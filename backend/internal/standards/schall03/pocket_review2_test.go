package schall03

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A receiver linked to its facade that stands a little way behind the corner
// at the facade's end, on the party wall, stands at that corner as the strings
// see it (place). The ways round a pocket see it so too: it hears what a
// receiver exactly on the corner hears.
func TestPocketWayToAReceiverJustBehindItsCorner(t *testing.T) {
	t.Parallel()

	house := facadeWithFeatures(-12, 15, 10, [3]float64{-10, -7.4, 3.6}, [3]float64{-0.5, 6.3, 1}, [3]float64{11.5, 14.8, 8.6})
	panels := append(housePanels("house", house), housePanels("neighbour", facadeWithFeatures(15, 24, 12, [3]float64{19.3, 23.9, 4.9}))...)
	source, corner := geo.Point2D{X: -1.7, Y: 2.2}, geo.Point2D{X: 15}
	key := &geo.FacadeKey{BuildingRef: "house", From: corner, To: geo.Point2D{X: 14.8}}

	level := func(receiver geo.Point2D) BeiblattSpectrum {
		linked := NormativeScene{Barriers: panels}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: key}).Barriers

		return ComputePathBarrierAttenuation(source, receiver, 0, 4, linked, BeiblattSpectrum{})
	}

	at := level(corner)

	for _, behind := range []float64{1e-5, 1e-3, 1e-2} {
		assertSpectrum(t, fmt.Sprintf("%g m behind the corner", behind), level(geo.Point2D{X: corner.X, Y: -behind}), at, 0.01)
	}
}

// No way round a pocket, nor the string round the others, runs through a part
// receiver: that obstacle closes a pocket too. Among the scenes are obstacles
// in several pieces, which nothing else would mark.
func TestPocketWaysRunThroughNoOtherObstacle(t *testing.T) {
	t.Parallel()

	closed, added := 0, 0

	for seed := range uint64(20000) {
		rng := rand.New(rand.NewPCG(seed, 18))

		sc, ok := randomPocketScene(rng)
		if !ok {
			continue
		}

		barriers := sc.barriers()

		for range 2 + rng.IntN(2) {
			other, ok := randomPocketScene(rng)
			if !ok {
				continue
			}

			dx, dy := rng.Float64()*60-30, rng.Float64()*40-20
			for _, b := range other.barriers() {
				b.A.X, b.A.Y, b.B.X, b.B.Y = b.A.X+dx, b.A.Y+dy, b.B.X+dx, b.B.Y+dy
				b.ObstacleID, b.TopHeightM = "other", 30
				barriers = append(barriers, b)
			}
		}

		s := newPathShielding(barriers)
		s.direct(geo.Point2D{}, geo.Point2D{X: 100})

		if !s.findStanding(1, 1) {
			continue
		}

		s.countWiderThan(0)
		s.ways(1, 1, BeiblattSpectrum{})

		for side := range s.sides {
			if len(s.pockets) == 0 || !s.sides[side].open {
				continue
			}

			closed++

			for _, i := range s.counting {
				if slices.ContainsFunc(s.pockets, func(p pocketObstacle) bool { return p.index == i }) {
					continue
				}

				if own, other := s.obstacles[i].isCrossed(pathSide(side), 100, s.sides[side].corners); own || other {
					t.Fatalf("seed %d, side %d: the way %v runs through %s", seed, side, s.sides[side].corners, s.obstacles[i].name)
				}
			}
		}

		for _, p := range s.pockets {
			added += boolCount(!s.obstacles[p.index].closed[leftSide] && !s.obstacles[p.index].closed[rightSide])
		}
	}

	t.Logf("%d sides beside a pocket, %d obstacles that only a way runs through", closed, added)

	if closed < 10000 || added < 100 {
		t.Error("the scenes test too little")
	}
}

// What the shape of an obstacle keeps from path to path changes no path: the
// paths of a shielding come out to the bit as each does on its own.
func TestPocketWaysDoNotDependOnEarlierPaths(t *testing.T) {
	t.Parallel()

	for _, barriers := range [][]BarrierSegment{jaggedBlock(300), uShapedHouse(), polyline("coil", 50,
		geo.Point2D{X: 95, Y: -6}, geo.Point2D{X: 108, Y: -6}, geo.Point2D{X: 108, Y: 8}, geo.Point2D{X: 88, Y: 8}, geo.Point2D{X: 88, Y: -14},
		geo.Point2D{X: 118, Y: -14}, geo.Point2D{X: 118, Y: 18}, geo.Point2D{X: 80, Y: 18}, geo.Point2D{X: 80, Y: -4})} {
		shared := newPathShielding(barriers)

		for k := range 60 {
			source := geo.Point2D{X: -50 + 1.37*float64(k), Y: 7 - 0.4*float64(k)}

			shared.direct(source, geo.Point2D{X: 100})
			got := shared.attenuation(2, 3, BeiblattSpectrum{})

			alone := newPathShielding(barriers)
			alone.direct(source, geo.Point2D{X: 100})

			if want := alone.attenuation(2, 3, BeiblattSpectrum{}); got != want {
				t.Fatalf("%d panels, path %d: A_bar %v after the others, %v alone", len(barriers), k, got, want)
			}
		}
	}
}

// sideLengths is the length of the way on each side, Inf where there is none,
// with the search pruned or trying every straight way.
func sideLengths(source, receiver geo.Point2D, barriers []BarrierSegment, noPrune bool) ([2]float64, bool) {
	s := newPathShielding(barriers)
	s.search.noPrune = noPrune
	s.direct(source, receiver)

	var lengths [2]float64

	if !s.findStanding(1, 4) {
		return lengths, false
	}

	s.countWiderThan(0)
	s.ways(1, 4, BeiblattSpectrum{})

	for i, side := range s.sides {
		lengths[i] = math.Inf(1)
		if side.open {
			lengths[i] = stringLength(s.totalM, side.corners...)
		}
	}

	return lengths, len(s.pockets) > 0
}

// What the search leaves out, ways that touch no corner on the outside, ways
// to corners that point into the obstacle, panels in cells the way does not
// pass, changes no way: random pockets, and receivers on their own facade,
// bent a few centimetres, beside wings that close a pocket.
func TestPocketSearchPrunesNoWay(t *testing.T) {
	t.Parallel()

	pockets, facades := 0, 0

	check := func(what string, source, receiver geo.Point2D, barriers []BarrierSegment) bool {
		want, pocket := sideLengths(source, receiver, barriers, true)
		got, _ := sideLengths(source, receiver, barriers, false)

		for side := range got {
			if !(got[side] == want[side] || math.Abs(got[side]-want[side]) <= 1e-9*want[side]) {
				t.Fatalf("%s, side %d: way of %.9f m pruned, %.9f m tried in full", what, side, got[side], want[side])
			}
		}

		return pocket
	}

	for seed := range uint64(3000) {
		rng := rand.New(rand.NewPCG(seed, 19))

		if sc, ok := randomPocketScene(rng); ok && check(fmt.Sprint("seed ", seed), geo.Point2D{}, geo.Point2D{X: 100}, sc.barriers()) {
			pockets++
		}

		// A facade on y = 0, bent at its middle by up to 5 cm, a wing in
		// front of it, and a linked receiver on the facade.
		bend, x := rng.Float64()*0.1-0.05, -14+rng.Float64()*8
		if seed%2 == 1 {
			x = -4 + rng.Float64()*8 // on the other half of the facade
		}

		ring := []geo.Point2D{
			{X: -15}, {X: -15, Y: -10}, {X: 15, Y: -10}, {X: 15}, {X: 8}, {X: 8, Y: 6 + rng.Float64()*10}, {X: 5, Y: 6}, {X: 5}, {X: -5, Y: bend}, {X: -15},
		}

		y := bend * (x + 15) / 10
		if x > -5 {
			y = bend * (x - 5) / -10
		}

		receiver := geo.Point2D{X: x, Y: y}
		key := &geo.FacadeKey{BuildingRef: "house", From: geo.Point2D{X: 5}, To: geo.Point2D{X: -15}}
		linked := NormativeScene{Barriers: housePanels("house", ring)}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: key}).Barriers
		source := geo.Point2D{X: 20 + rng.Float64()*40, Y: 1 + rng.Float64()*20}

		if seed%3 == 0 {
			source = geo.Point2D{X: -40 + rng.Float64()*30, Y: -15 - rng.Float64()*20} // behind the house
		}

		if check(fmt.Sprint("facade seed ", seed), source, receiver, linked) {
			facades++
		}
	}

	t.Logf("%d random pockets, %d at an own facade", pockets, facades)

	if pockets < 1000 || facades < 500 {
		t.Error("the scenes test too little")
	}
}
