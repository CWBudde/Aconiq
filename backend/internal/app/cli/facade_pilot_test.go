package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/facadeset"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/qa/golden"
	"github.com/aconiq/backend/internal/results"
)

// The facade pilot (PLAN.md Priority 18, F2): an invented block perimeter in
// the shape class of the real pilot, which stays out of the tree. Twelve
// houses close a 60 m × 50 m block round a yard, and "pilot" is the middle one
// of the south row: five storeys of 3.2 m, party walls both sides, a street
// facade (canonical edge 1) and a yard facade (edge 3). A longer row faces it
// across the street. The block is rotated off the axes (7-24-25), so no
// facade is axis-parallel. Its dimensions come from nowhere.
//
// The yard is enclosed by twelve buildings rather than cut out of one, so it
// is no courtyard ring: a footprint's holes have no walls in either module,
// and this fixture says nothing about them.
const (
	pilotRoad = `{"type":"Feature","properties":{"id":"road","kind":"source","source_type":"line"},
	 "geometry":{"type":"LineString","coordinates":[[549944.64,5799975.52],[550117.44,5800025.92]]}}`

	pilotTrack = `{"type":"Feature","properties":{"id":"track","kind":"source","source_type":"line",
	  "schall03_strecke_max_kph":50,"schall03_operations":[{"zugart":"Niederflur-ET","trains_per_hour_day":8,"trains_per_hour_night":2}]},
	 "geometry":{"type":"LineString","coordinates":[[549944.64,5799975.52],[550117.44,5800025.92]]}}`

	pilotPlant = `{"type":"Feature","properties":{"id":"plant","kind":"source","source_type":"point","iso9613_sound_power_level_db":90},
	 "geometry":{"type":"Point","coordinates":[550023.2,5800027.6]}}`
)

// pilotProject is the block with one source in it.
func pilotProject(t *testing.T, source string) string {
	t.Helper()

	block, err := os.ReadFile(testdataPath(t, "facade-pilot", "block.geojson"))
	if err != nil {
		t.Fatal(err)
	}

	return facadeProject(t, strings.Replace(string(block), `"features":[`, `"features":[`+source+`,`, 1))
}

// pilotRun computes at the pilot's facades and returns its receiver table.
func pilotRun(t *testing.T, projectDir, standard string) []results.ReceiverRecord {
	t.Helper()

	mustRunCLI(t, facadeRunArgs(projectDir, standard, "--receiver-mode", receiverModeFacade,
		"--facade-building", "pilot", "--facade-spacing-m", "5", "--allow-unconfirmed")...)

	_, resultsDir := facadeRunOutputs(t, projectDir)

	return readReceiverTableJSON(t, filepath.Join(resultsDir, "receivers.json")).Records
}

type pilotPoint struct {
	ID      string  `json:"id"`
	Rule    string  `json:"placement_rule"`
	Storey  int     `json:"storey"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	HeightM float64 `json:"height_m"`
}

// pilotPoints is a table's placement, to the micrometre: a fact on every
// architecture rather than one machine's last bits.
func pilotPoints(records []results.ReceiverRecord) []pilotPoint {
	points := make([]pilotPoint, len(records))
	for i, r := range records {
		points[i] = pilotPoint{
			ID: r.ID, Rule: r.PlacementRule, Storey: *r.Storey,
			X: math.Round(r.X*1e6) / 1e6, Y: math.Round(r.Y*1e6) / 1e6, HeightM: math.Round(r.HeightM*1e6) / 1e6,
		}
	}

	return points
}

// Where each standard puts the pilot's Immissionsorte, with stations alone and
// with its windows (C1's placement rules): two sensitive windows on the street,
// one in the yard, a stairwell that is not sensitive and one a person rejected.
func TestFacadePilotPlacement(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		standard, source string
		stations         bool
	}{
		{"rls19-road", pilotRoad, true},
		{"schall03", pilotTrack, true},
		{"iso9613", pilotPlant, false}, // TA Lärm places at windows only
	} {
		t.Run(tc.standard, func(t *testing.T) {
			t.Parallel()

			if tc.stations {
				golden.AssertJSONSnapshot(t,
					testdataPath(t, "facade-pilot", "stations-"+tc.standard+".golden.json"),
					pilotPoints(pilotRun(t, pilotProject(t, tc.source), tc.standard)))
			}

			withWindows := pilotProject(t, tc.source)
			mustRunCLI(t, "--project", withWindows, "import", "--windows", testdataPath(t, "facade-pilot", "windows.csv"))

			golden.AssertJSONSnapshot(t,
				testdataPath(t, "facade-pilot", "windows-"+tc.standard+".golden.json"),
				pilotPoints(pilotRun(t, withWindows, tc.standard)))
		})
	}
}

// A window read off an invented photo of the street facade: the four corners
// as a person would click them, rectified onto the facade's frame (D1). The
// solve is bit-identical on every architecture by construction, so the matrix
// needs no rounding.
func TestFacadePilotRectification(t *testing.T) {
	t.Parallel()

	photo := geo.PhotoTransform{
		ImagePoints:  [][]float64{{312, 2871}, {3604, 2702}, {3391, 344}, {498, 127}},
		FacadePoints: [][]float64{{0, 0}, {12, 0}, {12, 16}, {0, 16}},
	}

	rectified, err := facadeset.Rectify(photo)
	if err != nil {
		t.Fatal(err)
	}

	matrix := geo.Homography(rectified.Matrix)

	// The corners of one window, in pixels.
	window := make([]geo.Point2D, 0, 4)

	for _, px := range []geo.Point2D{{X: 900, Y: 1580}, {X: 1260, Y: 1574}, {X: 1256, Y: 1190}, {X: 904, Y: 1182}} {
		p, ok := matrix.Apply(px)
		if !ok {
			t.Fatalf("pixel %v has no place on the facade", px)
		}

		window = append(window, geo.Point2D{X: math.Round(p.X*1e6) / 1e6, Y: math.Round(p.Y*1e6) / 1e6})
	}

	golden.AssertJSONSnapshot(t, testdataPath(t, "facade-pilot", "rectification.golden.json"), map[string]any{
		"matrix": rectified.Matrix,
		"window": window,
	})
}

// pilotHouse is the pilot alone, without the block round it.
func pilotHouse(t *testing.T) string {
	t.Helper()

	raw, err := os.ReadFile(testdataPath(t, "facade-pilot", "block.geojson"))
	if err != nil {
		t.Fatal(err)
	}

	var collection struct {
		Features []json.RawMessage `json:"features"`
	}

	err = json.Unmarshal(raw, &collection)
	if err != nil {
		t.Fatal(err)
	}

	for _, feature := range collection.Features {
		if strings.Contains(string(feature), `"id": "pilot"`) {
			return string(feature)
		}
	}

	t.Fatal("the block holds no building called pilot")

	return ""
}

// pilotUnlinked computes at the same points with no facade link, with the
// given building or, for an empty one, none.
func pilotUnlinked(t *testing.T, standard, source, building string, at []results.ReceiverRecord) map[string]float64 {
	t.Helper()

	features := []string{source}
	if building != "" {
		features = append(features, building)
	}

	for _, r := range at {
		features = append(features, fmt.Sprintf(
			`{"type":"Feature","properties":{"id":%q,"kind":"receiver","height_m":%v},"geometry":{"type":"Point","coordinates":[%v,%v]}}`,
			r.ID, r.HeightM, r.X, r.Y,
		))
	}

	projectDir := facadeProject(t, facadeModel(features...))
	mustRunCLI(t, facadeRunArgs(projectDir, standard, "--receiver-mode", receiverModeCustom)...)

	_, resultsDir := facadeRunOutputs(t, projectDir)

	return pilotDayLevels(t, readReceiverTableJSON(t, filepath.Join(resultsDir, "receivers.json")).Records)
}

func pilotDayLevels(t *testing.T, records []results.ReceiverRecord) map[string]float64 {
	t.Helper()

	levels := make(map[string]float64, len(records))

	for _, r := range records {
		level, ok := r.Values["LrDay"]
		if !ok {
			t.Fatalf("row %q has no LrDay: %v", r.ID, r.Values)
		}

		levels[r.ID] = level
	}

	return levels
}

// The own-facade rule end to end (PLAN.md Priority 1 §1.9). With no other
// building, the street facade of a house is no different from open ground: its
// own facade neither reflects to its Immissionsorte nor shields them, up to
// the top storey, whose slab is the roof edge.
func TestFacadePilotAloneReadsFreeField(t *testing.T) {
	t.Parallel()

	for standard, source := range map[string]string{"rls19-road": pilotRoad, "schall03": pilotTrack} {
		t.Run(standard, func(t *testing.T) {
			t.Parallel()

			house := pilotHouse(t)

			var street []results.ReceiverRecord

			for _, r := range pilotRun(t, facadeProject(t, facadeModel(source, house)), standard) {
				if r.Facade.Edge == 1 {
					street = append(street, r)
				}
			}

			if len(street) != 15 {
				t.Fatalf("the street facade has %d points, want 3 stations on 5 storeys", len(street))
			}

			linked := pilotDayLevels(t, street)
			free := pilotUnlinked(t, standard, source, "", street)
			unlinked := pilotUnlinked(t, standard, source, house, street)

			for _, r := range street {
				if diff := linked[r.ID] - free[r.ID]; !(math.Abs(diff) <= 1e-6) {
					t.Errorf("%s: %+.6f dB over free field", r.ID, diff)
				}

				t.Logf("%s: %.3f dB, %+.3f dB with no facade link", r.ID, linked[r.ID], unlinked[r.ID]-linked[r.ID])
			}
		})
	}
}

// The levels of the whole block, at its windows. What is pinned is today's
// result to a hundredth of a decibel, not a conformance claim: the row's
// neighbours still reach these points through their own walls
// (docs/conformance/rls19-konformitaetserklaerung.md).
func TestFacadePilotLevels(t *testing.T) {
	t.Parallel()

	for standard, source := range map[string]string{"rls19-road": pilotRoad, "schall03": pilotTrack} {
		t.Run(standard, func(t *testing.T) {
			t.Parallel()

			projectDir := pilotProject(t, source)
			mustRunCLI(t, "--project", projectDir, "import", "--windows", testdataPath(t, "facade-pilot", "windows.csv"))

			levels := pilotDayLevels(t, pilotRun(t, projectDir, standard))
			for id, level := range levels {
				levels[id] = math.Round(level*100) / 100
			}

			golden.AssertJSONSnapshot(t, testdataPath(t, "facade-pilot", "levels-"+standard+".golden.json"), levels)
		})
	}
}
