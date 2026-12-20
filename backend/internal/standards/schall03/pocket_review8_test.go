package schall03

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// pathOfLegs is a path 100 m long, unfolded, of the given number of legs, from
// the source to the receiver.
func pathOfLegs(legs int, source, receiver geo.Point2D) *pathShielding {
	s := &pathShielding{totalM: 100}
	for range legs {
		s.legs = append(s.legs, directLeg(source, receiver))
	}

	return s
}

// turnedRound is a choice as it stands on the same path the other way round:
// each corner xM along it is 100 - xM, the corners come in the other order,
// on the leg counted from the other end, and the sides are the other way round
// where the path has an even number of bounces (place). Its corners keep
// their yM, as wayOf counts it towards the way's own side, and that side is
// the same one in the scene, and the vertices they stand at.
func turnedRound(c pocketChoice, legs int) pocketChoice {
	var out pocketChoice

	for side := range c.corners {
		to := side
		if (legs-1)%2 == 0 {
			to = 1 - side
		}

		corners := make([]stringCorner, 0, len(c.corners[side]))
		for _, corner := range slices.Backward(c.corners[side]) {
			corner.xM, corner.leg = 100-corner.xM, legs-1-corner.leg
			corners = append(corners, corner)
		}

		out.corners[to], out.open[to] = corners, c.open[side]
	}

	return out
}

// choiceOver is a choice with ways on both sides over the given corners, on
// the first leg of a path along the x axis: each stands at a vertex where it
// is in the scene, yM off the line towards its own side.
func choiceOver(left, right []stringCorner) pocketChoice {
	c := pocketChoice{corners: [2][]stringCorner{slices.Clone(left), slices.Clone(right)}, open: [2]bool{true, true}}

	for side, toward := range [2]float64{1, -1} {
		for i := range c.corners[side] {
			corner := &c.corners[side][i]
			corner.vertex = &obstacleVertex{at: geo.Point2D{X: corner.xM, Y: toward * corner.yM}}
		}
	}

	return c
}

// Choices among tied classes that leave ways equal in all wayKey reads are
// told apart by their corners, seen from the end of the path first in the
// scene. The other way round, the corners come in the other order, each
// totalM - xM along the path, and on a path of one bounce, or of three, on the
// same side: place turns the frame once at each bounce. The sides were taken
// the other way round on every path, and a path of one bounce kept another
// choice the other way round. And corners were compared by how far they stand
// from the line, which a corner on either side of it does: two choices whose
// ways differ only in that were not told apart either way, and the one first
// in the enumeration, which turns round with the path, was kept. Corners are
// told apart by the vertices they stand at, in the scene.
func TestChoicesAmongTiedClassesRankTheSameBothWays(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		what string
		a, b pocketChoice
	}{
		{
			"one side before, the other after",
			choiceOver([]stringCorner{{xM: 30, yM: 10, topM: 5}}, []stringCorner{{xM: 40, yM: 10, topM: 5}}),
			choiceOver([]stringCorner{{xM: 35, yM: 10, topM: 5}}, []stringCorner{{xM: 20, yM: 10, topM: 5}}),
		},
		{
			"a corner on either side of the line",
			choiceOver([]stringCorner{{xM: 30, yM: 10, topM: 5}}, []stringCorner{{xM: 50, yM: 20, topM: 5}}),
			choiceOver([]stringCorner{{xM: 30, yM: -10, topM: 5}}, []stringCorner{{xM: 50, yM: 20, topM: 5}}),
		},
		{
			"as far along, the higher top",
			choiceOver([]stringCorner{{xM: 30, yM: 10, topM: 5}, {xM: 60, yM: 10, topM: 5}}, []stringCorner{{xM: 50, yM: 20, topM: 5}}),
			choiceOver([]stringCorner{{xM: 30, yM: 10, topM: 5}, {xM: 60, yM: 10, topM: 7}}, []stringCorner{{xM: 50, yM: 20, topM: 5}}),
		},
	} {
		for legs := 1; legs <= 4; legs++ {
			what := fmt.Sprintf("%s, %d legs", c.what, legs)

			forth := pathOfLegs(legs, geo.Point2D{}, geo.Point2D{X: 100})
			back := pathOfLegs(legs, geo.Point2D{X: 100}, geo.Point2D{})
			aBack, bBack := turnedRound(c.a, legs), turnedRound(c.b, legs)

			ab, ba := forth.choiceRanksBefore(&c.a, &c.b), forth.choiceRanksBefore(&c.b, &c.a)
			if ab == ba {
				t.Errorf("%s: the choices are not told apart", what)
			}

			if got := back.choiceRanksBefore(&aBack, &bBack); got != ab {
				t.Errorf("%s: the one ranks before the other %v forth, %v back", what, ab, got)
			}

			if got := back.choiceRanksBefore(&bBack, &aBack); got != ba {
				t.Errorf("%s: the other ranks before the one %v forth, %v back", what, ba, got)
			}
		}
	}
}

// The ways round pockets on paths that bounce once, twice and three times off
// two long walls either side, past walls bent at random, coiled walls and
// U-shaped houses, and their mirror images: from the other end, the way on a
// side is the way choiceRanksBefore takes it for. Its corners come in the
// other order, each totalM - xM along the path and as far out from it towards
// its own side, and that side is the other one where the path bounces an even
// number of times. The levels are the same both ways.
func TestReflectedPocketWaysTurnRoundAsTheyRank(t *testing.T) {
	t.Parallel()

	walls := []ReflectingWall{
		{A: geo.Point2D{X: -400, Y: -60}, B: geo.Point2D{X: 500, Y: -60}, HeightM: 200},
		{A: geo.Point2D{X: 500, Y: 60}, B: geo.Point2D{X: -400, Y: 60}, HeightM: 200},
	}
	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	forthPaths, backPaths := EnumerateReflectionPaths(source, receiver, walls, 3), EnumerateReflectionPaths(receiver, source, walls, 3)
	checked := map[int]int{}

	for seed := range uint64(400) {
		sc, ok := randomPocketScene(rand.New(rand.NewPCG(seed, 16)))
		if !ok {
			continue
		}

		barriers := sc.barriers()
		for _, b := range sc.barriers() {
			b.A, b.B = geo.Point2D{X: 100 - b.A.X, Y: b.A.Y}, geo.Point2D{X: 100 - b.B.X, Y: b.B.Y}
			b.ObstacleID, b.TopHeightM = "mirror", 7
			barriers = append(barriers, b)
		}

		for i := range forthPaths {
			reversed := slices.Clone(forthPaths[i].Walls)
			slices.Reverse(reversed)

			j := slices.IndexFunc(backPaths, func(p ReflectionPath) bool { return slices.Equal(p.Walls, reversed) })
			if j < 0 {
				t.Fatalf("no path back off %v", forthPaths[i].Walls)
			}

			forth, back := newPathShielding(barriers), newPathShielding(barriers)
			forth.along(source, receiver, &forthPaths[i], walls)
			back.along(receiver, source, &backPaths[j], walls)

			what := fmt.Sprintf("seed %d, off %v", seed, forthPaths[i].Walls)
			assertSpectrum(t, what, back.attenuation(3, 2, BeiblattSpectrum{}), forth.attenuation(2, 3, BeiblattSpectrum{}), 1e-9)

			for side := range forth.sides {
				to := side
				if (len(forth.legs)-1)%2 == 0 {
					to = 1 - side
				}

				f, b := &forth.sides[side], &back.sides[to]
				if !f.pocket || !f.open || !b.open || len(forth.pockets) != len(back.pockets) {
					continue
				}

				checked[len(forth.legs)-1]++

				same := len(f.corners) == len(b.corners)
				for k := 0; same && k < len(f.corners); k++ {
					c, d := f.corners[k], b.corners[len(b.corners)-1-k]
					same = math.Abs(c.xM-(forth.totalM-d.xM)) <= 1e-9*forth.totalM && math.Abs(c.yM-d.yM) <= 1e-9*forth.totalM
				}

				if !same {
					t.Errorf("%s, side %d: the way over %v, back over %v on side %d", what, side, f.corners, b.corners, to)
				}
			}
		}
	}

	t.Logf("ways checked by bounces: %v", checked)

	for bounces := 1; bounces <= 3; bounces++ {
		if checked[bounces] < 100 {
			t.Errorf("%d ways round pockets checked on paths of %d bounces: the scenes test too little", checked[bounces], bounces)
		}
	}
}
