// Package tin builds a terrain surface from scattered elevation points and from
// contour or break lines, and samples it onto a regular raster.
//
// The surface is a constrained Delaunay triangulation: every line segment is an
// edge of it, so the crest and the toe of an embankment stay where the lines
// put them instead of being cut off by triangles that join one toe to the
// other. Heights are linear within each triangle.
//
// # Determinism
//
// The same points and lines give the same bits whatever their order, whichever
// way a line runs, and on amd64 as on arm64. Coordinates are rounded to whole
// millimetres, sorted and merged before anything is built from them, every
// geometric decision is exact integer arithmetic, and no floating-point product
// is left for the compiler to fuse into an addition.
package tin

import "errors"

// Errors a caller can tell apart with errors.Is.
var (
	// ErrTooFewPoints: fewer than three points remain once samples at the same
	// millimetre are merged.
	ErrTooFewPoints = errors.New("tin: fewer than three distinct points")

	// ErrCollinear: all points lie on one line and span no surface.
	ErrCollinear = errors.New("tin: all points lie on one line")

	// ErrNonFinite: a coordinate or height is NaN or infinite.
	ErrNonFinite = errors.New("tin: coordinate is not a finite number")

	// ErrExtentTooLarge: the points span more than 1073.7 km on one axis, the
	// range of the exact predicates, or a coordinate or height is beyond 1e9 m,
	// where a float64 no longer resolves the millimetre with room to spare.
	ErrExtentTooLarge = errors.New("tin: coordinates exceed the range of the exact predicates")

	// ErrRasterOptions: the cell size or the cell limit is unusable.
	ErrRasterOptions = errors.New("tin: invalid raster options")
)

// Point is one elevation sample, in metres.
type Point struct{ X, Y, Z float64 }

// Stats counts what Build made of its input.
type Stats struct {
	// InputPoints counts every sample given: the points and the vertices of the
	// lines, LineVertices of them.
	InputPoints  int
	LineVertices int

	// Vertices counts the distinct positions after rounding to the millimetre,
	// MergedDuplicates the samples beyond the first at each. A vertex that two
	// lines share, or that closes a line, is such a duplicate.
	Vertices         int
	MergedDuplicates int

	// ConflictingHeights counts the positions whose samples differ in height at
	// all. They take the mean of their samples, one given twice counting twice.
	// MaxHeightSpreadM is the largest such difference, which tells measuring
	// noise from a mistake.
	ConflictingHeights int
	MaxHeightSpreadM   float64

	// Lines counts the lines with two or more distinct vertices, Segments the
	// distinct segments they consist of: one that occurs twice, in either
	// direction, counts once.
	Lines    int
	Segments int

	// UnenforcedCrossings counts the segments that are not edges of the surface
	// because they properly cross one that is: the two meet in one point that
	// is inside both and is no vertex. A segment counts once however many it
	// crosses.
	//
	// Segments are taken in the order of their vertices, sorted by x and then
	// y, and the earlier of two wins. The whole of the later one is dropped,
	// its end points stay. Segments that share an end, that overlap, or that
	// meet in a vertex are no crossings: each is enforced as the chain of edges
	// between the vertices on it.
	UnenforcedCrossings int

	// Triangles counts the triangles of the surface.
	Triangles int
}

// Surface is a constrained Delaunay triangulation of elevation samples. Use
// Build to make one. It is not changed afterwards and may be shared between
// goroutines.
type Surface struct {
	mesh    *mesh
	heights []float64 // one per vertex
	stats   Stats

	// originXMM and originYMM are the position of vertex coordinate (0, 0),
	// low and high the corners of the box around all vertices.
	originXMM, originYMM int64
	low, high            vertex
}

// Build triangulates the points together with the vertices of the lines, and
// enforces each segment of the lines as an edge. A line of one vertex adds that
// vertex, an empty one nothing.
//
// It takes O(n log n) time for the triangulation. A segment costs the edges it
// crosses times at worst their number again, so input made for the purpose can
// still take time in proportion to the square of its size.
func Build(points []Point, lines [][]Point) (*Surface, error) {
	net, err := newNetwork(points, lines)
	if err != nil {
		return nil, err
	}

	surface := &Surface{
		mesh:      newMesh(newDelaunay(net.vertices)),
		heights:   net.heights,
		stats:     net.stats,
		originXMM: net.originXMM,
		originYMM: net.originYMM,
		low:       net.vertices[0],
		high:      net.vertices[0],
	}

	for _, v := range net.vertices {
		surface.low = vertex{min(surface.low.x, v.x), min(surface.low.y, v.y)}
		surface.high = vertex{max(surface.high.x, v.x), max(surface.high.y, v.y)}
	}

	for _, s := range net.segments {
		enforced, err := surface.mesh.insert(s)
		if err != nil {
			return nil, err
		}

		if !enforced {
			surface.stats.UnenforcedCrossings++
		}
	}

	surface.stats.Triangles = len(surface.mesh.from) / 3

	return surface, nil
}

// Stats returns the counts of the Build that made the surface.
func (s *Surface) Stats() Stats { return s.stats }
