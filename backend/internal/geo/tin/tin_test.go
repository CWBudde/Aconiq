package tin

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

const testMaxCells = 4_000_000

func mustBuild(tb testing.TB, points []Point, lines [][]Point) *Surface {
	tb.Helper()

	surface, err := Build(points, lines)
	if err != nil {
		tb.Fatalf("Build: %v", err)
	}

	return surface
}

func mustRaster(tb testing.TB, surface *Surface, cell float64) Grid {
	tb.Helper()

	grid, err := surface.Rasterize(RasterOptions{CellSizeM: cell, MaxCells: testMaxCells})
	if err != nil {
		tb.Fatalf("Rasterize: %v", err)
	}

	if len(grid.Values) != grid.Width*grid.Height || grid.Width < 1 || grid.Height < 1 {
		tb.Fatalf("grid %d x %d holds %d values", grid.Width, grid.Height, len(grid.Values))
	}

	return grid
}

func (g Grid) centre(col, row int) (float64, float64) {
	return g.OriginX + (float64(col)+0.5)*g.CellSizeM, g.OriginY - (float64(row)+0.5)*g.CellSizeM
}

// at returns the value of the cell whose centre is (x, y).
func (g Grid) at(tb testing.TB, x, y float64) float64 {
	tb.Helper()

	col := int(math.Floor((x - g.OriginX) / g.CellSizeM))
	row := int(math.Floor((g.OriginY - y) / g.CellSizeM))

	if col < 0 || row < 0 || col >= g.Width || row >= g.Height {
		tb.Fatalf("(%g, %g) is outside the grid", x, y)
	}

	cx, cy := g.centre(col, row)
	if math.Abs(cx-x) > 1e-6 || math.Abs(cy-y) > 1e-6 {
		tb.Fatalf("(%g, %g) is not a cell centre, the nearest is (%g, %g)", x, y, cx, cy)
	}

	return g.Values[row*g.Width+col]
}

func digest(g Grid) string {
	hash := sha256.New()
	buf := make([]byte, 8)

	write := func(v float64) {
		binary.LittleEndian.PutUint64(buf, math.Float64bits(v))
		hash.Write(buf)
	}

	for _, v := range []float64{
		g.OriginX, g.OriginY, g.CellSizeM, float64(g.Width), float64(g.Height), float64(g.CoveredCells), g.NoData,
	} {
		write(v)
	}

	for _, v := range g.Values {
		write(v)
	}

	return hex.EncodeToString(hash.Sum(nil))
}

func newRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 17)) }

// terrainHeight is a smooth synthetic landscape.
func terrainHeight(x, y float64) float64 {
	return 80 + 12*math.Sin(x/90) + 9*math.Cos(y/70)
}

func randomPoints(rng *rand.Rand, n int, x0, y0, size float64) []Point {
	points := make([]Point, n)
	for i := range points {
		dx, dy := rng.Float64()*size, rng.Float64()*size
		points[i] = Point{x0 + dx, y0 + dy, terrainHeight(dx, dy)}
	}

	return points
}

// shuffled returns the input in another order: points and lines permuted, and
// about half of the lines reversed.
func shuffled(rng *rand.Rand, points []Point, lines [][]Point) ([]Point, [][]Point) {
	points = slices.Clone(points)
	rng.Shuffle(len(points), func(i, j int) { points[i], points[j] = points[j], points[i] })

	out := make([][]Point, len(lines))
	for i, line := range lines {
		out[i] = slices.Clone(line)
		if rng.IntN(2) == 0 {
			slices.Reverse(out[i])
		}
	}

	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })

	return points, out
}

func TestTiltedPlaneIsReproduced(t *testing.T) {
	plane := func(x, y float64) float64 { return 100 + 0.02*(x-500000) - 0.01*(y-5800000) }

	rng := newRand(1)
	points := make([]Point, 2000)

	for i := range points {
		x, y := 500000+rng.Float64()*300, 5800000+rng.Float64()*200
		points[i] = Point{x, y, plane(x, y)}
	}

	grid := mustRaster(t, mustBuild(t, points, nil), 2)

	// Rounding moves a vertex by at most half a millimetre on each axis, so the
	// plane it spans is off by at most its own slope times that.
	const tolerance = 0.0005*(0.02+0.01) + 1e-9

	covered := 0

	for row := range grid.Height {
		for col := range grid.Width {
			got := grid.Values[row*grid.Width+col]
			if got == grid.NoData {
				continue
			}

			covered++

			x, y := grid.centre(col, row)
			if want := plane(x, y); math.Abs(got-want) > tolerance {
				t.Fatalf("height at (%g, %g) = %.9f, want %.9f", x, y, got, want)
			}
		}
	}

	if covered != grid.CoveredCells {
		t.Errorf("CoveredCells = %d, counted %d", grid.CoveredCells, covered)
	}

	if covered < grid.Width*grid.Height*9/10 {
		t.Errorf("only %d of %d cells have a height", covered, grid.Width*grid.Height)
	}
}

// embankment is a dam along x = 101 with a crest at 5 m and toes at 0 m, four
// metres to each side. Its crest vertices are 80 m apart and its toe points
// 8 m, so a triangulation that ignores the lines joins toe to toe across it.
func embankment() ([]Point, [][]Point) {
	crest := []Point{{101, 0, 5}, {101, 80, 5}, {101, 160, 5}}

	var west, east, ground []Point

	for y := 0.0; y <= 160; y += 8 {
		west = append(west, Point{97, y, 0})
		east = append(east, Point{105, y, 0})
		ground = append(ground, Point{61, y, 0}, Point{141, y, 0})
	}

	return ground, [][]Point{crest, west, east}
}

func TestBreakLinesKeepTheEmbankment(t *testing.T) {
	ground, lines := embankment()
	grid := mustRaster(t, mustBuild(t, ground, lines), 2)

	check := func(x, y, want float64) {
		t.Helper()

		if got := grid.at(t, x, y); math.Abs(got-want) > 1e-9 {
			t.Errorf("height at (%g, %g) = %g, want %g", x, y, got, want)
		}
	}

	for y := 1.0; y < 160; y += 2 {
		check(101, y, 5)
		check(97, y, 0)
		check(105, y, 0)
		check(99, y, 2.5)
		check(103, y, 2.5)
		check(81, y, 0)
	}

	// The same vertices without the lines must lose the crest, or the checks
	// above prove nothing about the constraints.
	loose := slices.Clone(ground)
	for _, line := range lines {
		loose = append(loose, line...)
	}

	if got := mustRaster(t, mustBuild(t, loose, nil), 2).at(t, 101, 41); got > 4 {
		t.Errorf("without break lines the crest stands at %g, the scene tests nothing", got)
	}
}

func TestDuplicatesWithTheSameHeightMerge(t *testing.T) {
	points := []Point{{0, 0, 0.1}, {10, 0, 0.1}, {10, 10, 0.1}, {0, 10, 0.1}}
	doubled := append(slices.Clone(points), points...)
	doubled = append(doubled, Point{0.0004, -0.0004, 0.1})

	surface := mustBuild(t, doubled, nil)
	stats := surface.Stats()

	if stats.InputPoints != 9 || stats.Vertices != 4 || stats.MergedDuplicates != 5 || stats.ConflictingHeights != 0 {
		t.Errorf("stats = %+v", stats)
	}

	if a, b := digest(mustRaster(t, surface, 1)), digest(mustRaster(t, mustBuild(t, points, nil), 1)); a != b {
		t.Error("duplicates changed the surface")
	}
}

func TestDuplicatesWithOtherHeightsTakeTheMean(t *testing.T) {
	corners := []Point{{0, 0, 0}, {10, 0, 0}, {10, 10, 0}, {0, 10, 0}}
	// 0.1, 0.2 and 0.3 sum to different bits in different orders, and the
	// repeated sample must not bring the order back.
	spot := []Point{{5.5, 5.5, 0.1}, {5.5, 5.5, 0.2}, {5.5, 5.5, 0.3}, {5.5, 5.5, 0.1}}

	surface := mustBuild(t, append(slices.Clone(corners), spot...), nil)
	stats := surface.Stats()

	if stats.MergedDuplicates != 3 || stats.ConflictingHeights != 1 {
		t.Errorf("stats = %+v", stats)
	}

	if math.Abs(stats.MaxHeightSpreadM-0.2) > 1e-12 {
		t.Errorf("MaxHeightSpreadM = %g, want 0.2", stats.MaxHeightSpreadM)
	}

	grid := mustRaster(t, surface, 1)
	if got := grid.at(t, 5.5, 5.5); math.Abs(got-0.175) > 1e-12 {
		t.Errorf("height = %g, want the mean 0.175", got)
	}

	want := digest(grid)
	rng := newRand(2)

	for range 24 {
		points, _ := shuffled(rng, append(slices.Clone(corners), spot...), nil)
		if got := digest(mustRaster(t, mustBuild(t, points, nil), 1)); got != want {
			t.Fatalf("the mean depends on the order of %v", points)
		}
	}
}

func TestNegativeZeroDoesNotDependOnOrder(t *testing.T) {
	// The sign survives only where all three corners have it.
	minus := math.Copysign(0, -1)
	plain := []Point{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}}
	signed := []Point{{0, 0, minus}, {10, 0, minus}, {0, 10, minus}}

	a := mustRaster(t, mustBuild(t, slices.Concat(plain, signed), nil), 1)
	b := mustRaster(t, mustBuild(t, slices.Concat(signed, plain), nil), 1)

	if digest(a) != digest(b) {
		t.Error("the sign of a zero height depends on the input order")
	}
}

func TestRefusals(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	square := []Point{{0, 0, 1}, {10, 0, 1}, {10, 10, 1}, {0, 10, 1}}

	tests := []struct {
		name   string
		points []Point
		lines  [][]Point
		want   error
	}{
		{"nothing", nil, nil, ErrTooFewPoints},
		{"empty lines", nil, [][]Point{nil, {}}, ErrTooFewPoints},
		{"two points", square[:2], nil, ErrTooFewPoints},
		{"many samples at two spots", []Point{{0, 0, 1}, {5, 5, 1}, {0, 0, 2}, {5.0001, 5, 3}}, nil, ErrTooFewPoints},
		{"horizontal line", []Point{{0, 0, 1}, {5, 0, 2}, {10, 0, 3}}, nil, ErrCollinear},
		{"vertical line", []Point{{3, 0, 1}, {3, 5, 2}, {3, 9, 3}, {3, 1, 3}}, nil, ErrCollinear},
		{"sloping line", nil, [][]Point{{{1, 1, 0}, {2, 3, 0}, {4, 7, 0}}}, ErrCollinear},
		{"NaN x", append(slices.Clone(square), Point{nan, 0, 0}), nil, ErrNonFinite},
		{"infinite y", append(slices.Clone(square), Point{0, inf, 0}), nil, ErrNonFinite},
		{"NaN height", append(slices.Clone(square), Point{1, 1, nan}), nil, ErrNonFinite},
		{"infinite height in a line", square, [][]Point{{{1, 1, -inf}, {2, 2, 0}}}, ErrNonFinite},
		{"extent", append(slices.Clone(square), Point{1_200_000, 0, 0}), nil, ErrExtentTooLarge},
		{"far from zero", []Point{{1e300, 0, 0}, {1e300, 1, 0}, {1e300, 2, 1}}, nil, ErrExtentTooLarge},
		{"opposite ends", []Point{{-math.MaxFloat64, 0, 0}, {math.MaxFloat64, 1, 0}, {0, 2, 1}}, nil, ErrExtentTooLarge},
		{"height", append(slices.Clone(square), Point{1, 1, 1e308}), nil, ErrExtentTooLarge},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			surface, err := Build(test.points, test.lines)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}

			if surface != nil {
				t.Error("a refusal returned a surface")
			}
		})
	}
}

func TestRasterOptionsAreChecked(t *testing.T) {
	surface := mustBuild(t, []Point{{0, 0, 1}, {10, 0, 1}, {0, 10, 1}}, nil)

	for _, opts := range []RasterOptions{
		{0, 100},
		{-2, 100},
		{math.NaN(), 100},
		{math.Inf(1), 100},
		{1e300, 100},
		{0.0001, 100},
		{2.0005, 100},
		{2, 0},
		{2, -1},
		{2, 3},
	} {
		_, err := surface.Rasterize(opts)
		if !errors.Is(err, ErrRasterOptions) {
			t.Errorf("%+v: error = %v, want ErrRasterOptions", opts, err)
		}
	}

	var empty Surface

	_, err := empty.Rasterize(RasterOptions{2, 100})
	if !errors.Is(err, ErrTooFewPoints) {
		t.Errorf("zero Surface: error = %v", err)
	}
}

// contourScene is a small UTM-sized scene with scattered points, wavy closed
// contours, a break line across them and duplicates.
func contourScene(rng *rand.Rand) ([]Point, [][]Point) {
	const x0, y0 = 500123.457, 5800321.123

	points := randomPoints(rng, 400, x0, y0, 200)

	lines := make([][]Point, 0, 8)

	for level := range 6 {
		line := make([]Point, 0, 61)

		for step := range 61 {
			angle := 2 * math.Pi * float64(step%60) / 60
			radius := (12 + 14*float64(level)) * (1 + 0.1*math.Sin(3*angle))
			line = append(line, Point{x0 + 100 + radius*math.Cos(angle), y0 + 100 + radius*math.Sin(angle), 70 + float64(level)})
		}

		lines = append(lines, line)
	}

	lines = append(
		lines,
		[]Point{{x0, y0 + 3, 60}, {x0 + 90, y0 + 101, 75}, {x0 + 200, y0 + 180, 66}},
		[]Point{{x0 + 190, y0, 60}, {x0 + 180, y0 + 199, 61}},
	)

	return append(points, points[:40]...), lines
}

func TestInputOrderDoesNotMatter(t *testing.T) {
	rng := newRand(3)
	points, lines := contourScene(rng)

	surface := mustBuild(t, points, lines)
	want := digest(mustRaster(t, surface, 1))

	for range 12 {
		otherPoints, otherLines := shuffled(rng, points, lines)
		other := mustBuild(t, otherPoints, otherLines)

		if got := digest(mustRaster(t, other, 1)); got != want {
			t.Fatal("the grid depends on the input order")
		}

		if other.Stats() != surface.Stats() {
			t.Fatalf("the counts depend on the input order: %+v and %+v", other.Stats(), surface.Stats())
		}
	}
}

func TestOutsideTheHullThereIsNoHeight(t *testing.T) {
	// The triangle's long side runs through the centres (9, 1), (7, 3), ...
	grid := mustRaster(t, mustBuild(t, []Point{{0, 0, 10}, {10, 0, 20}, {0, 10, 30}}, nil), 2)

	if grid.NoData != -9999 {
		t.Errorf("NoData = %g", grid.NoData)
	}

	if grid.Width != 5 || grid.Height != 5 || grid.OriginX != 0 || grid.OriginY != 10 {
		t.Fatalf("grid = %+v", grid)
	}

	for row := range grid.Height {
		for col := range grid.Width {
			x, y := grid.centre(col, row)
			got := grid.Values[row*grid.Width+col]

			if x+y > 10 {
				if got != grid.NoData {
					t.Errorf("(%g, %g) lies outside but has the height %g", x, y, got)
				}

				continue
			}

			if want := 10 + x + 2*y; math.Abs(got-want) > 1e-12 {
				t.Errorf("height at (%g, %g) = %g, want %g", x, y, got, want)
			}
		}
	}

	if grid.CoveredCells != 15 {
		t.Errorf("CoveredCells = %d, want 15 with the five on the edge", grid.CoveredCells)
	}
}

func TestNothingIsExtrapolated(t *testing.T) {
	rng := newRand(4)

	for range 20 {
		points := randomPoints(rng, 3+rng.IntN(60), 1000, 2000, 50)
		low, high := math.Inf(1), math.Inf(-1)

		for _, p := range points {
			low, high = min(low, p.Z), max(high, p.Z)
		}

		grid := mustRaster(t, mustBuild(t, points, nil), 0.5)
		for _, v := range grid.Values {
			if v != grid.NoData && (v < low || v > high) {
				t.Fatalf("height %g lies outside the samples' range %g to %g", v, low, high)
			}
		}
	}
}

func TestHeightsStayBetweenTheCornersOfTheirTriangle(t *testing.T) {
	rng := newRand(8)
	tri := [3]vertex{{0, 0}, {14, 0}, {0, 22}}

	for range 2000 {
		z := [3]float64{rng.Float64(), rng.Float64(), rng.Float64()}
		p := plane{z: z, low: min(z[0], z[1], z[2]), high: max(z[0], z[1], z[2])}

		for _, v := range [...]vertex{tri[0], tri[1], tri[2], {7, 0}, {0, 11}, {7, 11}, {3, 5}} {
			if got := p.at(tri, v); got < p.low || got > p.high {
				t.Fatalf("heights %v give %v at %v", z, got, v)
			}
		}
	}
}

func TestRegularGridOfPoints(t *testing.T) {
	// Every four neighbours are cocircular.
	points := make([]Point, 0, 21*21)

	for i := range 21 {
		for j := range 21 {
			points = append(points, Point{float64(i), float64(j), float64(i*i) - float64(3*j)})
		}
	}

	surface := mustBuild(t, points, nil)
	if got := surface.Stats().Triangles; got != 800 {
		t.Errorf("%d triangles, want 800", got)
	}

	want := mustRaster(t, surface, 0.5)
	if want.CoveredCells != want.Width*want.Height {
		t.Errorf("%d of %d cells have a height", want.CoveredCells, want.Width*want.Height)
	}

	rng := newRand(5)

	for range 10 {
		other, _ := shuffled(rng, points, nil)
		if digest(mustRaster(t, mustBuild(t, other, nil), 0.5)) != digest(want) {
			t.Fatal("cocircular ties depend on the input order")
		}
	}
}

func TestVertexOnASegmentSplitsIt(t *testing.T) {
	points := []Point{{0, 0, 0}, {20, 0, 0}, {20, 20, 0}, {0, 20, 0}, {11, 11, 8}}
	lines := [][]Point{{{1, 1, 4}, {19, 19, 4}}}

	surface := mustBuild(t, points, lines)
	if got := surface.Stats(); got.Segments != 1 || got.UnenforcedCrossings != 0 {
		t.Errorf("stats = %+v", got)
	}

	grid := mustRaster(t, surface, 2)
	// Between (1, 1) and (11, 11) the segment climbs from 4 to 8.
	for x := 1.0; x <= 11; x += 2 {
		if got, want := grid.at(t, x, x), 4+4*(x-1)/10; math.Abs(got-want) > 1e-12 {
			t.Errorf("height at (%g, %g) = %g, want %g", x, x, got, want)
		}
	}
}

func TestCrossingSegments(t *testing.T) {
	corners := []Point{{0, 0, 0}, {40, 0, 0}, {40, 40, 0}, {0, 40, 0}}
	low := []Point{{1, 21, 10}, {39, 21, 10}}
	high := []Point{{21, 1, 30}, {21, 39, 30}}

	surface := mustBuild(t, corners, [][]Point{low, high})
	if got := surface.Stats(); got.Segments != 2 || got.UnenforcedCrossings != 1 || got.Vertices != 8 {
		t.Errorf("stats = %+v", got)
	}

	grid := mustRaster(t, surface, 2)
	// (1, 21) sorts before (21, 1), so its segment is the one that is kept.
	if got := grid.at(t, 21, 21); got != 10 {
		t.Errorf("height at the crossing = %g, want 10 from the first segment", got)
	}

	// The dropped segment's end points still hold their height.
	if got := grid.at(t, 21, 39); got != 30 {
		t.Errorf("height at the dropped segment's end = %g, want 30", got)
	}

	want := digest(grid)
	rng := newRand(6)

	for range 16 {
		points, lines := shuffled(rng, corners, [][]Point{low, high})
		if digest(mustRaster(t, mustBuild(t, points, lines), 2)) != want {
			t.Fatal("which segment is dropped depends on the input order")
		}
	}
}

func TestSharedAndRepeatedSegmentsAreNotCrossings(t *testing.T) {
	corners := []Point{{0, 0, 0}, {40, 0, 0}, {40, 40, 0}, {0, 40, 0}}

	tests := []struct {
		name            string
		lines           [][]Point
		lineN, segments int
	}{
		{"the same segment twice", [][]Point{{{5, 5, 1}, {30, 20, 1}}, {{30, 20, 1}, {5, 5, 1}}}, 2, 1},
		{"overlapping segments", [][]Point{{{5, 5, 1}, {25, 25, 1}}, {{15, 15, 1}, {35, 35, 1}}}, 2, 2},
		{"one inside the other", [][]Point{{{5, 5, 1}, {35, 35, 1}}, {{15, 15, 1}, {25, 25, 1}}}, 2, 2},
		{"a T", [][]Point{{{5, 20, 1}, {35, 20, 1}}, {{20, 20, 1}, {20, 35, 1}}}, 2, 2},
		{"crossing in a vertex", [][]Point{{{5, 5, 1}, {20, 20, 1}, {35, 35, 1}}, {{5, 35, 1}, {35, 5, 1}}}, 2, 3},
		{"along the hull", [][]Point{{{0, 0, 1}, {40, 0, 1}}, {{10, 0, 1}, {20, 0, 1}}}, 2, 2},
		{"closed line", [][]Point{{{5, 5, 1}, {30, 5, 1}, {20, 20, 1}, {5, 5, 1}}}, 1, 3},
		{"zero length", [][]Point{{{5, 5, 1}, {5, 5, 1}}, {{7, 7, 1}}, nil}, 0, 0},
		{"there and back", [][]Point{{{5, 5, 1}, {30, 5, 1}, {5, 5, 1}}}, 1, 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := mustBuild(t, corners, test.lines).Stats()
			if got.UnenforcedCrossings != 0 || got.Lines != test.lineN || got.Segments != test.segments {
				t.Errorf("stats = %+v, want %d lines, %d segments and no crossing", got, test.lineN, test.segments)
			}
		})
	}
}

func TestStatsCountLineVertices(t *testing.T) {
	got := mustBuild(t, []Point{{0, 0, 0}, {10, 0, 0}}, [][]Point{{{0, 10, 0}, {10, 10, 0}, {0, 0, 0}}}).Stats()
	want := Stats{InputPoints: 5, LineVertices: 3, Vertices: 4, MergedDuplicates: 1, Lines: 1, Segments: 2, Triangles: 2}

	if got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

func TestOriginIsAMultipleOfTheCellSize(t *testing.T) {
	tests := []struct {
		name                   string
		points                 []Point
		cell                   float64
		originX, originY       float64
		width, height, covered int
	}{
		{"UTM", []Point{{500001.5, 5800003.2, 1}, {500009, 5800003.2, 1}, {500001.5, 5800012.1, 1}}, 2, 500000, 5800014, 5, 6, 6},
		{"negative", []Point{{-5, -5, 1}, {-1, -5, 1}, {-5, -1, 1}, {-1, -1, 1}}, 2, -6, 0, 3, 3, 9},
		{"across zero", []Point{{-1, -1, 1}, {1, -1, 1}, {-1, 1, 1}, {1, 1, 1}}, 2, -2, 2, 2, 2, 4},
		{"on the multiples", []Point{{2, 2, 1}, {6, 2, 1}, {2, 6, 1}, {6, 6, 1}}, 2, 2, 6, 2, 2, 4},
		{"decimal cell", []Point{{0.1, 0.1, 1}, {0.4, 0.1, 1}, {0.1, 0.4, 1}, {0.4, 0.4, 1}}, 0.1, 0.1, 0.4, 3, 3, 9},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			grid := mustRaster(t, mustBuild(t, test.points, nil), test.cell)

			if grid.OriginX != test.originX || grid.OriginY != test.originY || grid.CellSizeM != test.cell {
				t.Errorf("origin (%g, %g), cell %g", grid.OriginX, grid.OriginY, grid.CellSizeM)
			}

			if grid.Width != test.width || grid.Height != test.height || grid.CoveredCells != test.covered {
				t.Errorf("%d x %d with %d covered, want %d x %d with %d",
					grid.Width, grid.Height, grid.CoveredCells, test.width, test.height, test.covered)
			}

			if grid.Coarsened {
				t.Error("the grid was coarsened")
			}
		})
	}
}

func TestSurfaceSmallerThanACell(t *testing.T) {
	missed := mustRaster(t, mustBuild(t, []Point{{10.1, 10.1, 1}, {10.2, 10.1, 2}, {10.1, 10.2, 3}}, nil), 2)
	if missed.Width != 1 || missed.Height != 1 || missed.CoveredCells != 0 || missed.Values[0] != missed.NoData {
		t.Errorf("a surface beside the cell centre gave %+v", missed)
	}

	hit := mustRaster(t, mustBuild(t, []Point{{10.9, 10.9, 4}, {11.2, 10.9, 4}, {10.9, 11.2, 4}}, nil), 2)
	if hit.Width != 1 || hit.Height != 1 || hit.CoveredCells != 1 || hit.Values[0] != 4 {
		t.Errorf("a surface over the cell centre gave %+v", hit)
	}
}

func TestCoarseningAtMaxCells(t *testing.T) {
	// 100 m x 60 m at 2 m are 50 x 30 = 1500 cells.
	surface := mustBuild(t, []Point{{0, 0, 1}, {100, 0, 1}, {100, 60, 1}, {0, 60, 1}}, nil)

	raster := func(maxCells int) Grid {
		t.Helper()

		grid, err := surface.Rasterize(RasterOptions{CellSizeM: 2, MaxCells: maxCells})
		if err != nil {
			t.Fatalf("MaxCells %d: %v", maxCells, err)
		}

		if grid.Width*grid.Height > maxCells || len(grid.Values) != grid.Width*grid.Height {
			t.Fatalf("MaxCells %d gave %d x %d", maxCells, grid.Width, grid.Height)
		}

		return grid
	}

	if grid := raster(1500); grid.Coarsened || grid.CellSizeM != 2 {
		t.Errorf("a grid that fits was coarsened to %g", grid.CellSizeM)
	}

	for _, test := range []struct {
		maxCells int
		cell     float64
	}{
		// One cell too many: 2.1 m gives 48 x 29 = 1392.
		{1499, 2.1},
		{1392, 2.1},
		// 2.2 m gives 46 x 28 = 1288.
		{1391, 2.2},
		// 2 x 2 cells need 50 m.
		{4, 50},
	} {
		grid := raster(test.maxCells)
		if !grid.Coarsened || grid.CellSizeM != test.cell {
			t.Errorf("MaxCells %d: cell size %g, coarsened %t, want %g", test.maxCells, grid.CellSizeM, grid.Coarsened, test.cell)
		}
	}

	// A cell size that is no whole number of decimetres grows to the next one.
	grid, err := surface.Rasterize(RasterOptions{CellSizeM: 2.05, MaxCells: 1392})
	if err != nil || grid.CellSizeM != 2.1 {
		t.Errorf("from 2.05 m: cell size %g, error %v, want 2.1", grid.CellSizeM, err)
	}
}

func TestCoarseningTheLargestExtentTerminates(t *testing.T) {
	const size = 1_073_741

	for _, points := range [][]Point{
		{{-size / 2, -size / 2, 1}, {size / 2, -size / 2, 1}, {size / 2, size / 2, 1}},
		{{0, 0, 1}, {0.001, 0, 1}, {0, size, 1}},
		{{-0.001, 0, 1}, {0.001, 0, 1}, {0, size, 1}},
	} {
		surface := mustBuild(t, points, nil)

		for _, maxCells := range []int{4, 5, 1000, 100_000} {
			grid, err := surface.Rasterize(RasterOptions{CellSizeM: 0.001, MaxCells: maxCells})
			if err != nil || grid.Width*grid.Height > maxCells || !grid.Coarsened {
				t.Errorf("MaxCells %d: %d x %d, error %v", maxCells, grid.Width, grid.Height, err)
			}
		}
	}
}

// gridDigest pins the bits of a small scene. It must hold on amd64 and on
// arm64 alike: a difference means that a product was fused into an addition, or
// that a function whose result depends on the architecture crept in. The scene
// uses only + - * / and Sqrt, and converts each product, for the same reason: Go
// fuses across statements, so assigning it to a variable first is not enough.
const gridDigest = "9138bd78d7de51fcf824379447040d555eafb16dfbbb08ec88b6f45940bcf9a0"

func TestGridDigestIsTheSameOnEveryArchitecture(t *testing.T) {
	rng := newRand(7)
	points := make([]Point, 0, 300)

	for range 300 {
		x, y := float64(rng.Float64()*97), float64(rng.Float64()*61)
		points = append(points, Point{500100.25 + x, 5800200.75 + y, 50 + math.Sqrt(float64(x*3.7)+y)})
	}

	lines := [][]Point{
		{{500101, 5800203, 51.3}, {500150.5, 5800230.125, 57.9}, {500195, 5800259, 63.1}},
		{{500110, 5800255, 52.2}, {500190, 5800205, 58.7}},
		{{500120, 5800201, 53.35}, {500120, 5800260, 54.45}},
	}

	surface := mustBuild(t, points, lines)
	if surface.Stats().UnenforcedCrossings == 0 {
		t.Error("the scene has no crossing")
	}

	if got := digest(mustRaster(t, surface, 0.7)); got != gridDigest {
		t.Errorf("digest = %s, want %s", got, gridDigest)
	}
}
