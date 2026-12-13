package tin

import (
	"cmp"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// bigOrient and bigInCircle restate the predicates as determinants in
// arithmetic that cannot overflow.
func bigOrient(a, b, c vertex) int {
	sub := func(p, q int64) *big.Int { return new(big.Int).Sub(big.NewInt(p), big.NewInt(q)) }
	left := new(big.Int).Mul(sub(b.x, a.x), sub(c.y, a.y))
	right := new(big.Int).Mul(sub(b.y, a.y), sub(c.x, a.x))

	return left.Cmp(right)
}

func bigInCircle(a, b, c, d vertex) bool {
	mul := func(p, q *big.Int) *big.Int { return new(big.Int).Mul(p, q) }
	sub := func(p, q *big.Int) *big.Int { return new(big.Int).Sub(p, q) }
	add := func(p, q *big.Int) *big.Int { return new(big.Int).Add(p, q) }

	var rows [3][3]*big.Int

	for i, p := range [...]vertex{a, b, c} {
		dx := sub(big.NewInt(p.x), big.NewInt(d.x))
		dy := sub(big.NewInt(p.y), big.NewInt(d.y))
		rows[i] = [3]*big.Int{dx, dy, add(mul(dx, dx), mul(dy, dy))}
	}

	minor := func(p, q [3]*big.Int) *big.Int { return sub(mul(p[0], q[1]), mul(p[1], q[0])) }
	det := add(
		add(mul(rows[0][2], minor(rows[1], rows[2])), mul(rows[1][2], minor(rows[2], rows[0]))),
		mul(rows[2][2], minor(rows[0], rows[1])),
	)

	return det.Sign() > 0
}

func TestPredicatesMatchBigIntegers(t *testing.T) {
	const top = maxExtentMM

	rng := newRand(11)

	check := func(a, b, c, d vertex) {
		t.Helper()

		side := orient(a, b, c)
		if cmp.Compare(side, 0) != bigOrient(a, b, c) {
			t.Fatalf("orient(%v, %v, %v) = %d", a, b, c, side)
		}

		// The raster asks in half millimetres.
		double := func(v vertex) vertex { return vertex{2 * v.x, 2 * v.y} }
		if cmp.Compare(orient(double(a), double(b), double(c)), 0) != cmp.Compare(side, 0) {
			t.Fatalf("orient overflows in half millimetres at %v, %v, %v", a, b, c)
		}

		if side < 0 {
			b, c = c, b
		}

		if got, want := inCircle(a, b, c, d), bigInCircle(a, b, c, d); side != 0 && got != want {
			t.Fatalf("inCircle(%v, %v, %v, %v) = %t", a, b, c, d, got)
		}
	}

	// Every arrangement of the extreme corners and their neighbours.
	extreme := make([]vertex, 0, 20)

	for _, x := range []int64{0, 1, top / 2, top - 1, top} {
		for _, y := range []int64{0, 1, top - 1, top} {
			extreme = append(extreme, vertex{x, y})
		}
	}

	for _, a := range extreme {
		for _, b := range extreme {
			for _, c := range extreme {
				check(a, b, c, extreme[rng.IntN(len(extreme))])
				check(a, b, c, vertex{rng.Int64N(top + 1), rng.Int64N(top + 1)})
			}
		}
	}

	for _, size := range []int64{4, 1000, 1 << 22, top + 1} {
		for range 5000 {
			var v [4]vertex
			for i := range v {
				v[i] = vertex{rng.Int64N(size), rng.Int64N(size)}
			}

			check(v[0], v[1], v[2], v[3])
		}
	}
}

func TestCocircularVerticesAreNotInside(t *testing.T) {
	square := [4]vertex{{0, 0}, {maxExtentMM, 0}, {maxExtentMM, maxExtentMM}, {0, maxExtentMM}}

	for i := range square {
		if inCircle(square[i], square[(i+1)%4], square[(i+2)%4], square[(i+3)%4]) {
			t.Errorf("corner %d lies inside the circle through the others", (i+3)%4)
		}
	}

	inside := vertex{1, 1}
	if !inCircle(square[0], square[1], square[2], inside) {
		t.Error("a vertex next to the corner lies outside")
	}
}

// keptSegments finds by exhaustion which segments Build must enforce: in
// canonical order, each that properly crosses none kept before it.
func keptSegments(net *network) []segment {
	v := net.vertices

	crosses := func(s, o segment) bool {
		a, b, c, d := v[s.from], v[s.to], v[o.from], v[o.to]
		if cmp.Compare(orient(a, b, c), 0)*cmp.Compare(orient(a, b, d), 0) >= 0 ||
			cmp.Compare(orient(c, d, a), 0)*cmp.Compare(orient(c, d, b), 0) >= 0 {
			return false
		}

		// They cross in one point inside both. A vertex there splits them.
		return !slices.ContainsFunc(v, func(w vertex) bool { return orient(a, b, w) == 0 && orient(c, d, w) == 0 })
	}

	var kept []segment

	for _, s := range net.segments {
		if !slices.ContainsFunc(kept, func(o segment) bool { return crosses(s, o) }) {
			kept = append(kept, s)
		}
	}

	return kept
}

// chainOf lists the edges a segment consists of: between successive vertices
// on it.
func chainOf(vertices []vertex, s segment) []segment {
	a, b := vertices[s.from], vertices[s.to]

	var chain []segment

	last := s.from
	// The vertices are in (x, y) order, so those on a segment run along it.
	for i := s.from + 1; i <= s.to; i++ {
		if orient(a, b, vertices[i]) == 0 {
			chain = append(chain, segment{last, i})
			last = i
		}
	}

	return chain
}

// hullArea is twice the area of the convex hull, by Andrew's monotone chain.
func hullArea(vertices []vertex) int64 {
	var hull []vertex

	half := func(seq []vertex) {
		base := len(hull)
		for _, v := range seq {
			for len(hull) >= base+2 && orient(hull[len(hull)-2], hull[len(hull)-1], v) <= 0 {
				hull = hull[:len(hull)-1]
			}

			hull = append(hull, v)
		}

		hull = hull[:len(hull)-1]
	}

	half(vertices)

	reversed := slices.Clone(vertices)
	slices.Reverse(reversed)
	half(reversed)

	var area int64
	for i := 1; i+1 < len(hull); i++ {
		area += orient(hull[0], hull[i], hull[i+1])
	}

	return area
}

// checkStructure verifies what every half-edge mesh must hold.
func checkStructure(tb testing.TB, m *mesh) {
	tb.Helper()

	degree := make([]int, len(m.vertices))

	var area int64

	for e := range m.from {
		from, to := m.from[e], m.from[nextSide(e)]
		degree[from]++

		if e%3 == 0 {
			twice := orient(m.vertices[from], m.vertices[to], m.vertices[m.from[e+2]])
			if twice <= 0 {
				tb.Fatalf("triangle %d has twice the area %d", e/3, twice)
			}

			area += twice
		}

		twin := m.twin[e]
		if twin < 0 {
			degree[to]++

			if m.out[from] != e {
				tb.Fatalf("hull vertex %d does not start at its hull edge", from)
			}

			continue
		}

		if m.twin[twin] != e || m.from[twin] != to || m.from[nextSide(twin)] != from || m.fixed[twin] != m.fixed[e] {
			tb.Fatalf("half-edges %d and %d are no twins", e, twin)
		}
	}

	for v := range m.vertices {
		if degree[v] == 0 || m.degree[v] != degree[v] {
			tb.Fatalf("vertex %d has %d edges, recorded %d", v, degree[v], m.degree[v])
		}

		if m.from[m.out[v]] != v {
			tb.Fatalf("vertex %d starts at a half-edge of vertex %d", v, m.from[m.out[v]])
		}
	}

	if want := hullArea(m.vertices); area != want {
		tb.Fatalf("the triangles cover twice the area %d, the hull %d", area, want)
	}
}

// checkDelaunay tests the empty circle: for every edge that is not fixed
// against the vertex across it, and for every triangle against every vertex
// that its centroid sees past the fixed edges.
func checkDelaunay(tb testing.TB, m *mesh, exhaustive bool) {
	tb.Helper()

	v := m.vertices

	for e, twin := range m.twin {
		if twin < 0 || m.fixed[e] {
			continue
		}

		apex := m.from[prevSide(twin)]
		if inCircle(v[m.from[e]], v[m.from[nextSide(e)]], v[m.from[prevSide(e)]], v[apex]) {
			tb.Fatalf("edge %d-%d is not locally Delaunay", m.from[e], m.from[nextSide(e)])
		}
	}

	if !exhaustive {
		return
	}

	// Three times the coordinates make the centroid an integer.
	triple := func(p vertex) vertex { return vertex{3 * p.x, 3 * p.y} }

	for e := 0; e < len(m.from); e += 3 {
		a, b, c := v[m.from[e]], v[m.from[e+1]], v[m.from[e+2]]
		centroid := vertex{a.x + b.x + c.x, a.y + b.y + c.y}

		for i, p := range v {
			if inCircle(a, b, c, p) && !hidden(m, centroid, triple(p), triple) {
				tb.Fatalf("the circle of triangle %d holds vertex %d", e/3, i)
			}
		}
	}
}

// hidden reports whether a fixed edge touches the view from eye to p.
func hidden(m *mesh, eye, p vertex, scale func(vertex) vertex) bool {
	for e, fixed := range m.fixed {
		if !fixed {
			continue
		}

		a, b := scale(m.vertices[m.from[e]]), scale(m.vertices[m.from[nextSide(e)]])
		if a == p || b == p {
			continue
		}

		if cmp.Compare(orient(a, b, eye), 0)*cmp.Compare(orient(a, b, p), 0) <= 0 &&
			cmp.Compare(orient(eye, p, a), 0)*cmp.Compare(orient(eye, p, b), 0) <= 0 {
			return true
		}
	}

	return false
}

// checkSurface holds a surface against the brute-force reading of its input.
func checkSurface(tb testing.TB, points []Point, lines [][]Point, exhaustive bool) *Surface {
	tb.Helper()

	surface := mustBuild(tb, points, lines)

	net, err := newNetwork(points, lines)
	if err != nil {
		tb.Fatal(err)
	}

	checkStructure(tb, surface.mesh)
	checkDelaunay(tb, surface.mesh, exhaustive)

	kept := keptSegments(net)
	if got, want := surface.stats.UnenforcedCrossings, len(net.segments)-len(kept); got != want {
		tb.Fatalf("UnenforcedCrossings = %d, want %d", got, want)
	}

	want := map[segment]bool{}

	for _, s := range kept {
		for _, part := range chainOf(net.vertices, s) {
			want[part] = true
		}
	}

	got := map[segment]bool{}

	for e, fixed := range surface.mesh.fixed {
		if fixed {
			a, b := surface.mesh.from[e], surface.mesh.from[nextSide(e)]
			got[segment{min(a, b), max(a, b)}] = true
		}
	}

	for s := range want {
		if !got[s] {
			tb.Fatalf("segment part %v is no edge of the surface", s)
		}
	}

	if len(got) != len(want) {
		tb.Fatalf("%d edges are fixed, the segments have %d parts", len(got), len(want))
	}

	return surface
}

// latticeScene draws points and lines on a lattice of the given size. A small
// one is full of duplicates, collinear triples and cocircular quadruples.
func latticeScene(rng *rand.Rand, size, pointN, lineN int) ([]Point, [][]Point) {
	draw := func() Point {
		return Point{float64(rng.IntN(size)), float64(rng.IntN(size)), float64(rng.IntN(9))}
	}

	// Three corners keep the scene from being collinear.
	far := float64(size)
	points := make([]Point, 0, pointN+3)
	points = append(points, Point{0, 0, 0}, Point{far, 0, 1}, Point{0, far, 2})

	for range pointN {
		points = append(points, draw())
	}

	lines := make([][]Point, lineN)
	for i := range lines {
		for range 1 + rng.IntN(5) {
			lines[i] = append(lines[i], draw())
		}
	}

	return points, lines
}

func TestRandomScenesAgainstBruteForce(t *testing.T) {
	rng := newRand(12)

	for _, size := range []int{4, 9, 40, 1000, 1_000_000} {
		for round := range 150 {
			pointN, lineN := rng.IntN(60), rng.IntN(12)
			points, lines := latticeScene(rng, size, pointN, lineN)

			if round%3 == 0 {
				lines = nil // an unconstrained Delaunay triangulation
			}

			surface := checkSurface(t, points, lines, true)
			if t.Failed() {
				t.Fatalf("size %d: points %v, lines %v", size, points, lines)
			}

			otherPoints, otherLines := shuffled(rng, points, lines)
			opts := RasterOptions{CellSizeM: float64(size) / 8, MaxCells: 1000}
			a, errA := surface.Rasterize(opts)
			b, errB := mustBuild(t, otherPoints, otherLines).Rasterize(opts)

			if errA != nil || errB != nil || digest(a) != digest(b) {
				t.Fatalf("size %d: the grid depends on the input order (%v, %v)", size, errA, errB)
			}
		}
	}
}

func TestLongSegmentsThroughDensePoints(t *testing.T) {
	rng := newRand(13)
	points := randomPoints(rng, 3000, 0, 0, 100)
	lines := [][]Point{
		{{-1, 40, 0}, {101, 61, 0}},
		{{-1, 41, 0}, {50, 99, 0}, {101, 62, 0}},
		{{50, -1, 0}, {50.5, 101, 0}},
		{{-1, 10, 0}, {101, 10, 0}},
		{{-1, 10.001, 0}, {101, 10.002, 0}},
	}

	checkSurface(t, points, lines, false)
}

func TestContoursAgainstBruteForce(t *testing.T) {
	points, lines := contourScene(newRand(14))
	if got := checkSurface(t, points, lines, true).Stats().UnenforcedCrossings; got == 0 {
		t.Error("the scene has no crossing")
	}
}

// TestChannelOnBothSidesOfAnEdge covers an edge that ends inside the channel
// without crossing the line, so that both of its sides are emptied at once.
func TestChannelOnBothSidesOfAnEdge(t *testing.T) {
	// (0, 5) stands between the line and (0, 60), and both lower points reach
	// past it on either side, so the edge between the two is such a one.
	line := []Point{{-1000, 0, 0}, {1000, 0, 0}}
	points := append(slices.Clone(line), Point{-30, -50, 0}, Point{30, -50, 0}, Point{0, 5, 0}, Point{0, 60, 0})

	before := mustBuild(t, points, nil).mesh

	net, err := newNetwork(points, [][]Point{line})
	if err != nil {
		t.Fatal(err)
	}

	p, free, err := before.trace(net.segments[0].from, net.segments[0].to)
	if err != nil || !free || p.edge >= 0 {
		t.Fatalf("trace = %+v, %t, %v: the scene has no channel", p, free, err)
	}

	before.openChannel(p)

	if !slices.ContainsFunc(before.border, func(b borderEdge) bool { return b.partner >= 0 }) {
		t.Fatal("no border edge has its twin in the channel, the scene tests nothing")
	}

	checkSurface(t, points, [][]Point{line}, true)
}

// TestHostileShapesFinish builds inputs that drive a careless triangulator into
// quadratic time or deep recursion.
func TestHostileShapesFinish(t *testing.T) {
	// The rails make the one segment between them cost the square of its
	// length, so they are shorter.
	const n, railN = 20_000, 3_000

	parabola, circle := make([]Point, 0, n), make([]Point, 0, n)
	rails := make([]Point, 0, 2*railN)

	for i := range railN {
		rails = append(rails, Point{float64(i), 0, 1}, Point{float64(i) + 0.5, 0.001, 2})
	}

	for i := range n {
		f := float64(i)
		parabola = append(parabola, Point{f / 10, f * f / 4000, 1})
		angle := 2 * math.Pi * f / n
		circle = append(circle, Point{1000 * math.Cos(angle), 1000 * math.Sin(angle), 1})
	}

	star := make([][]Point, 0, n)
	for _, p := range circle {
		star = append(star, []Point{{0, 0, 5}, p})
	}

	for _, test := range []struct {
		name   string
		points []Point
		lines  [][]Point
	}{
		{"parabola", parabola, nil},
		{"two rails", rails, [][]Point{{{0, 0.001, 0}, {railN, 0, 0}}}},
		{"circle", circle, nil},
		{"star", nil, star},
	} {
		t.Run(test.name, func(t *testing.T) {
			surface := mustBuild(t, test.points, test.lines)
			checkStructure(t, surface.mesh)
			checkDelaunay(t, surface.mesh, false)
		})
	}
}

// FuzzBuild reads points and lines out of arbitrary bytes. The first byte
// chooses between a small lattice, where degenerate cases are the rule, the
// same lattice at UTM coordinates, and raw float64 bits.
func FuzzBuild(f *testing.F) {
	f.Add([]byte{0, 1, 1, 1, 9, 1, 2, 5, 9, 3, 0x81, 7, 4, 0x80, 3, 2})
	f.Add([]byte{1, 0, 0, 0, 15, 0, 0, 15, 15, 0, 0x80, 15, 0, 0x80, 0, 15, 0x00, 5, 5})
	f.Add(append([]byte{2}, make([]byte, 96)...))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 || len(data) > 400 {
			return
		}

		mode, data := data[0]%3, data[1:]

		points, lines := fuzzScene(mode, data)

		surface, err := Build(points, lines)
		if err != nil {
			if surface != nil {
				t.Fatal("an error came with a surface")
			}

			return
		}

		checkSurface(t, points, lines, mode != 2)

		opts := RasterOptions{CellSizeM: 0.5, MaxCells: 2000}

		grid, err := surface.Rasterize(opts)
		if err != nil {
			t.Fatal(err)
		}

		if grid.Width < 1 || grid.Height < 1 || grid.Width*grid.Height > 2000 {
			t.Fatalf("grid of %d x %d cells", grid.Width, grid.Height)
		}

		for _, v := range grid.Values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("a cell is not a number")
			}
		}

		otherPoints, otherLines := shuffled(newRand(uint64(len(data))), points, lines)

		other, err := mustBuild(t, otherPoints, otherLines).Rasterize(opts)
		if err != nil || digest(other) != digest(grid) {
			t.Fatalf("the grid depends on the input order (%v)", err)
		}
	})
}

func fuzzScene(mode byte, data []byte) ([]Point, [][]Point) {
	width := 3
	if mode == 2 {
		width = 25
	}

	var (
		points []Point
		lines  [][]Point
		line   []Point
	)

	for ; len(data) >= width; data = data[width:] {
		p := Point{float64(data[1] % 16), float64(data[2] % 16), float64(data[0] % 8)}

		switch mode {
		case 1:
			p.X += 500000
			p.Y += 5800000
		case 2:
			bits := func(at int) float64 {
				var v uint64
				for _, b := range data[at : at+8] {
					v = v<<8 | uint64(b)
				}

				return math.Float64frombits(v)
			}
			p = Point{bits(1), bits(9), bits(17)}
		}

		// The top bit carries on a line, the next one starts another.
		switch {
		case data[0]&0x80 != 0:
			line = append(line, p)
		case data[0]&0x40 != 0:
			lines = append(lines, line)
			line = []Point{p}
		default:
			points = append(points, p)
		}
	}

	return points, append(lines, line)
}

// benchScene is n samples: nine tenths on wavy closed contours, the rest
// scattered.
func benchScene(n int) ([]Point, [][]Point) {
	const size, levels = 4000.0, 100

	rng := newRand(15)
	perLevel := n * 9 / 10 / levels

	lines := make([][]Point, levels)
	for level := range lines {
		for step := range perLevel + 1 {
			angle := 2 * math.Pi * float64(step%perLevel) / float64(perLevel)
			radius := (30 + 17*float64(level)) * (1 + 0.1*math.Sin(5*angle))
			lines[level] = append(lines[level], Point{
				500000 + size/2 + radius*math.Cos(angle),
				5800000 + size/2 + radius*math.Sin(angle),
				200 - float64(level),
			})
		}
	}

	return randomPoints(rng, n-perLevel*levels, 500000, 5800000, size), lines
}

func benchmarkSurface(b *testing.B, points []Point, lines [][]Point) {
	b.Helper()

	var surface *Surface

	b.Run("Build", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			surface = mustBuild(b, points, lines)
		}

		b.ReportMetric(float64(surface.Stats().Vertices), "vertices")
		b.ReportMetric(float64(surface.Stats().Segments), "segments")
	})

	b.Run("Rasterize", func(b *testing.B) {
		surface := mustBuild(b, points, lines)

		b.ReportAllocs()

		var grid Grid
		for b.Loop() {
			grid = mustRaster(b, surface, 2)
		}

		b.ReportMetric(float64(grid.Width*grid.Height), "cells")
	})
}

func BenchmarkContours100k(b *testing.B) {
	points, lines := benchScene(100_000)
	benchmarkSurface(b, points, lines)
}

func BenchmarkScattered100k(b *testing.B) {
	benchmarkSurface(b, randomPoints(newRand(16), 100_000, 500000, 5800000, 4000), nil)
}

// BenchmarkScatteredWithBreakLines100k forces 2,000 segments of 200 m through
// scattered points, where each crosses some thirty edges.
func BenchmarkScatteredWithBreakLines100k(b *testing.B) {
	points := randomPoints(newRand(17), 96_000, 500000, 5800000, 4000)

	lines := make([][]Point, 0, 100)

	for i := range 100 {
		line := make([]Point, 0, 21)

		for step := range 21 {
			x, y := float64(step)*199, 13+float64(i)*39.5
			line = append(line, Point{500000 + x, 5800000 + y, terrainHeight(x, y)})
		}

		lines = append(lines, line)
	}

	benchmarkSurface(b, points, lines)
}
