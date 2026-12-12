package road

import (
	"fmt"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A mirrored path is shielded along its real legs, source to bounce to
// receiver, against every barrier, the walls of the building it bounced off
// included: RLS-19 Nr. 3.5.5, Anmerkung, runs the Gummibandmethode over the
// whole unfolded path.
//
// The oracle in each case below is the unfolded frame itself, built by hand:
// the one obstacle the path's legs cross is mirrored across the walls that
// carry its leg into that frame, and the straight path from the image source
// to the receiver is shielded by the mirrored copy. Each scene is laid out so
// that nothing else crosses the unfolded line, which is what makes the copy
// the whole answer.

const (
	legSourceHeightM   = 0.5
	legReceiverHeightM = 4.0
)

func mirroredBarrier(b Barrier, walls ...wallSeg) Barrier {
	out := b
	out.Geometry = make([]geo.Point2D, len(b.Geometry))

	for i, p := range b.Geometry {
		for _, w := range walls {
			p = mirrorPoint(p, w.a, w.b)
		}

		out.Geometry[i] = p
	}

	return out
}

// pathOff is the one first-order path off the wall that matches.
func pathOff(t *testing.T, field *reflectorField, source, receiver geo.Point2D, bounces int, match func(wallSeg) bool) reflectedPath {
	t.Helper()

	var found []reflectedPath

	for _, p := range field.appendPaths(nil, source, 0, receiver, 0, nil) {
		if p.bounces == bounces && match(field.walls[p.walls[0]]) {
			found = append(found, p)
		}
	}

	if len(found) != 1 {
		t.Fatalf("scene: %d matching paths of order %d, want 1", len(found), bounces)
	}

	return found[0]
}

func anyWall(wallSeg) bool { return true }

func mirroredDz(t *testing.T, field *reflectorField, rp reflectedPath, source, receiver geo.Point2D, barriers []Barrier) float64 {
	t.Helper()

	dz, ok := field.mirroredShielding(&rp, source, legSourceHeightM, receiver, legReceiverHeightM, barriers, nil, nil)
	if !ok {
		t.Fatalf("path over walls %v left out", rp.walls[:rp.bounces])
	}

	return dz
}

// A screen that stands across the first leg only shields the path by what it
// shields in the unfolded frame. Shielded from the image source, the screen at
// its real place is not on the line at all.
func TestMirroredLegs_FirstLegScreen(t *testing.T) {
	t.Parallel()

	wall := Reflector{ID: "wall", Geometry: []geo.Point2D{{X: -50, Y: 40}, {X: 50, Y: 40}}, HeightM: 20}
	screen := Barrier{ID: "screen", Geometry: []geo.Point2D{{X: -14, Y: 15}, {X: -11, Y: 15}}, HeightM: 6}
	source, receiver := geo.Point2D{X: -20, Y: 0}, geo.Point2D{X: 20, Y: 0}

	field := newReflectorField([]Reflector{wall})
	rp := pathOff(t, &field, source, receiver, 1, anyWall)

	got := mirroredDz(t, &field, rp, source, receiver, []Barrier{screen})
	want := ComputeShielding(rp.imagePoint, legSourceHeightM, receiver, legReceiverHeightM,
		[]Barrier{mirroredBarrier(screen, field.walls[0])}).InsertionLoss
	beside := ComputeShielding(rp.imagePoint, legSourceHeightM, receiver, legReceiverHeightM, []Barrier{screen}).InsertionLoss

	if !(want > 1) || beside != 0 {
		t.Fatalf("scene: unfolded D_z %.3f dB, from the image source %.3f dB; want a screen only the first leg crosses", want, beside)
	}

	assertSameLevel(t, "D_z", got, want)
}

// An L-shaped building: the path bounces off the main facade, and its first
// leg runs through the wing. The wing is the same building, and it shields the
// path as it would shield any other.
func TestMirroredLegs_OwnWingShields(t *testing.T) {
	t.Parallel()

	house := Building{
		ID: "house",
		Footprint: []geo.Point2D{
			{X: 0, Y: 40}, {X: 20, Y: 40}, {X: 20, Y: 20}, {X: 30, Y: 20}, {X: 30, Y: 60}, {X: 0, Y: 60},
		},
		HeightM: 12,
	}
	wing := Barrier{ID: "wing", Geometry: closedPolygon(rectRing(20, 20, 30, 40)), HeightM: 12}
	source, receiver := geo.Point2D{X: 45, Y: 0}, geo.Point2D{X: -20, Y: 0}

	field := newReflectorField(house.asReflectors())
	rp := pathOff(t, &field, source, receiver, 1, func(w wallSeg) bool { return w.a.Y == 40 && w.b.Y == 40 })

	got := mirroredDz(t, &field, rp, source, receiver, house.asBarriers())
	want := ComputeShielding(rp.imagePoint, legSourceHeightM, receiver, legReceiverHeightM,
		[]Barrier{mirroredBarrier(wing, field.walls[rp.walls[0]])}).InsertionLoss

	if !(want > 5) {
		t.Fatalf("scene: the mirrored wing shields %.3f dB, want a wing across the first leg", want)
	}

	assertSameLevel(t, "D_z", got, want)
}

// Two parallel walls, the path bouncing off both; a screen across the leg
// between them is mirrored once, across the second wall.
func TestMirroredLegs_MiddleLegScreen(t *testing.T) {
	t.Parallel()

	south := Reflector{ID: "south", Geometry: []geo.Point2D{{X: -100, Y: -10}, {X: 100, Y: -10}}, HeightM: 20}
	north := Reflector{ID: "north", Geometry: []geo.Point2D{{X: -100, Y: 30}, {X: 100, Y: 30}}, HeightM: 20}
	source, receiver := geo.Point2D{X: -40, Y: 0}, geo.Point2D{X: 40, Y: 0}

	field := newReflectorField([]Reflector{south, north})

	for _, first := range []int32{0, 1} {
		t.Run(fmt.Sprintf("first wall %d", first), func(t *testing.T) {
			t.Parallel()

			var (
				rp    reflectedPath
				found bool
			)

			for _, p := range field.appendPaths(nil, source, 0, receiver, 0, nil) {
				if p.bounces == 2 && p.walls[0] == first {
					rp, found = p, true
				}
			}

			if !found {
				t.Fatal("scene: no second-order path")
			}

			route, ok := field.pathLegs(&rp, source, receiver)
			if !ok {
				t.Fatal("path left out")
			}

			// A short screen across the middle of the middle leg.
			mid := geo.Point2D{X: (route[1].X + route[2].X) / 2, Y: (route[1].Y + route[2].Y) / 2}
			screen := Barrier{ID: "screen", Geometry: []geo.Point2D{{X: mid.X - 1, Y: mid.Y}, {X: mid.X + 1, Y: mid.Y}}, HeightM: 8}

			got := mirroredDz(t, &field, rp, source, receiver, []Barrier{screen})
			want := ComputeShielding(rp.imagePoint, legSourceHeightM, receiver, legReceiverHeightM,
				[]Barrier{mirroredBarrier(screen, field.walls[rp.walls[1]])}).InsertionLoss

			if !(want > 1) {
				t.Fatalf("scene: the mirrored screen shields %.3f dB, want a screen across the middle leg", want)
			}

			assertSameLevel(t, "D_z", got, want)
		})
	}
}

// A path that bounces off the inner side of a building's wall runs through
// the building on both legs. It does not exist, at any receiver, linked to a
// facade or not.
func TestMirroredLegs_InnerSideBounceIsLeftOut(t *testing.T) {
	t.Parallel()

	house := Building{ID: "house", Footprint: rectRing(0, 40, 10, 50), HeightM: 10}
	source, receiver := geo.Point2D{X: -20, Y: 0}, geo.Point2D{X: 20, Y: 20}

	field := newReflectorField(house.asReflectors())
	rp := pathOff(t, &field, source, receiver, 1, func(w wallSeg) bool { return w.a.Y == 50 && w.b.Y == 50 })

	if _, ok := field.mirroredShielding(&rp, source, legSourceHeightM, receiver, legReceiverHeightM, house.asBarriers(), nil, nil); ok {
		t.Error("a bounce off the back wall's inner side is kept")
	}
}
