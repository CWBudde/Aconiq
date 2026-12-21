package road

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Receivers that carry a facade link (geo.PointReceiver.OwnFacade): what the
// link takes out of a level, and what it must leave in. The unlinked case is
// pinned in own_facade_reflection_test.go.
//
// Measured on 2026-12-11, and on 2026-12-12 for the paths through buildings
// (PLAN.md §1.9) and once more when a mirrored path came to be shielded along
// its legs (legs.go), LrDay, sampleSource traffic unless a test says
// otherwise; the same on arm64 and on js/wasm, which like amd64 fuses no
// multiply-adds:
//
//	                                              unlinked    linked
//	lone Building, over free field                +2.750 dB    0 dB
//	own Building in two abutting parts            +2.750 dB    0 dB
//	canyon, own Building, over opposite alone     +2.758 dB   +0.014 dB
//	L-shaped own Building, over its shield alone  +4.959 dB   +2.210 dB
//
// The unlinked column was +3.293, +2.886, +3.331 and +6.962 dB, and the linked
// canyon +0.025 dB, before the legs: paths off a wall of the house seen from
// inside, its back wall from the road say, reached the receiver unshielded
// because the house's walls did not shield its own mirrored paths.
//
// On a 600 m road, over free field:
//
//	neighbour line, 0.10 m from the party wall                +0.264 dB
//	neighbour Building, 0.10 m from the party wall            +0.264 dB
//	between two neighbours, at the middle of the own facade    0 dB
//
// The last two, and the two abutting parts, were +0.583, +0.411 and +0.173 dB
// before the link also left out the paths that end on the inner side of any
// building's wall, or whose last leg runs through the own building
// (leftOutAtFacade). What the neighbour Building keeps is its coplanar facade,
// which reflects as the neighbour line does.

// equalToleranceDB is for two levels that are the same sum of the same
// contributions, one of them with more obstacles in the scene.
const equalToleranceDB = 1e-9

// streetFacade links a receiver to building's facade on y = ownFacadeY.
func streetFacade(building string, x0, x1 float64) *geo.FacadeKey {
	return &geo.FacadeKey{
		BuildingRef: building,
		From:        geo.Point2D{X: x0, Y: ownFacadeY},
		To:          geo.Point2D{X: x1, Y: ownFacadeY},
	}
}

func facadeReceiver(x float64, link *geo.FacadeKey) geo.PointReceiver {
	return geo.PointReceiver{
		ID:        "facade",
		Point:     geo.Point2D{X: x, Y: ownFacadeY - facadeOffsetM},
		HeightM:   facadeReceiverZ,
		OwnFacade: link,
	}
}

// linkedLevel is LrDay at one receiver, through the entry point a run takes.
func linkedLevel(t *testing.T, receiver geo.PointReceiver, sources []RoadSource, scene facadeScene) float64 {
	t.Helper()

	cfg := DefaultPropagationConfig()
	cfg.Reflectors = scene.reflectors
	cfg.Buildings = scene.buildings

	outputs, err := ComputeReceiverOutputs([]geo.PointReceiver{receiver}, sources, scene.barriers, cfg)
	if err != nil {
		t.Fatalf("ComputeReceiverOutputs: %v", err)
	}

	return outputs[0].Indicators.LrDay
}

func assertSameLevel(t *testing.T, what string, got, want float64) {
	t.Helper()

	if !(math.Abs(got-want) <= equalToleranceDB) {
		t.Errorf("%s: %.9f dB, want %.9f dB", what, got, want)
	}
}

// barriersOf is the shielding half of the buildings, without their walls.
func barriersOf(buildings ...Building) []Barrier {
	return buildingBarriers(nil, buildings)
}

// The acceptance case: with nothing else in the scene, an Immissionsort at a
// facade hears free field.
func TestLinkedFacade_LoneBuildingIsFreeField(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	open := facadeBuilding("house", -5, 5).Footprint
	reversed := slices.Clone(open)
	slices.Reverse(reversed)

	for name, footprint := range map[string][]geo.Point2D{
		"counterclockwise, open":   open,
		"counterclockwise, closed": append(slices.Clone(open), open[0]),
		"clockwise, open":          reversed,
		"clockwise, closed":        append(slices.Clone(reversed), reversed[0]),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			scene := facadeScene{buildings: []Building{{ID: "house", Footprint: footprint, HeightM: facadeBuildingTop}}}

			for _, x := range []float64{-4.9, -2, 0, 4.9} {
				free := linkedLevel(t, facadeReceiver(x, nil), sources, facadeScene{})
				unlinked := linkedLevel(t, facadeReceiver(x, nil), sources, scene)
				linked := linkedLevel(t, facadeReceiver(x, streetFacade("house", -5, 5)), sources, scene)

				assertSameLevel(t, fmt.Sprintf("linked receiver at x = %g, against free field", x), linked, free)

				if unlinked < free+2 {
					t.Errorf("x = %g: unlinked %+.3f dB over free field; the link has nothing to remove", x, unlinked-free)
				}
			}
		})
	}
}

// The same at the size of projected coordinates, and off the axes: which side
// of a wall the receiver is on must not be lost to rounding.
func TestLinkedFacade_LoneBuildingAtProjectedCoordinates(t *testing.T) {
	t.Parallel()

	sin, cos := math.Sincos(0.6)
	place := func(p geo.Point2D) geo.Point2D {
		return geo.Point2D{X: 550_000 + cos*p.X - sin*p.Y, Y: 5_800_000 + sin*p.X + cos*p.Y}
	}

	road := sampleSource()
	for i, p := range road.Centerline {
		road.Centerline[i] = place(p)
	}

	house := facadeBuilding("house", -5, 5)
	for i, p := range house.Footprint {
		house.Footprint[i] = place(p)
	}

	link := streetFacade("house", -5, 5)
	link.From, link.To = place(link.From), place(link.To)

	receiver := facadeReceiver(1, link)
	receiver.Point = place(receiver.Point)

	sources := []RoadSource{road}
	free := linkedLevel(t, receiver, sources, facadeScene{})
	linked := linkedLevel(t, receiver, sources, facadeScene{buildings: []Building{house}})
	assertSameLevel(t, "linked receiver, against free field", linked, free)
}

// A road that runs round the house: the part the house stands in front of is
// shielded, and the link touches no shielding.
func TestLinkedFacade_KeepsTheBuildingsShielding(t *testing.T) {
	t.Parallel()

	road := sampleSource()
	road.Centerline = []geo.Point2D{{X: -50, Y: 0}, {X: 30, Y: 0}, {X: 30, Y: 60}, {X: -50, Y: 60}}
	sources := []RoadSource{road}
	house := facadeBuilding("house", -5, 5)

	free := linkedLevel(t, facadeReceiver(3, nil), sources, facadeScene{})
	shielded := linkedLevel(t, facadeReceiver(3, nil), sources, facadeScene{barriers: barriersOf(house)})
	linked := linkedLevel(t, facadeReceiver(3, streetFacade("house", -5, 5)), sources, facadeScene{buildings: []Building{house}})

	assertSameLevel(t, "linked receiver, against the house as a shield alone", linked, shielded)

	if shielded > free-0.1 {
		t.Errorf("the house shields %.3f dB: the scene tests nothing", free-shielded)
	}
}

// One facade drawn as two edges. The specular points of a road 20 m away lie
// within 0.13 m of the receiver, so the split has to be that close to matter.
func TestLinkedFacade_SplitAtACollinearVertex(t *testing.T) {
	t.Parallel()

	const split = 0.02

	sources := []RoadSource{sampleSource()}
	free := linkedLevel(t, facadeReceiver(0, nil), sources, facadeScene{})

	house := facadeBuilding("house", -5, 5)
	house.Footprint = slices.Insert(house.Footprint, 1, geo.Point2D{X: split, Y: ownFacadeY})

	// The same facade as two parts of a MultiPolygon, whose IDs are not the
	// feature the link names.
	west, east := facadeBuilding("house#0", -5, split), facadeBuilding("house#1", split, 5)
	west.BuildingRef, east.BuildingRef = "house", "house"

	parts := facadeScene{buildings: []Building{west, east}}

	unlinked := linkedLevel(t, facadeReceiver(0, nil), sources, parts)
	assertPinned(t, "two parts, unlinked, over free field", unlinked-free, 2.750)

	var linkedParts float64

	for _, link := range []*geo.FacadeKey{streetFacade("house", -5, split), streetFacade("house", split, 5)} {
		got := linkedLevel(t, facadeReceiver(0, link), sources, facadeScene{buildings: []Building{house}})
		assertSameLevel(t, "one footprint, against free field", got, free)

		// The parts abut. A path off the back wall and then the party wall
		// between them ends on the side of that wall that is outside one part
		// and inside the other; its last leg runs through the house.
		linkedParts = linkedLevel(t, facadeReceiver(0, link), sources, parts)
		assertPinned(t, "two parts, linked, over free field", linkedParts-free, 0)
	}

	// Two buildings of their own, linked to the western one: the eastern half
	// of the facade is a neighbour's and still reflects.
	west.BuildingRef, east.BuildingRef = "", ""

	got := linkedLevel(t, facadeReceiver(0, streetFacade("house#0", -5, split)), sources, facadeScene{buildings: []Building{west, east}})
	if got < linkedParts+0.5 {
		t.Errorf("half the facade is a neighbour's, yet the level is only %+.3f dB over the house's own parts", got-linkedParts)
	}
}

// RLS-19 drops the paths whose LAST bounce is on the own facade: own →
// opposite counts, opposite → own does not.
func TestLinkedFacade_Canyon(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	house := facadeBuilding("house", -5, 5)
	opposite := facadeLine("opposite", -50, 50, -20)
	link := streetFacade("house", -5, 5)

	scene := facadeScene{reflectors: []Reflector{opposite}, buildings: []Building{house}}
	oppositeOnly := linkedLevel(t, facadeReceiver(0, nil), sources, facadeScene{reflectors: []Reflector{opposite}})
	unlinked := linkedLevel(t, facadeReceiver(0, nil), sources, scene)
	linked := linkedLevel(t, facadeReceiver(0, link), sources, scene)

	assertPinned(t, "canyon, unlinked, over the opposite facade alone", unlinked-oppositeOnly, 2.758)
	assertPinned(t, "canyon, linked, over the opposite facade alone", linked-oppositeOnly, 0.014)

	// The paths themselves: what survives is what ends on the opposite facade.
	field := newReflectorField(buildingReflectors([]Reflector{opposite}, []Building{house}))
	receiver := facadeReceiver(0, link).Point
	own := field.ownFacade(link)
	oppositeClass, houseClass := field.classOf["opposite"], field.classOf["house"]

	var ownThenOpposite, oppositeThenOwn int

	for _, path := range field.appendPaths(nil, geo.Point2D{}, pointSourceHeightM, receiver, facadeReceiverZ, nil) {
		last := path.reflectorClasses[path.bounces-1]

		if dropped := field.leftOutAtFacade(&path, receiver, own); dropped != (last == houseClass) {
			t.Errorf("path over classes %v, %d bounces: dropped = %v", path.reflectorClasses, path.bounces, dropped)
		}

		switch {
		case path.bounces == 2 && last == oppositeClass:
			ownThenOpposite++
		case path.bounces == 2 && path.reflectorClasses[0] == oppositeClass:
			oppositeThenOwn++
		}
	}

	if ownThenOpposite == 0 || oppositeThenOwn == 0 {
		t.Errorf("%d own → opposite and %d opposite → own paths: the scene tests nothing", ownThenOpposite, oppositeThenOwn)
	}
}

// The neighbour's facade is coplanar but not the receiver's own, so it still
// reflects (PLAN.md §1.9).
func TestLinkedFacade_CoplanarNeighbour(t *testing.T) {
	t.Parallel()

	long := sampleSource()
	long.Centerline = []geo.Point2D{{X: -300, Y: 0}, {X: 300, Y: 0}}
	sources := []RoadSource{long}

	receiver := facadeReceiver(4.9, streetFacade("house", -5, 5))
	house := facadeBuilding("house", -5, 5)

	alone := linkedLevel(t, receiver, sources, facadeScene{buildings: []Building{house}})

	asLine := linkedLevel(t, receiver, sources, facadeScene{
		buildings: []Building{house}, reflectors: []Reflector{facadeLine("neighbour", 5, 15, ownFacadeY)},
	})
	assertPinned(t, "linked, neighbour facade line, 0.10 m from the party wall", asLine-alone, 0.264)

	asBuilding := linkedLevel(t, receiver, sources, facadeScene{
		buildings: []Building{house, facadeBuilding("neighbour", 5, 15)},
	})
	assertPinned(t, "linked, neighbour Building, 0.10 m from the party wall", asBuilding-alone, 0.264)

	row := linkedLevel(t, facadeReceiver(0, receiver.OwnFacade), sources, facadeScene{
		buildings: []Building{facadeBuilding("west", -15, -5), house, facadeBuilding("east", 5, 15)},
	})
	free := linkedLevel(t, facadeReceiver(0, nil), sources, facadeScene{})
	assertPinned(t, "linked, between two neighbour Buildings, over free field", row-free, 0)
}

// An L-shaped house whose wing reaches forward to the road, beside the facade
// the receiver stands at: the wing's wall is the same building's, but neither
// the receiver's facade nor seen from inside. It still reflects.
func TestLinkedFacade_OwnWingStillReflects(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	wingCorner := geo.Point2D{X: 5, Y: 5}
	house := Building{
		ID: "house",
		Footprint: []geo.Point2D{
			{X: -5, Y: ownFacadeY}, {X: 5, Y: ownFacadeY}, wingCorner, {X: 15, Y: 5}, {X: 15, Y: 30}, {X: -5, Y: 30},
		},
		HeightM: facadeBuildingTop,
	}
	clockwise := house
	clockwise.Footprint = slices.Clone(house.Footprint)
	slices.Reverse(clockwise.Footprint)

	link := streetFacade("house", -5, 5)
	shieldOnly := linkedLevel(t, facadeReceiver(3, nil), sources, facadeScene{barriers: barriersOf(house)})

	for name, building := range map[string]Building{"counterclockwise": house, "clockwise": clockwise} {
		scene := facadeScene{buildings: []Building{building}}
		unlinked := linkedLevel(t, facadeReceiver(3, nil), sources, scene)
		linked := linkedLevel(t, facadeReceiver(3, link), sources, scene)

		assertPinned(t, name+" L, unlinked, over its shield alone", unlinked-shieldOnly, 4.959)
		assertPinned(t, name+" L, linked, over its shield alone", linked-shieldOnly, 2.210)
	}

	field := newReflectorField([]Reflector{house.asReflector()})
	receiver := facadeReceiver(3, link).Point
	kept := 0

	for _, path := range field.appendPaths(nil, geo.Point2D{X: -10}, pointSourceHeightM, receiver, facadeReceiverZ, nil) {
		if field.leftOutAtFacade(&path, receiver, field.ownFacade(link)) {
			continue
		}

		kept++

		if wall := field.walls[path.walls[path.bounces-1]]; wall.a != (geo.Point2D{X: 5, Y: ownFacadeY}) || wall.b != wingCorner {
			t.Errorf("kept a path whose last wall is %v–%v, not the wing's", wall.a, wall.b)
		}
	}

	if kept == 0 {
		t.Error("no path off the wing survived")
	}
}

// A link drops nothing it cannot tie to a building's wall.
func TestLinkedFacade_ForeignWallsAreLeftIn(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	house := facadeBuilding("house", -5, 5)
	link := streetFacade("house", -5, 5)

	for name, test := range map[string]struct {
		link  *geo.FacadeKey
		scene facadeScene
	}{
		"unknown building": {streetFacade("elsewhere", -5, 5), facadeScene{buildings: []Building{house}}},
		"empty reference":  {streetFacade("", -5, 5), facadeScene{buildings: []Building{house}}},
		"no walls at all":  {link, facadeScene{}},
		"explicit reflector under the building's ID": {
			link, facadeScene{reflectors: []Reflector{facadeLine("house", -5, 5, ownFacadeY)}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			linked := linkedLevel(t, facadeReceiver(0, test.link), sources, test.scene)
			unlinked := linkedLevel(t, facadeReceiver(0, nil), sources, test.scene)

			if linked != unlinked {
				t.Errorf("linked %.9f dB, unlinked %.9f dB", linked, unlinked)
			}
		})
	}
}

// A Parkplatz reflects through the same code as a road.
func TestLinkedFacade_ParkingSource(t *testing.T) {
	t.Parallel()

	cfg := DefaultPropagationConfig()
	cfg.ParkingSources = []ParkingSource{{
		ID: "lot", AreaM2: 400, NumSpaces: 40, LotType: ParkingLotPkw,
		MovementsPerSpaceDay: MovementRate(1), MovementsPerSpaceNight: MovementRate(0.1),
	}}

	level := func(link *geo.FacadeKey, buildings ...Building) float64 {
		lotCfg := cfg
		lotCfg.Buildings = buildings

		outputs, err := ComputeReceiverOutputs([]geo.PointReceiver{facadeReceiver(0, link)}, nil, nil, lotCfg)
		if err != nil {
			t.Fatal(err)
		}

		return outputs[0].Indicators.LrDay
	}

	house := facadeBuilding("house", -5, 5)
	free := level(nil)

	assertSameLevel(t, "linked receiver at a lot, against free field", level(streetFacade("house", -5, 5), house), free)

	if unlinked := level(nil, house); unlinked < free+2 {
		t.Errorf("unlinked %+.3f dB over free field; the link has nothing to remove", unlinked-free)
	}
}

// linkedAndUnlinked is a run of receiver pairs, each pair one point with and
// without a link, along the facades of probeScene's buildings. Which of the
// two comes first alternates.
func linkedAndUnlinked() []geo.PointReceiver {
	var receivers []geo.PointReceiver

	for i := range 8 {
		x := 20 + float64(i)*45
		plain := geo.PointReceiver{ID: fmt.Sprintf("plain-%d", i), Point: geo.Point2D{X: x + 6, Y: 24.95}, HeightM: 4}
		linked := plain
		linked.ID = fmt.Sprintf("linked-%d", i)
		linked.OwnFacade = &geo.FacadeKey{
			BuildingRef: fmt.Sprintf("b-%d", i),
			From:        geo.Point2D{X: x, Y: 25},
			To:          geo.Point2D{X: x + 15, Y: 25},
		}

		if i%2 == 0 {
			receivers = append(receivers, linked, plain)
		} else {
			receivers = append(receivers, plain, linked)
		}
	}

	return receivers
}

// Two receivers at one point share the receiver-side reflection table and
// nothing else: neither the link nor its absence may reach the other, in
// either order, however the list is cut up.
func TestLinkedFacade_IsThePerReceiverInput(t *testing.T) {
	t.Parallel()

	sources, barriers, cfg := probeScene(SegmentLengthFixed)
	receivers := linkedAndUnlinked()

	// A link on the shared config is not a receiver's link.
	shared := cfg
	shared.OwnFacade = receivers[0].OwnFacade

	scene, err := PrepareScene(sources, barriers, cfg)
	if err != nil {
		t.Fatal(err)
	}

	want := make([]ReceiverOutput, 0, len(receivers))

	for _, receiver := range receivers {
		alone, err := ComputeReceiverOutputs([]geo.PointReceiver{receiver}, sources, barriers, cfg)
		if err != nil {
			t.Fatal(err)
		}

		want = append(want, alone...)
	}

	for i := 0; i < len(want); i += 2 {
		if math.Abs(want[i].Indicators.LrDay-want[i+1].Indicators.LrDay) < 0.5 {
			t.Errorf("%s and %s: %.3f and %.3f dB, the link makes no difference",
				want[i].Receiver.ID, want[i+1].Receiver.ID, want[i].Indicators.LrDay, want[i+1].Indicators.LrDay)
		}
	}

	check := func(what string, got []ReceiverOutput, err error) {
		t.Helper()

		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the levels differ from each receiver's own", what)
		}
	}

	got, err := scene.ComputeReceivers(receivers, cfg)
	check("one walk", got, err)

	got, err = scene.ComputeReceivers(receivers, shared)
	check("one walk, a link on the shared config", got, err)

	for _, workers := range []int{1, 2, 3, 8} {
		got, err = ComputeReceiverOutputsParallel(t.Context(), receivers, sources, barriers, cfg, workers)
		check(fmt.Sprintf("%d workers", workers), got, err)
	}

	walker := scene.NewWalker()
	got = nil

	for part := range slices.Chunk(receivers, 3) {
		outputs, err := walker.ComputeReceivers(part, cfg)
		if err != nil {
			t.Fatal(err)
		}

		got = append(got, outputs...)
	}

	check("chunks on one walker", got, nil)
}

// The run-time estimate prices the paths the run walks.
func TestLinkedFacade_ProbeWalksTheRunsPaths(t *testing.T) {
	t.Parallel()

	sources, barriers, cfg := probeScene(SegmentLengthFixed)
	receivers := linkedAndUnlinked()

	scene, err := PrepareScene(sources, barriers, cfg)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newEstimateKernel(scene, receivers, cfg)
	walker := kernel.newWalker()

	for i, receiver := range receivers {
		want, err := scene.receiverLevels(receiver.Point, cfg.forReceiver(receiver))
		if err != nil {
			t.Fatal(err)
		}

		walker.Begin(i)
		walker.sums = periodSums{}

		for unit := range kernel.Units(i) {
			walker.addUnit(i, unit)
		}

		got := PeriodLevels{LrDay: walker.sums.day.Level(), LrNight: walker.sums.night.Level()}
		if got != want {
			t.Errorf("receiver %s: the probe sums to %+v, the walk computes %+v", receiver.ID, got, want)
		}
	}
}

// The link is a receiver's and never part of a request's config.
func TestOwnFacadeStaysOutOfTheConfigJSON(t *testing.T) {
	t.Parallel()

	field, ok := reflect.TypeFor[PropagationConfig]().FieldByName("OwnFacade")
	if !ok || field.Tag.Get("json") != "-" {
		t.Errorf("PropagationConfig.OwnFacade: found %v, json tag %q, want \"-\"", ok, field.Tag.Get("json"))
	}
}

// A receiver on a facade rounds to a nanometre in front of it or behind it, and
// a saved model may put it a centimetre behind. None of that takes away what
// the house across the street reflects to it, or the street itself: a
// centimetre behind it is computed on it (onOwnFacade), to the bit.
func TestLinkedFacade_RoundingKeepsTheReflectionAcross(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	house := facadeBuilding("house", -5, 5)
	across := Building{ID: "across", HeightM: facadeBuildingTop, Footprint: []geo.Point2D{
		{X: -40, Y: -16}, {X: 40, Y: -16}, {X: 40, Y: -6}, {X: -40, Y: -6},
	}}

	level := func(behindM float64, buildings ...Building) float64 {
		receiver := facadeReceiver(1, streetFacade("house", -5, 5))
		receiver.Point.Y = ownFacadeY + behindM

		return linkedLevel(t, receiver, sources, facadeScene{buildings: buildings})
	}

	free, want := level(0, house), level(-1e-9, house, across)
	if want < free+0.5 {
		t.Fatalf("the house across adds %+.3f dB: the scene tests nothing", want-free)
	}

	on := level(0, house, across)

	for _, behindM := range []float64{0, 1e-9} {
		if got := level(behindM, house, across); !(math.Abs(got-want) <= 1e-6) {
			t.Errorf("%g m behind the facade: %.6f dB, want %.6f dB", behindM, got, want)
		}
	}

	if got := level(behindFacadeM, house, across); got != on {
		t.Errorf("%g m behind the facade: %.9f dB, on it %.9f dB: want the point on it", behindFacadeM, got, on)
	}
}

// behindFacadeM is how far behind its facade a linked point may lie in a
// model saved with seven decimals of a degree.
const behindFacadeM = 0.01

// behindReceiver is a receiver behindFacadeM behind the facade on
// y = ownFacadeY.
func behindReceiver(x float64, link *geo.FacadeKey) geo.PointReceiver {
	receiver := facadeReceiver(x, link)
	receiver.Point.Y = ownFacadeY + behindFacadeM

	return receiver
}

// onFacadeReceiver is a receiver on the facade on y = ownFacadeY, where
// onOwnFacade puts behindReceiver(x, link) for a facade from x = -5 or from a
// vertex at a whole metre: the same bits.
func onFacadeReceiver(x float64, link *geo.FacadeKey) geo.PointReceiver {
	receiver := facadeReceiver(x, link)
	receiver.Point.Y = ownFacadeY

	return receiver
}

// A linked point a centimetre behind its facade is computed on it
// (onOwnFacade), to the bit, and a lone house reads free field there, at a road
// and at a Parkplatz.
func TestLinkedFacade_BehindTheFacadeIsFreeField(t *testing.T) {
	t.Parallel()

	house := facadeBuilding("house", -5, 5)
	link := streetFacade("house", -5, 5)

	t.Run("road", func(t *testing.T) {
		t.Parallel()

		sources := []RoadSource{sampleSource()}

		for _, x := range []float64{-4, 0, 3} {
			scene := facadeScene{buildings: []Building{house}}
			free := linkedLevel(t, onFacadeReceiver(x, nil), sources, facadeScene{})
			on := linkedLevel(t, onFacadeReceiver(x, link), sources, scene)
			linked := linkedLevel(t, behindReceiver(x, link), sources, scene)

			assertBehindIsOn(t, fmt.Sprintf("x = %g", x), linked, on)
			assertSameLevel(t, fmt.Sprintf("x = %g, against free field", x), on, free)
		}
	})

	// The link names the feature, not its parts.
	t.Run("a part of a MultiPolygon", func(t *testing.T) {
		t.Parallel()

		west, east := facadeBuilding("house#0", -5, -2), facadeBuilding("house#1", -2, 5)
		west.BuildingRef, east.BuildingRef = "house", "house"

		sources := []RoadSource{sampleSource()}
		scene := facadeScene{buildings: []Building{west, east}}
		free := linkedLevel(t, onFacadeReceiver(1, nil), sources, facadeScene{})
		on := linkedLevel(t, onFacadeReceiver(1, link), sources, scene)

		assertBehindIsOn(t, "x = 1", linkedLevel(t, behindReceiver(1, link), sources, scene), on)
		assertSameLevel(t, "against free field", on, free)
	})

	t.Run("projected coordinates", func(t *testing.T) {
		t.Parallel()

		sin, cos := math.Sincos(0.6)
		place := func(p geo.Point2D) geo.Point2D {
			return geo.Point2D{X: 550_000 + cos*p.X - sin*p.Y, Y: 5_800_000 + sin*p.X + cos*p.Y}
		}

		road := sampleSource()
		for i, p := range road.Centerline {
			road.Centerline[i] = place(p)
		}

		placed := facadeBuilding("house", -5, 5)
		for i, p := range placed.Footprint {
			placed.Footprint[i] = place(p)
		}

		receiver := behindReceiver(1, streetFacade("house", -5, 5))
		receiver.Point = place(receiver.Point)
		receiver.OwnFacade.From, receiver.OwnFacade.To = place(receiver.OwnFacade.From), place(receiver.OwnFacade.To)

		// Where onOwnFacade puts it: as far along the placed facade, 0 m out.
		onFacade := receiver
		along, _ := foot(receiver.Point, placed.Footprint[0], placed.Footprint[1])
		onFacade.Point = geo.FacadePoint(placed.Footprint[0], placed.Footprint[1], along, 0)

		sources := []RoadSource{road}
		scene := facadeScene{buildings: []Building{placed}}
		on := linkedLevel(t, onFacade, sources, scene)

		assertBehindIsOn(t, "x = 1", linkedLevel(t, receiver, sources, scene), on)
		assertSameLevel(t, "against free field", on, linkedLevel(t, onFacade, sources, facadeScene{}))
	})

	t.Run("parking lot", func(t *testing.T) {
		t.Parallel()

		level := func(receiver geo.PointReceiver, buildings ...Building) float64 {
			cfg := DefaultPropagationConfig()
			cfg.Buildings = buildings
			cfg.ParkingSources = []ParkingSource{{
				ID: "lot", AreaM2: 400, NumSpaces: 40, LotType: ParkingLotPkw,
				MovementsPerSpaceDay: MovementRate(1), MovementsPerSpaceNight: MovementRate(0.1),
			}}

			outputs, err := ComputeReceiverOutputs([]geo.PointReceiver{receiver}, nil, nil, cfg)
			if err != nil {
				t.Fatal(err)
			}

			return outputs[0].Indicators.LrDay
		}

		on := level(onFacadeReceiver(1, link), house)

		assertBehindIsOn(t, "x = 1", level(behindReceiver(1, link), house), on)
		assertSameLevel(t, "against free field", on, level(onFacadeReceiver(1, link)))
	})

	// The facade of a courtyard is a wall of a hole, whose ring is a barrier of
	// its own. Its key runs as a canonical one does, out of the house on its
	// right and so into the yard: onOwnFacade takes only a wall facing the
	// key's way.
	t.Run("courtyard", func(t *testing.T) {
		t.Parallel()

		yardLink := &geo.FacadeKey{BuildingRef: "block", From: geo.Point2D{X: -15, Y: 65}, To: geo.Point2D{X: 15, Y: 65}}
		sources := shortRoad(-10, 10, 50)
		scene := facadeScene{buildings: []Building{yardBlock()}}

		on := linkedLevel(t, yardReceiver(1, 65, yardLink), sources, scene)

		behind := linkedLevel(t, yardReceiver(1, 65+behindFacadeM, yardLink), sources, scene)
		assertBehindIsOn(t, "behind the yard facade", behind, on)
	})
}

// assertBehindIsOn holds a linked receiver behind its facade to the same
// receiver on it, to the bit.
func assertBehindIsOn(t *testing.T, what string, behind, on float64) {
	t.Helper()

	if behind != on {
		t.Errorf("%s: behind the facade %.9f dB, on it %.9f dB (%+.9f dB): want the point on it", what, behind, on, behind-on)
	}
}

// Only the own facade lets the sound through to a point behind it, which is
// computed on it. The other walls of the house shield, and so does everything
// else, as they do for a point on the facade.
func TestLinkedFacade_BehindTheFacadeTheRestStillShields(t *testing.T) {
	t.Parallel()

	house := facadeBuilding("house", -5, 5)
	lShaped := Building{
		ID: "house",
		Footprint: []geo.Point2D{
			{X: -5, Y: ownFacadeY}, {X: 5, Y: ownFacadeY}, {X: 5, Y: 5}, {X: 15, Y: 5}, {X: 15, Y: 30}, {X: -5, Y: 30},
		},
		HeightM: facadeBuildingTop,
	}

	for name, test := range map[string]struct {
		sources []RoadSource
		scene   facadeScene
	}{
		"the back wall, from a road behind the house": {
			shortRoad(-50, 50, 60), facadeScene{buildings: []Building{house}},
		},
		"the own wing, from a road beyond it": {
			shortRoad(30, 50, 10), facadeScene{buildings: []Building{lShaped}},
		},
		"a screen under the building's ID": {
			[]RoadSource{sampleSource()},
			facadeScene{
				buildings: []Building{house},
				barriers:  []Barrier{{ID: "house", Geometry: []geo.Point2D{{X: -60, Y: 10}, {X: 60, Y: 10}}, HeightM: 6}},
			},
		},
		"another house in the street": {
			[]RoadSource{sampleSource()},
			facadeScene{buildings: []Building{house, {ID: "front", Footprint: rectRing(-60, 6, 60, 12), HeightM: facadeBuildingTop}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Not on a whole metre: from x = 1 a path off both houses bounces
			// exactly on a corner, and a centimetre decides whether it exists.
			const x = 1.3

			// Where onOwnFacade puts the point behind: x + 5 along the
			// facade from x = -5, which rounds 1.3 a bit below itself.
			onFacade := facadeReceiver(x, streetFacade("house", -5, 5))
			onFacade.Point = geo.FacadePoint(onFacade.OwnFacade.From, onFacade.OwnFacade.To, x+5, 0)

			on := linkedLevel(t, onFacade, test.sources, test.scene)
			behind := linkedLevel(t, behindReceiver(x, onFacade.OwnFacade), test.sources, test.scene)
			free := linkedLevel(t, onFacade, test.sources, facadeScene{})

			assertBehindIsOn(t, name, behind, on)

			if behind > free-3 {
				t.Errorf("%.3f dB of shielding: the scene tests nothing", free-behind)
			}
		})
	}
}

// The own facade is open on the leg that ends at the receiver and on no other:
// an earlier leg that enters the house by it runs through the house.
func TestLinkedFacade_EarlierLegsMeetTheOwnFacade(t *testing.T) {
	t.Parallel()

	barriers := barriersOf(facadeBuilding("house", -5, 5))
	link := streetFacade("house", -5, 5)

	// In by the street facade, out by the back wall, and round to the receiver.
	earlier := []geo.Point2D{{X: 0, Y: 0}, {X: 0, Y: 50}, {X: 20, Y: 35}}
	want := legShielding(earlier, pointSourceHeightM, facadeReceiverZ, barriers, nil, nil)

	if !want.Shielded {
		t.Fatal("the house does not stand in the first leg: the scene tests nothing")
	}

	if got := legShielding(earlier, pointSourceHeightM, facadeReceiverZ, barriers, link, nil); got != want {
		t.Errorf("first leg through the house: %+v with the link, %+v without", got, want)
	}

	// Off a wall across the street to a point behind the facade.
	last := []geo.Point2D{{X: 0, Y: 0}, {X: 0.5, Y: -6}, {X: 1, Y: ownFacadeY + behindFacadeM}}
	if got := legShielding(last, pointSourceHeightM, facadeReceiverZ, barriers, link, nil); got.Shielded {
		t.Errorf("last leg onto the facade: shielded by %.3f dB", got.InsertionLoss)
	}
}

// Without a link to it, the house shields a point behind its facade, as it
// always has: nothing guesses a facade from where a point lies.
func TestLinkedFacade_BehindTheFacadeUnlinkedStaysShielded(t *testing.T) {
	t.Parallel()

	sources := []RoadSource{sampleSource()}
	scene := facadeScene{buildings: []Building{facadeBuilding("house", -5, 5)}}

	free := linkedLevel(t, behindReceiver(0, nil), sources, facadeScene{})
	unlinked := linkedLevel(t, behindReceiver(0, nil), sources, scene)

	if unlinked > free-10 {
		t.Errorf("unlinked %+.3f dB over free field, want it shielded", unlinked-free)
	}

	for name, link := range map[string]*geo.FacadeKey{
		"another building": streetFacade("elsewhere", -5, 5),
		"no building":      streetFacade("", -5, 5),
	} {
		if got := linkedLevel(t, behindReceiver(0, link), sources, scene); got != unlinked {
			t.Errorf("linked to %s: %.9f dB, want the unlinked %.9f dB", name, got, unlinked)
		}
	}

	// A screen in the facade's plane that only shares the building's ID is not
	// the building's facade.
	screen := facadeScene{barriers: []Barrier{{
		ID: "house", Geometry: []geo.Point2D{{X: -60, Y: ownFacadeY}, {X: 60, Y: ownFacadeY}}, HeightM: facadeBuildingTop,
	}}}

	want := linkedLevel(t, behindReceiver(0, nil), sources, screen)
	if want > free-10 {
		t.Errorf("behind the screen %+.3f dB over free field, want it shielded", want-free)
	}

	for _, ref := range []string{"house", ""} {
		if got := linkedLevel(t, behindReceiver(0, streetFacade(ref, -5, 5)), sources, screen); got != want {
			t.Errorf("behind a screen, linked to %q: %.9f dB, want the unlinked %.9f dB", ref, got, want)
		}
	}
}
