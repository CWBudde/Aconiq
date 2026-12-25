package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/app/run"
)

// roadSource is a road along y with the review_status given, "" for none: a
// source taken from plans or an import.
func roadSource(id string, y string, reviewStatus string) string {
	review := ""
	if reviewStatus != "" {
		review = `,"review_status":"` + reviewStatus + `","evidence":[{"kind":"orthophoto","licence":"CC-BY-4.0"}]`
	}

	return `
    {"type":"Feature","properties":{"id":"` + id + `","kind":"source","source_type":"line"` + review + `},
     "geometry":{"type":"LineString","coordinates":[[-100,` + y + `],[200,` + y + `]]}}`
}

const plainReceiver = `
    {"type":"Feature","properties":{"id":"r1","kind":"receiver","height_m":4},
     "geometry":{"type":"Point","coordinates":[5,30]}}`

func runSummary(t *testing.T, resultsDir string) map[string]any {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join(resultsDir, "run-summary.json"))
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

// A normative run over a source someone traced from imagery and nobody
// confirmed is refused before the run exists, and so is its estimate; the
// opt-in lifts both and records the count. A rejected source is not computed.
func TestProposedSourcesFollowTheGate(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(
		roadSource("traced", "-20", "proposed"), roadSource("gone", "-40", "rejected"), plainReceiver,
	))
	args := facadeRunArgs(projectDir, "rls19-road", "--receiver-mode", run.ReceiverModeCustom)

	requireErrorContaining(t, runCLI(args...), `"rls19-road" is normative`, "1 proposed source(s)", "--allow-unconfirmed")
	requireErrorContaining(t, runCLI(append(args, "--estimate", "--estimate-budget", "50ms")...), "1 proposed source(s)")

	if n := projectRunCount(t, projectDir); n != 0 {
		t.Fatalf("a refused run left %d runs", n)
	}

	mustRunCLI(t, append(args, "--allow-unconfirmed")...)

	metadata, resultsDir := facadeRunOutputs(t, projectDir)
	if metadata["source_proposed_count"] != "1" || metadata["source_rejected_count"] != "1" || metadata["allow_unconfirmed"] != "true" {
		t.Fatalf("provenance metadata = %v", metadata)
	}

	summary := runSummary(t, resultsDir)
	if summary["source_count"] != 1.0 || summary["source_proposed_count"] != 1.0 || summary["source_rejected_count"] != 1.0 {
		t.Fatalf("run summary = %v", summary)
	}
}

// Confirmed and unreviewed sources need no opt-in; a run over them records
// nothing new, and a rejected one is still left out.
func TestConfirmedSourcesRunWithoutTheOptIn(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(
		roadSource("checked", "-20", "confirmed"), roadSource("planned", "-30", ""),
		roadSource("gone", "-40", "rejected"), plainReceiver,
	))

	mustRunCLI(t, facadeRunArgs(projectDir, "rls19-road", "--receiver-mode", run.ReceiverModeCustom)...)

	metadata, resultsDir := facadeRunOutputs(t, projectDir)
	if metadata["source_proposed_count"] != "" || metadata["source_rejected_count"] != "1" || metadata["allow_unconfirmed"] != "" {
		t.Fatalf("provenance metadata = %v", metadata)
	}

	if summary := runSummary(t, resultsDir); summary["source_count"] != 2.0 {
		t.Fatalf("run summary = %v, want the two kept sources counted", summary)
	}
}

// tracedSource is a source line along y someone traced from imagery and nobody
// confirmed, carrying properties (a JSON object body without its braces).
func tracedSource(id string, y string, properties string) string {
	return `
    {"type":"Feature","properties":{"id":"` + id + `","kind":"source","source_type":"line",` + properties +
		`,"review_status":"proposed","evidence":[{"kind":"orthophoto","licence":"CC-BY-4.0"}]},
     "geometry":{"type":"LineString","coordinates":[[-100,` + y + `],[200,` + y + `]]}}`
}

// A rail line traced from imagery and nobody confirmed is no reason to refuse
// an RLS-19 run, which leaves it out: the gate and the proposed count cover
// the sources the run computes, and the rail line is counted as left out. A
// proposed road beside it is still refused, and counted alone.
func TestProposedSourcesAnRLS19RunLeavesOutAreNotGated(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(
		roadSource("checked", "-20", "confirmed"), tracedSource("traced-rail", "-60", `"railway":"rail"`), plainReceiver,
	))
	args := facadeRunArgs(projectDir, "rls19-road", "--receiver-mode", run.ReceiverModeCustom)

	mustRunCLI(t, append(args, "--estimate", "--estimate-budget", "50ms")...)
	mustRunCLI(t, args...)

	metadata, resultsDir := facadeRunOutputs(t, projectDir)
	if metadata["source_proposed_count"] != "" || metadata["allow_unconfirmed"] != "" {
		t.Fatalf("provenance metadata = %v, want no proposed source recorded", metadata)
	}

	summary := runSummary(t, resultsDir)
	if summary["left_out_source_count"] != 1.0 || summary["source_proposed_count"] != nil {
		t.Fatalf("run summary = %v, want the rail line left out and no proposed source", summary)
	}

	withRoad := facadeProject(t, facadeModel(
		roadSource("checked", "-20", "confirmed"), tracedSource("traced-rail", "-60", `"railway":"rail"`),
		tracedSource("traced-road", "-40", `"highway":"residential"`), plainReceiver,
	))
	requireErrorContaining(t, runCLI(facadeRunArgs(withRoad, "rls19-road", "--receiver-mode", run.ReceiverModeCustom)...),
		`"rls19-road" is normative`, "1 proposed source(s)")
}

// The mirror under a normative Schall 03 run: a road traced from imagery is
// left out, so it is not gated, and the run log names it as left out. A
// preview run, which leaves nothing out, is still refused over it.
func TestProposedSourcesANormativeSchall03RunLeavesOutAreNotGated(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierReceiverFeatures,
		tracedSource("traced-road", "40", `"highway":"residential","lane_count":2`))
	args := facadeRunArgs(projectDir, "schall03", "--receiver-mode", run.ReceiverModeCustom)

	requireErrorContaining(t, runCLI(append(args, "--param", "schall03_engine=preview")...),
		`"schall03" is normative`, "1 proposed source(s)")

	mustRunCLI(t, append(args, "--estimate", "--estimate-budget", "50ms")...)
	mustRunCLI(t, args...)

	metadata, resultsDir := facadeRunOutputs(t, projectDir)
	if metadata["source_proposed_count"] != "" || metadata["allow_unconfirmed"] != "" {
		t.Fatalf("provenance metadata = %v, want no proposed source recorded", metadata)
	}

	if summary := runSummary(t, resultsDir); summary["source_proposed_count"] != nil {
		t.Fatalf("run summary = %v, want no proposed source", summary)
	}

	logPayload, err := os.ReadFile(filepath.Join(filepath.Dir(resultsDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	if !strings.Contains(string(logPayload), "schall03_left_out_sources=1 ids=traced-road") {
		t.Fatalf("run.log does not name the road left out:\n%s", logPayload)
	}
}
