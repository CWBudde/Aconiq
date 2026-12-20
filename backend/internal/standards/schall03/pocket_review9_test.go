package schall03

import (
	"fmt"
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// turnedBy turns a point by angle about (37.3, −11.9).
func turnedBy(angle float64, p geo.Point2D) geo.Point2D {
	sin, cos := math.Sincos(angle)
	dx, dy := p.X-37.3, p.Y+11.9

	return geo.Point2D{X: 37.3 + cos*dx - sin*dy, Y: -11.9 + sin*dx + cos*dy}
}

// choicesAt are two choices on a path, with an obstacle 5 m high on the given
// leg that has a vertex at each of the points. On side, the way of the one
// goes round the first vertex and that of the other round the second; on the
// other side, both go round the third.
func choicesAt(s *pathShielding, leg int, points [3]geo.Point2D, side pathSide) (a, b pocketChoice) {
	o := legObstacle{obstacle: &obstacle{topM: 5, vertices: []obstacleVertex{{at: points[0]}, {at: points[1]}, {at: points[2]}}}, leg: leg}
	s.place(&o)

	other := leftSide
	if side == leftSide {
		other = rightSide
	}

	corner := func(i int, on pathSide) []stringCorner {
		yM := o.placed[i].yM
		if on == rightSide {
			yM = -yM
		}

		return []stringCorner{o.cornerAt(i, yM)}
	}

	a.open, b.open = [2]bool{true, true}, [2]bool{true, true}
	a.corners[side], a.corners[other] = corner(0, side), corner(2, other)
	b.corners[side], b.corners[other] = corner(1, side), corner(2, other)

	return a, b
}

// Two choices among tied classes differ only in a corner on one side, at two
// vertices that are mirror images across the path, the same distance along
// it, on a path turned at an angle in the scene. Their distance along the
// path, in the unfolded frame, is the same but for rounding, and it differs
// from end to end: told apart by it first, the choices were in one order
// forth and in the other back, at 67 of these 300 angles on the direct path
// and at 63 off the wall. They are told apart by
// the vertices they stand at, in the scene, the same way at every angle, on a
// direct path and on one that bounces off a wall once.
func TestChoicesRankByTheirVerticesOnAPathAtAnAngle(t *testing.T) {
	t.Parallel()

	for k := range 300 {
		angle := 0.1 + float64(k)*0.0137
		turn := func(p geo.Point2D) geo.Point2D { return turnedBy(angle, p) }
		source, receiver := turn(geo.Point2D{}), turn(geo.Point2D{X: 100})

		// Direct, the vertices are mirror images across the line.
		points := [3]geo.Point2D{turn(geo.Point2D{X: 30, Y: 12}), turn(geo.Point2D{X: 30, Y: -12}), turn(geo.Point2D{X: 50, Y: -20})}
		forth, back := newPathShielding(nil), newPathShielding(nil)
		forth.direct(source, receiver)
		back.direct(receiver, source)
		rankTheSameBothWays(t, fmt.Sprintf("direct, at %.4f rad", angle), forth, back, 0, 0, points)

		// Off a wall, they are mirror images across the leg to the receiver.
		walls := []ReflectingWall{{A: turn(geo.Point2D{X: -400, Y: -60}), B: turn(geo.Point2D{X: 500, Y: -60}), HeightM: 200}}
		forthPaths, backPaths := EnumerateReflectionPaths(source, receiver, walls, 1), EnumerateReflectionPaths(receiver, source, walls, 1)

		if len(forthPaths) != 1 || len(backPaths) != 1 {
			t.Fatalf("at %.4f rad: %d paths forth, %d back, want one each", angle, len(forthPaths), len(backPaths))
		}

		bounce := forthPaths[0].Geometries[0].ReflectionPoint
		lengthM := geo.Distance(bounce, receiver)
		ux, uy := (receiver.X-bounce.X)/lengthM, (receiver.Y-bounce.Y)/lengthM
		at := func(alongM, offM float64) geo.Point2D {
			return geo.Point2D{X: bounce.X + alongM*ux - offM*uy, Y: bounce.Y + alongM*uy + offM*ux}
		}

		forth, back = newPathShielding(nil), newPathShielding(nil)
		forth.along(source, receiver, &forthPaths[0], walls)
		back.along(receiver, source, &backPaths[0], walls)
		rankTheSameBothWays(t, fmt.Sprintf("off a wall, at %.4f rad", angle), forth, back, 1, 0, [3]geo.Point2D{at(30, 12), at(30, -12), at(50, -20)})
	}
}

// rankTheSameBothWays checks that the choices at the points, on the leg
// forthLeg of forth and backLeg of back, the same path the other way round,
// are told apart, and in the same order both ways.
func rankTheSameBothWays(t *testing.T, what string, forth, back *pathShielding, forthLeg, backLeg int, points [3]geo.Point2D) {
	t.Helper()

	// The sides are the other way round where the path bounces an even number
	// of times.
	backSide := leftSide
	if (len(forth.legs)-1)%2 == 0 {
		backSide = rightSide
	}

	a, b := choicesAt(forth, forthLeg, points, leftSide)
	aBack, bBack := choicesAt(back, backLeg, points, backSide)

	ab, ba := forth.choiceRanksBefore(&a, &b), forth.choiceRanksBefore(&b, &a)
	if ab == ba {
		t.Errorf("%s: the choices are not told apart", what)
	}

	if got := back.choiceRanksBefore(&aBack, &bBack); got != ab {
		t.Errorf("%s: the one ranks before the other %v forth, %v back", what, ab, got)
	}
}
