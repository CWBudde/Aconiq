package schall03_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// A linked receiver exactly on the corner where its facade ends at a party
// wall: the vertex the neighbour's facade and party wall start at. Facade mode
// places no point there; a hand-placed one can stand on it.
//
// A source straight in front sends its ray almost along the party wall, which
// goes on behind the receiver. Solved in floating point, that ray met the party
// wall up to 1.5e-5 m short of the receiver, beyond receiverTouchToleranceM, and
// the party wall shielded the loudest sources: −0.51 dB. And the neighbour's
// facade, and the two flanks of the party wall, reflected sound to the point
// with a bounce on it, a last leg of 1e-15 m that FresnelCheck counts: up to
// +2.3 dB where only walls stand (PLAN.md Priority 2).
//
// Row houses A and B, 10 m wide and 10 m deep, a track 20 m in front, over 309
// rotations and origins near zero and at UTM magnitude. At the corner nothing
// shields the receiver and nothing reflects to it, as on the facade a hair
// inside the end.
func TestOwnFacade_Schall03_Linked_PartyWallCornerIsNotShieldedByTheNeighbour(t *testing.T) {
	t.Parallel()

	const widthM, depthM = 10.0, 10.0

	origins := []geo.Point2D{{X: 0, Y: 0}, {X: 1000, Y: 2000}, {X: 512345.67, Y: 5801234.89}}

	for _, origin := range origins {
		for step := range 103 {
			deg := float64(step) * 360 / 103
			angle := deg * math.Pi / 180
			tx, ty := math.Cos(angle), math.Sin(angle)
			// along(u, d) is u along the row's street facades and d out of
			// them, towards the track.
			along := func(u, d float64) geo.Point2D {
				return geo.Point2D{X: origin.X + u*tx + d*ty, Y: origin.Y + u*ty - d*tx}
			}

			a, corner := along(0, 0), along(widthM, 0)
			own := &geo.FacadeKey{BuildingRef: "a", From: a, To: corner}
			aWalls, aFootprint := linkedBuilding("a", a, corner, along(widthM, -depthM), along(0, -depthM))
			bWalls, bFootprint := linkedBuilding("b", corner, along(2*widthM, 0), along(2*widthM, -depthM), along(widthM, -depthM))

			track := facadeTrack(t, 100)
			track.TrackCenterline = []geo.Point2D{along(-290, 20), along(310, 20)}

			free := facadeLevel(t, corner, track, nil, nil)
			inside := geo.FacadePoint(a, corner, widthM-1e-5, 0)

			for _, scene := range []struct {
				name      string
				walls     []schall03.ReflectingWall
				footprint []schall03.BarrierSegment
			}{
				{"footprints", nil, slices.Concat(aFootprint, bFootprint)},
				{"walls", slices.Concat(aWalls, bWalls), nil},
				{"walls and footprints", slices.Concat(aWalls, bWalls), slices.Concat(aFootprint, bFootprint)},
			} {
				what := fmt.Sprintf("%v, %.2f°, %s: ", origin, deg, scene.name)
				got := linkedLevel(t, corner, own, track, scene.walls, scene.footprint)

				// Written so that a NaN fails, and only a failure logs.
				if !(math.Abs(got-free) <= freeFieldToleranceDB) {
					assertMeasured(t, what+"corner over free field", got-free, 0, freeFieldToleranceDB)
				}

				if hair := linkedLevel(t, inside, own, track, scene.walls, scene.footprint); !(math.Abs(got-hair) <= pinnedToleranceDB) {
					assertMeasured(t, what+"corner over 0.01 mm inside the end", got-hair, 0, pinnedToleranceDB)
				}
			}

			// No reflection off the neighbour's walls bounces on the receiver,
			// from any source on the track: none within coincidentBounceM.
			for u := -290.0; u <= 310; u++ {
				for _, path := range schall03.EnumerateReflectionPaths(along(u, 20), corner, bWalls, 1) {
					if last := path.Geometries[len(path.Geometries)-1]; last.DOR <= 1e-6 {
						t.Errorf("%v, %.2f°, source at u = %g m: a reflection off wall %v ends %g m from the receiver",
							origin, deg, u, path.Walls, last.DOR)
					}
				}
			}
		}
	}
}
