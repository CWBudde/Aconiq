package schall03

import (
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// rowHouse is a 10 m square house of a row along y = 20, as the CLI extracts
// it for a receiver that may name it.
func rowHouse(ref string, x0, x1 float64) ([]ReflectingWall, []BarrierSegment) {
	ring := []geo.Point2D{{X: x0, Y: 20}, {X: x1, Y: 20}, {X: x1, Y: 30}, {X: x0, Y: 30}}

	walls := make([]ReflectingWall, 0, len(ring))
	panels := make([]BarrierSegment, 0, len(ring))

	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		walls = append(walls, ReflectingWall{
			A: a, B: b, HeightM: 10, Surface: WallSurfaceBuilding,
			ObstacleID: "part#" + ref, BuildingRef: ref, InteriorSide: geo.RingInteriorSide(ring),
		})
		panels = append(panels, BarrierSegment{A: a, B: b, TopHeightM: 10, ObstacleID: "part#" + ref, BuildingRef: ref})
	}

	return walls, panels
}

// A receiver at a facade in a closed row, path by path: no path ends on the
// inner side of any building's wall, linked or not, and where it is linked none
// has a last leg through the own house (PLAN.md §1.9). Unlinked, that kind
// exists in this scene, and so do walls seen from inside that would mirror the
// source to the receiver.
//
// The oracle samples the last leg against the own footprint with the
// strict-interior point test, independently of the code under test.
func TestLinkedFacadeRowPathsThroughBuildings(t *testing.T) {
	t.Parallel()

	var (
		walls  []ReflectingWall
		panels []BarrierSegment
	)

	for _, h := range []struct {
		ref    string
		x0, x1 float64
	}{{"west", -15, -5}, {"house", -5, 5}, {"east", 5, 15}} {
		w, p := rowHouse(h.ref, h.x0, h.x1)
		walls, panels = append(walls, w...), append(panels, p...)
	}

	ownRing := [][]geo.Point2D{{{X: -5, Y: 20}, {X: 5, Y: 20}, {X: 5, Y: 30}, {X: -5, Y: 30}, {X: -5, Y: 20}}}
	key := &geo.FacadeKey{BuildingRef: "house", From: geo.Point2D{X: -5, Y: 20}, To: geo.Point2D{X: 5, Y: 20}}
	sources := []geo.Point2D{{X: -40}, {X: 0}, {X: 6}, {X: 12}, {X: 40}, {X: -40, Y: 50}, {X: 4, Y: 50}, {X: 12, Y: 50}}

	var insideMirrored, throughUnlinked int

	for _, point := range []geo.Point2D{{X: 0, Y: 20}, {X: 4.9, Y: 20}, {X: 4.9, Y: 19.95}} {
		linked := NormativeScene{Walls: walls, Barriers: panels}.forReceiver(ReceiverInput{Point: point, OwnFacade: key})

		for _, source := range sources {
			for _, w := range walls {
				_, mirrored := ComputeReflectionGeometry(source, point, w)
				insideMirrored += boolCount(mirrored && geo.SideOfLine(w.A, w.B, point) == w.InteriorSide)
			}

			for name, scene := range map[string][]ReflectingWall{"unlinked": walls, "linked": linked.Walls} {
				for _, p := range EnumerateReflectionPaths(source, point, scene, MaxReflectionOrder) {
					last := scene[p.Walls[len(p.Walls)-1]]
					bounce := p.Geometries[len(p.Geometries)-1].ReflectionPoint
					inside := last.InteriorSide != geo.LineSideNone && geo.SideOfLine(last.A, last.B, point) == last.InteriorSide
					through := sampledLegRunsThrough(bounce, point, ownRing)

					if name == "unlinked" {
						throughUnlinked += boolCount(through)
						through = false
					}

					if inside || through {
						t.Errorf("%s receiver %v, source %v: path off %v (order %d) reaches it through a building (inside %v, through %v)",
							name, point, source, p.Walls, p.Order, inside, through)
					}
				}
			}
		}
	}

	if insideMirrored == 0 || throughUnlinked == 0 {
		t.Errorf("%d walls mirror on their inner side, %d paths through the house unlinked: the scene tests nothing",
			insideMirrored, throughUnlinked)
	}
}

func sampledLegRunsThrough(from, to geo.Point2D, rings [][]geo.Point2D) bool {
	const samples = 2000

	for i := 1; i < samples; i++ {
		f := float64(i) / samples
		if geo.PointInPolygonInterior(geo.Point2D{X: from.X + f*(to.X-from.X), Y: from.Y + f*(to.Y-from.Y)}, rings) {
			return true
		}
	}

	return false
}

func boolCount(b bool) int {
	if b {
		return 1
	}

	return 0
}
