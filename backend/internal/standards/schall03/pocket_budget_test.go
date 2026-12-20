package schall03

import (
	"math/rand/v2"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// budgetedPath is the ways past a scene's obstacles on one path, with the
// searches that passed the budget counted.
func budgetedPath(barriers []BarrierSegment, source, receiver geo.Point2D) (*pathShielding, int) {
	fallbacks := 0

	s := newPathShielding(barriers)
	s.pocketFallbacks = &fallbacks
	s.direct(source, receiver)

	if s.findStanding(2, 2) {
		s.countWiderThan(0)
		s.ways(2, 2, BeiblattSpectrum{})
	}

	return s, fallbacks
}

// A wall of 20,000 corners that zigzags along the path is past the search's
// budget: the search stops there, counted, and the wall keeps one corner on the
// sides it closes, as one the classes cannot be counted round. Seen from the
// other end, the path spends the same work and comes out the same.
func TestPocketSearchStopsAtItsBudget(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("a search to its budget takes seconds")
	}

	wall := zigzagWall(20000)
	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}

	s, fallbacks := budgetedPath(wall, source, receiver)
	o := &s.obstacles[0]

	if !o.pocketOver || fallbacks != 1 || len(s.pockets) != 1 || s.pockets[0].searched {
		t.Fatalf("over %v, fallbacks %d, pockets %+v: want the search past its budget, counted once", o.pocketOver, fallbacks, s.pockets)
	}

	// It stops at the first unit past the budget.
	if o.pocketWork != pocketBudget+1 {
		t.Errorf("work %d, want the budget and one, %d", o.pocketWork, pocketBudget+1)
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

	back, backFallbacks := budgetedPath(wall, receiver, source)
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
		s, fallbacks := budgetedPath(barriers, geo.Point2D{}, geo.Point2D{X: 100})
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

		if _, fallbacks := budgetedPath(sc.barriers(), geo.Point2D{}, geo.Point2D{X: 100}); fallbacks > 0 {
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

	if testing.Short() {
		t.Skip("a search to its budget takes seconds")
	}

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
		Barriers: zigzagWall(20000),
	}

	levels, err := ComputeNormativeReceiverLevelsForScene(ReceiverInput{ID: "r", Point: geo.Point2D{X: 100}, HeightM: 2}, scene)
	if err != nil {
		t.Fatal(err)
	}

	if levels.PocketBudgetFallbacks != 2 {
		t.Errorf("%d searches past the budget, want one for the day's walk and one for the night's", levels.PocketBudgetFallbacks)
	}
}

// A block of 100,000 corners round the receiver's court: the search stops
// the moment its work passes the budget, in making the shape, in listing a
// corner's neighbours or in the search itself. Every charge is of one unit
// then, so the work it ends at is the budget and one. A second path on the
// same shielding, which keeps what the first made whole, ends there too.
func TestPocketSearchStopsAtOnceOnAHugeBlock(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("a search to its budget takes seconds")
	}

	block := jaggedBlock(100000)

	s, fallbacks := budgetedPath(block, geo.Point2D{}, geo.Point2D{X: 100})
	if o := &s.obstacles[0]; !o.pocketOver || fallbacks != 1 || o.pocketWork != pocketBudget+1 {
		t.Fatalf("over %v, fallbacks %d, work %d: want the search stopped at %d", o.pocketOver, fallbacks, o.pocketWork, pocketBudget+1)
	}

	first := s.attenuation(2, 2, BeiblattSpectrum{})

	s.direct(geo.Point2D{}, geo.Point2D{X: 100})
	s.findStanding(2, 2)
	s.countWiderThan(0)
	s.ways(2, 2, BeiblattSpectrum{})

	if o := &s.obstacles[0]; !o.pocketOver || o.pocketWork != pocketBudget+1 {
		t.Fatalf("the path again: over %v, work %d, want the search stopped at %d", o.pocketOver, o.pocketWork, pocketBudget+1)
	}

	assertSpectrum(t, "the path again", s.attenuation(2, 2, BeiblattSpectrum{}), first, 0)
}
