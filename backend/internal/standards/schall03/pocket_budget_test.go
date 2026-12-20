package schall03

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo"
)

// testBudget is the budget the tests that run a search past it set in place
// of pocketBudget: the search passes it in milliseconds, where it takes
// seconds to pass pocketBudget, and minutes under a coverage run.
const testBudget = 1 << 20

// budgetedPath is the ways past a scene's obstacles on one path, with the
// searches that passed the budget counted: pocketBudget, or budget where it
// is set.
func budgetedPath(barriers []BarrierSegment, source, receiver geo.Point2D, budget int) (*pathShielding, int) {
	fallbacks := 0

	s := newPathShielding(barriers)
	s.pocketFallbacks, s.pocketBudget = &fallbacks, budget
	s.direct(source, receiver)

	if s.findStanding(2, 2) {
		s.countWiderThan(0)
		s.ways(2, 2, BeiblattSpectrum{})
	}

	return s, fallbacks
}

// A wall of 2,000 corners that zigzags along the path is past the search's
// budget: the search stops there, counted, and the wall keeps one corner on the
// sides it closes, as one the classes cannot be counted round. Seen from the
// other end, the path spends the same work and comes out the same.
func TestPocketSearchStopsAtItsBudget(t *testing.T) {
	t.Parallel()

	wall := zigzagWall(2000)
	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}

	s, fallbacks := budgetedPath(wall, source, receiver, testBudget)
	o := &s.obstacles[0]

	if !o.pocketOver || fallbacks != 1 || len(s.pockets) != 1 || s.pockets[0].searched {
		t.Fatalf("over %v, fallbacks %d, pockets %+v: want the search past its budget, counted once", o.pocketOver, fallbacks, s.pockets)
	}

	// It stops at the first unit past the budget.
	if o.pocketWork != testBudget+1 {
		t.Errorf("work %d, want the budget and one, %d", o.pocketWork, testBudget+1)
	}

	// Each side it closes has the longer of the string round everything and
	// the way round its one corner.
	for side := range s.sides {
		if !s.pockets[0].closes[side] {
			continue
		}

		full := newPathShielding(wall)
		full.direct(source, receiver)
		full.findStanding(2, 2)
		full.countWiderThan(0)
		full.pullString(pathSide(side), false)

		want := stringLength(100, full.sides[side].corners...)
		if corner, ok := full.obstacles[0].singleCorner(pathSide(side), 100); ok {
			want = max(want, stringLength(100, corner))
		}

		if got := stringLength(100, s.sides[side].corners...); got != want {
			t.Errorf("side %d: way of %.9f m, want %.9f m", side, got, want)
		}
	}

	back, backFallbacks := budgetedPath(wall, receiver, source, testBudget)
	if b := &back.obstacles[0]; !b.pocketOver || b.pocketWork != o.pocketWork || backFallbacks != 1 {
		t.Errorf("the other way: over %v, work %d, fallbacks %d, want over, work %d, one", b.pocketOver, b.pocketWork, backFallbacks, o.pocketWork)
	}

	// The searches on these paths are made; A_bar reads them.
	assertSpectrum(t, "the other way", back.attenuation(2, 2, BeiblattSpectrum{}), s.attenuation(2, 2, BeiblattSpectrum{}), 1e-9)
}

// No scene of the tests and the benchmarks, up to the 2,000-corner zigzag
// wall, comes near the budget: none falls back for it.
func TestPocketSearchesStayInsideTheBudget(t *testing.T) {
	t.Parallel()

	coil := polyline("coil", 50,
		geo.Point2D{X: 95, Y: -6}, geo.Point2D{X: 108, Y: -6}, geo.Point2D{X: 108, Y: 8}, geo.Point2D{X: 88, Y: 8}, geo.Point2D{X: 88, Y: -14},
		geo.Point2D{X: 118, Y: -14}, geo.Point2D{X: 118, Y: 18}, geo.Point2D{X: 80, Y: 18}, geo.Point2D{X: 80, Y: -4})

	scenes := map[string][]BarrierSegment{
		"court": uShapedHouse(), "coil": coil, "block 300": jaggedBlock(300), "block 1000": jaggedBlock(1000), "zigzag 2000": zigzagWall(2000),
	}

	most := 0

	for name, barriers := range scenes {
		s, fallbacks := budgetedPath(barriers, geo.Point2D{}, geo.Point2D{X: 100}, 0)
		if fallbacks > 0 {
			t.Errorf("%s: %d searches past the budget", name, fallbacks)
		}

		for _, o := range s.obstacles {
			most = max(most, o.pocketWork)
		}
	}

	for seed := range uint64(5000) {
		sc, ok := randomPocketScene(rand.New(rand.NewPCG(seed, 15)))
		if !ok {
			continue
		}

		if _, fallbacks := budgetedPath(sc.barriers(), geo.Point2D{}, geo.Point2D{X: 100}, 0); fallbacks > 0 {
			t.Errorf("seed %d: %d searches past the budget", seed, fallbacks)
		}
	}

	if most > pocketBudget/2 {
		t.Errorf("the most work is %d, within half of the budget of %d", most, pocketBudget)
	}
}

// A receiver's levels count its searches past the budget: here one track of
// one Teilstück, walked for the day and the night, past the zigzag wall.
func TestReceiverLevelsCountPocketBudgetFallbacks(t *testing.T) {
	t.Parallel()

	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	scene := NormativeScene{
		Segments: []TrackSegment{{
			ID:              "track",
			TrackCenterline: []geo.Point2D{{X: -0.5}, {X: 0.5}},
			Fahrbahn:        FahrbahnartSchwellengleis,
			Surface:         SurfaceCondNone,
			StreckeMaxKPH:   250,
			Operations:      []TrainOperation{*op},
		}},
		Barriers:     zigzagWall(2000),
		pocketBudget: testBudget,
	}

	levels, err := ComputeNormativeReceiverLevelsForScene(ReceiverInput{ID: "r", Point: geo.Point2D{X: 100}, HeightM: 2}, scene)
	if err != nil {
		t.Fatal(err)
	}

	if levels.PocketBudgetFallbacks != 2 {
		t.Errorf("%d searches past the budget, want one for the day's walk and one for the night's", levels.PocketBudgetFallbacks)
	}
}

// The shielding of a run's paths, and a scene's walks, search to pocketBudget:
// only a test sets another.
func TestPocketSearchesRunToPocketBudgetByDefault(t *testing.T) {
	t.Parallel()

	s, _ := budgetedPath(uShapedHouse(), geo.Point2D{}, geo.Point2D{X: 100}, 0)
	if len(s.pockets) == 0 {
		t.Fatal("no pocket")
	}

	if got := budgetOr(s.search.budget); got != pocketBudget || budgetOr(s.search.shape.budget) != pocketBudget {
		t.Errorf("the search's budget is %d, its shape's %d, want pocketBudget, %d", got, budgetOr(s.search.shape.budget), pocketBudget)
	}

	// A run over a block whose search needs some 110,000 units: within
	// pocketBudget, past a budget of 1,000.
	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	scene := NormativeScene{
		Segments: []TrackSegment{{
			ID:              "track",
			TrackCenterline: []geo.Point2D{{X: -0.5}, {X: 0.5}},
			Fahrbahn:        FahrbahnartSchwellengleis,
			Surface:         SurfaceCondNone,
			StreckeMaxKPH:   250,
			Operations:      []TrainOperation{*op},
		}},
		Barriers: jaggedBlock(300),
	}
	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{X: 100}, HeightM: 2}

	levels, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	scene.pocketBudget = 1000

	small, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	if levels.PocketBudgetFallbacks != 0 || small.PocketBudgetFallbacks == 0 {
		t.Errorf("%d searches past the budget by default, %d past 1,000, want none and some", levels.PocketBudgetFallbacks, small.PocketBudgetFallbacks)
	}
}

// A block of 3,000 corners round the receiver's court: the search stops
// the moment its work passes the budget, in making the shape, in listing a
// corner's neighbours or in the search itself. Every charge is of one unit
// then, so the work it ends at is the budget and one. A second path on the
// same shielding, which keeps what the first made whole, ends there too.
func TestPocketSearchStopsAtOnceOnAHugeBlock(t *testing.T) {
	t.Parallel()

	block := jaggedBlock(3000)

	s, fallbacks := budgetedPath(block, geo.Point2D{}, geo.Point2D{X: 100}, testBudget)
	if o := &s.obstacles[0]; !o.pocketOver || fallbacks != 1 || o.pocketWork != testBudget+1 {
		t.Fatalf("over %v, fallbacks %d, work %d: want the search stopped at %d", o.pocketOver, fallbacks, o.pocketWork, testBudget+1)
	}

	first := s.attenuation(2, 2, BeiblattSpectrum{})

	s.direct(geo.Point2D{}, geo.Point2D{X: 100})
	s.findStanding(2, 2)
	s.countWiderThan(0)
	s.ways(2, 2, BeiblattSpectrum{})

	if o := &s.obstacles[0]; !o.pocketOver || o.pocketWork != testBudget+1 {
		t.Fatalf("the path again: over %v, work %d, want the search stopped at %d", o.pocketOver, o.pocketWork, testBudget+1)
	}

	assertSpectrum(t, "the path again", s.attenuation(2, 2, BeiblattSpectrum{}), first, 0)
}

// A way across the empty court of a large block tests no panel, but passes
// through many cells of the grid, and each is charged.
func TestPocketSightIsChargedForEveryCell(t *testing.T) {
	t.Parallel()

	s := newPathShielding(jaggedCourt(1000))
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(2, 2) {
		t.Fatal("nothing stands on the path")
	}

	o := &s.obstacles[0]

	var p pocketSearch

	p.reset(s.totalM, true)
	p.orient(&s.legs[0], 1, o.vertices)

	if !p.build(o) {
		t.Fatal("no shape")
	}

	before := p.work
	if !p.seesBetween(geo.Point2D{X: 200, Y: 200}, geo.Point2D{X: 800, Y: 800}, false) {
		t.Fatal("the way across the court is blocked")
	}

	// 600 m across and up: at least as many cells as columns.
	if cells, columns := p.work-before, int(600/p.shape.grid.cellM); cells < columns {
		t.Errorf("a way across the court charged %d, want one for each of at least %d cells it passes through", cells, columns)
	}
}

// A wall of 100,000 panels spread along the x axis, so that few corners are
// near each other in x and joining them is quick: making its shape looks at
// each panel a fixed number of times, and is charged for each look. Its
// setup costs no more a unit than the search does, and the search stops at
// the budget and one, counted.
func TestPocketShapeOfAHugeWallIsChargedWhatItCosts(t *testing.T) {
	if testing.Short() {
		t.Skip("a search to its budget takes seconds")
	}

	if raceDetector {
		t.Skip("the race detector slows the setup and the search unlike each other")
	}

	// Not parallel: it times its setup against its search.
	points := make([]geo.Point2D, 0, 100001)
	for k := range 100001 {
		points = append(points, geo.Point2D{X: -100 + 10*float64(k), Y: float64(k%2*2 - 1)})
	}

	wall := polyline("wall", 20, points...)

	s := newPathShielding(wall)
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(2, 2) {
		t.Fatal("nothing stands on the path")
	}

	// The quickest of three, against the noise of a busy machine.
	setup, setupWork := time.Duration(math.MaxInt64), 0

	for range 3 {
		var sh pocketShape

		start := time.Now()

		sh.build(&s.obstacles[0])

		setup = min(setup, time.Since(start))

		if !sh.ok || sh.setupWork < len(points)-1 {
			t.Fatalf("shape made %v, setup work %d, want it made, at least one unit for each of %d panels", sh.ok, sh.setupWork, len(points)-1)
		}

		setupWork = sh.setupWork
	}

	start := time.Now()
	s, fallbacks := budgetedPath(wall, geo.Point2D{}, geo.Point2D{X: 100}, 0)
	search := time.Since(start)

	if o := &s.obstacles[0]; !o.pocketOver || fallbacks != 1 || o.pocketWork != pocketBudget+1 {
		t.Fatalf("over %v, fallbacks %d, work %d: want the search stopped at %d, counted", o.pocketOver, fallbacks, o.pocketWork, pocketBudget+1)
	}

	// Leaving out a panel between corners already kept by looking it up among
	// all those kept took seconds here, charged as one unit a panel: some five
	// times the search's cost a unit, where a set makes it about one. The
	// search's cost a unit leaves out the setup it made too.
	perUnit := float64(setup) / float64(setupWork)
	searchPerUnit := float64(search-setup) / float64(pocketBudget+1-setupWork)

	t.Logf("setup %.1f ns a unit, search %.1f ns a unit", perUnit, searchPerUnit)

	if perUnit > 3*searchPerUnit {
		t.Errorf("the setup took %v for %d units, %.1f ns a unit, against the search's %.1f ns: it is charged less than it costs",
			setup, setupWork, perUnit, searchPerUnit)
	}
}
