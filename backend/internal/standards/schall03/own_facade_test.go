package schall03

import (
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// ownFacadeTestHouse is a 10 m square house whose street facade lies on
// y = 20, and the link to that facade. Panel and wall 0 are the street
// facade, 2 the back wall.
func ownFacadeTestHouse() ([]ReflectingWall, []BarrierSegment, *geo.FacadeKey) {
	ring := []geo.Point2D{{X: -5, Y: 20}, {X: 5, Y: 20}, {X: 5, Y: 30}, {X: -5, Y: 30}}

	walls := make([]ReflectingWall, 0, len(ring))
	panels := make([]BarrierSegment, 0, len(ring))

	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		walls = append(walls, ReflectingWall{
			A: a, B: b, HeightM: 10, Surface: WallSurfaceBuilding,
			ObstacleID: "part", BuildingRef: "house", InteriorSide: geo.RingInteriorSide(ring),
		})
		panels = append(panels, BarrierSegment{A: a, B: b, TopHeightM: 10, ObstacleID: "part", BuildingRef: "house"})
	}

	return walls, panels, &geo.FacadeKey{BuildingRef: "house", From: ring[0], To: ring[1]}
}

func TestSceneForReceiverWithoutLinkIsTheScene(t *testing.T) {
	t.Parallel()

	walls, panels, _ := ownFacadeTestHouse()
	scene := NormativeScene{Walls: walls, Barriers: panels}
	got := scene.forReceiver(ReceiverInput{Point: geo.Point2D{X: 0, Y: 20}})

	if &got.Walls[0] != &walls[0] || &got.Barriers[0] != &panels[0] {
		t.Error("a receiver without a facade link got a copy of the scene, want the scene itself")
	}
}

// The own panel comes first in the scene and the ray passes through the
// corner it shares with the flank: ignoring the own crossing must leave the
// flank's, and the obstacle must keep every corner.
func TestOwnFacadeCrossingIsIgnoredBeforeTheCornerDedupe(t *testing.T) {
	t.Parallel()

	_, panels, key := ownFacadeTestHouse()
	receiver := geo.Point2D{X: 0, Y: 19.5}
	source := geo.Point2D{X: 10, Y: 20.5} // the ray meets the corner (5, 20)

	if crossed := FindBarrierCrossings(source, receiver, panels); len(crossed) != 1 || crossed[0].BarrierIdx != 0 {
		t.Fatalf("unlinked: want one crossing, of the facade (panel 0), got %+v", crossed)
	}

	scene := NormativeScene{Barriers: panels}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: key})

	crossed := FindBarrierCrossings(source, receiver, scene.Barriers)
	if len(crossed) != 1 || crossed[0].BarrierIdx != 1 {
		t.Fatalf("linked: want one crossing, of the flank (panel 1), got %+v", crossed)
	}

	want := []geo.Point2D{{X: -5, Y: 20}, {X: 5, Y: 20}, {X: 5, Y: 30}, {X: -5, Y: 30}}
	got := make([]geo.Point2D, 0, len(want))

	for _, v := range newPathShielding(scene.Barriers).obstacleAt(1).vertices {
		got = append(got, v.at)
	}

	if !slices.Equal(got, want) {
		t.Errorf("corners to go round %v, want the whole ring's %v", got, want)
	}
}

// The own facade is gone as a reflector at every order; a wall whose inner
// face looks at the receiver ends no path but is still a wall of the scene.
func TestOwnFacadeReflectionPaths(t *testing.T) {
	t.Parallel()

	walls, _, key := ownFacadeTestHouse()
	opposite := ReflectingWall{A: geo.Point2D{X: -100, Y: -20}, B: geo.Point2D{X: 100, Y: -20}, HeightM: 20, Surface: WallSurfaceBuilding}
	walls = append(walls, opposite)

	receiver := ReceiverInput{Point: geo.Point2D{X: 0, Y: 19.95}, OwnFacade: key}
	scene := NormativeScene{Walls: walls}.forReceiver(receiver)

	var sawOpposite bool

	for _, p := range EnumerateReflectionPaths(geo.Point2D{}, receiver.Point, scene.Walls, MaxReflectionOrder) {
		for _, i := range p.Walls {
			if key.Coplanar(scene.Walls[i].A, scene.Walls[i].B) {
				t.Errorf("path %v touches the own facade", p.Walls)
			}
		}

		last := scene.Walls[p.Walls[len(p.Walls)-1]]
		if last.BuildingRef == key.BuildingRef && geo.SideOfLine(last.A, last.B, receiver.Point) == last.InteriorSide {
			t.Errorf("path %v ends on the inner side of an own wall", p.Walls)
		}

		sawOpposite = sawOpposite || (p.Order == 1 && last.A == opposite.A)
	}

	if !sawOpposite {
		t.Error("the opposite wall's own reflection is gone")
	}
}

// The estimate prices the scene the run computes for a linked receiver.
func TestOwnFacadeProbeUnitsAreTheWalks(t *testing.T) {
	t.Parallel()

	receivers, scene := probeNormativeScene(t, 600, 1)
	walls, panels, key := ownFacadeTestHouse()
	scene.Walls = append(scene.Walls, walls...)
	scene.Barriers = append(scene.Barriers, panels...)

	plain := receivers[0]
	plain.Point = geo.Point2D{X: 0, Y: 20}
	linked := plain
	linked.OwnFacade = key
	receivers = []ReceiverInput{linked, plain, linked}

	parts, err := prepareSpeedZoneParts(scene.Segments)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newNormativeKernel(receivers, scene, parts)
	walker := kernel.newWalker()

	days := make([]float64, 0, len(receivers))

	for i, r := range receivers {
		want, err := walkNormativeReceiver(t.Context(), r, scene)
		if err != nil {
			t.Fatal(err)
		}

		wantDay, wantNight := want.strecke[periodDay].Sum(), want.strecke[periodNight].Sum()

		walker.Begin(i)
		walker.sums = receiverSums{}

		for u := range kernel.Units(i) {
			walker.addUnit(u)
		}

		gotDay, gotNight := walker.sums.strecke[periodDay].Sum(), walker.sums.strecke[periodNight].Sum()
		if math.Float64bits(gotDay) != math.Float64bits(wantDay) || math.Float64bits(gotNight) != math.Float64bits(wantNight) {
			t.Errorf("receiver %d: units sum to %v / %v, the walk to %v / %v", i, gotDay, gotNight, wantDay, wantNight)
		}

		days = append(days, wantDay)
	}

	if days[0] == days[1] || days[0] != days[2] {
		t.Errorf("day sums %v: want the linked receivers alike and unlike the unlinked one", days)
	}
}
