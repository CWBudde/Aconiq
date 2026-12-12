package schall03

import (
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A building with a courtyard: a 60 m block, 12 m high, around a 30 m yard,
// as the CLI extracts it. The track runs along y = 0.

const yardBlockTop = 12.0

func rectRing(x0, y0, x1, y1 float64) []geo.Point2D {
	return []geo.Point2D{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}, {X: x0, Y: y0}}
}

func yardBlockRings() [][]geo.Point2D {
	return [][]geo.Point2D{rectRing(-30, 20, 30, 80), rectRing(-15, 35, 15, 65)}
}

func yardScene(rings [][]geo.Point2D) ([]ReflectingWall, []BarrierSegment) {
	const id = "block"

	var (
		walls  []ReflectingWall
		panels []BarrierSegment
	)

	for n, ring := range rings {
		side := geo.RingInteriorSide(ring)
		if n > 0 {
			side = -side
		}

		for i := range len(ring) - 1 {
			panels = append(panels, BarrierSegment{
				A: ring[i], B: ring[i+1], TopHeightM: yardBlockTop, ObstacleID: id, BuildingRef: id, Yard: n,
			})
			walls = append(walls, ReflectingWall{
				A: ring[i], B: ring[i+1], HeightM: yardBlockTop, Surface: WallSurfaceBuilding,
				ObstacleID: id, BuildingRef: id, InteriorSide: side, Yard: n,
			})
		}
	}

	return walls, panels
}

func yardTrack(t *testing.T, x0, x1, y float64) []TrackSegment {
	t.Helper()

	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	return []TrackSegment{{
		ID:              "track",
		TrackCenterline: []geo.Point2D{{X: x0, Y: y}, {X: x1, Y: y}},
		Fahrbahn:        FahrbahnartSchwellengleis,
		Surface:         SurfaceCondNone,
		StreckeMaxKPH:   250,
		Operations:      []TrainOperation{*op},
	}}
}

func yardLevel(t *testing.T, x, y float64, link *geo.FacadeKey, scene NormativeScene) float64 {
	t.Helper()

	levels, err := ComputeNormativeReceiverLevelsForScene(
		ReceiverInput{ID: "r", Point: geo.Point2D{X: x, Y: y}, HeightM: 4, OwnFacade: link}, scene,
	)
	if err != nil {
		t.Fatal(err)
	}

	return levels.LpAeqDay
}

// Sound from the track enters the yard over the roof and no other way: both
// walls of the wing diffract it, and no corner lets it by, whatever else
// stands in the way.
func TestYard_DirectShieldingIsOverTheRoof(t *testing.T) {
	t.Parallel()

	_, block := yardScene(yardBlockRings())
	post := BarrierSegment{A: geo.Point2D{X: -1, Y: 10}, B: geo.Point2D{X: 1, Y: 10}, TopHeightM: 5, ObstacleID: "post"}

	for _, receiver := range []geo.Point2D{{X: 0, Y: 50}, {X: 0, Y: 36}, {X: 0, Y: 64.95}} {
		dist := receiver.Y
		edges := []DiffractionEdge{
			{DistFromSource: 20, HeightM: yardBlockTop}, {DistFromSource: 35, HeightM: yardBlockTop},
		}
		want := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, 0.5, 4, dist), BeiblattSpectrum{})

		for name, barriers := range map[string][]BarrierSegment{
			"block": block, "block and post": append(slices.Clone(block), post),
		} {
			got := ComputePathBarrierAttenuation(geo.Point2D{}, receiver, 0.5, 4, barriers, BeiblattSpectrum{})
			for f := range got {
				if !(math.Abs(got[f]-want[f]) < 1e-9) {
					t.Errorf("%s, %v, band %d: %.4f dB, want %.4f dB", name, receiver, f, got[f], want[f])
				}
			}
		}
	}
}

// Inside a yard with a corner in the way, no path rounds the building outside.
func TestYard_NoDetourAroundTheBlockInsideOneYard(t *testing.T) {
	t.Parallel()

	ell := []geo.Point2D{
		{X: -15, Y: 35}, {X: 15, Y: 35}, {X: 15, Y: 45}, {X: -5, Y: 45}, {X: -5, Y: 65}, {X: -15, Y: 65}, {X: -15, Y: 35},
	}
	_, block := yardScene([][]geo.Point2D{yardBlockRings()[0], ell})
	source, receiver := geo.Point2D{X: 10, Y: 40}, geo.Point2D{X: -10, Y: 60}

	dist := geo.Distance(source, receiver)
	edges := SelectDiffractionEdges(0.5, 4, dist, FindBarrierCrossings(source, receiver, block))
	want := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, 0.5, 4, dist), BeiblattSpectrum{})

	if got := ComputePathBarrierAttenuation(source, receiver, 0.5, 4, block, BeiblattSpectrum{}); len(edges) == 0 || got != want {
		t.Errorf("A_bar = %v, want %v over the roof", got, want)
	}
}

func TestYard_ReflectionIntoTheYardIsShielded(t *testing.T) {
	t.Parallel()

	walls, panels := yardScene(yardBlockRings())
	track := yardTrack(t, -100, 100, 0)

	// Nearer the front, Gl. 27 finds the far wall too low to reflect.
	for _, y := range []float64{50, 64.95} {
		direct := yardLevel(t, 0, y, nil, NormativeScene{Segments: track, Barriers: panels})
		block := yardLevel(t, 0, y, nil, NormativeScene{Segments: track, Barriers: panels, Walls: walls})
		t.Logf("y = %g: direct %.2f dB, with reflections %+.2f dB", y, direct, block-direct)

		if added := block - direct; !(added > 0 && added < 6) {
			t.Errorf("y = %g: reflections add %.2f dB, want more than 0 and less than 6", y, added)
		}
	}
}

// No path is mirrored by the inner side of a wall: not the outer back wall's,
// nor the yard wall's seen from within the wing.
func TestYard_NoBounceOffAnInnerSide(t *testing.T) {
	t.Parallel()

	walls, _ := yardScene(yardBlockRings())
	source, receiver := geo.Point2D{X: 0, Y: 0}, geo.Point2D{X: 2, Y: 50}

	// Wall 2 is the outer back wall, wall 6 the yard's far wall.
	for wall, want := range map[int]bool{2: false, 6: true} {
		geometry, ok := ComputeReflectionGeometry(source, receiver, walls[wall])
		if !ok {
			t.Fatalf("wall %d mirrors nothing", wall)
		}

		path := ReflectionPath{Order: 1, Walls: []int{wall}, Geometries: []ReflectionGeometry{geometry}}
		if _, got := yardPathRoute(path, walls, source, receiver); got != want {
			t.Errorf("a bounce off wall %d counts: %v, want %v", wall, got, want)
		}
	}
}

func TestYard_SoundInsideTheYard(t *testing.T) {
	t.Parallel()

	walls, panels := yardScene(yardBlockRings())
	track := yardTrack(t, -5, 5, 45)

	got := yardLevel(t, 2, 58, nil, NormativeScene{Segments: track, Barriers: panels, Walls: walls})
	want := yardLevel(t, 2, 58, nil, NormativeScene{Segments: track, Walls: walls[4:]})

	if !(math.Abs(got-want) < 1e-9) {
		t.Errorf("in the yard %.9f dB, want %.9f dB", got, want)
	}
}

// A receiver on a yard wall, where Nr. 2.2.10 puts it, hears the yard's other
// walls but not its own, which does not shield it either.
func TestYard_LinkedReceiver(t *testing.T) {
	t.Parallel()

	walls, panels := yardScene(yardBlockRings())
	link := &geo.FacadeKey{BuildingRef: "block", From: geo.Point2D{X: 15, Y: 65}, To: geo.Point2D{X: -15, Y: 65}}

	// Wall 6 is the yard's far wall, the receiver's own.
	others := []ReflectingWall{walls[4], walls[5], walls[7]}

	inside := yardTrack(t, -5, 5, 45)
	got := yardLevel(t, 2, 65, link, NormativeScene{Segments: inside, Barriers: panels, Walls: walls})
	want := yardLevel(t, 2, 65, nil, NormativeScene{Segments: inside, Walls: others})

	if !(math.Abs(got-want) < 1e-9) {
		t.Errorf("sound in the yard: %.9f dB, want %.9f dB", got, want)
	}

	street := yardTrack(t, -100, 100, 0)
	on := yardLevel(t, 2, 65, link, NormativeScene{Segments: street, Barriers: panels})
	front := yardLevel(t, 2, 64.95, link, NormativeScene{Segments: street, Barriers: panels})

	if !(math.Abs(on-front) < 0.05) {
		t.Errorf("sound from outside: %.3f dB on the wall, %.3f dB 5 cm in front", on, front)
	}
}

func TestYard_RingDirection(t *testing.T) {
	t.Parallel()

	track := yardTrack(t, -100, 100, 0)
	rings := yardBlockRings()
	walls, panels := yardScene(rings)

	for _, ring := range rings {
		slices.Reverse(ring)
	}

	reversedWalls, reversedPanels := yardScene(rings)

	for _, at := range []geo.Point2D{{X: 3, Y: 41}, {X: -14.95, Y: 50}, {X: 2, Y: 64.95}} {
		a := yardLevel(t, at.X, at.Y, nil, NormativeScene{Segments: track, Barriers: panels, Walls: walls})
		b := yardLevel(t, at.X, at.Y, nil, NormativeScene{Segments: track, Barriers: reversedPanels, Walls: reversedWalls})

		if !(math.Abs(a-b) < 1e-9) {
			t.Errorf("%v: %.9f dB, %.9f dB with the rings the other way", at, a, b)
		}
	}
}
