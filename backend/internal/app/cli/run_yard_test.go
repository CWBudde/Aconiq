package cli

import (
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// A block with a courtyard cut out of it, 30 m from a street, whose walls
// reflect in Schall 03 too.
const yardBlockFeature = `
    {"type":"Feature","properties":{"id":"block","kind":"building","height_m":12,"building:levels":"4","schall03_reflecting_wall":true},
     "geometry":{"type":"Polygon","coordinates":[
       [[0,10],[60,10],[60,70],[0,70],[0,10]],
       [[15,25],[15,55],[45,55],[45,25],[15,25]]]}}`

// Facade mode in the yard, end to end: every yard facade is computed, and
// what it hears of the street has come over the roof. Before the yard had
// walls, RLS-19 mirrored the street into it through the house.
func TestCourtyardFacadesAreShieldedFromTheStreet(t *testing.T) {
	t.Parallel()

	track := `{"type":"Feature","properties":{"id":"track","kind":"source","source_type":"line",
	  "schall03_strecke_max_kph":50,"schall03_operations":[{"zugart":"Niederflur-ET","trains_per_hour_day":8,"trains_per_hour_night":2}]},
	 "geometry":{"type":"LineString","coordinates":[[-100,-20],[200,-20]]}}`

	for standard, source := range map[string]string{"rls19-road": facadeRoad, "schall03": track} {
		t.Run(standard, func(t *testing.T) {
			t.Parallel()

			projectDir := facadeProject(t, facadeModel(source, yardBlockFeature))
			mustRunCLI(t, facadeRunArgs(projectDir, standard, "--receiver-mode", receiverModeFacade,
				"--facade-building", "block", "--facade-courtyard", "--facade-spacing-m", "15", "--allow-unconfirmed")...)

			_, resultsDir := facadeRunOutputs(t, projectDir)
			records := readReceiverTableJSON(t, filepath.Join(resultsDir, "receivers.json")).Records

			// The street facade's points at least, the yard's at most.
			street, yard := 999.0, -999.0
			count := 0

			for _, r := range records {
				level := r.Values["LrDay"]

				switch {
				case r.Facade.Ring > 0:
					yard = max(yard, level)
					count++
				case r.Y <= 10.01:
					street = min(street, level)
				}
			}

			t.Logf("street facade at least %.1f dB, yard at most %.1f dB", street, yard)

			if count == 0 {
				t.Fatal("no yard facade was computed")
			}

			if !(yard < street-10) || !(yard > 0) {
				t.Errorf("yard at most %.1f dB, want 10 dB below the street facade's %.1f dB or more", yard, street)
			}
		})
	}
}

// Both extractions hand the yard's walls on, the building on their outer side.
func TestExtractionKeepsTheCourtyard(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[`+normativeTrackFeature+`, {
		"id": "block", "kind": "building", "height_m": 8, "geometry_type": "MultiPolygon",
		"properties": {"height_m": 8, "schall03_reflecting_wall": true},
		"coordinates": [
			[[[0,20],[30,20],[30,50],[0,50],[0,20]], [[10,30],[20,30],[20,40],[10,40],[10,30]]],
			[[[60,20],[70,20],[70,30],[60,30],[60,20]]]]
	}]`)

	buildings, err := extractRLS19Buildings(model)
	if err != nil {
		t.Fatal(err)
	}

	if len(buildings) != 2 || len(buildings[0].Holes) != 1 || len(buildings[0].Holes[0]) != 5 || len(buildings[1].Holes) != 0 {
		t.Errorf("RLS-19 buildings = %+v, want the first part with one hole", buildings)
	}

	scene, err := extractSchall03NormativeScene(model, []string{"line"})
	if err != nil {
		t.Fatal(err)
	}

	if len(scene.Barriers) != 12 || len(scene.Walls) != 12 {
		t.Fatalf("%d panels and %d walls, want 12 each", len(scene.Barriers), len(scene.Walls))
	}

	for i, wall := range scene.Walls {
		wantYard, wantSide := 0, geo.LineSideLeft
		if i >= 4 && i < 8 {
			wantYard, wantSide = 1, geo.LineSideRight
		}

		if wall.Yard != wantYard || wall.InteriorSide != wantSide || scene.Barriers[i].Yard != wantYard {
			t.Errorf("wall %d = %+v, panel %+v: want yard %d, interior %d", i, wall, scene.Barriers[i], wantYard, wantSide)
		}

		if sameObstacle := wall.ObstacleID == scene.Walls[0].ObstacleID; sameObstacle != (i < 8) {
			t.Errorf("wall %d is in obstacle %q", i, wall.ObstacleID)
		}
	}
}
