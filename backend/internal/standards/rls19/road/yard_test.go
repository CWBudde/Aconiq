package road

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A building with a courtyard: a 60 m block, 12 m high, around a 30 m yard.
// The street runs 20 m in front of it.

const yardBlockTop = 12.0

func rectRing(x0, y0, x1, y1 float64) []geo.Point2D {
	return []geo.Point2D{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

func yardBlock() Building {
	return Building{
		ID:        "block",
		Footprint: rectRing(-30, 20, 30, 80),
		Holes:     [][]geo.Point2D{rectRing(-15, 35, 15, 65)},
		HeightM:   yardBlockTop,
	}
}

// wallLines are the walls of a ring, one explicit barrier each.
func wallLines(id string, ring []geo.Point2D) []Barrier {
	closed := closedPolygon(ring)
	out := make([]Barrier, 0, len(closed)-1)

	for i := range len(closed) - 1 {
		out = append(out, Barrier{ID: fmt.Sprintf("%s-%d", id, i), Geometry: closed[i : i+2], HeightM: yardBlockTop})
	}

	return out
}

func reflectorLines(id string, ring []geo.Point2D) []Reflector {
	lines := wallLines(id, ring)
	out := make([]Reflector, 0, len(lines))

	for _, b := range lines {
		out = append(out, Reflector{ID: b.ID, Geometry: b.Geometry, HeightM: b.HeightM})
	}

	return out
}

func shortRoad(x0, x1, y float64) []RoadSource {
	source := sampleSource()
	source.Centerline = []geo.Point2D{{X: x0, Y: y}, {X: x1, Y: y}}

	return []RoadSource{source}
}

func yardReceiver(x, y float64, link *geo.FacadeKey) geo.PointReceiver {
	return geo.PointReceiver{ID: "yard", Point: geo.Point2D{X: x, Y: y}, HeightM: 4, OwnFacade: link}
}

// The block shields the yard as its four wings do, each wing's street-side and
// yard-side wall standing on its own.
func TestYard_DirectShieldingIsTheWings(t *testing.T) {
	t.Parallel()

	wings := slices.Concat(
		wallLines("south", rectRing(-30, 20, 30, 35)), wallLines("north", rectRing(-30, 65, 30, 80)),
		wallLines("west", rectRing(-30, 35, -15, 65)), wallLines("east", rectRing(15, 35, 30, 65)),
	)
	block := barriersOf(yardBlock())

	solid := yardBlock()
	solid.Holes = nil

	for _, source := range []geo.Point2D{{X: 0, Y: 0}, {X: -50, Y: 0}, {X: 41, Y: 0}} {
		for _, receiver := range []geo.Point2D{{X: 0, Y: 50}, {X: -14, Y: 36}, {X: 9, Y: 64.95}} {
			got := ComputeShielding(source, 0.5, receiver, 4, block).InsertionLoss
			want := ComputeShielding(source, 0.5, receiver, 4, wings).InsertionLoss
			assertSameLevel(t, fmt.Sprintf("D_z %v to %v", source, receiver), got, want)

			if outer := ComputeShielding(source, 0.5, receiver, 4, barriersOf(solid)).InsertionLoss; !(got > outer) {
				t.Errorf("%v to %v: D_z %.3f dB, no more than the outer ring's %.3f dB", source, receiver, got, outer)
			}
		}
	}
}

// Sound from the street reaches the yard over the roof, reflected or not. A
// reflection off the far yard wall crosses the front wing as the direct sound
// does, and nothing is mirrored by the inner side of the outer walls.
func TestYard_ReflectionIntoTheYardIsShielded(t *testing.T) {
	t.Parallel()

	street := []RoadSource{sampleSource()}

	for _, y := range []float64{35.05, 50, 64.95} {
		receiver := yardReceiver(0, y, nil)
		direct := linkedLevel(t, receiver, street, facadeScene{barriers: barriersOf(yardBlock())})
		block := linkedLevel(t, receiver, street, facadeScene{buildings: []Building{yardBlock()}})
		t.Logf("y = %g: direct %.2f dB, with reflections %+.2f dB", y, direct, block-direct)

		if added := block - direct; !(added > 0 && added < 6) {
			t.Errorf("y = %g: reflections add %.2f dB to the direct sound, want more than 0 and less than 6", y, added)
		}
	}
}

// A source and a receiver that share the yard hear its walls and nothing else.
func TestYard_SoundInsideTheYard(t *testing.T) {
	t.Parallel()

	inside := shortRoad(-5, 5, 45)
	receiver := yardReceiver(2, 58, nil)
	got := linkedLevel(t, receiver, inside, facadeScene{buildings: []Building{yardBlock()}})
	want := linkedLevel(t, receiver, inside, facadeScene{reflectors: reflectorLines("yard", yardBlock().Holes[0])})
	assertSameLevel(t, "in the yard", got, want)
}

// At a yard facade the own wall's reflection is left out, and the opposite
// wall's stays.
func TestYard_LinkedReceiver(t *testing.T) {
	t.Parallel()

	inside := shortRoad(-5, 5, 45)
	link := &geo.FacadeKey{BuildingRef: "block", From: geo.Point2D{X: 15, Y: 65}, To: geo.Point2D{X: -15, Y: 65}}
	scene := facadeScene{buildings: []Building{yardBlock()}}
	unlinked := linkedLevel(t, yardReceiver(2, 64.95, nil), inside, scene)
	linked := linkedLevel(t, yardReceiver(2, 64.95, link), inside, scene)
	free := linkedLevel(t, yardReceiver(2, 64.95, nil), inside, facadeScene{})

	if !(linked < unlinked-1) || !(linked > free) {
		t.Errorf("linked %.2f dB, want between free field %.2f and 1 dB below unlinked %.2f", linked, free, unlinked)
	}
}

// Outside, in front of the block, the yard is all but silent: what comes back
// from it has crossed the roof twice.
func TestYard_OutsideIsAllButUnchanged(t *testing.T) {
	t.Parallel()

	solid := yardBlock()
	solid.Holes = nil

	receiver := yardReceiver(3, -30, nil)
	road := []RoadSource{sampleSource()}

	got := linkedLevel(t, receiver, road, facadeScene{buildings: []Building{yardBlock()}})
	if want := linkedLevel(t, receiver, road, facadeScene{buildings: []Building{solid}}); !(math.Abs(got-want) < 0.01) {
		t.Errorf("in front of the block %v dB, %v dB without the yard", got, want)
	}
}

// Neither the direction the rings are written in, nor the walk's index, moves
// a level.
func TestYard_RingDirectionAndIndex(t *testing.T) {
	t.Parallel()

	reversed := yardBlock()
	slices.Reverse(reversed.Footprint)
	slices.Reverse(reversed.Holes[0])

	neighbour := Building{ID: "house", Footprint: rectRing(-40, -25, 40, -15), HeightM: 9}
	road := []RoadSource{sampleSource()}

	for _, point := range []geo.Point2D{{X: 3, Y: 41}, {X: -14.95, Y: 50}, {X: 2, Y: 64.95}} {
		receiver := yardReceiver(point.X, point.Y, nil)
		a := linkedLevel(t, receiver, road, facadeScene{buildings: []Building{yardBlock(), neighbour}})
		b := linkedLevel(t, receiver, road, facadeScene{buildings: []Building{reversed, neighbour}})
		assertSameLevel(t, "rings written the other way", b, a)

		cfg := DefaultPropagationConfig()
		cfg.ReceiverHeightM = 4
		cfg.Buildings = []Building{yardBlock(), neighbour}

		scene, err := PrepareScene(road, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}

		indexed, err := scene.receiverLevelsOn(point, cfg, scene.newScratch())
		if err != nil {
			t.Fatal(err)
		}

		plain, err := scene.receiverLevelsOn(point, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}

		if math.IsNaN(plain.LrDay) || indexed != plain {
			t.Errorf("%v: %v with the index, %v without", point, indexed, plain)
		}
	}
}

func TestYard_HoleValidation(t *testing.T) {
	t.Parallel()

	short, infinite := yardBlock(), yardBlock()
	short.Holes[0] = short.Holes[0][:2]
	infinite.Holes[0][1].X = math.Inf(1)

	for name, b := range map[string]Building{"two vertices": short, "infinite": infinite} {
		if b.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
