package cli

import (
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/api/httpv1"
)

// apiChildFailure is one request whose refusal comes from the `aconiq run`
// child the API starts, and the whole answer to it.
type apiChildFailure struct {
	name    string
	project func(t *testing.T) string
	method  string
	path    string
	body    string

	status int
	// response is the response body, with the project directory as <project>.
	response string
}

func unevenLineProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(`
    {"type":"Feature","properties":{"id":"s1","kind":"source","source_type":"line"},
     "geometry":{"type":"LineString","coordinates":[[0,0,1],[100,0]]}}`))
}

func sunkenSourceProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(`
    {"type":"Feature","properties":{"id":"s1","kind":"source","source_type":"point","iso9613_source_height_m":-1},
     "geometry":{"type":"Point","coordinates":[0,0]}}`))
}

func roadProjectWithDamagedModel(t *testing.T) string {
	t.Helper()

	projectDir := roadProject(t)
	writeProjectFile(t, projectDir, ".noise/model/model.normalized.geojson", "{")

	return projectDir
}

func sourcelessProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(facadeHouses))
}

// Every answer is pinned to the byte, through a real child process.
func TestAPIAnswersToAChildsFailureStayTheSame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the pinned messages quote Unix paths and system errors")
	}

	// The stand-in makes this test binary the child. t.Setenv rules out
	// t.Parallel.
	t.Setenv(cliStandInEnv, "1")

	for _, tc := range apiChildFailures {
		t.Run(tc.name, func(t *testing.T) {
			projectDir := tc.project(t)
			store := openStore(t, projectDir)

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Host = "127.0.0.1:8080"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(httpv1.ClientHeaderName, "failure-behaviour-test")

			rec := httptest.NewRecorder()
			httpv1.NewHandler(store, nil).ServeHTTP(rec, req)

			response := strings.ReplaceAll(strings.TrimSuffix(rec.Body.String(), "\n"), projectDir, projectPlaceholder)
			if rec.Code != tc.status || response != tc.response {
				t.Errorf("got %d %s\nwant %d %s", rec.Code, response, tc.status, tc.response)
			}
		})
	}
}
