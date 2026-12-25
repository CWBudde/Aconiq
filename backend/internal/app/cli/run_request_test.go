package cli

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/app/config"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/standards/framework"
)

// A run needs a request, a store and a context, and nothing of a command: what
// it left behind is in the result, and the result agrees with the manifest and
// the files.
func TestARunNeedsOnlyARequest(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(facadeHouses, facadeRoad, facadeReceiver("r1", "")))
	store, _ := loadProjectManifest(t, projectDir)

	req := newRunRequest()
	req.StandardID = "rls19-road"
	req.ReceiverMode = receiverModeCustom
	req.RunID = "run-from-a-request"

	resolved, err := resolveRun(req)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	estimate, err := estimateRun(t.Context(), store, resolved, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("estimate: %v", err)
	}

	if !estimate.Available || estimate.StandardID != "rls19-road" {
		t.Fatalf("estimate = %+v, want one for rls19-road", estimate)
	}

	if count := projectRunCount(t, projectDir); count != 0 {
		t.Fatalf("the estimate created %d runs", count)
	}

	result, err := executeRun(t.Context(), store, resolved)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	_, proj := loadProjectManifest(t, projectDir)
	if len(proj.Runs) != 1 {
		t.Fatalf("project has %d runs, want 1", len(proj.Runs))
	}

	recorded := proj.Runs[0]
	if result.RunID != req.RunID || recorded.ID != req.RunID ||
		result.Status != recorded.Status || recorded.Status != project.RunStatusCompleted ||
		result.ScenarioID != recorded.ScenarioID || result.Standard != recorded.Standard {
		t.Fatalf("result = %+v, manifest records %+v", result, recorded)
	}

	if result.EvidenceTier != framework.EvidenceTierNormative || result.OutputHash == "" {
		t.Fatalf("result = %+v, want the normative tier and an output hash", result)
	}

	for _, path := range []string{result.ProvenancePath, filepath.Join(result.ResultsPath, "receivers.json")} {
		_, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("the result names a file that is not there: %v", err)
		}
	}
}

// The defaults fill the request in once, up front. A field emptied afterwards
// is judged as empty: `--standard ""` is refused, not run as the default.
func TestAnEmptiedRequestFieldIsNotDefaulted(t *testing.T) {
	t.Parallel()

	req := newRunRequest()

	_, err := resolveRun(req)
	if err != nil {
		t.Fatalf("the default request does not resolve: %v", err)
	}

	req.StandardID = ""

	_, err = resolveRun(req)
	if err == nil {
		t.Fatal("a request that names no standard resolved")
	}
}

// compare's own run is found by the id it was recorded under, over the model's
// receivers, and is logged like any other. The end-to-end compare test needs a
// licensed bundle, so the run is held here on its own.
func TestCompareRunsOverTheModelsReceivers(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierReceiverFeatures)
	store, _ := loadProjectManifest(t, projectDir)

	var logs bytes.Buffer

	a := &app{
		Config: config.Config{ProjectPath: projectDir, CacheDir: filepath.Join(projectDir, ".noise", "cache")},
		Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
	}

	result, err := executeCompareRun(t.Context(), a, store, compareRequest{
		scenarioID: "default",
		standardID: "schall03",
		rawParams:  []string{"schall03_engine=normative"},
	}, defaultModelPath)
	if err != nil {
		t.Fatalf("compare run: %v", err)
	}

	_, proj := loadProjectManifest(t, projectDir)
	if len(proj.Runs) != 1 || proj.Runs[0].ID != result.RunID || proj.Runs[0].ReceiverMode != receiverModeCustom {
		t.Fatalf("result names run %q, manifest records %+v", result.RunID, proj.Runs)
	}

	var event map[string]any

	err = json.Unmarshal(logs.Bytes(), &event)
	if err != nil {
		t.Fatalf("decode completion event %q: %v", logs.String(), err)
	}

	if event["msg"] != "run completed" || event["run_id"] != result.RunID {
		t.Fatalf("completion event = %v, want run %q", event, result.RunID)
	}
}
