package road

import (
	"fmt"
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A receiver linked to its facade but standing a little way behind it, as
// coordinates rounded to centimetres or a hand-placed point leave it, is
// computed on its facade (reflectorField.onOwnFacade, the owner's rule of
// 2026-12-19 and 2026-12-21, as Schall 03 applies it).
//
// Schall 03's grazing scene, a road that runs on beyond the facade's end 5 mm
// in front of its plane, run through RLS-19: a ray from it to a point behind
// the facade meets the plane only beyond the facade's end, and enters the
// house through its flank, or through the neighbour and the party wall. Before
// the move, measured on 2026-12-21 on arm64, LrDay, receiver 3 m up, houses
// 10 m high, the point behind read as an unlinked one there does, to the bit:
//
//	lone house, 12 m facade, 23°, rounded to cm      behind − on the wall
//	  u = 1, 4, 6.5, 9, 11.5 m (0.7 to 1.4 cm behind) −20.29, −21.41, −22.57, −24.00, −25.68 dB
//	row houses, receiver at A, road beyond B          −21.98 dB (u = 5 m), −24.79 dB (u = 9.99 m)
//
// With the road further out the loss was smaller: at u = 11.5 m, 0.5 m out
// −2.95 dB, 2 m out −0.25 dB, 5 m out −0.001 dB.

const (
	grazingReceiverHeightM = 3.0

	// grazingRoadOffsetM is how far in front of the facade's plane the road
	// runs, as Schall 03's track does.
	grazingRoadOffsetM = 0.005

	// grazingShieldedDB is how much less than on the wall a point the house
	// shields hears, at least: 20.3 to 25.7 dB were measured.
	grazingShieldedDB = 15.0
)

// grazingFrame places a point u metres along a facade from origin and d metres
// out of it, along the right-hand normal, as geo.FacadePoint does.
type grazingFrame struct {
	origin geo.Point2D
	tx, ty float64
}

func newGrazingFrame(origin geo.Point2D, deg float64) grazingFrame {
	sin, cos := math.Sincos(deg * math.Pi / 180)

	return grazingFrame{origin: origin, tx: cos, ty: sin}
}

func (f grazingFrame) at(u, d float64) geo.Point2D {
	return geo.Point2D{X: f.origin.X + u*f.tx + d*f.ty, Y: f.origin.Y + u*f.ty - d*f.tx}
}

// block is a 10 m deep, 10 m high building whose street facade runs along the
// frame from u0 to u1, with the house on its left.
func (f grazingFrame) block(id string, u0, u1 float64) Building {
	return Building{
		ID:        id,
		HeightM:   facadeBuildingTop,
		Footprint: []geo.Point2D{f.at(u0, 0), f.at(u1, 0), f.at(u1, -10), f.at(u0, -10)},
	}
}

// road runs along the frame from u0 to u1, grazingRoadOffsetM out.
func (f grazingFrame) road(u0, u1 float64) []RoadSource {
	source := sampleSource()
	source.Centerline = []geo.Point2D{f.at(u0, grazingRoadOffsetM), f.at(u1, grazingRoadOffsetM)}

	return []RoadSource{source}
}

// foot is where p's perpendicular meets the facade from a to b, u along it,
// and how far out p stands, each product rounded on its own as the move
// rounds them.
func foot(p, a, b geo.Point2D) (u, out float64) {
	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	tx, ty := (b.X-a.X)/length, (b.Y-a.Y)/length

	return float64((p.X-a.X)*tx) + float64((p.Y-a.Y)*ty), float64((p.X-a.X)*ty) - float64((p.Y-a.Y)*tx)
}

func grazingLevel(t *testing.T, p geo.Point2D, link *geo.FacadeKey, sources []RoadSource, buildings ...Building) float64 {
	t.Helper()

	receiver := geo.PointReceiver{ID: "r", Point: p, HeightM: grazingReceiverHeightM, OwnFacade: link}
	level := linkedLevel(t, receiver, sources, facadeScene{buildings: buildings})

	if math.IsNaN(level) || math.IsInf(level, 0) {
		t.Fatalf("LrDay at %v is %v, want a finite level", p, level)
	}

	return level
}

// assertOnItsFacade holds a receiver behind its facade to the point on it, to
// the bit, and an unlinked one there to the house's shielding.
func assertOnItsFacade(
	t *testing.T, what string, behind, onWall geo.Point2D, link *geo.FacadeKey,
	sources []RoadSource, buildings ...Building,
) {
	t.Helper()

	linked := grazingLevel(t, behind, link, sources, buildings...)
	on := grazingLevel(t, onWall, link, sources, buildings...)
	unlinked := grazingLevel(t, behind, nil, sources, buildings...)
	free := grazingLevel(t, onWall, nil, sources)

	t.Logf("%s: on the wall %.9f dB, free field %.9f dB; behind linked %.9f dB, unlinked %.9f dB (%+.3f)",
		what, on, free, linked, unlinked, unlinked-on)

	if linked != on {
		t.Errorf("%s: behind its facade %.9f dB, on it %.9f dB (%+.6f dB): want the point on it", what, linked, on, linked-on)
	}

	assertSameLevel(t, what+": on the wall, against free field", on, free)

	if !(unlinked < on-grazingShieldedDB) {
		t.Errorf("%s: unlinked behind %.6f dB, on the wall %.6f dB: want the house to shield it", what, unlinked, on)
	}
}

// A lone house, its facade turned off the axes, the receiver at coordinates
// rounded to centimetres a centimetre behind it. Further behind than the
// facade's plane reaches it is computed where it stands, and the house
// shields it.
func TestLinkedFacade_GrazingBehindItsFacadeIsOnIt(t *testing.T) {
	t.Parallel()

	const lengthM = 12.0

	f := newGrazingFrame(geo.Point2D{X: 1000, Y: 2000}, 23)
	a, b := f.at(0, 0), f.at(lengthM, 0)
	link := &geo.FacadeKey{BuildingRef: "house", From: a, To: b}
	house := f.block("house", 0, lengthM)
	sources := f.road(lengthM+20, lengthM+300)

	for _, u := range []float64{1, 4, 6.5, 9, 11.5} {
		p := f.at(u, -0.01)
		behind := geo.Point2D{X: math.Round(p.X*100) / 100, Y: math.Round(p.Y*100) / 100}

		along, out := foot(behind, a, b)
		if !(out < -1e-3 && out > -0.03) {
			t.Fatalf("u = %g m: %v is %.4f m out, want a centimetre or so behind", u, behind, out)
		}

		on := geo.FacadePoint(a, b, along, 0)
		assertOnItsFacade(t, fmt.Sprintf("u = %g m, %.4f m behind", u, -out), behind, on, link, sources, house)

		if deep := grazingLevel(t, f.at(u, -0.06), link, sources, house); !(deep < grazingLevel(t, on, link, sources, house)-10) {
			t.Errorf("u = %g m: 6 cm behind %.6f dB: the house shields nothing behind its facade's plane", u, deep)
		}
	}
}

// Row houses A and B, the receiver at A's facade, the road beyond B's end: the
// ray to a point behind A's facade crosses B and the party wall. A point
// behind the facade and past its end, in B, is not moved (owner, 2026-12-19):
// facade mode places no point on a corner, and at a party wall that corner is
// where the neighbour's facade starts. Near the origin and at UTM magnitude,
// on the axes and turned.
func TestLinkedFacade_GrazingAtAPartyWall(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		origin geo.Point2D
		deg    float64
	}{
		{geo.Point2D{X: 1000, Y: 2000}, 0},
		{geo.Point2D{X: 512345, Y: 5801234}, 23},
		{geo.Point2D{X: 512345, Y: 5801234}, 74.9},
	} {
		f := newGrazingFrame(c.origin, c.deg)
		a, end := f.at(0, 0), f.at(10, 0)
		link := &geo.FacadeKey{BuildingRef: "a", From: a, To: end}
		row := []Building{f.block("a", 0, 10), f.block("b", 10, 20)}
		sources := f.road(40, 320)
		what := fmt.Sprintf("%v, %g°", c.origin, c.deg)

		for _, u := range []float64{5, 9.99} {
			behind := f.at(u, -0.01)
			along, _ := foot(behind, a, end)

			assertOnItsFacade(t, fmt.Sprintf("%s, u = %g m", what, u),
				behind, geo.FacadePoint(a, end, along, 0), link, sources, row...)
		}

		on := grazingLevel(t, geo.FacadePoint(a, end, 9.99, 0), link, sources, row...)
		if past := grazingLevel(t, f.at(10.02, -0.01), link, sources, row...); !(past < on-grazingShieldedDB) {
			t.Errorf("%s: behind and past the end %.6f dB, 1 cm inside it on the facade %.6f dB: want it computed in B",
				what, past, on)
		}
	}
}

// The run-time estimate walks the point the run computes.
func TestLinkedFacade_GrazingProbeWalksTheMovedPoint(t *testing.T) {
	t.Parallel()

	f := newGrazingFrame(geo.Point2D{X: 1000, Y: 2000}, 23)
	a, b := f.at(0, 0), f.at(12, 0)
	link := &geo.FacadeKey{BuildingRef: "house", From: a, To: b}
	sources := f.road(32, 312)

	cfg := DefaultPropagationConfig()
	cfg.Buildings = []Building{f.block("house", 0, 12)}

	receivers := []geo.PointReceiver{
		{ID: "behind", Point: f.at(6.5, -0.01), HeightM: grazingReceiverHeightM, OwnFacade: link},
		{ID: "unlinked", Point: f.at(6.5, -0.01), HeightM: grazingReceiverHeightM},
	}

	outputs, err := ComputeReceiverOutputs(receivers, sources, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}

	scene, err := PrepareScene(sources, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newEstimateKernel(scene, receivers, cfg)
	walker := kernel.newWalker()

	for i, receiver := range receivers {
		walker.Begin(i)
		walker.sums = periodSums{}

		for unit := range kernel.Units(i) {
			walker.addUnit(i, unit)
		}

		got := PeriodLevels{LrDay: walker.sums.day.Level(), LrNight: walker.sums.night.Level()}
		want := PeriodLevels{LrDay: outputs[i].Indicators.LrDay, LrNight: outputs[i].Indicators.LrNight}

		if got != want {
			t.Errorf("receiver %s: the probe sums to %+v, the run computes %+v", receiver.ID, got, want)
		}

		// The run reports the point as it was given.
		if outputs[i].Receiver.Point != receiver.Point {
			t.Errorf("receiver %s: reported at %v, given at %v", receiver.ID, outputs[i].Receiver.Point, receiver.Point)
		}
	}
}

// Which points onOwnFacade moves, and where to.
func TestLinkedFacade_OnOwnFacadeMovesOnlyAReceiverBehindIt(t *testing.T) {
	t.Parallel()

	const lengthM = 12.0

	f := newGrazingFrame(geo.Point2D{X: 512345, Y: 5801234}, 23)
	a, b := f.at(0, 0), f.at(lengthM, 0)
	link := &geo.FacadeKey{BuildingRef: "house", From: a, To: b}

	house := f.block("house", 0, lengthM)
	field := newReflectorField(buildingReflectors(nil, []Building{house}))

	// The same house in two parts of one feature, split at a collinear vertex
	// of the facade.
	west, east := f.block("house#0", 0, 5), f.block("house#1", 5, lengthM)
	west.BuildingRef, east.BuildingRef = "house", "house"
	split := newReflectorField(buildingReflectors(nil, []Building{west, east}))

	moved := func(u float64) geo.Point2D { return geo.FacadePoint(a, b, u, 0) }

	for _, c := range []struct {
		name  string
		field reflectorField
		p     geo.Point2D
		key   *geo.FacadeKey
		stays bool
		// exact is a move onto the one wall from a to b, at the point
		// geo.FacadePoint puts it, to the bit.
		exact bool
	}{
		{"1 cm behind", field, f.at(6.5, -0.01), link, false, true},
		{"5 cm behind", field, f.at(6.5, -0.0499), link, false, true},
		{"1 cm behind, 1 cm inside an end", field, f.at(lengthM-0.01, -0.01), link, false, true},
		{"split at a collinear vertex", split, f.at(9, -0.01), link, false, false},
		{"on the facade", field, f.at(6.5, 0), link, true, false},
		{"a rounding error behind", field, f.at(6.5, -1e-9), link, true, false},
		{"in front", field, f.at(6.5, 0.05), link, true, false},
		{"6 cm behind", field, f.at(6.5, -0.06), link, true, false},
		{"behind and past the end", field, f.at(lengthM+0.02, -0.01), link, true, false},
		{"behind, its foot on the end", field, f.at(lengthM-1e-7, -0.01), link, true, false},
		{"unlinked", field, f.at(6.5, -0.01), nil, true, false},
		{
			"linked to a building not in the scene", field, f.at(6.5, -0.01),
			&geo.FacadeKey{BuildingRef: "elsewhere", From: a, To: b}, true, false,
		},
		{"linked to no building", field, f.at(6.5, -0.01), &geo.FacadeKey{From: a, To: b}, true, false},
		{
			"a key that names half the wall", field, f.at(3, -0.01),
			&geo.FacadeKey{BuildingRef: "house", From: a, To: f.at(6, 0)}, true, false,
		},
		{
			"a key the wrong way round", field, f.at(6.5, -0.01),
			&geo.FacadeKey{BuildingRef: "house", From: b, To: a}, true, false,
		},
	} {
		got := c.field.onOwnFacade(c.p, c.key)

		if c.stays {
			if got != c.p {
				t.Errorf("%s: %v moved to %v, want it where it stands", c.name, c.p, got)
			}

			continue
		}

		u, out := foot(c.p, a, b)
		gotU, gotOut := foot(got, a, b)

		if c.exact && got != moved(u) {
			t.Errorf("%s: %v moved to %v, want %v", c.name, c.p, got, moved(u))
		}

		if !(math.Abs(gotOut) <= 1e-9 && math.Abs(gotU-u) <= 1e-9) {
			t.Errorf("%s: %v (u %.9f, %.4f m out) moved to u %.9f, %.12f m out: want it on the facade, as far along",
				c.name, c.p, u, out, gotU, gotOut)
		}
	}
}

// A facade key may stand off its footprint edge by up to a millimetre
// (validation's receiver.facade.moved). The receiver is moved onto the wall
// the scene holds, not onto the key's line: half a millimetre behind the wall
// is far beyond touching it, and the grazing path is shielded again.
func TestLinkedFacade_GrazingKeyOffItsWallMovesOntoTheWall(t *testing.T) {
	t.Parallel()

	const lengthM, keyOffM = 12.0, 0.0005

	f := newGrazingFrame(geo.Point2D{X: 1000, Y: 2000}, 23)
	a, b := f.at(0, 0), f.at(lengthM, 0)
	house := f.block("house", 0, lengthM)
	sources := f.road(lengthM+20, lengthM+300)

	for name, off := range map[string]float64{"in front of the wall": keyOffM, "behind the wall": -keyOffM} {
		link := &geo.FacadeKey{BuildingRef: "house", From: f.at(0, off), To: f.at(lengthM, off)}

		for _, u := range []float64{4, 9} {
			behind := f.at(u, -0.01)
			along, _ := foot(behind, a, b)

			assertOnItsFacade(t, fmt.Sprintf("key %s, u = %g m", name, u),
				behind, geo.FacadePoint(a, b, along, 0), link, sources, house)
		}
	}
}
