// Package contour turns a computed raster into ISO-band contour lines.
//
// It is its own package because marching squares has three consumers that must
// not be able to disagree: `aconiq export --format contour-geojson|contour-gpkg`,
// which writes the files a reviewer opens in QGIS; the WebAssembly kernel,
// which gives browser mode contours at all; and GET /api/v1/runs/{id}/contours,
// which gives API mode the same. Where a 55 dB line falls is read as an
// assessment, so a second implementation in any of the three would be a second
// answer to that question with nothing holding the two together.
//
// It is deliberately below all three rather than inside one of them, for the
// reason internal/geo/crstransform gives for the projection — but here there is
// a second, harder constraint. It used to live in internal/report/export, and
// that package cannot be imported by the kernel: its GeoPackage writer reaches
// modernc.org/sqlite through database/sql, which would link libc and an SQL
// engine into a WebAssembly binary to reach one file of geometry. This package
// depends on internal/results — which has no non-stdlib dependencies at
// all — on internal/geo for the reprojection, and on internal/acoustics (which
// imports only math) for the silence threshold, and on nothing else. Keep it
// that way: an import added here is an import added to the browser bundle.
//
// The writers stay in internal/report/export, which is where writing files
// belongs, and that package keeps aliases for everything it re-exports so no
// caller and no golden had to move when this package was split out.
package contour

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/results"
)

// Line is a single contour at a given dB level.
type Line struct {
	Level    float64      `json:"level"`
	BandName string       `json:"band_name"`
	Points   [][2]float64 `json:"points"`
}

// Options configures contour generation.
type Options struct {
	// Interval is the dB step between contour levels (default 5 per EU END convention).
	Interval float64

	// MinLevel is the minimum contour level to generate. Zero means auto-detect from data.
	MinLevel float64

	// MaxLevel is the maximum contour level to generate. Zero means auto-detect from data.
	MaxLevel float64
}

// DefaultInterval is 5 dB per EU Environmental Noise Directive convention.
const DefaultInterval = 5.0

// MaxLevels is how many levels one band may be traced at (owner decision,
// 2026-12-22). A run's levels span some hundred decibels, so only a tiny
// interval or a damaged raster reaches it.
const MaxLevels = 1000

// ErrTooManyLevels is a level range and an interval that give more than
// MaxLevels levels. Without the refusal the request never ends: an interval of
// 1e-300 dB takes the process's memory first, and at the magnitude of a damaged
// cell such as 1e300 adding the interval no longer changes the level at all.
var ErrTooManyLevels = errors.New("too many contour levels")

// GenerateContours generates ISO-band contour lines from a raster using marching squares.
func GenerateContours(raster *results.Raster, gt GeoTransform, opts Options) ([]Line, error) {
	if raster == nil {
		return nil, errors.New("raster is nil")
	}

	meta := raster.Metadata()
	if meta.Width < 2 || meta.Height < 2 {
		return nil, fmt.Errorf("raster too small for contour generation (%dx%d)", meta.Width, meta.Height)
	}

	if opts.Interval <= 0 {
		opts.Interval = DefaultInterval
	}

	var allContours []Line

	for band := range meta.Bands {
		bandName := contourBandName(meta, band)

		grid, dataMin, dataMax, err := extractBandGrid(raster, meta, band)
		if err != nil {
			return nil, err
		}

		if math.IsInf(dataMin, 1) || math.IsInf(dataMax, -1) {
			continue // no valid data in this band
		}

		minLevel, maxLevel := contourLevelRange(opts, dataMin, dataMax)

		levels, err := contourLevels(bandName, minLevel, maxLevel, opts.Interval)
		if err != nil {
			return nil, err
		}

		for _, level := range levels {
			allContours = append(allContours, contoursForLevel(grid, meta, gt, level, bandName)...)
		}
	}

	return allContours, nil
}

// contourBandName resolves the display name of a raster band.
func contourBandName(meta results.RasterMetadata, band int) string {
	if band < len(meta.BandNames) && meta.BandNames[band] != "" {
		return meta.BandNames[band]
	}

	return fmt.Sprintf("band%d", band)
}

// extractBandGrid reads one band into a 2D grid and reports its valid data range.
//
// A silent cell is written into the grid as nodata, so from here on the tracer
// cannot tell it from a building-masked cell: it stays out of the level range
// and marching squares skips every cell it is a corner of. A standard writes
// acoustics.SilenceDB (-999 dB) where a receiver has no contribution, and read
// as a number that pulled every contour beside it towards -999 dB and, through
// the auto-detected range, added a level every Interval from there upwards.
// The rule is the energetic sum's (acoustics.SilenceThresholdDB, inclusive), as
// it is for the map and the table in frontend/src/results/level.ts.
//
// No cell is non-finite, and this function relies on it: a NaN would fail every
// comparison in marching squares, the nodata test included, and a +Inf would
// become the top of the level range. results.Raster guarantees it — Set and Fill refuse such a value,
// and DecodeRaster and LoadRaster read a stored one as nodata. meta.NoData is
// finite too, because results.NewRaster refuses one that is not, so the equality
// test in appendCellSegments holds for every cell written here.
func extractBandGrid(raster *results.Raster, meta results.RasterMetadata, band int) ([][]float64, float64, float64, error) {
	grid := make([][]float64, meta.Height)
	dataMin := math.Inf(1)
	dataMax := math.Inf(-1)

	for y := range meta.Height {
		grid[y] = make([]float64, meta.Width)

		for x := range meta.Width {
			val, err := raster.At(x, y, band)
			if err != nil {
				return nil, 0, 0, fmt.Errorf("read raster band %d at (%d, %d): %w", band, x, y, err)
			}

			if val <= acoustics.SilenceThresholdDB {
				val = meta.NoData
			}

			grid[y][x] = val

			if val != meta.NoData {
				if val < dataMin {
					dataMin = val
				}

				if val > dataMax {
					dataMax = val
				}
			}
		}
	}

	return grid, dataMin, dataMax, nil
}

// contourLevelRange determines the min/max contour levels, auto-detecting from data when unset.
func contourLevelRange(opts Options, dataMin float64, dataMax float64) (float64, float64) {
	minLevel := opts.MinLevel
	if minLevel == 0 {
		minLevel = math.Floor(dataMin/opts.Interval) * opts.Interval
	}

	maxLevel := opts.MaxLevel
	if maxLevel == 0 {
		maxLevel = math.Ceil(dataMax/opts.Interval) * opts.Interval
	}

	return minLevel, maxLevel
}

// contourLevels lists the levels from minLevel to maxLevel, and refuses a list
// of more than MaxLevels or one that would never end.
//
// It takes the steps rather than dividing the range by the interval, because
// the sums are rounded: near 2^53 adding 1 dB advances from one level and
// stalls at the next, and at 1e300 it stalls at once, while the quotient says
// that a few steps are enough.
func contourLevels(bandName string, minLevel, maxLevel, interval float64) ([]float64, error) {
	refusal := fmt.Errorf(
		"%w: band %q from %g dB to %g dB at an interval of %g dB gives more than %d; "+
			"use a larger interval, or check the raster for damaged cells if that range is implausible",
		ErrTooManyLevels, bandName, minLevel, maxLevel, interval, MaxLevels,
	)

	if math.IsNaN(minLevel) || math.IsNaN(maxLevel) || math.IsNaN(interval) {
		return nil, refusal
	}

	var levels []float64

	for level := minLevel; level <= maxLevel; {
		if len(levels) == MaxLevels {
			return nil, refusal
		}

		levels = append(levels, level)

		next := level + interval
		if next <= level {
			return nil, refusal
		}

		level = next
	}

	return levels, nil
}

// contoursForLevel builds the projected contour lines of a single level for one band.
func contoursForLevel(grid [][]float64, meta results.RasterMetadata, gt GeoTransform, level float64, bandName string) []Line {
	segments := marchingSquares(grid, level, meta.NoData)
	lines := joinSegments(segments)

	out := make([]Line, 0, len(lines))

	for _, pts := range lines {
		// Transform pixel coordinates to projected coordinates.
		projected := make([][2]float64, len(pts))
		for i, pt := range pts {
			// pt is in grid coordinates (col, row from bottom).
			// GeoTransform: origin is top-left corner of top-left pixel.
			// Our grid row 0 = bottom (MinY), so we flip.
			gx := gt.OriginX + (pt[0]+0.5)*gt.PixelSizeX
			gy := gt.OriginY + (float64(meta.Height)-pt[1]-0.5)*gt.PixelSizeY
			projected[i] = [2]float64{gx, gy}
		}

		out = append(out, Line{
			Level:    level,
			BandName: bandName,
			Points:   projected,
		})
	}

	return out
}

// marchingSquares extracts line segments for a single contour level.
// Returns segments as pairs of [2]float64 (start, end) in grid coordinates.
func marchingSquares(grid [][]float64, level float64, nodata float64) [][2][2]float64 {
	height := len(grid)
	if height < 2 {
		return nil
	}

	width := len(grid[0])
	if width < 2 {
		return nil
	}

	var segments [][2][2]float64

	for row := range height - 1 {
		for col := range width - 1 {
			segments = appendCellSegments(segments, grid, row, col, level, nodata)
		}
	}

	return segments
}

// cellCorners holds the four corner values of a marching-squares cell
// (bottom-left origin convention).
type cellCorners struct {
	bl float64
	br float64
	tr float64
	tl float64
}

// cellEdges holds the interpolated crossing points on the four cell edges.
type cellEdges struct {
	bottom [2]float64
	right  [2]float64
	top    [2]float64
	left   [2]float64
}

// appendCellSegments appends the contour segments produced by a single cell.
// It preserves the original per-cell evaluation and append order exactly.
func appendCellSegments(segments [][2][2]float64, grid [][]float64, row int, col int, level float64, nodata float64) [][2][2]float64 {
	// bl=grid[row][col], br=grid[row][col+1], tr=grid[row+1][col+1], tl=grid[row+1][col]
	c := cellCorners{
		bl: grid[row][col],
		br: grid[row][col+1],
		tr: grid[row+1][col+1],
		tl: grid[row+1][col],
	}

	// Skip cells with nodata corners.
	if c.bl == nodata || c.br == nodata || c.tr == nodata || c.tl == nodata {
		return segments
	}

	caseIdx := marchingSquaresCase(c, level)
	if caseIdx == 0 || caseIdx == 15 {
		return segments // fully below or above
	}

	// Interpolation helpers.
	fcol := float64(col)
	frow := float64(row)

	// Edge midpoints with linear interpolation.
	edges := cellEdges{
		// Bottom edge (bl-br).
		bottom: [2]float64{fcol + interpolate(c.bl, c.br, level), frow},
		// Right edge (br-tr).
		right: [2]float64{fcol + 1, frow + interpolate(c.br, c.tr, level)},
		// Top edge (tl-tr).
		top: [2]float64{fcol + interpolate(c.tl, c.tr, level), frow + 1},
		// Left edge (bl-tl).
		left: [2]float64{fcol, frow + interpolate(c.bl, c.tl, level)},
	}

	return appendCaseSegments(segments, caseIdx, edges, c, level)
}

// marchingSquaresCase computes the 4-bit case index of a cell.
func marchingSquaresCase(c cellCorners, level float64) int {
	caseIdx := 0
	if c.bl >= level {
		caseIdx |= 1
	}

	if c.br >= level {
		caseIdx |= 2
	}

	if c.tr >= level {
		caseIdx |= 4
	}

	if c.tl >= level {
		caseIdx |= 8
	}

	return caseIdx
}

// appendCaseSegments appends the segments of one non-degenerate marching-squares case.
// Cases 5 and 10 are ambiguous saddles resolved via the cell center value.
func appendCaseSegments(segments [][2][2]float64, caseIdx int, e cellEdges, c cellCorners, level float64) [][2][2]float64 {
	switch caseIdx {
	case 5:
		// Saddle point: use center value to disambiguate.
		if cellCenter(c) >= level {
			return append(segments, [2][2]float64{e.top, e.left}, [2][2]float64{e.right, e.bottom})
		}

		return append(segments, [2][2]float64{e.top, e.right}, [2][2]float64{e.bottom, e.left})
	case 10:
		// Saddle point.
		if cellCenter(c) >= level {
			return append(segments, [2][2]float64{e.bottom, e.right}, [2][2]float64{e.left, e.top})
		}

		return append(segments, [2][2]float64{e.bottom, e.left}, [2][2]float64{e.right, e.top})
	default:
		return appendUnambiguousCaseSegments(segments, caseIdx, e)
	}
}

// appendUnambiguousCaseSegments appends the single segment of a non-saddle case.
func appendUnambiguousCaseSegments(segments [][2][2]float64, caseIdx int, e cellEdges) [][2][2]float64 {
	switch caseIdx {
	case 1:
		return append(segments, [2][2]float64{e.bottom, e.left})
	case 2:
		return append(segments, [2][2]float64{e.right, e.bottom})
	case 3:
		return append(segments, [2][2]float64{e.right, e.left})
	case 4:
		return append(segments, [2][2]float64{e.top, e.right})
	case 6:
		return append(segments, [2][2]float64{e.top, e.bottom})
	case 7:
		return append(segments, [2][2]float64{e.top, e.left})
	case 8:
		return append(segments, [2][2]float64{e.left, e.top})
	case 9:
		return append(segments, [2][2]float64{e.bottom, e.top})
	case 11:
		return append(segments, [2][2]float64{e.right, e.top})
	case 12:
		return append(segments, [2][2]float64{e.left, e.right})
	case 13:
		return append(segments, [2][2]float64{e.bottom, e.right})
	case 14:
		return append(segments, [2][2]float64{e.left, e.bottom})
	default:
		return segments
	}
}

// cellCenter is the mean of the four corner values, used to disambiguate saddle cases.
func cellCenter(c cellCorners) float64 {
	return (c.bl + c.br + c.tr + c.tl) / 4
}

// interpolate computes the fractional position between a and b where the level crosses.
func interpolate(a float64, b float64, level float64) float64 {
	denom := b - a
	if math.Abs(denom) < 1e-12 {
		return 0.5
	}

	t := (level - a) / denom
	if t < 0 {
		t = 0
	}

	if t > 1 {
		t = 1
	}

	return t
}

// endpoint is the quantized key of a segment endpoint used for adjacency lookup.
type endpoint struct {
	x, y float64
}

func quantizeCoord(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func endpointKey(pt [2]float64) endpoint {
	return endpoint{quantizeCoord(pt[0]), quantizeCoord(pt[1])}
}

// firstUnused returns the first not-yet-consumed segment index from candidates,
// preserving the insertion order of the adjacency lists.
func firstUnused(candidates []int, used []bool) (int, bool) {
	for _, idx := range candidates {
		if used[idx] {
			continue
		}

		return idx, true
	}

	return 0, false
}

// extendLineForward repeatedly appends segments whose start matches the line end.
func extendLineForward(line [][2]float64, segments [][2][2]float64, startIndex map[endpoint][]int, used []bool) [][2]float64 {
	for {
		idx, found := firstUnused(startIndex[endpointKey(line[len(line)-1])], used)
		if !found {
			return line
		}

		used[idx] = true
		line = append(line, segments[idx][1])
	}
}

// extendLineBackward repeatedly prepends segments whose end matches the line start.
func extendLineBackward(line [][2]float64, segments [][2][2]float64, endIndex map[endpoint][]int, used []bool) [][2]float64 {
	for {
		idx, found := firstUnused(endIndex[endpointKey(line[0])], used)
		if !found {
			return line
		}

		used[idx] = true
		line = append([][2]float64{segments[idx][0]}, line...)
	}
}

// joinSegments connects contiguous segments into polylines.
func joinSegments(segments [][2][2]float64) [][][2]float64 {
	if len(segments) == 0 {
		return nil
	}

	const eps = 1e-9

	_ = eps // used conceptually via quantize

	// Build adjacency.
	used := make([]bool, len(segments))
	startIndex := make(map[endpoint][]int)
	endIndex := make(map[endpoint][]int)

	for i, seg := range segments {
		sk := endpointKey(seg[0])
		ek := endpointKey(seg[1])

		startIndex[sk] = append(startIndex[sk], i)
		endIndex[ek] = append(endIndex[ek], i)
	}

	var lines [][][2]float64

	for i := range segments {
		if used[i] {
			continue
		}

		used[i] = true
		line := [][2]float64{segments[i][0], segments[i][1]}

		// Extend forward from the end, then backward from the start.
		line = extendLineForward(line, segments, startIndex, used)
		line = extendLineBackward(line, segments, endIndex, used)

		if len(line) >= 2 {
			lines = append(lines, line)
		}
	}

	// Sort for deterministic output.
	sort.Slice(lines, func(i, j int) bool {
		if lines[i][0][0] != lines[j][0][0] {
			return lines[i][0][0] < lines[j][0][0]
		}

		return lines[i][0][1] < lines[j][0][1]
	})

	return lines
}
