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

// The estimate prices the scene the run computes for a linked receiver, and
// puts it on its facade where the run does.
func TestOwnFacadeProbeUnitsAreTheWalks(t *testing.T) {
	t.Parallel()

	receivers, scene := probeNormativeScene(t, 600, 1)
	walls, panels, key := ownFacadeTestHouse()
	scene.Walls = append(scene.Walls, walls...)
	scene.Barriers = append(scene.Barriers, panels...)

	// Each on the ground under its own point, as the CLI samples it.
	grounded := func(r ReceiverInput) ReceiverInput {
		r.TerrainZ, _ = scene.Terrain.ElevationAt(r.Point.X, r.Point.Y)

		return r
	}

	plain := receivers[0]
	plain.Point = geo.Point2D{X: 0, Y: 20}
	plain = grounded(plain)
	linked := plain
	linked.OwnFacade = key
	behind := linked
	behind.Point.Y += 0.01
	behind = grounded(behind)
	receivers = []ReceiverInput{linked, plain, linked, behind}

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

	if days[0] == days[1] || days[0] != days[2] || days[0] != days[3] {
		t.Errorf("day sums %v: want the linked receivers, on the facade and a centimetre behind it, alike and unlike the unlinked one", days)
	}
}

// Only a linked receiver behind its own facade, within the facade's plane and
// between its ends, is moved, and onto the facade's nearest point. Every other
// receiver keeps its bits, one behind and past an end, or behind the end
// itself, among them.
func TestOnOwnFacadeMovesOnlyAReceiverBehindIt(t *testing.T) {
	t.Parallel()

	walls, panels, key := ownFacadeTestHouse()
	scene := NormativeScene{Walls: walls, Barriers: panels}

	for _, c := range []struct {
		name      string
		at, want  geo.Point2D
		key       *geo.FacadeKey
		scene     NormativeScene
		unchanged bool
	}{
		{name: "a centimetre behind", at: geo.Point2D{X: 1.5, Y: 20.01}, want: geo.Point2D{X: 1.5, Y: 20}, key: key, scene: scene},
		{name: "4.9 cm behind", at: geo.Point2D{X: 1.5, Y: 20.049}, want: geo.Point2D{X: 1.5, Y: 20}, key: key, scene: scene},
		{name: "behind, footprint only", at: geo.Point2D{X: 1.5, Y: 20.01}, want: geo.Point2D{X: 1.5, Y: 20}, key: key, scene: NormativeScene{Barriers: panels}},
		{name: "behind, walls only", at: geo.Point2D{X: 1.5, Y: 20.01}, want: geo.Point2D{X: 1.5, Y: 20}, key: key, scene: NormativeScene{Walls: walls}},
		{name: "behind, beyond the end", at: geo.Point2D{X: 5.02, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "behind, before the start", at: geo.Point2D{X: -5.02, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "behind the end", at: geo.Point2D{X: 5, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "behind the start", at: geo.Point2D{X: -5, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "behind, 1e-8 m inside the end", at: geo.Point2D{X: 5 - 1e-8, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "behind, 1e-8 m inside the start", at: geo.Point2D{X: -5 + 1e-8, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "on the facade", at: geo.Point2D{X: 1.5, Y: 20}, key: key, scene: scene, unchanged: true},
		{name: "a nanometre behind", at: geo.Point2D{X: 1.5, Y: 20 + 1e-9}, key: key, scene: scene, unchanged: true},
		{name: "a centimetre in front", at: geo.Point2D{X: 1.5, Y: 19.99}, key: key, scene: scene, unchanged: true},
		{name: "6 cm behind", at: geo.Point2D{X: 1.5, Y: 20.06}, key: key, scene: scene, unchanged: true},
		{name: "behind, 6 cm beyond the end", at: geo.Point2D{X: 5.06, Y: 20.01}, key: key, scene: scene, unchanged: true},
		{name: "unlinked", at: geo.Point2D{X: 1.5, Y: 20.01}, scene: scene, unchanged: true},
		{name: "no building named", at: geo.Point2D{X: 1.5, Y: 20.01}, key: &geo.FacadeKey{From: key.From, To: key.To}, scene: scene, unchanged: true},
		{name: "a building not in the scene", at: geo.Point2D{X: 1.5, Y: 20.01}, key: key, scene: NormativeScene{}, unchanged: true},
	} {
		if c.unchanged {
			c.want = c.at
		}

		receiver := ReceiverInput{ID: "r", Point: c.at, HeightM: 4, OwnFacade: c.key}
		got := c.scene.onOwnFacade(receiver)

		if got.Point != c.want {
			t.Errorf("%s: %v moved to %v, want %v", c.name, c.at, got.Point, c.want)
		}

		got.Point = receiver.Point
		if got != receiver {
			t.Errorf("%s: %+v changed more than its point: %+v", c.name, receiver, got)
		}
	}
}

// A linked receiver behind its facade and past one of its ends is computed
// where it stands, to the bit: at the party wall it stands in the neighbour,
// and the facade's end is the vertex the neighbour's facade and party wall
// start at, where facade mode places no point. One just inside the end is
// still moved onto the facade, so the scene is one the rule acts in. On the
// axes the end is the vertex to the bit; turned, rounding puts it a few ulps
// off. TestOwnFacade_Schall03_Linked_PastTheEndAtAPartyWall has the levels.
func TestOnOwnFacadeLeavesAPointPastItsEndWhereItStands(t *testing.T) {
	t.Parallel()

	const widthM, depthM = 10.0, 10.0

	ring := func(ref string, corners ...geo.Point2D) ([]ReflectingWall, []BarrierSegment) {
		walls := make([]ReflectingWall, 0, len(corners))
		panels := make([]BarrierSegment, 0, len(corners))

		for i, a := range corners {
			b := corners[(i+1)%len(corners)]
			walls = append(walls, ReflectingWall{
				A: a, B: b, HeightM: 10, Surface: WallSurfaceBuilding,
				ObstacleID: "part#" + ref, BuildingRef: ref, InteriorSide: geo.RingInteriorSide(corners),
			})
			panels = append(panels, BarrierSegment{A: a, B: b, TopHeightM: 10, ObstacleID: "part#" + ref, BuildingRef: ref})
		}

		return walls, panels
	}

	// Near the origin and at UTM magnitude, on the axes and turned.
	rows := []struct {
		origin geo.Point2D
		deg    float64
	}{
		{geo.Point2D{X: 1000, Y: 2000}, 0},
		{geo.Point2D{X: 1000, Y: 2000}, 23},
		{geo.Point2D{X: 512345, Y: 5801234}, 23},
		{geo.Point2D{X: 512345, Y: 5801234}, 74.9},
	}

	for _, c := range rows {
		origin, deg := c.origin, c.deg
		angle := deg * math.Pi / 180
		tx, ty := math.Cos(angle), math.Sin(angle)
		along := func(u, d float64) geo.Point2D {
			return geo.Point2D{X: origin.X + u*tx + d*ty, Y: origin.Y + u*ty - d*tx}
		}

		a, end := along(0, 0), along(widthM, 0)
		key := &geo.FacadeKey{BuildingRef: "a", From: a, To: end}
		aWalls, aPanels := ring("a", a, end, along(widthM, -depthM), along(0, -depthM))
		bWalls, bPanels := ring("b", end, along(2*widthM, 0), along(2*widthM, -depthM), along(widthM, -depthM))
		scene := NormativeScene{Walls: slices.Concat(aWalls, bWalls), Barriers: slices.Concat(aPanels, bPanels)}

		for _, at := range []struct {
			name  string
			point geo.Point2D
		}{
			{"behind and past the end, in the neighbour", along(widthM+0.02, -0.01)},
			{"behind and 1e-8 m inside the end, at the party wall", along(widthM-1e-8, -0.01)},
			{"behind and before the start, at the free corner", along(-0.02, -0.01)},
		} {
			receiver := ReceiverInput{ID: "r", Point: at.point, HeightM: 4, OwnFacade: key}
			if got := scene.onOwnFacade(receiver); got != receiver {
				t.Errorf("%v, %g°, %s: %v moved to %v, want it where it stands", origin, deg, at.name, receiver.Point, got.Point)
			}
		}

		inside := ReceiverInput{ID: "r", Point: along(widthM-0.01, -0.01), HeightM: 4, OwnFacade: key}
		if got := scene.onOwnFacade(inside).Point; !(geo.DistancePointToSegment(got, a, end) <= receiverTouchToleranceM) {
			t.Fatalf("%v, %g°: 1 cm inside the end and behind it, %v moved to %v, not onto the facade: the scene tests nothing",
				origin, deg, inside.Point, got)
		}
	}
}

// A linked receiver moved onto its facade stands on the ground there: on a
// slope its level is the one a receiver placed at the facade point gets, with
// the ground the run samples under that point, to the bit, in the run and in
// the estimate's probe. The DTM falls 0.5 m per metre away from the house, so
// 3 cm behind the facade the ground stands 1.5 cm higher.
func TestOnOwnFacadeStandsOnTheGroundAtTheFacade(t *testing.T) {
	t.Parallel()

	walls, panels, key := ownFacadeTestHouse()
	slope := profileTerrain{
		bounds: [4]float64{-1000, -1000, 1000, 1000},
		z:      func(_, y float64) float64 { return 100 + 0.5*y },
	}

	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	scene := NormativeScene{
		Segments: []TrackSegment{{
			ID: "seg", TrackCenterline: []geo.Point2D{{X: -200, Y: -30}, {X: 200, Y: -30}},
			Fahrbahn: FahrbahnartSchwellengleis, Surface: SurfaceCondNone, StreckeMaxKPH: 250,
			Operations: []TrainOperation{*op},
		}},
		Walls: walls, Barriers: panels, Terrain: slope,
	}

	// As the CLI builds them: the ground sampled under each point as it stands.
	at := func(p geo.Point2D) ReceiverInput {
		z, _ := slope.ElevationAt(p.X, p.Y)

		return ReceiverInput{ID: "r", Point: p, HeightM: 4, TerrainZ: z, OwnFacade: key}
	}

	onFacade, behind := at(geo.Point2D{X: 1.5, Y: 20}), at(geo.Point2D{X: 1.5, Y: 20.03})

	want, err := ComputeNormativeReceiverLevelsForScene(onFacade, scene)
	if err != nil {
		t.Fatal(err)
	}

	got, err := ComputeNormativeReceiverLevelsForScene(behind, scene)
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Errorf("3 cm behind the facade on a slope: %+v, on the facade %+v (%+.6f dB)", got, want, got.LpAeqDay-want.LpAeqDay)
	}

	receivers := []ReceiverInput{onFacade, behind}

	parts, err := prepareSpeedZoneParts(scene.Segments)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newNormativeKernel(receivers, scene, parts)
	walker := kernel.newWalker()

	for i, r := range receivers {
		walk, err := walkNormativeReceiver(t.Context(), r, scene)
		if err != nil {
			t.Fatal(err)
		}

		walker.Begin(i)
		walker.sums = receiverSums{}

		for u := range kernel.Units(i) {
			walker.addUnit(u)
		}

		if got, want := walker.sums.strecke[periodDay].Sum(), walk.strecke[periodDay].Sum(); math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("receiver %d: the probe's units sum to %v, the walk to %v", i, got, want)
		}
	}
}

// Only the wall the key names, in one piece or several, facing the way it
// does, takes a receiver: not another part's wall facing it across a gap
// within the facade's plane, nor a step a few centimetres long between two
// stretches of the facade, nor a wall turned off a short facade. A receiver on
// its facade keeps its bits, and one behind it is put on the facade itself.
func TestOnOwnFacadeTakesOnlyTheWallTheKeyNames(t *testing.T) {
	t.Parallel()

	// ring is one part of building h, as walls and as panels.
	ring := func(part string, corners ...geo.Point2D) ([]ReflectingWall, []BarrierSegment) {
		walls := make([]ReflectingWall, 0, len(corners))
		panels := make([]BarrierSegment, 0, len(corners))

		for i, a := range corners {
			b := corners[(i+1)%len(corners)]
			walls = append(walls, ReflectingWall{
				A: a, B: b, HeightM: 10, Surface: WallSurfaceBuilding,
				ObstacleID: part, BuildingRef: "h", InteriorSide: geo.RingInteriorSide(corners),
			})
			panels = append(panels, BarrierSegment{A: a, B: b, TopHeightM: 10, ObstacleID: part, BuildingRef: "h"})
		}

		return walls, panels
	}

	scenes := func(walls []ReflectingWall, panels []BarrierSegment) []NormativeScene {
		return []NormativeScene{{Walls: walls, Barriers: panels}, {Barriers: panels}, {Walls: walls}}
	}

	// Part A's street facade on y = 20 from x = −5 to 5, the house behind it;
	// part B in front of it, its back wall facing A's facade 3 cm away. Part B
	// is wound the other way round, which must not matter.
	aWalls, aPanels := ring("h#0", geo.Point2D{X: -5, Y: 20}, geo.Point2D{X: 5, Y: 20}, geo.Point2D{X: 5, Y: 30}, geo.Point2D{X: -5, Y: 30})
	bWalls, bPanels := ring("h#1", geo.Point2D{X: -5, Y: 19.97}, geo.Point2D{X: -5, Y: 10}, geo.Point2D{X: 5, Y: 10}, geo.Point2D{X: 5, Y: 19.97})
	key := &geo.FacadeKey{BuildingRef: "h", From: geo.Point2D{X: -5, Y: 20}, To: geo.Point2D{X: 5, Y: 20}}

	for i, scene := range scenes(slices.Concat(aWalls, bWalls), slices.Concat(aPanels, bPanels)) {
		on := ReceiverInput{ID: "r", Point: geo.Point2D{X: 1.5, Y: 20}, HeightM: 4, OwnFacade: key}
		if got := scene.onOwnFacade(on); got != on {
			t.Errorf("two parts, scene %d: on A's facade %v moved to %v, want it where it stands", i, on.Point, got.Point)
		}

		behind := ReceiverInput{ID: "r", Point: geo.Point2D{X: 1.5, Y: 20.01}, HeightM: 4, OwnFacade: key}
		if got := scene.onOwnFacade(behind).Point; got != (geo.Point2D{X: 1.5, Y: 20}) {
			t.Errorf("two parts, scene %d: 1 cm behind A's facade %v moved to %v, want onto A's facade", i, behind.Point, got)
		}
	}

	// A facade on y = 20 from x = −5 to 1, then a 2 cm step back, and on along
	// y = 20.02. The receiver stands 1 cm behind the facade, 5 mm from the step.
	stepWalls, stepPanels := ring("h#0",
		geo.Point2D{X: -5, Y: 20}, geo.Point2D{X: 1, Y: 20}, geo.Point2D{X: 1, Y: 20.02}, geo.Point2D{X: 5, Y: 20.02},
		geo.Point2D{X: 5, Y: 30}, geo.Point2D{X: -5, Y: 30})
	stepKey := &geo.FacadeKey{BuildingRef: "h", From: geo.Point2D{X: -5, Y: 20}, To: geo.Point2D{X: 1, Y: 20}}

	for i, scene := range scenes(stepWalls, stepPanels) {
		behind := ReceiverInput{ID: "r", Point: geo.Point2D{X: 0.995, Y: 20.01}, HeightM: 4, OwnFacade: stepKey}
		if got := scene.onOwnFacade(behind).Point; got.Y != 20 || !(math.Abs(got.X-0.995) < 1e-12) {
			t.Errorf("step, scene %d: %v moved to %v, want onto the facade at (0.995, 20)", i, behind.Point, got)
		}

		on := ReceiverInput{ID: "r", Point: geo.Point2D{X: 0.995, Y: 20}, HeightM: 4, OwnFacade: stepKey}
		if got := scene.onOwnFacade(on); got != on {
			t.Errorf("step, scene %d: on the facade %v moved to %v, want it where it stands", i, on.Point, got.Point)
		}
	}

	// A facade 8 cm long, from (0, 20) to (0.08, 20), and a 4 cm wall turned
	// 45° back into the house from its end, inside the facade's plane. The
	// receiver stands 1 cm behind the diagonal wall, beyond the facade's end.
	diagonal := 0.04 / math.Sqrt2
	shortWalls, shortPanels := ring("h#0",
		geo.Point2D{X: 0, Y: 20}, geo.Point2D{X: 0.08, Y: 20}, geo.Point2D{X: 0.08 + diagonal, Y: 20 + diagonal},
		geo.Point2D{X: 0.08 + diagonal, Y: 30}, geo.Point2D{X: 0, Y: 30})
	shortKey := &geo.FacadeKey{BuildingRef: "h", From: geo.Point2D{X: 0, Y: 20}, To: geo.Point2D{X: 0.08, Y: 20}}
	behindDiagonal := geo.Point2D{X: 0.08 + diagonal/2 - 0.01/math.Sqrt2, Y: 20 + diagonal/2 + 0.01/math.Sqrt2}

	for i, scene := range scenes(shortWalls, shortPanels) {
		r := ReceiverInput{ID: "r", Point: behindDiagonal, HeightM: 4, OwnFacade: shortKey}
		if got := scene.onOwnFacade(r); got != r {
			t.Errorf("short facade, scene %d: behind the diagonal wall %v moved to %v, want it where it stands", i, r.Point, got.Point)
		}
	}

	// One footprint edge from (−5, 20) to (5, 20) split at x = 2, and the key
	// naming the whole of it: behind either piece the receiver is put on it.
	splitWalls, splitPanels := ring("h#0",
		geo.Point2D{X: -5, Y: 20}, geo.Point2D{X: 2, Y: 20}, geo.Point2D{X: 5, Y: 20},
		geo.Point2D{X: 5, Y: 30}, geo.Point2D{X: -5, Y: 30})

	for i, scene := range scenes(splitWalls, splitPanels) {
		for _, x := range []float64{0, 3.5} {
			r := ReceiverInput{ID: "r", Point: geo.Point2D{X: x, Y: 20.01}, HeightM: 4, OwnFacade: key}
			if got := scene.onOwnFacade(r).Point; got != (geo.Point2D{X: x, Y: 20}) {
				t.Errorf("split facade, scene %d: %v moved to %v, want onto the piece at (%g, 20)", i, r.Point, got, x)
			}
		}
	}
}
