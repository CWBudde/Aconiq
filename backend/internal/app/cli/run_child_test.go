package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/api/httpv1"
	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/runestimate"
)

// askChild runs `aconiq run --child` in this process and returns its answer and
// the error the command ended with. The answer is all of stdout.
func askChild(t *testing.T, projectDir string, stdin string) (run.ChildResponse, error) {
	t.Helper()

	var stdout bytes.Buffer

	cmd := newRootCommand(&app{})
	cmd.SetArgs([]string{"--project", projectDir, "run", "--child"})
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&stdout)
	cmd.SetErr(io.Discard)

	cmdErr := cmd.ExecuteContext(t.Context())

	response, err := run.DecodeChildResponse(&stdout)
	if err != nil {
		t.Fatalf("stdout is not one response: %v", err)
	}

	return response, cmdErr
}

func childRequestJSON(t *testing.T, request run.ChildRequest) string {
	t.Helper()

	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}

	return string(encoded)
}

func TestRunChildAnswersARequest(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(facadeHouses, facadeRoad, facadeReceiver("r1", "")))

	request := run.ChildRequest{Run: run.NewRequest(), Estimate: true}
	request.Run.StandardID = "rls19-road"
	request.Run.ReceiverMode = run.ReceiverModeCustom

	response, err := askChild(t, projectDir, childRequestJSON(t, request))
	if err != nil {
		t.Fatalf("estimate: %v", err)
	}

	var estimate runestimate.Estimate

	err = json.Unmarshal(response.Estimate, &estimate)
	if err != nil || !estimate.Available || projectRunCount(t, projectDir) != 0 {
		t.Fatalf("estimate %s (%v), want one and no run", response.Estimate, err)
	}

	request.Estimate = false
	request.Run.RunID = "run-of-a-child"

	response, err = askChild(t, projectDir, childRequestJSON(t, request))
	if err != nil || response.Result == nil {
		t.Fatalf("run answered %+v (%v)", response, err)
	}

	_, proj := loadProjectManifest(t, projectDir)
	if len(proj.Runs) != 1 || proj.Runs[0].ID != "run-of-a-child" || response.Result.RunID != "run-of-a-child" ||
		response.Result.Status != project.RunStatusCompleted || response.Result.OutputHash == "" {
		t.Fatalf("answered %+v, manifest records %+v", response.Result, proj.Runs)
	}
}

// A failure is answered with its own kind and text and is also the command's
// error, so it is logged and sets the exit status.
func TestRunChildAnswersAFailure(t *testing.T) {
	t.Parallel()

	projectDir := facadeProject(t, facadeModel(facadeHouses, facadeRoad))

	unknown := run.ChildRequest{Run: run.NewRequest()}
	unknown.Run.StandardID = "nope"

	missing := run.ChildRequest{Run: run.NewRequest()}
	missing.Run.ModelPath = "missing.geojson"

	for name, testCase := range map[string]struct {
		stdin string
		kind  domainerrors.Kind
	}{
		"unknown standard": {childRequestJSON(t, unknown), domainerrors.KindUserInput},
		"missing model":    {childRequestJSON(t, missing), domainerrors.KindNotFound},
		"no request":       {"", domainerrors.KindInternal},
	} {
		response, err := askChild(t, projectDir, testCase.stdin)
		if err == nil || response.Error == nil || response.Error.Kind != testCase.kind || response.Error.Message != err.Error() {
			t.Errorf("%s: answered %+v, command error %v", name, response.Error, err)
		}
	}
}

// Through the API and a real child process: a refusal comes back as a 400 in
// the run command's words, for a run and an estimate alike.
func TestAPIAnswersAChildsRefusal(t *testing.T) {
	// The stand-in makes this test binary the child. t.Setenv rules out
	// t.Parallel.
	t.Setenv(cliStandInEnv, "1")

	projectDir := facadeProject(t, facadeModel(facadeHouses, facadeRoad))
	store, _ := loadProjectManifest(t, projectDir)
	handler := httpv1.NewHandler(store, nil)

	for _, path := range []string{"/api/v1/runs", "/api/v1/runs/estimate"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"standard_id":"rls19-road","params":{"nope":"1"}}`))
		req.Host = "127.0.0.1:8080"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(httpv1.ClientHeaderName, "run-child-test")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `cli.run: unknown run parameter \"nope\"`) {
			t.Errorf("POST %s: status %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}
