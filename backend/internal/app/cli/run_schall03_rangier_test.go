package cli

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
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

// rangierRoadFeature is another standard's source, which a Schall 03 run
// leaves out and counts.
const rangierRoadFeature = `
    {"type": "Feature",
     "properties": {"id": "road", "kind": "source", "source_type": "line", "highway": "secondary", "traffic_day_pkw": 600},
     "geometry": {"type": "LineString", "coordinates": [[0, -40], [200, -40]]}}`

var rangierShareIndicators = []string{
	schall03.IndicatorLpAeqDayStrecke, schall03.IndicatorLpAeqNightStrecke,
	schall03.IndicatorLpAeqDayRangier, schall03.IndicatorLpAeqNightRangier,
}

// A yard run writes the Strecke and Rangier L_pAeq beside the totals, a
// silent share as the silence sentinel; its raster keeps the totals, its
// provenance names the order, and its run summary carries the yard: counts,
// the K_L each source is computed with, the notes, and how the chain is
// checked.
func TestRunSchall03WritesTheYardSharesAndSummary(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierYardFeatures, rangierRoadFeature)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03",
		"--param", "grid_resolution_m=50", "--param", "grid_padding_m=0")

	runDir := latestRunDir(t, projectDir)

	wantOrder := append([]string{schall03.IndicatorLrDay, schall03.IndicatorLrNight}, rangierShareIndicators...)

	table := readReceiverTableJSON(t, filepath.Join(runDir, "results", "receivers.json"))
	if !slices.Equal(table.IndicatorOrder, wantOrder) {
		t.Fatalf("indicator order %v, want %v", table.IndicatorOrder, wantOrder)
	}

	for _, record := range table.Records {
		values := record.Values
		if values[schall03.IndicatorLpAeqDayStrecke] != -999 || values[schall03.IndicatorLpAeqNightStrecke] != -999 {
			t.Fatalf("receiver %s: a yard-only run's Strecke share is %v, want the silence sentinel", record.ID, values)
		}

		if values[schall03.IndicatorLpAeqDayRangier] != values[schall03.IndicatorLrDay] ||
			values[schall03.IndicatorLpAeqNightRangier] != values[schall03.IndicatorLrNight] {
			t.Fatalf("receiver %s: a yard-only run's L_r is not its yard share: %v", record.ID, values)
		}
	}

	csvHeader := readFirstLine(t, filepath.Join(runDir, "results", "receivers.csv"))
	if want := "id,x,y,height_m," + strings.Join(wantOrder, ","); csvHeader != want {
		t.Errorf("csv header %q, want %q", csvHeader, want)
	}

	var raster struct {
		BandNames []string `json:"band_names"`
	}

	readJSONInto(t, filepath.Join(runDir, "results", schall03.StandardID+".json"), &raster)

	if !slices.Equal(raster.BandNames, []string{schall03.IndicatorLrDay, schall03.IndicatorLrNight}) {
		t.Errorf("raster bands %v; the raster keeps the totals", raster.BandNames)
	}

	var provenance struct {
		Metadata map[string]string `json:"metadata"`
	}

	readJSONInto(t, filepath.Join(runDir, "provenance.json"), &provenance)

	if got := provenance.Metadata["indicator_order"]; got != strings.Join(wantOrder, ",") {
		t.Errorf("provenance indicator_order %q", got)
	}

	summary := readRunSummary(t, filepath.Join(runDir, "results", "run-summary.json"))

	yard, ok := summary["schall03_rangier"].(map[string]any)
	if !ok {
		t.Fatalf("run summary carries no schall03_rangier: %v", summary)
	}

	if yard["verification"] != "checked by hand calculation only" {
		t.Errorf("verification %v", yard["verification"])
	}

	for key, want := range map[string]float64{
		"source_count": 4, "movement_track_count": 1, "no_contribution_db": -999,
	} {
		if yard[key] != want {
			t.Errorf("%s = %v, want %v", key, yard[key], want)
		}
	}

	// The road left out is counted once, at the top level, as on a run
	// without a yard; the yard block does not repeat it.
	if got := summary["left_out_source_count"]; got != 1.0 {
		t.Errorf("left_out_source_count = %v, want 1", got)
	}

	if got, ok := yard["left_out_source_count"]; ok {
		t.Errorf("schall03_rangier repeats the left-out count: %v", got)
	}

	kinds, _ := yard["sources_by_kind"].(map[string]any)
	for kind, want := range map[string]float64{"kurvenfahrgeraeusch": 1, "abdruecken": 1, "anreissen_abbremsen": 1, "gleisbremse": 1} {
		if kinds[kind] != want {
			t.Errorf("sources_by_kind %v", kinds)
		}
	}

	corrections, _ := yard["corrections"].([]any)
	if len(corrections) != 4 {
		t.Fatalf("corrections %v", yard["corrections"])
	}

	wantKL := map[string]float64{"yard-curve": 6, "yard-push": 0, "yard-anreissen": 6, "yard-brake": 0}

	for _, entry := range corrections {
		correction, _ := entry.(map[string]any)

		id, _ := correction["source_id"].(string)
		if correction["k_l_db"] != wantKL[id] || correction["k_la_db"] != 0.0 {
			t.Errorf("correction %v, want K_L %v", correction, wantKL[id])
		}
	}

	notes, _ := yard["notes"].([]any)
	if len(notes) != 3 {
		t.Errorf("notes %v", yard["notes"])
	}
}

// A Strecke beside a yard: both shares carry a level, and the totals are
// Gl. 35/36 with K_S = 0 on the Strecke share.
func TestRunSchall03WritesBothSharesOfAStreckeBesideAYard(t *testing.T) {
	t.Parallel()

	mixed := runRangierCustomReceivers(t, rangierStreckeFeature, rangierYardFeatures, rangierReceiverFeatures)

	for id, values := range mixed {
		for _, pair := range [][3]string{
			{schall03.IndicatorLrDay, schall03.IndicatorLpAeqDayStrecke, schall03.IndicatorLpAeqDayRangier},
			{schall03.IndicatorLrNight, schall03.IndicatorLpAeqNightStrecke, schall03.IndicatorLpAeqNightRangier},
		} {
			strecke, rangier := values[pair[1]], values[pair[2]]
			if !(strecke > 0) || !(rangier > 0) {
				t.Fatalf("receiver %s: shares %v / %v, want both to carry a level", id, strecke, rangier)
			}

			gl35 := 10 * math.Log10(math.Pow(10, 0.1*rangier)+math.Pow(10, 0.1*strecke))
			if math.Abs(values[pair[0]]-gl35) > 1e-9 {
				t.Errorf("receiver %s %s = %v, Gl. 35/36 of its shares %v", id, pair[0], values[pair[0]], gl35)
			}
		}
	}
}

// A Strecke-only run writes what it always wrote: two indicators, no yard in
// its summary, the Strecke order in its provenance, and a report that says
// nothing of a yard.
func TestRunSchall03StreckeOnlyWritesNoYard(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierRoadFeature, rangierReceiverFeatures)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	runDir := latestRunDir(t, projectDir)

	table := readReceiverTableJSON(t, filepath.Join(runDir, "results", "receivers.json"))
	if !slices.Equal(table.IndicatorOrder, []string{schall03.IndicatorLrDay, schall03.IndicatorLrNight}) {
		t.Errorf("indicator order %v", table.IndicatorOrder)
	}

	summary := readRunSummary(t, filepath.Join(runDir, "results", "run-summary.json"))
	if _, ok := summary["schall03_rangier"]; ok {
		t.Errorf("a Strecke-only run summary carries a yard: %v", summary["schall03_rangier"])
	}

	var provenance struct {
		Metadata map[string]string `json:"metadata"`
	}

	readJSONInto(t, filepath.Join(runDir, "provenance.json"), &provenance)

	if got := provenance.Metadata["indicator_order"]; got != "LrDay,LrNight" {
		t.Errorf("provenance indicator_order %q", got)
	}

	mustRunCLI(t, "--project", projectDir, "export")

	report := readText(t, filepath.Join(latestExportBundleDir(t, projectDir), "report.md"))
	if strings.Contains(report, "Umschlagbahnhof") || strings.Contains(report, "hand calculation") || strings.Contains(report, "LpAeq") {
		t.Errorf("a Strecke-only report mentions a yard:\n%s", report)
	}
}

// The report of a yard run shows the shares beside L_r, how they combine, the
// counts, the K_L each source is computed with, the notes, and that the chain
// is checked by hand calculation only. The road the run left out is stated
// once, beside the source count, not again in the yard section.
func TestExportReportsAYardRun(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierYardFeatures, rangierRoadFeature, rangierReceiverFeatures)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")
	mustRunCLI(t, "--project", projectDir, "export")

	bundleDir := latestExportBundleDir(t, projectDir)

	report := readText(t, filepath.Join(bundleDir, "report.md"))
	for _, want := range []string{
		"## Schall 03 Rangier- und Umschlagbahnhof",
		"checked by hand calculation only",
		"Gl. 35/36",
		"K_S = 0 dB on the Strecke share only",
		"| LpAeqDayStrecke | dB |",
		"| LpAeqNightRangier | dB |",
		"- Rangier sources: 4",
		"- Yard movement tracks: 1",
		"| yard-curve | kurvenfahrgeraeusch | 4 | 6 | 0 |",
		"| yard-brake | gleisbremse | none | 0 | 0 |",
		"`" + schall03.RangierNoteGummiwalkNoKL + "`",
		"at the given 5 km/h",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report.md does not contain %q:\n%s", want, report)
		}
	}

	for _, name := range []string{"report.html", "report.typ", "report-context.json"} {
		if text := readText(t, filepath.Join(bundleDir, name)); !strings.Contains(text, "checked by hand calculation only") {
			t.Errorf("%s does not state how the yard chain is checked", name)
		}
	}

	if !strings.Contains(report, "- Sources of other standards left out: 1\n") {
		t.Errorf("report.md does not state the left-out road:\n%s", report)
	}

	for _, name := range []string{"report.md", "report.html", "report.typ"} {
		if n := strings.Count(readText(t, filepath.Join(bundleDir, name)), "Sources of other standards left out"); n != 1 {
			t.Errorf("%s states the left-out count %d times, want once", name, n)
		}
	}
}

func readFirstLine(t *testing.T, path string) string {
	t.Helper()

	line, _, _ := strings.Cut(readText(t, path), "\n")

	return strings.TrimRight(line, "\r")
}

func readText(t *testing.T, path string) string {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(payload)
}

func readJSONInto(t *testing.T, path string, into any) {
	t.Helper()

	err := json.Unmarshal([]byte(readText(t, path)), into)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
