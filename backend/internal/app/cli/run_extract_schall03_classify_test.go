package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Through the CLI: the road is left out, the run log says which, and the run
// completes.
func TestRunSchall03LeavesRoadsOutOfAMixedModel(t *testing.T) {
	t.Parallel()

	roads := make([]string, 0, 22)
	for i := range 22 {
		roads = append(roads, fmt.Sprintf(`
    {"type": "Feature",
     "properties": {"id": "road-%02d", "kind": "source", "source_type": "line", "highway": "residential", "lane_count": 2},
     "geometry": {"type": "LineString", "coordinates": [[0, %d], [200, %d]]}}`, i+1, 30+i, 30+i))
	}

	features := append([]string{rangierStreckeFeature, rangierReceiverFeatures}, roads...)
	projectDir := initRangierProject(t, features...)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, projectDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	wantIDs := make([]string, 0, 20)
	for i := range 20 {
		wantIDs = append(wantIDs, fmt.Sprintf("road-%02d", i+1))
	}

	want := "schall03_left_out_sources=22 ids=" + strings.Join(wantIDs, ",") + ",…"
	if !strings.Contains(string(logPayload), want) {
		t.Fatalf("run.log does not contain %q:\n%s", want, logPayload)
	}

	if strings.Contains(string(logPayload), "road-21") {
		t.Fatalf("run.log lists more than 20 left-out roads:\n%s", logPayload)
	}

	// A Strecke-only run writes no yard block, so the summary counts the
	// roads at its top level, and the report states them.
	summary := readRunSummaryMap(t, latestRunDir(t, projectDir))
	if got := summary["left_out_source_count"]; got != 22.0 {
		t.Errorf("left_out_source_count = %v, want 22", got)
	}

	mustRunCLI(t, "--project", projectDir, "export")

	report := readText(t, filepath.Join(latestExportBundleDir(t, projectDir), "report.md"))
	if !strings.Contains(report, "- Sources of other standards left out: 22") {
		t.Errorf("report.md does not state the left-out roads:\n%s", report)
	}
}

// A rail run over a model without roads logs no left-out line.
func TestRunSchall03LogsNoLeftOutSourcesWhenThereAreNone(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierReceiverFeatures)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, projectDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	if strings.Contains(string(logPayload), "schall03_left_out_sources") {
		t.Fatalf("run.log reports left-out roads where there are none:\n%s", logPayload)
	}

	if got, ok := readRunSummaryMap(t, latestRunDir(t, projectDir))["left_out_source_count"]; ok {
		t.Fatalf("run summary counts %v left-out sources where there are none", got)
	}
}
