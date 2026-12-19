// Package terrain provides elevation queries over a terrain surface loaded
// from a GeoTIFF digital terrain model (DTM).
package terrain

import (
	"fmt"
	"math"
)

// Model provides elevation queries over a terrain surface.
type Model interface {
	// ElevationAt returns the bilinear-interpolated elevation at (x, y) in the
	// terrain's native CRS. The second return value is false when the point
	// falls outside the terrain bounds, or when a nodata cell carries weight
	// in the interpolation there. A NaN cell is nodata whatever the file's
	// tags say.
	ElevationAt(x, y float64) (float64, bool)

	// Bounds returns [minX, minY, maxX, maxY] in the terrain's native CRS.
	Bounds() [4]float64

	// Info returns metadata about the terrain grid.
	Info() Info
}

// Info describes the dimensions and geospatial extent of a terrain model.
type Info struct {
	Bounds    [4]float64 `json:"bounds"`     // [minX, minY, maxX, maxY]
	PixelSize [2]float64 `json:"pixel_size"` // [sizeX, sizeY]
	GridSize  [2]int     `json:"grid_size"`  // [width, height]
}

// Load reads a GeoTIFF elevation raster and returns a Model for querying elevations.
// Supports single-band float32, float64, and int16 GeoTIFF files with strip
// or tile layout, uncompressed or deflate-compressed.
func Load(path string) (Model, error) {
	grid, err := readGeoTIFF(path)
	if err != nil {
		return nil, fmt.Errorf("terrain: load %q: %w", path, err)
	}

	return grid, nil
}

// LoadFromBytes parses a GeoTIFF from raw bytes and returns a Model.
func LoadFromBytes(data []byte) (Model, error) {
	grid, err := parseGeoTIFF(data)
	if err != nil {
		return nil, fmt.Errorf("terrain: parse: %w", err)
	}

	return grid, nil
}

// gridModel is an in-memory elevation grid with bilinear interpolation.
type gridModel struct {
	data       []float64
	width      int
	height     int
	originX    float64 // X coordinate of upper-left pixel center
	originY    float64 // Y coordinate of upper-left pixel center
	pixelSizeX float64 // positive; X increases rightward
	pixelSizeY float64 // positive; Y decreases downward
	noData     float64
	hasNoData  bool

	// edgeTolX and edgeTolY are how far past its outer edge the grid still
	// answers, in cells; see edgeTolerance.
	edgeTolX, edgeTolY float64
}

// maxEdgeTolerance caps edgeTolerance, in cells. Real rasters stay below it:
// 0.1 m cells at a UTM northing come to 8e-8. It is there for a header whose
// cells are smaller than its coordinates can resolve.
const maxEdgeTolerance = 1e-6

// edgeTolerance is the error, in cells, with which a point on the outer edge
// of a grid reaches ElevationAt's bounds check: the edge runs from first to
// last in world coordinates, in cells of pixelSize.
//
// The edge is half a cell from a pixel centre, and neither the stored centre,
// nor the edge as a caller computes it, nor their difference is exact. Each
// step is off by at most one unit in the last place of the largest coordinate
// on the edge, or of the extent, which is at most twice that. Those add up to
// about five units; eight leave some room. At a UTM northing that is 7
// nanometres, so nothing that is measurably outside gets in.
func edgeTolerance(first, last, pixelSize float64) float64 {
	const units = 8

	largest := max(math.Abs(first), math.Abs(last))
	unit := math.Nextafter(largest, math.Inf(1)) - largest

	tolerance := units * unit / pixelSize
	if tolerance < maxEdgeTolerance {
		return tolerance
	}

	// Also the answer for NaN, which a coordinate that is not finite gives and
	// against which no point would be outside.
	return maxEdgeTolerance
}

// withEdgeTolerance completes a grid whose place and size are set.
func withEdgeTolerance(g gridModel) *gridModel {
	bounds := g.Bounds()
	g.edgeTolX = edgeTolerance(bounds[0], bounds[2], g.pixelSizeX)
	g.edgeTolY = edgeTolerance(bounds[1], bounds[3], g.pixelSizeY)

	return &g
}

func (g *gridModel) Bounds() [4]float64 {
	minX := g.originX - g.pixelSizeX/2
	maxX := g.originX + float64(g.width-1)*g.pixelSizeX + g.pixelSizeX/2
	maxY := g.originY + g.pixelSizeY/2
	minY := g.originY - float64(g.height-1)*g.pixelSizeY - g.pixelSizeY/2

	return [4]float64{minX, minY, maxX, maxY}
}

func (g *gridModel) Info() Info {
	return Info{
		Bounds:    g.Bounds(),
		PixelSize: [2]float64{g.pixelSizeX, g.pixelSizeY},
		GridSize:  [2]int{g.width, g.height},
	}
}

func (g *gridModel) ElevationAt(x, y float64) (float64, bool) {
	// Convert world coordinates to continuous pixel coordinates.
	px := (x - g.originX) / g.pixelSizeX
	py := (g.originY - y) / g.pixelSizeY

	// Check bounds with a half-pixel margin (data covers pixel centers), and
	// the rounding of a point on the edge. Such a point reads the edge cell, as
	// the clamping below gives it for the whole margin.
	if px < -0.5-g.edgeTolX || px > float64(g.width)-0.5+g.edgeTolX ||
		py < -0.5-g.edgeTolY || py > float64(g.height)-0.5+g.edgeTolY {
		return 0, false
	}

	// Bilinear interpolation between four surrounding pixel centers.
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	x1 := x0 + 1
	y1 := y0 + 1

	// Clamp to valid pixel range.
	x0 = clampInt(x0, g.width-1)
	x1 = clampInt(x1, g.width-1)
	y0 = clampInt(y0, g.height-1)
	y1 = clampInt(y1, g.height-1)

	fx := px - math.Floor(px)
	fy := py - math.Floor(py)

	// A gap among the four is no height, unless its weight is zero: on a
	// cell's centre, or on the line to its eastern or southern neighbour's,
	// the cells beyond take no part, and a gap there must not lose the cell.
	// A weight is zero when one of its two factors is.
	v00, ok00 := g.neighbour(x0, y0, fx == 1 || fy == 1)
	v10, ok10 := g.neighbour(x1, y0, fx == 0 || fy == 1)
	v01, ok01 := g.neighbour(x0, y1, fx == 1 || fy == 0)
	v11, ok11 := g.neighbour(x1, y1, fx == 0 || fy == 0)

	if !ok00 || !ok10 || !ok01 || !ok11 {
		return 0, false
	}

	v := v00*(1-fx)*(1-fy) + v10*fx*(1-fy) + v01*(1-fx)*fy + v11*fx*fy

	return v, true
}

// EachCell calls fn with the centre and the stored value of every cell of the
// grid behind model, row by row from the north-west corner, skipping the gaps
// isGap names: NaN, and the declared nodata value.
// It stops at, and returns, the first error fn returns.
//
// It answers the stored values, not ElevationAt at the centres: bilinear
// interpolation at a centre computed in floating point can land a hair off
// the cell and mix in a neighbour, and a nodata neighbour would drop a cell
// that holds a value. It refuses a model that is not a loaded grid — a
// wrapper such as InComputeCRS answers queries in another CRS and has no
// cells of its own.
func EachCell(model Model, fn func(x, y, z float64) error) error {
	g, ok := model.(*gridModel)
	if !ok {
		return fmt.Errorf("terrain: %T is not a loaded grid and has no cells to enumerate", model)
	}

	for row := range g.height {
		y := g.originY - float64(row)*g.pixelSizeY

		for col := range g.width {
			v := g.at(col, row)
			if g.isGap(v) {
				continue
			}

			err := fn(g.originX+float64(col)*g.pixelSizeX, y, v)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (g *gridModel) at(x, y int) float64 {
	return g.data[y*g.width+x]
}

// neighbour answers the cell at (col, row) as one of the four ElevationAt
// interpolates between, and false when it is a gap (isGap) and weighs in.
//
// A weightless neighbour is not read. A gap there, or a value that is not
// finite, comes back as 0, which its zero weight turns into a zero term rather
// than a NaN. Any other value comes back as it is: times its zero weight it is
// a zero term already, and one whose sign the sum has always seen, so a
// terrain without gaps keeps the bits of its elevations.
func (g *gridModel) neighbour(col, row int, weightless bool) (float64, bool) {
	v := g.at(col, row)
	gap := g.isGap(v)

	if !weightless {
		return v, !gap
	}

	if gap || !isFinite(v) {
		return 0, true
	}

	return v, true
}

// isGap reports whether a stored value is no height: a NaN, whatever the file's
// tags say, or the GDAL_NODATA value the file declares. It is the one test
// ElevationAt and EachCell both apply.
//
// An infinite value is not a gap: EachCell yields it, and ElevationAt
// interpolates it wherever it weighs in.
func (g *gridModel) isGap(v float64) bool {
	return math.IsNaN(v) || g.hasNoData && v == g.noData
}

func clampInt(v, hi int) int {
	if v < 0 {
		return 0
	}

	if v > hi {
		return hi
	}

	return v
}
