package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// The synthetic yard below lies on a local grid near the origin: no real site.
//
// rangierYardFeatures are the yard's own sources. The Gummiwalkbremse stands
// apart from every line, at (300, 150), so an auto grid that ignored point
// sources would stop short of it.
const rangierYardFeatures = `
    {"type": "Feature",
     "properties": {"id": "yard-track", "kind": "source", "source_type": "line",
       "schall03_yard_movements": true,
       "schall03_operations": [{"zugart": "Gueterzug-E-Lok", "trains_per_hour_day": 3, "trains_per_hour_night": 2}]},
     "geometry": {"type": "LineString", "coordinates": [[0, 100], [200, 100]]}},
    {"type": "Feature",
     "properties": {"id": "yard-curve", "kind": "source", "source_type": "line",
       "schall03_yard_kind": "kurvenfahrgeraeusch",
       "schall03_yard_events_per_hour_day": 30, "schall03_yard_events_per_hour_night": 20},
     "geometry": {"type": "LineString", "coordinates": [[0, 120], [100, 130], [200, 120]]}},
    {"type": "Feature",
     "properties": {"id": "yard-push", "kind": "source", "source_type": "line",
       "schall03_yard_kind": "abdruecken", "schall03_yard_fz": 8, "schall03_yard_speed_kph": 5,
       "schall03_yard_events_per_hour_day": 2, "schall03_yard_events_per_hour_night": 2},
     "geometry": {"type": "LineString", "coordinates": [[0, 140], [120, 140]]}},
    {"type": "Feature",
     "properties": {"id": "yard-anreissen", "kind": "source", "source_type": "line",
       "schall03_yard_kind": "anreissen_abbremsen",
       "schall03_yard_events_per_hour_day": 4, "schall03_yard_events_per_hour_night": 4},
     "geometry": {"type": "LineString", "coordinates": [[20, 110], [180, 110]]}},
    {"type": "Feature",
     "properties": {"id": "yard-brake", "kind": "source", "source_type": "point",
       "schall03_yard_kind": "gleisbremse", "schall03_yard_brake": "gummiwalkbremse",
       "schall03_yard_events_per_hour_day": 10, "schall03_yard_events_per_hour_night": 8},
     "geometry": {"type": "Point", "coordinates": [300, 150]}},
    {"type": "Feature",
     "properties": {"id": "traced-twice", "kind": "source", "source_type": "line", "review_status": "rejected"},
     "geometry": {"type": "LineString", "coordinates": [[0, 0], [10, 0]]}}`

// rangierStreckeFeature is a Strecke beside the yard.
const rangierStreckeFeature = `
    {"type": "Feature",
     "properties": {"id": "strecke", "kind": "source", "source_type": "line",
       "schall03_strecke_max_kph": 120,
       "schall03_operations": [{"zugart": "Nahverkehrszug-ET", "trains_per_hour_day": 4, "trains_per_hour_night": 1}]},
     "geometry": {"type": "LineString", "coordinates": [[0, 0], [200, 0]]}}`

// rangierReceiverFeatures stand between the Strecke and the yard, and beyond.
const rangierReceiverFeatures = `
    {"type": "Feature", "properties": {"id": "between", "kind": "receiver", "height_m": 4},
     "geometry": {"type": "Point", "coordinates": [100, 60]}},
    {"type": "Feature", "properties": {"id": "beyond", "kind": "receiver", "height_m": 4},
     "geometry": {"type": "Point", "coordinates": [100, 220]}}`

func writeRangierModel(t *testing.T, dir string, features ...string) string {
	t.Helper()

	path := filepath.Join(dir, "model.geojson")

	payload := `{"type": "FeatureCollection", "features": [` + strings.Join(features, ",") + `]}`

	err := os.WriteFile(path, []byte(payload), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	return path
}

func initRangierProject(t *testing.T, features ...string) string {
	t.Helper()

	projectDir := t.TempDir()
	modelPath := writeRangierModel(t, t.TempDir(), features...)

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Rangier", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)

	return projectDir
}

// A yard with no Strecke runs end to end: the engine resolves to the normative
// chain, the auto grid spans every yard source, point ones included, and the
// run log carries the notes on the readings the run rests on.
func TestRunSchall03ComputesAYardOnlyModel(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierYardFeatures)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03",
		"--param", "grid_resolution_m=25", "--param", "grid_padding_m=0")

	runDir := latestRunDir(t, projectDir)

	_, _, maxX, maxY := receiverTableBounds(t, filepath.Join(runDir, "results", "receivers.csv"))
	if maxX < 300 || maxY < 150 {
		t.Errorf("auto grid reaches (%g, %g); it must span the Gleisbremse at (300, 150)", maxX, maxY)
	}

	logPayload, err := os.ReadFile(filepath.Join(runDir, "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	runLog := string(logPayload)
	for _, want := range []string{
		"schall03_engine=" + schall03.EngineNormative,
		"schall03_rangier_sources=4 rangier_tracks=1",
		"source=yard-brake code=" + schall03.RangierNoteGummiwalkNoKL,
		"source=yard-anreissen code=" + schall03.RangierNoteAnreissenUnscaled,
		"source=yard-push code=" + schall03.RangierNoteAbdrueckenSpeed,
		"at the given 5 km/h",
	} {
		if !strings.Contains(runLog, want) {
			t.Errorf("run.log does not contain %q:\n%s", want, runLog)
		}
	}

	table := readReceiverTableJSON(t, filepath.Join(runDir, "results", "receivers.json"))
	if len(table.Records) == 0 {
		t.Fatal("no receiver records")
	}

	for _, record := range table.Records {
		if !(record.Values[schall03.IndicatorLrDay] > 0) {
			t.Fatalf("receiver %s has no day level from the yard: %v", record.ID, record.Values)
		}
	}
}

// A Strecke and a yard run together, and the yard's sources reach the
// receivers: dropping them lowers every level.
func TestRunSchall03ComputesAStreckeAndAYardTogether(t *testing.T) {
	t.Parallel()

	streckeOnly := runRangierCustomReceivers(t, rangierStreckeFeature, rangierReceiverFeatures)
	mixed := runRangierCustomReceivers(t, rangierStreckeFeature, rangierYardFeatures, rangierReceiverFeatures)

	for _, id := range []string{"between", "beyond"} {
		for _, indicator := range []string{schall03.IndicatorLrDay, schall03.IndicatorLrNight} {
			if !(mixed[id][indicator] > streckeOnly[id][indicator]+0.1) {
				t.Errorf("receiver %s %s: %.2f dB with the yard, %.2f dB without; the yard is not computed",
					id, indicator, mixed[id][indicator], streckeOnly[id][indicator])
			}
		}
	}
}

func runRangierCustomReceivers(t *testing.T, features ...string) map[string]map[string]float64 {
	t.Helper()

	projectDir := initRangierProject(t, features...)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	table := readReceiverTableJSON(t, filepath.Join(latestRunDir(t, projectDir), "results", "receivers.json"))

	levels := make(map[string]map[string]float64, len(table.Records))
	for _, record := range table.Records {
		levels[record.ID] = record.Values
	}

	return levels
}

// The estimate prices the yard's sources as the run computes them.
func TestRunSchall03EstimatesAYardOnlyModel(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierYardFeatures)

	out := runCLIOutput(t, "--project", projectDir, "--json", "run", "--standard", "schall03",
		"--param", "grid_resolution_m=50", "--estimate", "--estimate-budget", "100ms")

	var payload struct {
		Estimate runestimate.Estimate `json:"estimate"`
	}

	err := json.Unmarshal([]byte(out), &payload)
	if err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}

	if !payload.Estimate.Available || payload.Estimate.Inputs == nil ||
		payload.Estimate.Inputs.Receivers == 0 || payload.Estimate.Inputs.Units == 0 {
		t.Fatalf("estimate of a yard-only model: %s", out)
	}
}

// No silent skip, through the CLI: a source the normative chain cannot compute
// fails the run by name, and a refused Rangier source does too.
func TestRunSchall03RefusesSourcesItCannotCompute(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		feature string
		want    []string
	}{
		"a source with no Schall 03 data": {
			`{"type": "Feature", "properties": {"id": "mystery", "kind": "source", "source_type": "line"},
			  "geometry": {"type": "LineString", "coordinates": [[0, 50], [50, 50]]}}`,
			[]string{`"mystery"`, "schall03_operations", "schall03_yard_kind"},
		},
		"a road that is marked as rail": {
			`{"type": "Feature", "properties": {"id": "tram-street", "kind": "source", "source_type": "line",
			  "highway": "tertiary", "rail_train_class": "tram"},
			  "geometry": {"type": "LineString", "coordinates": [[0, 50], [50, 50]]}}`,
			[]string{`"tram-street"`, "highway", "rail_train_class"},
		},
		"a Rangier source with a user K_L": {
			`{"type": "Feature", "properties": {"id": "loud", "kind": "source", "source_type": "point",
			  "schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_kl": 0,
			  "schall03_yard_events_per_hour_day": 1, "schall03_yard_events_per_hour_night": 1},
			  "geometry": {"type": "Point", "coordinates": [50, 50]}}`,
			[]string{`"loud"`, "schall03_yard_kl"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			projectDir := initRangierProject(t, rangierStreckeFeature, testCase.feature, rangierReceiverFeatures)

			err := runCLI("--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")
			if err == nil {
				t.Fatal("expected the run to be refused")
			}

			for _, want := range testCase.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

// A run that computes a yard is stamped as one, in provenance.json and in the
// run summary; a Strecke run beside it keeps the Strecke stamp.
func TestRunSchall03StampsAYardRunAsOne(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		features     []string
		wantModel    string
		wantBoundary string
	}{
		"Strecke only": {
			[]string{rangierStreckeFeature, rangierReceiverFeatures},
			schall03.NormativeModelVersion, schall03.ComplianceBoundaryNormative,
		},
		"Strecke and yard": {
			[]string{rangierStreckeFeature, rangierYardFeatures, rangierReceiverFeatures},
			schall03.NormativeRangierModelVersion, schall03.ComplianceBoundaryNormativeRangier,
		},
		"a yard movement track alone": {
			[]string{rangierMovementOnlyFeature, rangierReceiverFeatures},
			schall03.NormativeRangierModelVersion, schall03.ComplianceBoundaryNormativeRangier,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			projectDir := initRangierProject(t, testCase.features...)
			mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

			runDir := latestRunDir(t, projectDir)

			var provenance struct {
				Metadata map[string]string `json:"metadata"`
			}

			payload, err := os.ReadFile(filepath.Join(runDir, "provenance.json"))
			if err != nil {
				t.Fatalf("read provenance: %v", err)
			}

			err = json.Unmarshal(payload, &provenance)
			if err != nil {
				t.Fatalf("decode provenance: %v", err)
			}

			summary := readRunSummary(t, filepath.Join(runDir, "results", "run-summary.json"))

			for where, got := range map[string][2]any{
				"provenance.json":  {provenance.Metadata["model_version"], provenance.Metadata["compliance_boundary"]},
				"run-summary.json": {summary["model_version"], summary["compliance_boundary"]},
			} {
				if got[0] != testCase.wantModel || got[1] != testCase.wantBoundary {
					t.Errorf("%s stamps %v / %v, want %s / %s", where, got[0], got[1], testCase.wantModel, testCase.wantBoundary)
				}
			}
		})
	}
}

// rangierMovementOnlyFeature is a yard movement track and nothing else of a
// yard.
const rangierMovementOnlyFeature = `
    {"type": "Feature",
     "properties": {"id": "yard-track", "kind": "source", "source_type": "line",
       "schall03_yard_movements": true,
       "schall03_operations": [{"zugart": "Gueterzug-E-Lok", "trains_per_hour_day": 3, "trains_per_hour_night": 2}]},
     "geometry": {"type": "LineString", "coordinates": [[0, 100], [200, 100]]}}`
