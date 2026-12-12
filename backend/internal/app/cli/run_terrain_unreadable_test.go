package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// storedTerrainPath is where the terrain a run reads lies, relative to the
// project, as the refusal has to name it.
const storedTerrainPath = ".noise/model/terrain.tif"

// terrainProject is a project with a model and an imported terrain. damage is
// then let loose on the stored file.
func terrainProject(t *testing.T, damage func(t *testing.T, path string)) string {
	t.Helper()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(schall03GroundModelJSON(110)), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Terrain", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath, "--terrain", writeSlopeDTM(t, projectDir, 40))

	damage(t, filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath)))

	return projectDir
}

// failCLI runs a command that must fail, ends it as Execute does, and returns
// what it wrote to stdout and to stderr with its error.
func failCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cmd := newRootCommand()
	cmd.SetArgs(args)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	err := cmd.Execute()
	if err == nil {
		t.Fatalf("aconiq %v succeeded:\n%s", args, stdout.String())
	}

	state, ok := stateFromCommand(cmd)
	if !ok {
		t.Fatalf("aconiq %v failed before it had a logger: %v", args, err)
	}

	state.Run.End(err)

	return stdout.String(), stderr.String(), err
}

// A project whose terrain cannot be read is refused, by the run and by its
// estimate in the same words, before a run exists. Computed without the
// terrain, the levels would be those of a project that has none, and look like
// the levels of the site.
func TestRunRefusesATerrainItCannotRead(t *testing.T) {
	t.Parallel()

	overwrite := func(data []byte) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()

			err := os.WriteFile(path, data, 0o600)
			if err != nil {
				t.Fatalf("damage terrain: %v", err)
			}
		}
	}

	cases := []struct {
		name   string
		damage func(*testing.T, string)
		kind   domainerrors.Kind
		exit   int
		reason string
	}{
		{
			name: "missing", kind: domainerrors.KindNotFound, exit: 2, reason: "no such file",
			damage: func(t *testing.T, path string) {
				t.Helper()

				err := os.Remove(path)
				if err != nil {
					t.Fatalf("remove terrain: %v", err)
				}
			},
		},
		{
			name: "garbage", kind: domainerrors.KindValidation, exit: 2, reason: "invalid TIFF byte order",
			damage: overwrite([]byte("not a GeoTIFF at all")),
		},
		{
			name: "refused raster type", kind: domainerrors.KindValidation, exit: 2, reason: "GTRasterTypeGeoKey value 3",
			damage: func(t *testing.T, path string) {
				t.Helper()

				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read terrain: %v", err)
				}

				// The key as the exporter writes it, RasterPixelIsArea.
				key := []byte{0x01, 0x04, 0, 0, 1, 0, 1, 0}

				at := bytes.Index(data, key)
				if at < 0 {
					t.Fatal("the stored terrain has no GTRasterTypeGeoKey to change")
				}

				data[at+6] = 3
				overwrite(data)(t, path)
			},
		},
		{
			// There, but not readable: not the user's input but the disk.
			name: "unreadable", kind: domainerrors.KindInternal, exit: 1, reason: "is a directory",
			damage: func(t *testing.T, path string) {
				t.Helper()

				err := errors.Join(os.Remove(path), os.Mkdir(path, 0o750))
				if err != nil {
					t.Fatalf("damage terrain: %v", err)
				}
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			projectDir := terrainProject(t, testCase.damage)
			manifestBefore, runsBefore := projectSnapshot(t, projectDir)

			requests := [][]string{
				{"--standard", "schall03"},
				{"--standard", "rls19-road"},
				{"--standard", "schall03", "--estimate"},
			}
			messages := make([]string, 0, len(requests))

			for _, args := range requests {
				args = append([]string{"--project", projectDir, "--json", "run", "--receiver-mode", "custom"}, args...)

				stdout, stderr, err := failCLI(t, args...)

				var appErr *domainerrors.AppError
				if !errors.As(err, &appErr) || appErr.Kind != testCase.kind {
					t.Errorf("%v: error %v, want kind %s", args, err, testCase.kind)
				}

				for _, want := range []string{"terrain " + storedTerrainPath + " cannot be read", testCase.reason, "aconiq import --terrain"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("%v: %q does not say %q", args, err, want)
					}
				}

				if stdout != "" {
					t.Errorf("%v: a refused run wrote to stdout: %q", args, stdout)
				}

				if !strings.Contains(stderr, `"level":"ERROR"`) || strings.Contains(stderr, `"level":"WARN"`) {
					t.Errorf("%v: want the refusal at ERROR and no warning, got:\n%s", args, stderr)
				}

				if exit := Execute(args); exit != testCase.exit {
					t.Errorf("%v: exit code %d, want %d", args, exit, testCase.exit)
				}

				messages = append(messages, err.Error())
			}

			if len(slices.Compact(messages)) != 1 {
				t.Errorf("the run and its estimate refuse in different words: %q", messages)
			}

			manifestAfter, runsAfter := projectSnapshot(t, projectDir)
			if manifestAfter != manifestBefore || !slices.Equal(runsAfter, runsBefore) {
				t.Errorf("a refused run changed the project: runs %v -> %v", runsBefore, runsAfter)
			}

			// What the refusal says to do is the way out, once nothing that is
			// not a file is in its place.
			if testCase.kind == domainerrors.KindInternal {
				err := os.Remove(filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath)))
				if err != nil {
					t.Fatalf("clear terrain path: %v", err)
				}
			}

			mustRunCLI(t, "--project", projectDir, "import", "--terrain", writeSlopeDTM(t, t.TempDir(), 40))
			mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")
		})
	}
}

// A project that never had a terrain computes without one, as before.
func TestRunWithoutATerrainStillComputes(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(schall03GroundModelJSON(0)), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Terrain", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	if run := onlyRun(t, projectDir); run.Status != "completed" {
		t.Errorf("run status %q, want completed", run.Status)
	}
}
