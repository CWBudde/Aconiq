package road

import (
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A receiver linked to a facade in a closed row, path by path: a path whose
// last bounce is on the inner side of any building's wall, or whose last leg
// runs through the receiver's own house, reaches it through a building and is
// not counted (PLAN.md §1.9). Every other path still is.
//
// The oracle below is independent of the code under test: it finds the last
// bounce point by intersecting the image ray with the wall, and samples the
// last leg against the own building's footprints with the strict-interior
// point test.
func TestLinkedFacade_RowPathsThroughBuildings(t *testing.T) {
	t.Parallel()

	twoParts := func() []Building {
		west, east := facadeBuilding("house#0", -5, 0.02), facadeBuilding("house#1", 0.02, 5)
		west.BuildingRef, east.BuildingRef = "house", "house"

		return []Building{west, east}
	}

	row := []Building{facadeBuilding("west", -15, -5), facadeBuilding("house", -5, 5), facadeBuilding("east", 5, 15)}

	cases := []struct {
		name      string
		buildings []Building
		x         float64
	}{
		{"row, mid-facade", row, 0},
		{"row, at the party wall", row, 4.9},
		{"one neighbour, at the party wall", row[1:], 4.9},
		{"own building in two parts", twoParts(), 0},
	}

	var insideTotal, throughTotal int

	for _, tc := range cases {
		link := streetFacade("house", -5, 5)
		receiver := facadeReceiver(tc.x, link).Point
		field := newReflectorField(buildingReflectors(nil, tc.buildings))
		own := field.ownFacade(link)

		var ownRings [][][]geo.Point2D

		for _, b := range tc.buildings {
			if b.featureRef() == "house" {
				ownRings = append(ownRings, [][]geo.Point2D{closedPolygon(b.Footprint)})
			}
		}

		for _, source := range []geo.Point2D{{X: -40}, {X: -8}, {X: 0}, {X: 3}, {X: 12}, {X: 40}} {
			paths := field.appendPaths(nil, source, pointSourceHeightM, receiver, facadeReceiverZ, nil)

			for k := range paths {
				path := &paths[k]
				wall := &field.walls[path.walls[path.bounces-1]]

				bounce, _, ok := geo.SegmentIntersection(path.imagePoint, receiver, wall.a, wall.b)
				if !ok {
					t.Fatalf("%s: the image ray misses its last wall", tc.name)
				}

				ownWall := wall.buildingClass == own.building && own.key.Coplanar(wall.a, wall.b)
				inside := wall.interior != geo.LineSideNone && geo.SideOfLine(wall.a, wall.b, receiver) == wall.interior
				through := legRunsThrough(bounce, receiver, ownRings)

				if inside {
					insideTotal++
				}

				if through && !inside {
					throughTotal++
				}

				want := ownWall || inside || through
				if got := field.leftOutAtFacade(path, receiver, own); got != want {
					t.Errorf("%s, source %v: path off %q (%d bounces) left out = %v, want %v (own %v, inside %v, through %v)",
						tc.name, source, wall.ownerID, path.bounces, got, want, ownWall, inside, through)
				}
			}
		}
	}

	if insideTotal == 0 || throughTotal == 0 {
		t.Errorf("%d inner-side and %d through-the-house paths: the scenes test nothing", insideTotal, throughTotal)
	}
}

// legRunsThrough samples the open segment from → to against footprints.
func legRunsThrough(from, to geo.Point2D, footprints [][][]geo.Point2D) bool {
	const samples = 2000

	for i := 1; i < samples; i++ {
		f := float64(i) / samples
		p := geo.Point2D{X: from.X + f*(to.X-from.X), Y: from.Y + f*(to.Y-from.Y)}

		for _, rings := range footprints {
			if geo.PointInPolygonInterior(p, rings) {
				return true
			}
		}
	}

	return false
}
