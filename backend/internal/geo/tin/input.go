package tin

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/numeric"
)

const (
	// mmPerM is the resolution vertices are rounded to.
	mmPerM = 1000

	// maxCoordinateM bounds the size of a coordinate or height. It is far
	// beyond any projected CRS; what it guarantees is that a float64 still
	// resolves the millimetre, that the absolute position fits an int64 and
	// that no sum of heights overflows.
	maxCoordinateM = 1e9
)

// network is Build's input in canonical form: the distinct vertices in (x, y)
// order, their heights, and the distinct line segments between them in (from,
// to) order. Two inputs that differ only in the order of their points and
// lines, or in the direction of a line, give the same network bit for bit.
type network struct {
	vertices []vertex
	heights  []float64
	segments []segment

	// originXMM and originYMM are the position of vertex coordinate (0, 0): a
	// whole number of metres, so that rounding to the local grid is rounding to
	// the absolute millimetre.
	originXMM, originYMM int64

	stats Stats
}

// segment joins two vertices, from < to.
type segment struct{ from, to int }

// sample is one input point on the millimetre grid. source numbers it among
// the points, then the vertices of the lines in turn.
type sample struct {
	at     vertex
	z      float64
	source int
}

// newNetwork rounds, sorts and merges the input.
func newNetwork(points []Point, lines [][]Point) (*network, error) {
	total := len(points)
	for _, line := range lines {
		total += len(line)
	}

	all := make([]Point, 0, total)
	all = append(all, points...)

	for _, line := range lines {
		all = append(all, line...)
	}

	net := &network{}
	net.stats.InputPoints = total
	net.stats.LineVertices = total - len(points)

	samples, err := net.roundSamples(all)
	if err != nil {
		return nil, err
	}

	vertexOf := net.mergeSamples(samples)

	if len(net.vertices) < 3 {
		return nil, fmt.Errorf("%w: %d of %d samples", ErrTooFewPoints, len(net.vertices), total)
	}

	if net.collinear() {
		return nil, fmt.Errorf("%w: %d points", ErrCollinear, len(net.vertices))
	}

	net.collectSegments(vertexOf[len(points):], lines)

	return net, nil
}

// roundSamples checks every coordinate and moves it to the millimetre grid.
func (n *network) roundSamples(all []Point) ([]sample, error) {
	if len(all) == 0 {
		return nil, nil
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	inRange := true

	for _, p := range all {
		for _, v := range [...]float64{p.X, p.Y, p.Z} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: (%g, %g, %g)", ErrNonFinite, p.X, p.Y, p.Z)
			}

			inRange = inRange && math.Abs(v) <= maxCoordinateM
		}

		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}

	if !inRange {
		return nil, fmt.Errorf("%w: a coordinate or height is beyond %g m", ErrExtentTooLarge, float64(maxCoordinateM))
	}

	originX, originY := math.Floor(minX), math.Floor(minY)

	if toMM(maxX, originX) > maxExtentMM || toMM(maxY, originY) > maxExtentMM {
		return nil, fmt.Errorf("%w: the points span %g m by %g m, the limit is %g m",
			ErrExtentTooLarge, maxX-minX, maxY-minY, float64(maxExtentMM)/mmPerM)
	}

	n.originXMM, n.originYMM = int64(originX)*mmPerM, int64(originY)*mmPerM

	samples := make([]sample, len(all))

	for i, p := range all {
		z := p.Z
		if z == 0 {
			// -0 and +0 compare equal, so sorting cannot order them.
			z = 0
		}

		samples[i] = sample{at: vertex{toMM(p.X, originX), toMM(p.Y, originY)}, z: z, source: i}
	}

	return samples, nil
}

// toMM is v relative to origin, rounded to the millimetre.
func toMM(v, origin float64) int64 {
	return int64(math.Round((v - origin) * mmPerM))
}

// mergeSamples makes one vertex of all samples at one position and returns the
// vertex each source became.
func (n *network) mergeSamples(samples []sample) []int {
	// Samples equal in all three values stay in an undefined order. That shows
	// nowhere: they share a vertex, and their heights are the same number.
	slices.SortFunc(samples, func(a, b sample) int {
		return cmp.Or(cmp.Compare(a.at.x, b.at.x), cmp.Compare(a.at.y, b.at.y), cmp.Compare(a.z, b.z))
	})

	vertexOf := make([]int, len(samples))

	for start := 0; start < len(samples); {
		end := start + 1
		for end < len(samples) && samples[end].at == samples[start].at {
			end++
		}

		group := samples[start:end]
		for _, s := range group {
			vertexOf[s.source] = len(n.vertices)
		}

		n.vertices = append(n.vertices, group[0].at)
		n.heights = append(n.heights, meanHeight(group))

		if spread := group[len(group)-1].z - group[0].z; spread > 0 {
			n.stats.ConflictingHeights++
			n.stats.MaxHeightSpreadM = max(n.stats.MaxHeightSpreadM, spread)
		}

		start = end
	}

	n.stats.Vertices = len(n.vertices)
	n.stats.MergedDuplicates = n.stats.InputPoints - n.stats.Vertices

	return vertexOf
}

// meanHeight is the mean of a group of samples sorted by height. Every sample
// counts, so a height given twice weighs twice.
func meanHeight(group []sample) float64 {
	var sum numeric.CompensatedSum
	for _, s := range group {
		sum.Add(s.z)
	}

	// Rounding must not carry the mean of equal heights away from them.
	return min(max(sum.Sum()/float64(len(group)), group[0].z), group[len(group)-1].z)
}

// collinear reports whether all vertices lie on one line. The first and the
// last in (x, y) order are the two farthest apart on it, if there is one.
func (n *network) collinear() bool {
	first, last := n.vertices[0], n.vertices[len(n.vertices)-1]

	for _, v := range n.vertices {
		if orient(first, last, v) != 0 {
			return false
		}
	}

	return true
}

// collectSegments turns the lines into distinct segments in canonical order.
// vertexOf holds the vertices of all lines, one line after the other.
func (n *network) collectSegments(vertexOf []int, lines [][]Point) {
	for _, line := range lines {
		ids := vertexOf[:len(line)]
		vertexOf = vertexOf[len(line):]
		before := len(n.segments)

		for i := 1; i < len(ids); i++ {
			if from, to := ids[i-1], ids[i]; from != to {
				n.segments = append(n.segments, segment{min(from, to), max(from, to)})
			}
		}

		if len(n.segments) > before {
			n.stats.Lines++
		}
	}

	slices.SortFunc(n.segments, func(a, b segment) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})

	n.segments = slices.Compact(n.segments)
	n.stats.Segments = len(n.segments)
}
