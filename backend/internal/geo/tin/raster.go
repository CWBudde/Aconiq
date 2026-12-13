package tin

import (
	"fmt"
	"math"
)

const (
	// NoData is the value of a cell no triangle covers.
	NoData = -9999.0

	// minMaxCells is the smallest cell limit Rasterize takes. Cells as large as
	// the surface can still cut it in two on each axis, because their edges are
	// multiples of the cell size and not fitted to the surface.
	minMaxCells = 4

	// coarseStepMM is the step in which a cell size grows: one decimetre.
	coarseStepMM = 100
)

// RasterOptions configures Surface.Rasterize.
type RasterOptions struct {
	// CellSizeM is the edge length of a cell: a whole number of millimetres,
	// at most 1073.7 km.
	CellSizeM float64

	// MaxCells limits Width*Height, and with it the memory of the result (eight
	// bytes a cell). It must be at least 4.
	MaxCells int
}

// Grid is a north-up raster of square cells.
type Grid struct {
	// OriginX and OriginY are the upper-left corner of the upper-left cell, in
	// whole multiples of CellSizeM.
	OriginX, OriginY float64

	CellSizeM     float64
	Width, Height int

	// Values holds one height per cell, row by row from north to south and from
	// west to east within a row.
	Values []float64

	// NoData marks a cell whose centre lies outside the surface. A surface with
	// samples at that very height cannot be told from a gap by its values.
	NoData float64

	// CoveredCells counts the cells that have a height. It is zero when the
	// surface is so small that it misses every cell centre.
	CoveredCells int

	// Coarsened reports that CellSizeM is larger than the size asked for.
	Coarsened bool
}

// layout is the position of a raster in millimetres: cells of size cell, the
// first one's outer corner at (west, north) relative to the surface's origin.
type layout struct {
	cell, west, north int64
	width, height     int64
}

// Rasterize samples the surface at the centre of every cell.
//
// A height is interpolated linearly in the triangle that contains the centre. A
// centre on an edge of the convex hull belongs to the surface; one outside the
// hull has no height, and none is extrapolated for it. Both are decided
// exactly, in integers. A centre on an edge between two triangles takes its
// height from the one stored first, which is the same one on every run; the two
// differ at most in the last bits.
//
// When the cells would number more than opts.MaxCells, the cell size becomes
// the smallest whole number of decimetres above the one asked for that fits,
// and Grid.Coarsened is set.
//
// It walks the triangles row by row, so it takes time in proportion to the
// cells covered plus the rows each triangle spans.
func (s *Surface) Rasterize(opts RasterOptions) (Grid, error) {
	if s == nil || s.mesh == nil {
		return Grid{}, fmt.Errorf("%w: the surface is empty", ErrTooFewPoints)
	}

	cell, err := opts.cellMM()
	if err != nil {
		return Grid{}, err
	}

	at, coarsened := s.fitLayout(cell, int64(opts.MaxCells))

	grid := Grid{
		OriginX:   metres(s.originXMM + at.west),
		OriginY:   metres(s.originYMM + at.north),
		CellSizeM: metres(at.cell),
		Width:     int(at.width),
		Height:    int(at.height),
		Values:    make([]float64, at.width*at.height),
		NoData:    NoData,
		Coarsened: coarsened,
	}

	// NaN stands for "not reached yet": no triangle ever yields it, while
	// NoData could be a real height.
	for i := range grid.Values {
		grid.Values[i] = math.NaN()
	}

	for e := 0; e < len(s.mesh.from); e += 3 {
		s.paint(&grid, at, e)
	}

	for i, v := range grid.Values {
		if math.IsNaN(v) {
			grid.Values[i] = NoData
		}
	}

	return grid, nil
}

// metres converts millimetres. The quotient is the float64 nearest to the
// decimal number, so 2100 mm give exactly the constant 2.1.
func metres(mm int64) float64 { return float64(mm) / mmPerM }

func (o RasterOptions) cellMM() (int64, error) {
	if o.MaxCells < minMaxCells {
		return 0, fmt.Errorf("%w: a limit of %d cells, the smallest is %d", ErrRasterOptions, o.MaxCells, minMaxCells)
	}

	// Written so that NaN fails it too.
	if !(o.CellSizeM > 0 && o.CellSizeM <= maxCoordinateM) {
		return 0, fmt.Errorf("%w: cell size %g m", ErrRasterOptions, o.CellSizeM)
	}

	mm := int64(math.Round(o.CellSizeM * mmPerM))
	if mm > maxExtentMM || metres(mm) != o.CellSizeM {
		return 0, fmt.Errorf("%w: cell size %g m is not a whole number of millimetres up to %d",
			ErrRasterOptions, o.CellSizeM, maxExtentMM)
	}

	return mm, nil
}

// layoutFor is the smallest raster of whole cells that holds the surface.
func (s *Surface) layoutFor(cell int64) layout {
	west, east := floorDiv(s.originXMM+s.low.x, cell), -floorDiv(-s.originXMM-s.high.x, cell)
	south, north := floorDiv(s.originYMM+s.low.y, cell), -floorDiv(-s.originYMM-s.high.y, cell)

	return layout{
		cell:   cell,
		west:   west*cell - s.originXMM,
		north:  north*cell - s.originYMM,
		width:  east - west,
		height: north - south,
	}
}

// fitLayout grows the cell until the raster has at most maxCells cells, and
// reports whether it had to.
//
// The cell count does not fall steadily with the cell size, because the edges
// move with it, so the sizes are tried one by one. The search starts at the
// size below which the surface alone has more area, or more length, than
// maxCells cells. It ends at the surface's own extent at the latest, where two
// cells an axis are enough.
func (s *Surface) fitLayout(cell, maxCells int64) (layout, bool) {
	at := s.layoutFor(cell)
	if at.width*at.height <= maxCells {
		return at, false
	}

	width, height := float64(s.high.x-s.low.x), float64(s.high.y-s.low.y)
	limit := float64(maxCells)
	bound := max(math.Sqrt(width*height/limit), width/limit, height/limit)

	// One step back leaves room for the rounding in bound.
	step := max(cell/coarseStepMM+1, int64(bound)/coarseStepMM-1)

	for {
		at = s.layoutFor(step * coarseStepMM)
		if at.width*at.height <= maxCells {
			return at, true
		}

		step++
	}
}

// paint writes the cells whose centres lie in the triangle of half-edges e to
// e+2 and that have no height yet.
//
// It works in half millimetres, where a cell centre is an integer whatever the
// cell size.
func (s *Surface) paint(grid *Grid, at layout, e int) {
	corner := func(i int) vertex {
		v := s.mesh.vertices[s.mesh.from[e+i]]

		return vertex{2 * v.x, 2 * v.y}
	}

	tri := [3]vertex{corner(0), corner(1), corner(2)}
	heights := s.planeOf(e)
	step := 2 * at.cell

	// Centres stand at left + col*step and at top - row*step.
	left, top := 2*at.west+at.cell, 2*at.north-at.cell
	firstRow := -floorDiv(max(tri[0].y, tri[1].y, tri[2].y)-top, step)
	lastRow := floorDiv(top-min(tri[0].y, tri[1].y, tri[2].y), step)

	for row := firstRow; row <= lastRow; row++ {
		y := top - row*step
		from, to := span(tri, y)

		firstCol, lastCol := -floorDiv(left-from, step), floorDiv(to-left, step)
		for col := firstCol; col <= lastCol; col++ {
			cell := &grid.Values[row*at.width+col]
			if math.IsNaN(*cell) {
				*cell = heights.at(tri, vertex{left + col*step, y})
				grid.CoveredCells++
			}
		}
	}
}

// span returns the first and the last integer x on the line y that lie in the
// counter-clockwise triangle, whose y range must include the line.
func span(tri [3]vertex, y int64) (int64, int64) {
	from, to := int64(math.MinInt64), int64(math.MaxInt64)

	for i, a := range tri {
		b := tri[(i+1)%3]
		dx, dy := b.x-a.x, b.y-a.y

		// The interior lies left of a side: west of it where it climbs, east of
		// it where it falls. Horizontal sides are the y range's business.
		switch {
		case dy > 0:
			to = min(to, a.x+floorDiv(dx*(y-a.y), dy))
		case dy < 0:
			from = max(from, a.x-floorDiv(dx*(y-a.y), -dy))
		}
	}

	return from, to
}

// plane interpolates between the heights of a triangle's corners.
type plane struct {
	z         [3]float64
	low, high float64
}

func (s *Surface) planeOf(e int) plane {
	from := s.mesh.from[e : e+3]
	z := [3]float64{s.heights[from[0]], s.heights[from[1]], s.heights[from[2]]}

	return plane{z: z, low: min(z[0], z[1], z[2]), high: max(z[0], z[1], z[2])}
}

// at is the height at a position inside the triangle.
//
// The explicit float64 conversions are load-bearing: they keep Go from fusing a
// product into the addition after it, which arm64 would do and amd64 would not,
// and the two would then write different files.
func (p plane) at(tri [3]vertex, v vertex) float64 {
	// Each weight is twice the area of the triangle that v spans with the side
	// opposite a corner. Both they and their sum are exact.
	w0, w1, w2 := orient(tri[1], tri[2], v), orient(tri[2], tri[0], v), orient(tri[0], tri[1], v)
	area := float64(w0 + w1 + w2)

	rise := float64((p.z[1]-p.z[0])*float64(w1)) + float64((p.z[2]-p.z[0])*float64(w2))

	// Rounding must not carry a height past the corners it lies between.
	return min(max(p.z[0]+float64(rise/area), p.low), p.high)
}

// floorDiv divides rounding down; b must be positive. The quotient rounded up
// is -floorDiv(-a, b).
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}

	return q
}
