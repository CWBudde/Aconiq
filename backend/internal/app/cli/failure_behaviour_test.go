package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/io/projectfs"
)

// cliFailure is one command that fails and everything a caller sees of it.
type cliFailure struct {
	name string
	// project makes the project directory. files are then written into it, by
	// their path relative to it.
	project func(t *testing.T) string
	files   map[string]string
	args    []string

	exit int
	// message is the whole error text, with the project directory as
	// <project> and the time of an export as <time>.
	message string
	// logged is what the run log of the failed run says before "run failed".
	// Empty means that the command left no run behind.
	logged string
	// stdout is empty for all but the commands that report and then fail.
	stdout string
}

// String is the row's outcome.
func (f cliFailure) String() string {
	return fmt.Sprintf("exit %d\nmessage %q\nlogged %q\nstdout %q", f.exit, f.message, f.logged, f.stdout)
}

const projectPlaceholder = "<project>"

// exportTime is the time an export bundle is named after.
var exportTime = regexp.MustCompile(`\d{8}T\d{6}Z`)

func bareDirectory(t *testing.T) string {
	t.Helper()

	return t.TempDir()
}

func emptyProject(t *testing.T) string {
	t.Helper()

	projectDir := t.TempDir()
	mustRunCLI(t, "--project", projectDir, "init", "--name", "Failure", "--crs", "EPSG:25832")

	return projectDir
}

func roadProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(facadeRoad))
}

func facadeModelProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(facadeRoad, facadeHouses))
}

func proposedReceiverProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(facadeRoad, facadeHouses, facadeReceiver("r1", facadeProperties("proposed"))))
}

func receiverProject(t *testing.T) string {
	t.Helper()

	return facadeProject(t, facadeModel(facadeRoad, facadeHouses, facadeReceiver("r1", "")))
}

// projectWithRun holds one completed run over listed receivers, "run-1", which
// therefore has no raster.
func projectWithRun(t *testing.T) string {
	t.Helper()

	projectDir := facadeProject(t, facadeModel(facadeRoad, facadeReceiver("r1", "")))
	mustRunCLI(t, facadeRunArgs(projectDir, "rls19-road", "--receiver-mode", "custom", "--run-id", "run-1")...)

	return projectDir
}

func projectWithRunAndDamagedTerrain(t *testing.T) string {
	t.Helper()

	projectDir := withDistantTerrain(t, projectWithRun(t))
	writeProjectFile(t, projectDir, storedTerrainPath, "damaged")

	return projectDir
}

// exposureProjectWithRun holds one completed beb-exposure run over several
// buildings.
func exposureProjectWithRun(t *testing.T) string {
	t.Helper()

	projectDir := t.TempDir()
	mustRunCLI(t, "--project", projectDir, "init", "--name", "Exposure", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", testdataPath(t, "phase16", "beb_model.geojson"))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "beb-exposure")

	return projectDir
}

func oneBuildingExposureProjectWithRun(t *testing.T) string {
	t.Helper()

	house, _, _ := strings.Cut(facadeHouses, "},\n    {\"type\":\"Feature\",\"properties\":{\"id\":\"b\"")

	projectDir := facadeProject(t, facadeModel(facadeRoad, house+"}"))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "beb-exposure")

	return projectDir
}

func projectWithDamagedResults(t *testing.T) string {
	t.Helper()

	projectDir := projectWithRun(t)
	writeProjectFile(t, projectDir, ".noise/runs/run-1/results/receivers.json", "{")

	return projectDir
}

func roadProjectWithoutItsTerrain(t *testing.T) string {
	t.Helper()

	projectDir := roadProjectWithDistantTerrain(t)

	err := os.Remove(filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath)))
	if err != nil {
		t.Fatalf("remove terrain: %v", err)
	}

	return projectDir
}

func roadProjectWithDamagedTerrain(t *testing.T) string {
	t.Helper()

	projectDir := roadProjectWithDistantTerrain(t)
	writeProjectFile(t, projectDir, storedTerrainPath, "damaged")

	return projectDir
}

func roadProjectWithDistantTerrain(t *testing.T) string {
	t.Helper()

	return withDistantTerrain(t, roadProject(t))
}

func schall03ProjectWithDistantTerrain(t *testing.T) string {
	t.Helper()

	return withDistantTerrain(t, initRangierProject(t, rangierStreckeFeature))
}

// withDistantTerrain imports a terrain that covers none of the model.
func withDistantTerrain(t *testing.T, projectDir string) string {
	t.Helper()

	path := filepath.Join(projectDir, "distant.tif")
	writeFlatGeoTIFF(t, path, 4, 4, 900000, 900000, 10, 50)
	mustRunCLI(t, "--project", projectDir, "import", "--terrain", path)

	return projectDir
}

func writeProjectFile(t *testing.T, projectDir, name, content string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(projectDir, filepath.FromSlash(name)), []byte(content), 0o600)
	if err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func openStore(t *testing.T, projectDir string) projectfs.Store {
	t.Helper()

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("open project: %v", err)
	}

	return store
}

// failureText is the error a failed command reported: the last log record's
// under --json, or all of stderr when the command failed before it had a
// logger.
func failureText(t *testing.T, stderr string) string {
	t.Helper()

	if !strings.HasPrefix(stderr, "{") {
		return strings.TrimSuffix(stderr, "\n")
	}

	records := jsonLogRecords(t, stderr)
	message, _ := records[len(records)-1]["error"].(string)

	return message
}

// failureLogged is the last line of the newest failed run's log before
// "run failed", without its time, or "" when no run failed.
func failureLogged(t *testing.T, projectDir string) string {
	t.Helper()

	proj, err := openStore(t, projectDir).Load()
	if err != nil || len(proj.Runs) == 0 || proj.Runs[len(proj.Runs)-1].Status != "failed" {
		return ""
	}

	payload, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(proj.Runs[len(proj.Runs)-1].LogPath)))
	if err != nil {
		t.Fatalf("read run log: %v", err)
	}

	before, _, _ := strings.Cut(string(payload), " run failed")
	lines := strings.Split(before, "\n")

	_, text, _ := strings.Cut(lines[len(lines)-2], " ")

	return text
}

// Every command fails through Execute, in a process of its own, so the exit
// code is the one a caller gets and the message is the one on its stderr.
func TestCLIFailuresKeepTheirMessageAndExitCode(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the pinned messages quote Unix paths and system errors")
	}

	for _, tc := range slices.Concat(cliRunFailures, cliModelFailures, cliOtherFailures) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			projectDir := tc.project(t)
			for name, content := range tc.files {
				writeProjectFile(t, projectDir, name, content)
			}

			stdout, stderr, exit := runAconiqChild(t, append([]string{"--project", projectDir, "--json"}, tc.args...)...)

			message := strings.ReplaceAll(failureText(t, stderr), projectDir, projectPlaceholder)
			message = exportTime.ReplaceAllString(message, "<time>")
			logged := strings.ReplaceAll(failureLogged(t, projectDir), projectDir, projectPlaceholder)

			got := cliFailure{exit: exit, message: message, logged: logged, stdout: stdout}
			want := cliFailure{exit: tc.exit, message: tc.message, logged: tc.logged, stdout: tc.stdout}

			if got.String() != want.String() {
				t.Errorf("got %s\n\nwant %s", got, want)
			}
		})
	}
}
