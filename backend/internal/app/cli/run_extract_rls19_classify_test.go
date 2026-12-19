package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/roadrail"
)

// rls19MixedModelFeatures is a road, an OSM rail line, a Schall 03 Rangier
// point source and a rail area: everything but the road is left out, the
// point and the area before the source-type and Parkplatz checks would refuse
// them.
const rls19MixedModelFeatures = `[
	{"id": "road", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 0], [100, 0]], "properties": {"highway": "residential"}},
	{"id": "rail", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 50], [100, 50]], "properties": {"railway": "rail"}},
	{"id": "retarder", "kind": "source", "source_type": "point", "geometry_type": "Point",
	 "coordinates": [50, 80], "properties": {"schall03_yard_kind": "gleisbremse"}},
	{"id": "yard", "kind": "source", "source_type": "area", "geometry_type": "Polygon",
	 "coordinates": [[[0, 100], [100, 100], [100, 150], [0, 150], [0, 100]]], "properties": {"rail_track_type": "ballasted"}}
]`

func TestExtractRLS19RoadSourcesLeavesRailSourcesOut(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, rls19MixedModelFeatures)

	sources, _, err := extractRLS19RoadSources(model, laneCountTestOptions(), []string{"line", "area"})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}

	if len(sources) != 1 || sources[0].ID != "road" {
		t.Fatalf("sources %+v; want the road alone", sources)
	}

	parking, _, err := extractRLS19ParkingSources(model)
	if err != nil {
		t.Fatalf("extract parking: %v", err)
	}

	if len(parking) != 0 {
		t.Fatalf("parking sources %+v; want none, the rail area left out", parking)
	}

	leftOut, err := roadrail.RLS19LeftOut(model)
	if err != nil || strings.Join(leftOut, ",") != "rail,retarder,yard" {
		t.Fatalf("left out %v (%v); want rail,retarder,yard", leftOut, err)
	}
}

func TestExtractRLS19RoadSourcesRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[
	{"id": "tram-street", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 40], [100, 40]], "properties": {"highway": "tertiary", "railway": "tram"}}
]`)

	_, _, err := extractRLS19RoadSources(model, laneCountTestOptions(), []string{"line"})
	if err == nil {
		t.Fatal("a feature with road and rail markers was not refused")
	}

	for _, want := range []string{`"tram-street"`, "highway", "railway"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

const rls19RoadFeature = `
    {"type": "Feature",
     "properties": {"id": "road", "kind": "source", "source_type": "line", "highway": "residential"},
     "geometry": {"type": "LineString", "coordinates": [[0, 0], [200, 0]]}}`

const rls19ReceiverFeatures = `
    {"type": "Feature", "properties": {"id": "near", "kind": "receiver", "height_m": 4},
     "geometry": {"type": "Point", "coordinates": [100, 25]}},
    {"type": "Feature", "properties": {"id": "far", "kind": "receiver", "height_m": 4},
     "geometry": {"type": "Point", "coordinates": [100, 120]}}`

// Through the CLI: the rail lines are left out, the run log says which, and
// the levels are those of the road alone.
func TestRunRLS19LeavesRailLinesOutOfAMixedModel(t *testing.T) {
	t.Parallel()

	rails := make([]string, 0, 22)
	for i := range 22 {
		rails = append(rails, fmt.Sprintf(`
    {"type": "Feature",
     "properties": {"id": "rail-%02d", "kind": "source", "source_type": "line", "railway": "rail"},
     "geometry": {"type": "LineString", "coordinates": [[0, %d], [200, %d]]}}`, i+1, 50+i, 50+i))
	}

	mixedDir := initRangierProject(t, append([]string{rls19RoadFeature, rls19ReceiverFeatures}, rails...)...)
	roadDir := initRangierProject(t, rls19RoadFeature, rls19ReceiverFeatures)

	for _, dir := range []string{mixedDir, roadDir} {
		mustRunCLI(t, "--project", dir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")
	}

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, mixedDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	wantIDs := make([]string, 0, 20)
	for i := range 20 {
		wantIDs = append(wantIDs, fmt.Sprintf("rail-%02d", i+1))
	}

	want := "rls19_left_out_sources=22 ids=" + strings.Join(wantIDs, ",") + ",…"
	if !strings.Contains(string(logPayload), want) {
		t.Fatalf("run.log does not contain %q:\n%s", want, logPayload)
	}

	if strings.Contains(string(logPayload), "rail-21") {
		t.Fatalf("run.log lists more than 20 left-out rail lines:\n%s", logPayload)
	}

	if !strings.Contains(string(logPayload), "rls19_road_sources=1") {
		t.Fatalf("run.log does not count the road alone:\n%s", logPayload)
	}

	mixed, err := os.ReadFile(filepath.Join(latestRunDir(t, mixedDir), "results", "receivers.csv"))
	if err != nil {
		t.Fatalf("read mixed receivers: %v", err)
	}

	roadOnly, err := os.ReadFile(filepath.Join(latestRunDir(t, roadDir), "results", "receivers.csv"))
	if err != nil {
		t.Fatalf("read road receivers: %v", err)
	}

	if string(mixed) != string(roadOnly) {
		t.Fatalf("the mixed model's levels differ from the road's:\n%s\nwant\n%s", mixed, roadOnly)
	}

	// The summary counts them, and a run that left nothing out writes no
	// count, so its summary reads as it always has.
	for dir, want := range map[string]any{mixedDir: 22.0, roadDir: nil} {
		summary := readRunSummaryMap(t, latestRunDir(t, dir))
		if got := summary["left_out_source_count"]; got != want {
			t.Errorf("left_out_source_count = %v, want %v", got, want)
		}
	}
}

func readRunSummaryMap(t *testing.T, runDir string) map[string]any {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join(runDir, "results", "run-summary.json"))
	if err != nil {
		t.Fatalf("read run summary: %v", err)
	}

	var summary map[string]any

	err = json.Unmarshal(payload, &summary)
	if err != nil {
		t.Fatalf("decode run summary: %v", err)
	}

	return summary
}

// A road run over a model without rail lines logs no left-out line.
func TestRunRLS19LogsNoLeftOutSourcesWhenThereAreNone(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rls19RoadFeature, rls19ReceiverFeatures)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, projectDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	if strings.Contains(string(logPayload), "rls19_left_out_sources") {
		t.Fatalf("run.log reports left-out rail lines where there are none:\n%s", logPayload)
	}
}

// A feature marked as both road and rail is refused through the CLI too.
func TestRunRLS19RefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rls19ReceiverFeatures, `
    {"type": "Feature",
     "properties": {"id": "tram-street", "kind": "source", "source_type": "line", "highway": "tertiary", "railway": "tram"},
     "geometry": {"type": "LineString", "coordinates": [[0, 0], [200, 0]]}}`)

	err := runCLI("--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")
	if err == nil {
		t.Fatal("a run over a feature with road and rail markers was not refused")
	}

	// The words the kernel's reviewSources refuses it in, for a browser run.
	for _, want := range []string{"sources: run.sources: source feature \"tram-street\" carries road data (\"highway\") and rail data (\"railway\")"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
