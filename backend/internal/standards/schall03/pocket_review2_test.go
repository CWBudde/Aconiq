package schall03

import (
	"fmt"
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
// of another obstacle that meets the line only behind the source or beyond the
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

				if s.obstacles[i].isCut(pathSide(side), 100, s.sides[side].corners) {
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
