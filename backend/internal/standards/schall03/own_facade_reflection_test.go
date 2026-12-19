package schall03_test

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// Own-facade reflections at a facade receiver (PLAN.md Priority 1 §1.9).
//
// Anlage 2 Nr. 2.2.10 of the 16. BImSchV puts the Immissionsort at a building
// "auf der Fassade", 0.2 m above the window head, and excludes ALL reflections
// at the associated facade — not only the last one, as RLS-19 does. A receiver
// that names its facade (ReceiverInput.OwnFacade) is computed that way, and its
// own facade does not shield it either; NormativeScene.forReceiver has the
// rule and the TestOwnFacade_Schall03_Linked_* tests hold it. A receiver
// without a link — one placed by hand, or imported — says nothing about a
// facade, so every path that touches the facade it stands at is still counted,
// at every order up to the third, and the facade still shields it. The other
// tests are that case.
//
// The CLI emits a building's footprint as a shielding obstacle always, and its
// walls as reflectors only under schall03_reflecting_wall = true
// (appendSchall03Building). The walls-and-footprint cases below are that
// opt-in; the footprint-only cases are every other building.
//
// The unlinked tests measure what that does and PIN it. The tolerances are NOT a
// conformance tolerance and must never be read as one: they hold today's
// defective state so it cannot change unnoticed. Each is smaller than the
// smallest effect its case pins, so removing any one of them fails the test
// rather than passing inside the band.
//
// Measured without a link on 2026-12-13, LpAeq day, one ICE-1-Zug operation.
// Where something shields, the values moved that day, when the ways over and
// round an obstacle began to add up:
//
//	0.05 m in front, facade as walls + footprint      +2.524 dB over free field (opt-in)
//	0.05 m in front, facade as one wall               +2.518 dB
//	0.05 m in front, footprint only                   +0.000 dB (no opt-in: nothing reflects)
//	0 m (the Nr. 2.2.10 position), footprint only     −1.681 dB: the path touches the own facade at its end
//	0 m, facade as walls + footprint                  −1.674 dB on amd64, −0.204 dB on arm64
//	0 m, facade as one wall                           +0.000 dB on amd64, +1.047 dB on arm64
//	canyon: 5 of 6 paths touch the own facade, 3 end on it; removing it −2.591 dB
//	coplanar neighbour wall, 0.10 m from the party wall  +0.050 dB on amd64, +0.029 dB on arm64
//	coplanar neighbour building                       +0.051 dB on amd64, +0.030 dB on arm64
//
// The two architectures part where a reflection point falls exactly on a
// receiver or on a wall end, and Go's fused multiply-add on arm64 rounds the
// solved point differently from amd64. On the facade the last leg of the
// own-facade image has zero length, FresnelCheck refuses dOR <= 0, and whether
// dOR comes out 0 or ~1e-15 m decides whether the image is counted: amd64 drops
// almost all of it, arm64 keeps part. That is a defect of its own (§1.9); the
// on-facade wall values are pinned per architecture, CI checking both. A linked
// receiver has no such leg, because its own walls are never mirrored in: its
// values are the same on both, but for the coplanar neighbour wall 5 cm in
// front, whose end the reflection points still fall on.
//
// Measured with a link on 2026-12-13, over free field:
//
//	lone building, 0 m, ±1e-9 m and 0.05 m, with and without walls   0 dB
//	own building's wing towards the track: shields −0.93 dB, reflects +0.32 dB
//	source behind the building   −17.25 dB (−22.17 dB unlinked): the own facade's
//	                             diffraction edge is lost, which errs loud
//	coplanar neighbour wall, 0.10 m from the party wall   0 dB at 0 m; at 0.05 m
//	                             +0.052 dB on arm64, +0.089 dB without fused multiply-add
//	coplanar neighbour building  0 dB at 0 m; at 0.05 m what the wall alone gives,
//	                             +0.052 dB on arm64. It was +0.121 and +0.175 dB
//	                             until paths off the neighbour's back wall, seen
//	                             from inside, and through the own house were left
//	                             out (2026-12-12)

const (
	ownFacadeY      = 20.0
	facadeReceiverZ = 3.0
	facadeTopM      = 10.0

	// pinnedToleranceDB holds every case whose value is the same on amd64
	// and arm64; it is far below the smallest of their nonzero effects.
	pinnedToleranceDB = 0.005
	// coplanarToleranceDB spans the two architectures' coplanar-neighbour
	// results (see above) and is still below the +0.029 dB the neighbour
	// wall adds on arm64, so a neighbour that stops reflecting fails.
	coplanarToleranceDB = 0.015
	// linkedNeighbourWallToleranceDB does the same for the neighbour wall
	// at a linked receiver, +0.052 dB or +0.089 dB.
	linkedNeighbourWallToleranceDB = 0.025
)

func facadeTrack(t *testing.T, halfLengthM float64) schall03.TrackSegment {
	t.Helper()

	op, err := schall03.NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	return schall03.TrackSegment{
		ID:              "seg1",
		TrackCenterline: []geo.Point2D{{X: -halfLengthM, Y: 0}, {X: halfLengthM, Y: 0}},
		Fahrbahn:        schall03.FahrbahnartSchwellengleis,
		Surface:         schall03.SurfaceCondNone,
		StreckeMaxKPH:   250,
		Operations:      []schall03.TrainOperation{*op},
	}
}

// facadeHouse is a 10 m deep, 10 m high block whose street facade lies on
// y = ownFacadeY between x0 and x1, as reflecting walls and as a footprint,
// sharing one ObstacleID the way the CLI builds them. Wall 0 is the street
// facade, wall 2 the back wall.
func facadeHouse(id string, x0, x1 float64) ([]schall03.ReflectingWall, []schall03.BarrierSegment) {
	ring := []geo.Point2D{
		{X: x0, Y: ownFacadeY},
		{X: x1, Y: ownFacadeY},
		{X: x1, Y: ownFacadeY + 10},
		{X: x0, Y: ownFacadeY + 10},
		{X: x0, Y: ownFacadeY},
	}

	walls := make([]schall03.ReflectingWall, 0, len(ring)-1)
	footprint := make([]schall03.BarrierSegment, 0, len(ring)-1)

	for i := range len(ring) - 1 {
		walls = append(walls, schall03.ReflectingWall{
			A: ring[i], B: ring[i+1], HeightM: facadeTopM,
			Surface: schall03.WallSurfaceBuilding, ObstacleID: id,
		})
		footprint = append(footprint, schall03.BarrierSegment{
			A: ring[i], B: ring[i+1], TopHeightM: facadeTopM, ObstacleID: id,
		})
	}

	return walls, footprint
}

// facadeWall is one reflecting wall with no footprint behind it.
func facadeWall(x0, x1, y, heightM float64) schall03.ReflectingWall {
	return schall03.ReflectingWall{
		A: geo.Point2D{X: x0, Y: y}, B: geo.Point2D{X: x1, Y: y},
		HeightM: heightM, Surface: schall03.WallSurfaceBuilding,
	}
}

func facadeLevel(
	t *testing.T, receiver geo.Point2D, track schall03.TrackSegment,
	walls []schall03.ReflectingWall, footprint []schall03.BarrierSegment,
) float64 {
	t.Helper()

	result, err := schall03.ComputeNormativeReceiverLevelsWithScene(
		schall03.ReceiverInput{ID: "r1", Point: receiver, HeightM: facadeReceiverZ},
		[]schall03.TrackSegment{track}, walls, footprint,
	)
	if err != nil {
		t.Fatal(err)
	}

	return result.LpAeqDay
}

func assertPinned(t *testing.T, what string, got, measured, toleranceDB float64) {
	t.Helper()

	t.Logf("%s: %+.4f dB (pinned at %+.3f)", what, got, measured)

	// Written so a NaN or an infinity fails: NaN compares false both ways.
	if math.IsInf(got, 0) || !(math.Abs(got-measured) <= toleranceDB) {
		t.Errorf("%s = %+.4f dB, pinned at %+.3f ± %.3f dB: the behaviour of a receiver "+
			"without a facade link changed", what, got, measured, toleranceDB)
	}
}

func pathWalls(paths []schall03.ReflectionPath) [][]int {
	out := make([][]int, len(paths))
	for i, p := range paths {
		out[i] = p.Walls
	}

	return out
}

// 5 cm in front of a single facade, the offset RLS-19 uses: what a hand-placed
// or SoundPLAN-imported facade point gets under Schall 03.
func TestOwnFacade_Schall03_FiveCentimetres(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	receiver := geo.Point2D{X: 0, Y: ownFacadeY - 0.05}
	walls, footprint := facadeHouse("house", -5, 5)

	free := facadeLevel(t, receiver, track, nil, nil)

	assertPinned(t, "own facade as one wall, over free field",
		facadeLevel(t, receiver, track, []schall03.ReflectingWall{walls[0]}, nil)-free, 2.518, pinnedToleranceDB)

	// As walls plus footprint — a schall03_reflecting_wall building — it is
	// next to the same. These walls do not say which side of them is inside, so
	// the back wall's image still reaches the receiver through the building,
	// shielded by the front wall.
	assertPinned(t, "own facade as walls and footprint, over free field",
		facadeLevel(t, receiver, track, walls, footprint)-free, 2.524, pinnedToleranceDB)

	// The footprint alone — every building without the opt-in — reflects
	// nothing, and 5 cm in front of it the direct path is clear.
	assertPinned(t, "footprint alone, over free field",
		facadeLevel(t, receiver, track, nil, footprint)-free, 0, pinnedToleranceDB)

	paths := schall03.EnumerateReflectionPaths(geo.Point2D{X: 0, Y: 0}, receiver, walls, schall03.MaxReflectionOrder)

	var front, back bool

	for _, p := range paths {
		if p.Order == 1 && p.Walls[0] == 0 {
			front = true
		}

		if p.Order == 1 && p.Walls[0] == 2 {
			back = true
		}
	}

	if !front || !back {
		t.Errorf("want first-order paths off the street facade (wall 0) and the back wall (wall 2), got %v",
			pathWalls(paths))
	}
}

// On the facade, 0 m: the position Nr. 2.2.10 itself prescribes. The footprint
// edge the point stands on is a closed segment, so the direct path "crosses"
// it at its end point. The facade only touches the sight line there, and the ways
// round it are next to free: D_z tends to 10·lg 3 on either side.
func TestOwnFacade_Schall03_OnTheFacade(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	receiver := geo.Point2D{X: 0, Y: ownFacadeY}
	walls, footprint := facadeHouse("house", -5, 5)

	free := facadeLevel(t, receiver, track, nil, nil)

	assertPinned(t, "footprint alone, receiver on its edge, over free field",
		facadeLevel(t, receiver, track, nil, footprint)-free, -1.681, pinnedToleranceDB)

	// With the walls, the own-facade image's last leg has zero length and
	// rounding decides whether it is counted (see the file comment), so the
	// two values are pinned per architecture.
	withWalls := facadeLevel(t, receiver, track, walls, footprint) - free
	oneWall := facadeLevel(t, receiver, track, []schall03.ReflectingWall{walls[0]}, nil) - free

	var wantWithWalls, wantOneWall float64

	switch runtime.GOARCH {
	case "amd64":
		wantWithWalls, wantOneWall = -1.674, 0
	case "arm64":
		wantWithWalls, wantOneWall = -0.204, 1.047
	default:
		t.Logf("walls and footprint: %+.4f dB, one wall: %+.4f dB; not pinned on %s", withWalls, oneWall, runtime.GOARCH)

		return
	}

	assertPinned(t, "walls and footprint, receiver on the facade, over free field", withWalls, wantWithWalls, pinnedToleranceDB)
	assertPinned(t, "own facade as one wall, receiver on it, over free field", oneWall, wantOneWall, pinnedToleranceDB)
}

// A canyon: the own facade on y = 20, an opposite wall on y = −20, the track
// between, both 20 m high so the 63 Hz Fresnel condition admits every order.
// Nr. 2.2.10 drops every path that touches the own facade; a last-bounce rule
// like RLS-19's would keep two of them.
func TestOwnFacade_Schall03_Canyon(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	receiver := geo.Point2D{X: 0, Y: ownFacadeY - 0.05}
	own := facadeWall(-20, 20, ownFacadeY, 20) // wall 0
	opposite := facadeWall(-100, 100, -20, 20) // wall 1
	walls := []schall03.ReflectingWall{own, opposite}

	paths := schall03.EnumerateReflectionPaths(geo.Point2D{X: 0, Y: 0}, receiver, walls, schall03.MaxReflectionOrder)

	var touches, endsOn int

	for _, p := range paths {
		if slices.Contains(p.Walls, 0) {
			touches++
		}

		if p.Walls[len(p.Walls)-1] == 0 {
			endsOn++
		}
	}

	t.Logf("paths from the source point at x = 0: %v; touching the own facade: %d; ending on it: %d",
		pathWalls(paths), touches, endsOn)

	if len(paths) != 6 || touches != 5 || endsOn != 3 {
		t.Errorf("want 6 paths, 5 touching the own facade, 3 ending on it; got %d, %d, %d",
			len(paths), touches, endsOn)
	}

	assertPinned(t, "own facade in a canyon, over the opposite wall alone",
		facadeLevel(t, receiver, track, walls, nil)-facadeLevel(t, receiver, track, []schall03.ReflectingWall{opposite}, nil),
		2.591, pinnedToleranceDB)
}

// A coplanar neighbour across a party wall at x = 5.
func TestOwnFacade_Schall03_CoplanarNeighbour(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 300)
	receiver := geo.Point2D{X: 4.9, Y: ownFacadeY - 0.05}

	own := facadeWall(-5, 5, ownFacadeY, facadeTopM)
	neighbour := facadeWall(5, 15, ownFacadeY, facadeTopM)

	ownOnly := facadeLevel(t, receiver, track, []schall03.ReflectingWall{own}, nil)
	plane := facadeLevel(t, receiver, track, []schall03.ReflectingWall{own, neighbour}, nil)
	assertPinned(t, "neighbour wall on top of the own facade, 0.10 m from the party wall", plane-ownOnly, 0.040, coplanarToleranceDB)

	houseWalls, houseFootprint := facadeHouse("house", -5, 5)
	nbWalls, nbFootprint := facadeHouse("neighbour", 5, 15)

	ownBuilding := facadeLevel(t, receiver, track, houseWalls, houseFootprint)
	block := facadeLevel(
		t, receiver, track,
		append(append([]schall03.ReflectingWall{}, houseWalls...), nbWalls...),
		append(append([]schall03.BarrierSegment{}, houseFootprint...), nbFootprint...),
	)
	assertPinned(t, "neighbour building on top of the own building, 0.10 m from the party wall", block-ownBuilding, 0.040, coplanarToleranceDB)
}

// freeFieldToleranceDB is how far a linked receiver in front of a lone
// building may lie from free field: rounding, and nothing else.
const freeFieldToleranceDB = 1e-9

// linkedBuilding is one building ring as the CLI extracts it for a receiver
// that may name it: walls and footprint panels carrying the building's id,
// the walls the side its interior lies on.
func linkedBuilding(ref string, ring ...geo.Point2D) ([]schall03.ReflectingWall, []schall03.BarrierSegment) {
	walls := make([]schall03.ReflectingWall, 0, len(ring))
	footprint := make([]schall03.BarrierSegment, 0, len(ring))

	for i, a := range ring {
		b := ring[(i+1)%len(ring)]

		walls = append(walls, schall03.ReflectingWall{
			A: a, B: b, HeightM: facadeTopM, Surface: schall03.WallSurfaceBuilding,
			ObstacleID: "part#" + ref, BuildingRef: ref, InteriorSide: geo.RingInteriorSide(ring),
		})
		footprint = append(footprint, schall03.BarrierSegment{
			A: a, B: b, TopHeightM: facadeTopM, ObstacleID: "part#" + ref, BuildingRef: ref,
		})
	}

	return walls, footprint
}

// linkedHouse is facadeHouse with its identity.
func linkedHouse(ref string, x0, x1 float64) ([]schall03.ReflectingWall, []schall03.BarrierSegment) {
	return linkedBuilding(
		ref,
		geo.Point2D{X: x0, Y: ownFacadeY}, geo.Point2D{X: x1, Y: ownFacadeY},
		geo.Point2D{X: x1, Y: ownFacadeY + 10}, geo.Point2D{X: x0, Y: ownFacadeY + 10},
	)
}

// streetFacade is the link to the street facade of linkedHouse(ref, x0, x1).
func streetFacade(ref string, x0, x1 float64) *geo.FacadeKey {
	return &geo.FacadeKey{
		BuildingRef: ref,
		From:        geo.Point2D{X: x0, Y: ownFacadeY},
		To:          geo.Point2D{X: x1, Y: ownFacadeY},
	}
}

func linkedLevel(
	t *testing.T, receiver geo.Point2D, own *geo.FacadeKey, track schall03.TrackSegment,
	walls []schall03.ReflectingWall, footprint []schall03.BarrierSegment,
) float64 {
	t.Helper()

	result, err := schall03.ComputeNormativeReceiverLevelsForScene(
		schall03.ReceiverInput{ID: "r1", Point: receiver, HeightM: facadeReceiverZ, OwnFacade: own},
		schall03.NormativeScene{Segments: []schall03.TrackSegment{track}, Walls: walls, Barriers: footprint},
	)
	if err != nil {
		t.Fatal(err)
	}

	return result.LpAeqDay
}

// assertMeasured pins a linked case. Unlike assertPinned it pins the rule as
// it is meant to be, not a defect.
func assertMeasured(t *testing.T, what string, got, want, toleranceDB float64) {
	t.Helper()

	t.Logf("%s: %+.12f dB", what, got)

	if math.IsInf(got, 0) || !(math.Abs(got-want) <= toleranceDB) {
		t.Errorf("%s = %+.6f dB, want %+.6f ± %g dB", what, got, want, toleranceDB)
	}
}

// At a lone building the linked receiver is in free field, on the facade, a
// rounding error either side of it and 5 cm in front: the own facade neither
// reflects nor shields, and the back wall's image through the building is gone.
func TestOwnFacade_Schall03_Linked_LoneBuildingIsFreeField(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	own := streetFacade("house", -5, 5)
	walls, footprint := linkedHouse("house", -5, 5)

	// The same house with its street facade split at an extra vertex, 1 cm
	// off the line as imported footprints are, under the first half's link.
	splitWalls, splitFootprint := linkedBuilding(
		"house",
		geo.Point2D{X: -5, Y: ownFacadeY}, geo.Point2D{X: 2, Y: ownFacadeY}, geo.Point2D{X: 5, Y: ownFacadeY - 0.01},
		geo.Point2D{X: 5, Y: ownFacadeY + 10}, geo.Point2D{X: -5, Y: ownFacadeY + 10},
	)
	splitOwn := streetFacade("house", -5, 2)

	// And wound the other way round.
	reversedWalls, reversedFootprint := linkedBuilding(
		"house",
		geo.Point2D{X: -5, Y: ownFacadeY + 10}, geo.Point2D{X: 5, Y: ownFacadeY + 10},
		geo.Point2D{X: 5, Y: ownFacadeY}, geo.Point2D{X: -5, Y: ownFacadeY},
	)

	for _, y := range []float64{ownFacadeY, ownFacadeY - 1e-9, ownFacadeY + 1e-9, ownFacadeY - 0.05} {
		receiver := geo.Point2D{X: 0, Y: y}
		free := facadeLevel(t, receiver, track, nil, nil)
		what := fmt.Sprintf("%.2g m in front: ", ownFacadeY-y)

		assertMeasured(t, what+"footprint, over free field",
			linkedLevel(t, receiver, own, track, nil, footprint)-free, 0, freeFieldToleranceDB)
		assertMeasured(t, what+"walls and footprint, over free field",
			linkedLevel(t, receiver, own, track, walls, footprint)-free, 0, freeFieldToleranceDB)
		assertMeasured(t, what+"one wall, over free field",
			linkedLevel(t, receiver, own, track, walls[:1], nil)-free, 0, freeFieldToleranceDB)
		assertMeasured(t, what+"split facade, over free field",
			linkedLevel(t, receiver, splitOwn, track, splitWalls, splitFootprint)-free, 0, freeFieldToleranceDB)
		assertMeasured(t, what+"reversed ring, over free field",
			linkedLevel(t, receiver, own, track, reversedWalls, reversedFootprint)-free, 0, freeFieldToleranceDB)
	}
}

// Nr. 2.2.10 drops every canyon path that touches the own facade, the two
// that end on the opposite wall included.
func TestOwnFacade_Schall03_Linked_Canyon(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	own := facadeWall(-20, 20, ownFacadeY, 20)
	own.BuildingRef = "house"
	opposite := facadeWall(-100, 100, -20, 20)

	for _, y := range []float64{ownFacadeY, ownFacadeY - 0.05} {
		receiver := geo.Point2D{X: 0, Y: y}
		oppositeAlone := facadeLevel(t, receiver, track, []schall03.ReflectingWall{opposite}, nil)

		assertMeasured(t, fmt.Sprintf("%.2g m in front, own facade over the opposite wall alone", ownFacadeY-y),
			linkedLevel(t, receiver, streetFacade("house", -20, 20), track, []schall03.ReflectingWall{own, opposite}, nil)-oppositeAlone,
			0, freeFieldToleranceDB)
	}
}

// Only the facade is exempt, not the building: a wing of the own building
// standing out towards the track reflects to the receiver and shields it.
func TestOwnFacade_Schall03_Linked_WingStillReflectsAndShields(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	own := streetFacade("house", -5, 5)
	// Street facade y = 20 from x = −5 to 5, then a wing out to y = 10. The
	// wing's flank at x = 5 faces the receiver: the receiver is on its outer side.
	walls, footprint := linkedBuilding(
		"house",
		geo.Point2D{X: -5, Y: 20}, geo.Point2D{X: 5, Y: 20}, geo.Point2D{X: 5, Y: 10},
		geo.Point2D{X: 15, Y: 10}, geo.Point2D{X: 15, Y: 30}, geo.Point2D{X: -5, Y: 30},
	)

	for _, c := range []struct{ y, shielded, reflected float64 }{
		{ownFacadeY, -0.935, 0.321},
		{ownFacadeY - 0.05, -0.931, 0.319},
	} {
		receiver := geo.Point2D{X: 0, Y: c.y}
		what := fmt.Sprintf("%.2g m in front: ", ownFacadeY-c.y)
		free := facadeLevel(t, receiver, track, nil, nil)
		shielded := linkedLevel(t, receiver, own, track, nil, footprint)
		withWalls := linkedLevel(t, receiver, own, track, walls, footprint)

		assertMeasured(t, what+"wing as shield, over free field", shielded-free, c.shielded, pinnedToleranceDB)
		assertMeasured(t, what+"wing's reflections on top", withWalls-shielded, c.reflected, pinnedToleranceDB)
	}
}

// A source behind the building is still shielded by the rest of it. The
// second diffraction edge, at the own facade, is lost; that errs loud.
func TestOwnFacade_Schall03_Linked_SourceBehindStaysShielded(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	track.TrackCenterline = []geo.Point2D{{X: -15, Y: 60}, {X: 15, Y: 60}}
	walls, footprint := linkedHouse("house", -30, 30)

	for _, c := range []struct{ y, linked, unlinked float64 }{
		{ownFacadeY, -17.247, -22.173},
		{ownFacadeY - 0.05, -17.244, -22.169},
	} {
		receiver := geo.Point2D{X: 0, Y: c.y}
		what := fmt.Sprintf("%.2g m in front, source behind: ", ownFacadeY-c.y)
		free := facadeLevel(t, receiver, track, nil, nil)

		assertMeasured(t, what+"footprint, linked, over free field",
			linkedLevel(t, receiver, streetFacade("house", -30, 30), track, nil, footprint)-free, c.linked, pinnedToleranceDB)
		assertMeasured(t, what+"walls and footprint, linked, over free field",
			linkedLevel(t, receiver, streetFacade("house", -30, 30), track, walls, footprint)-free, c.linked, pinnedToleranceDB)
		assertMeasured(t, what+"footprint, unlinked, over free field",
			facadeLevel(t, receiver, track, nil, footprint)-free, c.unlinked, pinnedToleranceDB)
	}
}

// A neighbour's coplanar facade is not the receiver's own: it reflects and
// shields on.
func TestOwnFacade_Schall03_Linked_CoplanarNeighbour(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 300)
	own := streetFacade("house", -5, 5)
	houseWalls, houseFootprint := linkedHouse("house", -5, 5)
	nbWalls, nbFootprint := linkedHouse("neighbour", 5, 15)

	for _, c := range []struct{ y, wall, building, buildingTolerance float64 }{
		{ownFacadeY, 0, 0, coplanarToleranceDB},
		// The building keeps what its wall reflects, which differs between
		// the architectures as the wall's does.
		{ownFacadeY - 0.05, 0.070, 0.070, linkedNeighbourWallToleranceDB},
	} {
		receiver := geo.Point2D{X: 4.9, Y: c.y}
		what := fmt.Sprintf("%.2g m in front, 0.10 m from the party wall: ", ownFacadeY-c.y)
		free := facadeLevel(t, receiver, track, nil, nil)

		assertMeasured(t, what+"neighbour wall, over free field",
			linkedLevel(t, receiver, own, track, []schall03.ReflectingWall{houseWalls[0], nbWalls[0]}, nil)-free,
			c.wall, linkedNeighbourWallToleranceDB)
		assertMeasured(t, what+"neighbour building, over free field",
			linkedLevel(t, receiver, own, track,
				append(slices.Clone(houseWalls), nbWalls...), append(slices.Clone(houseFootprint), nbFootprint...))-free,
			c.building, c.buildingTolerance)
	}
}

// A link that names no building of the scene, or names none at all, computes
// what no link computes, to the bit.
func TestOwnFacade_Schall03_Linked_UnknownBuildingChangesNothing(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	walls, footprint := linkedHouse("house", -5, 5)
	// Nothing says which building these belong to; an empty link must not match them.
	bareWalls, bareFootprint := facadeHouse("house", -5, 5)

	for _, y := range []float64{ownFacadeY, ownFacadeY - 0.05} {
		receiver := geo.Point2D{X: 0, Y: y}

		for _, ref := range []string{"elsewhere", ""} {
			own := streetFacade(ref, -5, 5)

			if got, want := linkedLevel(t, receiver, own, track, walls, footprint),
				facadeLevel(t, receiver, track, walls, footprint); got != want {
				t.Errorf("link to %q: %v dB, unlinked %v dB", ref, got, want)
			}

			if got, want := linkedLevel(t, receiver, own, track, bareWalls, bareFootprint),
				facadeLevel(t, receiver, track, bareWalls, bareFootprint); got != want {
				t.Errorf("link to %q, unnamed building: %v dB, unlinked %v dB", ref, got, want)
			}
		}
	}
}

// Two receivers at one point, one linked: the link is the receiver's and not
// the scene's, whatever the order, and the caller's scene is left as it was.
func TestOwnFacade_Schall03_Linked_DoesNotLeakBetweenReceivers(t *testing.T) {
	t.Parallel()

	point := geo.Point2D{X: 0, Y: ownFacadeY}
	walls, footprint := linkedHouse("house", -5, 5)
	scene := schall03.NormativeScene{
		Segments: []schall03.TrackSegment{facadeTrack(t, 100)}, Walls: walls, Barriers: footprint,
	}
	plain := schall03.ReceiverInput{ID: "plain", Point: point, HeightM: facadeReceiverZ}
	linked := plain
	linked.ID, linked.OwnFacade = "linked", streetFacade("house", -5, 5)

	wallsBefore, footprintBefore := slices.Clone(walls), slices.Clone(footprint)

	alone := func(r schall03.ReceiverInput) float64 {
		levels, err := schall03.ComputeNormativeReceiverLevelsForScene(r, scene)
		if err != nil {
			t.Error(err)
		}

		return levels.LrDay
	}

	var group sync.WaitGroup

	for range 4 {
		for _, r := range []schall03.ReceiverInput{plain, linked} {
			group.Go(func() { alone(r) })
		}
	}

	group.Wait()

	wantPlain, wantLinked := alone(plain), alone(linked)
	if !(wantLinked > wantPlain+0.1) {
		t.Fatalf("linked %v dB, unlinked %v dB: the link does nothing and the test proves nothing", wantLinked, wantPlain)
	}

	outputs, err := schall03.ComputeNormativeReceiverOutputsForScene([]schall03.ReceiverInput{plain, linked, plain}, scene)
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []float64{wantPlain, wantLinked, wantPlain} {
		if got := outputs[i].Indicators.LrDay; got != want {
			t.Errorf("receiver %d: %v dB in the run, %v dB alone", i, got, want)
		}
	}

	if !slices.Equal(walls, wallsBefore) || !slices.Equal(footprint, footprintBefore) {
		t.Error("computing a linked receiver changed the caller's scene")
	}
}

// A linked receiver exactly on a corner of its house: the flank, and at a party
// wall the neighbour's walls, meet the point but stand behind it. A ray from
// the open side touches them only at the receiver, and no ray through a
// building reaches the point without crossing another of its walls first, so
// the touch shields nothing (PLAN.md §1.9). It shielded −4.5 dB alone.
func TestOwnFacade_Schall03_Linked_CornerIsNotShieldedByItsFlank(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	own := streetFacade("house", -5, 5)
	walls, footprint := linkedHouse("house", -5, 5)
	_, neighbour := linkedHouse("neighbour", 5, 15)

	for _, x := range []float64{-5, 5} {
		receiver := geo.Point2D{X: x, Y: ownFacadeY}
		free := facadeLevel(t, receiver, track, nil, nil)
		what := fmt.Sprintf("corner x = %g: ", x)

		assertMeasured(t, what+"footprint, over free field",
			linkedLevel(t, receiver, own, track, nil, footprint)-free, 0, freeFieldToleranceDB)
		assertMeasured(t, what+"walls and footprint, over free field",
			linkedLevel(t, receiver, own, track, walls, footprint)-free, 0, freeFieldToleranceDB)
	}

	receiver := geo.Point2D{X: 5, Y: ownFacadeY}
	free := facadeLevel(t, receiver, track, nil, nil)

	assertMeasured(t, "corner at the party wall, both footprints, over free field",
		linkedLevel(t, receiver, own, track, nil, append(slices.Clone(footprint), neighbour...))-free, 0, freeFieldToleranceDB)

	// Unlinked, the point stays where the generator never puts one: shielded.
	if unlinked := facadeLevel(t, receiver, track, nil, footprint) - free; unlinked > -1 {
		t.Errorf("unlinked corner %+.3f dB over free field: the scene tests nothing", unlinked)
	}
}

// A receiver on a facade rounds to a nanometre in front of it or behind it, and
// a saved model may put it a centimetre behind. None of that takes away what
// the house across the line reflects to it (PLAN.md §1.9).
func TestOwnFacade_Schall03_Linked_RoundingKeepsTheReflectionAcross(t *testing.T) {
	t.Parallel()

	track := facadeTrack(t, 100)
	own := streetFacade("house", -5, 5)
	houseWalls, houseFootprint := linkedHouse("house", -5, 5)
	acrossWalls, acrossFootprint := linkedBuilding("across",
		geo.Point2D{X: -40, Y: -16}, geo.Point2D{X: 40, Y: -16}, geo.Point2D{X: 40, Y: -6}, geo.Point2D{X: -40, Y: -6})
	walls, footprint := slices.Concat(houseWalls, acrossWalls), slices.Concat(houseFootprint, acrossFootprint)

	level := func(behindM float64) float64 {
		return linkedLevel(t, geo.Point2D{X: 1, Y: ownFacadeY + behindM}, own, track, walls, footprint)
	}

	free := linkedLevel(t, geo.Point2D{X: 1, Y: ownFacadeY}, own, track, houseWalls, houseFootprint)

	want := level(-1e-9)
	if want < free+0.5 {
		t.Fatalf("the house across adds %+.3f dB: the scene tests nothing", want-free)
	}

	assertMeasured(t, "on the facade", level(0)-want, 0, 1e-6)
	assertMeasured(t, "a nanometre behind", level(1e-9)-want, 0, 1e-6)
	assertMeasured(t, "a centimetre behind", level(0.01)-want, 0, 0.01)
}

// A linked receiver a little way behind its facade, as coordinates rounded to
// centimetres leave it, is computed on its facade: at the point facade mode
// would have placed it, as far along the facade and 0 m out (geo.FacadePoint).
// Behind it, sound that runs almost in the facade's plane met that plane only
// beyond the facade's end and crossed the flank: 15.7 to 17.4 dB less here
// (PLAN.md Priority 2, deviation 11). Further behind than the facade's plane
// reaches, the point is computed where it stands, and still loses that.
//
// The facade is turned off the axes, and the track runs on beyond its end, 5 mm
// in front of its plane.
func TestOwnFacade_Schall03_Linked_BehindItsFacadeIsOnIt(t *testing.T) {
	t.Parallel()

	const lengthM, depthM = 12.0, 10.0

	angle := 23 * math.Pi / 180
	tx, ty := math.Cos(angle), math.Sin(angle)
	along := func(u, d float64) geo.Point2D {
		return geo.Point2D{X: 1000 + u*tx + d*ty, Y: 2000 + u*ty - d*tx}
	}

	// The street facade runs from a to b, its outside on the right.
	a, b := along(0, 0), along(lengthM, 0)
	own := &geo.FacadeKey{BuildingRef: "house", From: a, To: b}
	walls, footprint := linkedBuilding("house", a, b, along(lengthM, -depthM), along(0, -depthM))

	track := facadeTrack(t, 100)
	track.TrackCenterline = []geo.Point2D{along(lengthM+20, 0.005), along(lengthM+300, 0.005)}

	roundCM := func(p geo.Point2D) geo.Point2D {
		return geo.Point2D{X: math.Round(p.X*100) / 100, Y: math.Round(p.Y*100) / 100}
	}

	// onFacade is the nearest point of the facade to p, placed as facade mode
	// places a point: u along it, 0 m out. out is how far out p stands.
	onFacade := func(p geo.Point2D) (geo.Point2D, float64) {
		length := math.Hypot(b.X-a.X, b.Y-a.Y)
		ux, uy := (b.X-a.X)/length, (b.Y-a.Y)/length
		u := float64((p.X-a.X)*ux) + float64((p.Y-a.Y)*uy)
		out := float64((p.X-a.X)*uy) - float64((p.Y-a.Y)*ux)

		return geo.FacadePoint(a, b, u, 0), out
	}

	for _, u := range []float64{1, 4, 6.5, 9, 11.5} {
		receiver := roundCM(along(u, -0.01))

		on, out := onFacade(receiver)
		if !(out < -1e-3 && out > -0.03) {
			t.Fatalf("u = %g m: %v is %.4f m out, want a centimetre or so behind", u, receiver, out)
		}

		for _, scene := range []struct {
			name      string
			walls     []schall03.ReflectingWall
			footprint []schall03.BarrierSegment
		}{
			{"footprint", nil, footprint},
			{"walls and footprint", walls, footprint},
		} {
			want := linkedLevel(t, on, own, track, scene.walls, scene.footprint)

			if got := linkedLevel(t, receiver, own, track, scene.walls, scene.footprint); got != want {
				t.Errorf("u = %g m, %s: %.4f m behind %v dB, on the facade %v dB (%+.3f dB)",
					u, scene.name, -out, got, want, got-want)
			}

			// On the facade it hears what an unlinked point just in front does.
			front := facadeLevel(t, along(u, 1e-5), track, scene.walls, scene.footprint)
			assertMeasured(t, fmt.Sprintf("u = %g m, %s: on the facade, over unlinked just in front", u, scene.name),
				want-front, 0, pinnedToleranceDB)

			if deep := linkedLevel(t, along(u, -0.06), own, track, scene.walls, scene.footprint); !(deep < want-10) {
				t.Errorf("u = %g m, %s: 6 cm behind %v dB, on the facade %v dB: the scene shields nothing behind it",
					u, scene.name, deep, want)
			}
		}
	}
}

// A linked receiver behind its facade and past its end is not moved onto it
// (onOwnFacade): at a party wall it stands in the neighbour, 1 cm behind the
// row's plane, and is computed there, shielded as before. The facade's end
// there is the vertex the neighbour's facade and party wall start at, where
// facade mode places no point. One 1 cm behind and 1 cm inside the end is moved
// onto the facade and hears what the point there hears.
//
// Row houses A and B, 10 m wide, 10 m deep, both as walls and footprint, with
// a house across the track whose wall reflects onto the facades; near the
// origin and at UTM magnitude, on the axes and turned.
//
// Measured on 2026-12-19 on arm64, over the facade 1 cm inside the end: behind
// and past the end −10.31 to −12.45 dB, which B's walls take from a point
// inside them; 1 cm behind and inside the end below 1e-9 dB.
func TestOwnFacade_Schall03_Linked_PastTheEndAtAPartyWall(t *testing.T) {
	t.Parallel()

	const widthM, depthM = 10.0, 10.0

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
		// along(u, d) is u along the row's street facades and d out of them,
		// towards the track.
		along := func(u, d float64) geo.Point2D {
			return geo.Point2D{X: origin.X + u*tx + d*ty, Y: origin.Y + u*ty - d*tx}
		}

		a, end := along(0, 0), along(widthM, 0)
		own := &geo.FacadeKey{BuildingRef: "a", From: a, To: end}
		aWalls, aFootprint := linkedBuilding("a", a, end, along(widthM, -depthM), along(0, -depthM))
		bWalls, bFootprint := linkedBuilding("b", end, along(2*widthM, 0), along(2*widthM, -depthM), along(widthM, -depthM))
		acrossWalls, acrossFootprint := linkedBuilding("across",
			along(-60, 26), along(-60, 36), along(80, 36), along(80, 26))

		track := facadeTrack(t, 100)
		track.TrackCenterline = []geo.Point2D{along(-290, 20), along(310, 20)}

		onFacade := geo.FacadePoint(a, end, widthM-0.01, 0)

		for _, scene := range []struct {
			name      string
			walls     []schall03.ReflectingWall
			footprint []schall03.BarrierSegment
		}{
			{"footprints", nil, slices.Concat(aFootprint, bFootprint)},
			{"walls and footprints", slices.Concat(aWalls, bWalls), slices.Concat(aFootprint, bFootprint)},
			{
				"walls and footprints, house across",
				slices.Concat(aWalls, bWalls, acrossWalls), slices.Concat(aFootprint, bFootprint, acrossFootprint),
			},
		} {
			what := fmt.Sprintf("%v, %g°, %s: ", origin, deg, scene.name)

			want := linkedLevel(t, onFacade, own, track, scene.walls, scene.footprint)
			pastEnd := linkedLevel(t, along(widthM+0.02, -0.01), own, track, scene.walls, scene.footprint)
			insideEnd := linkedLevel(t, along(widthM-0.01, -0.01), own, track, scene.walls, scene.footprint)

			if math.IsNaN(pastEnd) || math.IsInf(pastEnd, 0) || math.IsNaN(want) || math.IsInf(want, 0) {
				t.Fatalf("%spast the end %v dB, on the facade %v dB: want finite levels", what, pastEnd, want)
			}

			t.Logf("%son the facade 1 cm inside the end %.6f dB; 1 cm behind it %+.9f dB, behind and past the end %+.6f dB",
				what, want, insideEnd-want, pastEnd-want)

			assertMeasured(t, what+"1 cm behind and inside the end, over the facade", insideEnd-want, 0, 1e-6)

			if !(pastEnd < want-5) {
				t.Errorf("%sbehind and past the end %v dB, on the facade %v dB: want it computed in B, where it stands, "+
					"not on the facade", what, pastEnd, want)
			}
		}
	}
}

// A facade key may stand off its footprint edge by up to a millimetre
// (validation's receiver.facade.moved). A linked receiver behind the facade is
// put on the wall the scene holds, not on the key's line: half a millimetre
// behind the wall is far beyond touching it, and the grazing path the move
// exists for is shielded again (TestOwnFacade_Schall03_Linked_BehindItsFacadeIsOnIt).
func TestOwnFacade_Schall03_Linked_KeyOffItsWallMovesOntoTheWall(t *testing.T) {
	t.Parallel()

	const lengthM, depthM, keyOffM = 12.0, 10.0, 0.0005

	angle := 23 * math.Pi / 180
	tx, ty := math.Cos(angle), math.Sin(angle)
	along := func(u, d float64) geo.Point2D {
		return geo.Point2D{X: 1000 + u*tx + d*ty, Y: 2000 + u*ty - d*tx}
	}

	// The wall from a to b; the key half a millimetre inside the house.
	a, b := along(0, 0), along(lengthM, 0)
	own := &geo.FacadeKey{BuildingRef: "house", From: along(0, -keyOffM), To: along(lengthM, -keyOffM)}
	walls, footprint := linkedBuilding("house", a, b, along(lengthM, -depthM), along(0, -depthM))

	track := facadeTrack(t, 100)
	track.TrackCenterline = []geo.Point2D{along(lengthM+20, 0.005), along(lengthM+300, 0.005)}

	// onWall is the wall's point as far along it as p, 0 m out.
	onWall := func(p geo.Point2D) geo.Point2D {
		length := math.Hypot(b.X-a.X, b.Y-a.Y)
		ux, uy := (b.X-a.X)/length, (b.Y-a.Y)/length

		return geo.FacadePoint(a, b, float64((p.X-a.X)*ux)+float64((p.Y-a.Y)*uy), 0)
	}

	for _, u := range []float64{1, 6.5, 11.5} {
		receiver := along(u, -0.02)

		for _, scene := range []struct {
			name      string
			walls     []schall03.ReflectingWall
			footprint []schall03.BarrierSegment
		}{
			{"footprint", nil, footprint},
			{"walls and footprint", walls, footprint},
		} {
			want := linkedLevel(t, onWall(receiver), own, track, scene.walls, scene.footprint)

			if got := linkedLevel(t, receiver, own, track, scene.walls, scene.footprint); got != want {
				t.Errorf("u = %g m, %s: 2 cm behind the wall %v dB, on it %v dB (%+.3f dB)",
					u, scene.name, got, want, got-want)
			}
		}
	}
}
