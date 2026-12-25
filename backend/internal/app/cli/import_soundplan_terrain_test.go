package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/io/soundplanimport"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// The bundles here are made up, byte by byte, from the record layouts the
// parsers in io/soundplanimport describe. They hold no more than a track and
// elevations.

const (
	spElevationPoint = 0x040b
	spContourLine    = 0x040a
	spReceiver       = 0x03e9

	candidateTerrainPath = ".noise/model/soundplan-terrain.tif"
)

func spFloats(values ...float64) []byte {
	var out []byte
	for _, value := range values {
		out = binary.LittleEndian.AppendUint64(out, math.Float64bits(value))
	}

	return out
}

// spObject is the 44-byte :O& record that opens an object.
func spObject(objectType uint32) []byte {
	rec := make([]byte, 44)
	copy(rec, ":O&")
	binary.LittleEndian.PutUint32(rec[6:], objectType)

	return rec
}

// spPoint is a :G record: X, Y, Z and a ground height that terrain ignores.
func spPoint(x, y, z float64) []byte {
	return append([]byte(":G \x00\x00\x00"), spFloats(x, y, z, 0)...)
}

func spGeoTmpPoints(samples ...[3]float64) []byte {
	var out []byte
	for _, s := range samples {
		out = slices.Concat(out, spObject(spElevationPoint), spPoint(s[0], s[1], s[2]))
	}

	return out
}

func spGeoTmpLine(samples ...[3]float64) []byte {
	out := spObject(spContourLine)
	for _, s := range samples {
		out = append(out, spPoint(s[0], s[1], s[2])...)
	}

	return out
}

// spReceivers is a GeoObjs.geo with a receiver at each position.
func spReceivers(positions ...[2]float64) []byte {
	var out []byte

	for i, p := range positions {
		object := spObject(spReceiver)
		binary.LittleEndian.PutUint32(object[39:], uint32(i+1))
		out = slices.Concat(out, object, spPoint(p[0], p[1], 0))
	}

	return out
}

func spHoehen(samples ...[3]float64) []byte {
	var out strings.Builder
	for _, s := range samples {
		fmt.Fprintf(&out, "%g;%g;%g\n", s[0], s[1], s[2])
	}

	return []byte(strings.ReplaceAll(out.String(), ".", ","))
}

func spDGM(samples ...[3]float64) []byte {
	const header, record = 100, 24

	out := make([]byte, header+record*len(samples))
	binary.LittleEndian.PutUint32(out[12:], uint32(len(samples)))

	for i, s := range samples {
		at := header + i*record
		copy(out[at:], spFloats(s[0], s[1]))
		binary.LittleEndian.PutUint32(out[at+16:], math.Float32bits(float32(s[2])))
	}

	return out
}

// spTrack is a GeoRail.geo with one straight track along y = 0 at height z.
func spTrack(length, z float64) []byte {
	name := append([]byte(":D1"), make([]byte, 11)...)
	name = append(name, 7)
	name = append(name, "Track 1"...)

	params := make([]float64, 20)
	params[0], params[9] = 100, -1000

	return slices.Concat(
		spObject(0), name, spPoint(0, 0, z), spPoint(length, 0, z),
		[]byte(":D="), make([]byte, 12), spFloats(params...),
	)
}

// slopeZ rises to the north and, less, to the east, so that a raster that is
// turned or mirrored reads differently.
func slopeZ(x, y float64) float64 { return 100 + x/16 + y/4 }

// slopeSamples are the corners of a 40 m square on that slope.
func slopeSamples() [][3]float64 {
	corners := [][2]float64{{0, 0}, {40, 0}, {40, 40}, {0, 40}}

	samples := make([][3]float64, 0, len(corners))
	for _, c := range corners {
		samples = append(samples, [3]float64{c[0], c[1], slopeZ(c[0], c[1])})
	}

	return samples
}

// writeSoundPlanBundle writes a SoundPLAN project with a track and the given
// files, and returns its folder.
func writeSoundPlanBundle(t *testing.T, files map[string][]byte) string {
	t.Helper()

	dir := t.TempDir()
	all := map[string][]byte{"Project.sp": []byte("[PROJECT]\nTITLE=Synthetic\n"), "GeoRail.geo": spTrack(400, 100)}

	maps.Copy(all, files)

	for name, content := range all {
		err := os.WriteFile(filepath.Join(dir, name), content, 0o600)
		if err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func initSoundPlanProject(t *testing.T, crs string) string {
	t.Helper()

	projectDir := t.TempDir()
	mustRunCLI(t, "--project", projectDir, "init", "--name", "SoundPLAN", "--crs", crs)

	return projectDir
}

func importSoundPlan(t *testing.T, projectDir, bundleDir string, more ...string) string {
	t.Helper()

	return runCLIOutput(t, append([]string{"--project", projectDir, "import", "--from-soundplan", bundleDir}, more...)...)
}

func readSoundPlanReport(t *testing.T, projectDir string) soundPlanImportReport {
	t.Helper()

	var report soundPlanImportReport

	err := json.Unmarshal(readProjectFile(t, projectDir, ".noise/model/soundplan-import-report.json"), &report)
	if err != nil {
		t.Fatalf("decode import report: %v", err)
	}

	if report.Terrain == nil {
		t.Fatal("the import report has no terrain block")
	}

	return report
}

func readProjectFile(t *testing.T, projectDir, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}

func wantNoProjectFile(t *testing.T, projectDir, path string) {
	t.Helper()

	_, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(path)))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s exists (%v), want no such file", path, err)
	}
}

func wantText(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("want %q in:\n%s", want, text)
		}
	}
}

// listedTerrain is the terrain the manifest lists, which is what a run reads.
func listedTerrain(t *testing.T, projectDir string) string {
	t.Helper()

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("open project: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	return run.TerrainArtifactPath(proj)
}

// TestImportSoundPlanStoresATerrain drives each source through the command and
// reads the stored terrain the way a run does. The elevations are a slope, so
// the heights show where each cell lies: a raster written upside down fails.
func TestImportSoundPlanStoresATerrain(t *testing.T) {
	t.Parallel()

	samples := slopeSamples()
	ring := append(slopeSamples(), samples[0])

	for _, tc := range []struct {
		name, source, file string
		files              map[string][]byte
		points, lines      int
	}{
		{
			name: "points and a closed line", source: "GeoTmp.geo", file: "GeoTmp.geo", points: 1, lines: 1,
			files: map[string][]byte{"GeoTmp.geo": append(spGeoTmpPoints([3]float64{10, 20, slopeZ(10, 20)}), spGeoTmpLine(ring...)...)},
		},
		{
			name: "points only", source: "GeoTmp.geo", file: "GeoTmp.geo", points: 4,
			files: map[string][]byte{"GeoTmp.geo": spGeoTmpPoints(samples...)},
		},
		{
			name: "text", source: "Höhen.txt", file: "Höhen.txt", points: 4,
			files: map[string][]byte{"Höhen.txt": spHoehen(samples...)},
		},
		{
			name: "ground model", source: ".dgm", file: "RDGM0003.dgm", points: 4,
			files: map[string][]byte{"RDGM0003.dgm": spDGM(samples...)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			projectDir := initSoundPlanProject(t, "EPSG:25832")
			output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, tc.files))

			wantText(t, output, "Terrain: stored as "+storedTerrainPath+", made from "+tc.file+" (2 m cells)\n")

			if listed := listedTerrain(t, projectDir); listed != storedTerrainPath {
				t.Fatalf("the project lists %q as its terrain, want %s", listed, storedTerrainPath)
			}

			model, err := terrain.LoadFromBytes(readProjectFile(t, projectDir, storedTerrainPath))
			if err != nil {
				t.Fatalf("load the stored terrain: %v", err)
			}

			for _, at := range [][2]float64{{11, 31}, {31, 11}, {1, 1}, {39, 21}} {
				got, ok := model.ElevationAt(at[0], at[1])
				if want := slopeZ(at[0], at[1]); !ok || math.Abs(got-want) > 1e-9 {
					t.Errorf("elevation at %v = %v (%v), want %v", at, got, ok, want)
				}
			}

			if _, ok := model.ElevationAt(60, 20); ok {
				t.Error("there is an elevation outside the surveyed area")
			}

			report := readSoundPlanReport(t, projectDir)
			block := report.Terrain

			if report.TerrainSource != tc.source || block.Source != tc.source || block.SourceFile != tc.file {
				t.Errorf("source = %q, %q, %q; want %q from %q", report.TerrainSource, block.Source, block.SourceFile, tc.source, tc.file)
			}

			if block.Status != soundPlanTerrainStored || block.TerrainPath != storedTerrainPath || block.Counts == nil ||
				block.Raster == nil || block.Bounds == nil || block.MinHeightM == nil || block.MaxHeightM == nil {
				t.Fatalf("terrain block = %+v, want a complete one with status stored", block)
			}

			if block.Counts.Points != tc.points || block.Counts.Lines != tc.lines {
				t.Errorf("counts = %+v, want %d points and %d lines", *block.Counts, tc.points, tc.lines)
			}

			if *block.Raster != (soundPlanTerrainRaster{CellSizeM: 2, Width: 20, Height: 20, CoveredShare: 1}) {
				t.Errorf("raster = %+v, want 20 x 20 covered cells of 2 m", *block.Raster)
			}

			if *block.Bounds != (soundPlanBounds{MaxX: 40, MaxY: 40}) || *block.MinHeightM != slopeZ(0, 0) || *block.MaxHeightM != slopeZ(40, 40) {
				t.Errorf("bounds = %+v, heights %v to %v", *block.Bounds, *block.MinHeightM, *block.MaxHeightM)
			}

			wantNoProjectFile(t, projectDir, candidateTerrainPath)
		})
	}
}

// TestImportSoundPlanReportsWhatTheSurfaceDidWithItsInput pins the counts a
// user judges the source by, and that a placeholder that could be a height, 0,
// shows in the range.
func TestImportSoundPlanReportsWhatTheSurfaceDidWithItsInput(t *testing.T) {
	t.Parallel()

	a, b := [3]float64{0, 0, 10}, [3]float64{40, 40, 10}
	c, d := [3]float64{0, 40, 12}, [3]float64{40, 0, 12}

	projectDir := initSoundPlanProject(t, "EPSG:25832")
	importSoundPlan(t, projectDir, writeSoundPlanBundle(t, map[string][]byte{"GeoTmp.geo": slices.Concat(
		spGeoTmpLine(a, b), spGeoTmpLine(c, d),
		spGeoTmpPoints([3]float64{0, 0, 13}, [3]float64{60, 20, 0}),
	)}))

	block := readSoundPlanReport(t, projectDir).Terrain
	want := soundPlanTerrainCounts{
		Points: 2, Lines: 2, LineVertices: 4, Positions: 5, SharedPositionSamples: 1,
		ConflictingHeights: 1, MaxHeightSpreadM: 3, UnenforcedCrossings: 1,
	}

	if block.Counts == nil || *block.Counts != want {
		t.Errorf("counts = %+v, want %+v", block.Counts, want)
	}

	if block.MinHeightM == nil || *block.MinHeightM != 0 || *block.MaxHeightM != 13 {
		t.Errorf("heights = %v to %v, want 0 to 13", block.MinHeightM, block.MaxHeightM)
	}

	if block.Raster == nil || block.Raster.CoveredShare <= 0 || block.Raster.CoveredShare >= 1 {
		t.Errorf("raster = %+v, want one that is covered in part", block.Raster)
	}
}

// TestImportSoundPlanCoarsensALargeArea pins that the cell limit reaches the
// triangulation, and that the report and the console own up to it.
func TestImportSoundPlanCoarsensALargeArea(t *testing.T) {
	t.Parallel()

	projectDir := initSoundPlanProject(t, "EPSG:25832")
	output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, map[string][]byte{
		"Höhen.txt": spHoehen([3]float64{0, 0, 1}, [3]float64{8000, 0, 1}, [3]float64{0, 8000, 1}),
	}))

	raster := readSoundPlanReport(t, projectDir).Terrain.Raster
	if raster == nil || !raster.Coarsened || raster.CellSizeM <= 2 || raster.Width*raster.Height > 4_000_000 {
		t.Fatalf("raster = %+v, want coarser cells, at most 4 million", raster)
	}

	wantText(t, output, fmt.Sprintf("(%g m cells, coarser than 2 m because of the size of the area)", raster.CellSizeM))
}

// TestImportSoundPlanWithoutATerrain pins that a project without a usable
// surface is imported all the same, and that the report and the console give
// the reason and the way out.
func TestImportSoundPlanWithoutATerrain(t *testing.T) {
	t.Parallel()

	good := spHoehen(slopeSamples()...)

	for _, tc := range []struct {
		name, crs, reason string
		files             map[string][]byte
	}{
		{name: "no source", reason: "the SoundPLAN project has no GeoTmp.geo, Höhen.txt or .dgm file"},
		{
			name: "broken Höhen.txt", reason: "give none: Höhen.txt (hoehen.txt line 1: field 1 is not a finite number)\n",
			files: map[string][]byte{"Höhen.txt": []byte("X;Y;Z\n" + string(good))},
		},
		{
			name: "several ground models", reason: "give none: RDGM0001.dgm, RDGM0002.dgm (several ground models, ",
			files: map[string][]byte{"RDGM0001.dgm": spDGM(slopeSamples()...), "RDGM0002.dgm": spDGM(slopeSamples()...)},
		},
		{
			name: "too few points", reason: "fewer than three different positions",
			files: map[string][]byte{"Höhen.txt": spHoehen([3]float64{0, 0, 1}, [3]float64{40, 0, 1}, [3]float64{40, 0, 2})},
		},
		{
			name: "points on one line", reason: "all lie on one line",
			files: map[string][]byte{"Höhen.txt": spHoehen([3]float64{0, 0, 1}, [3]float64{20, 20, 1}, [3]float64{40, 40, 2})},
		},
		{
			name: "coordinates out of range", reason: "too far apart",
			files: map[string][]byte{"Höhen.txt": spHoehen([3]float64{0, 0, 1}, [3]float64{5e8, 0, 1}, [3]float64{0, 40, 2})},
		},
		{
			name: "an area between the cell centres", reason: "too small or too narrow",
			files: map[string][]byte{"Höhen.txt": spHoehen([3]float64{0, 0, 1}, [3]float64{0.5, 0, 1}, [3]float64{0, 0.5, 2})},
		},
		{
			name: "project CRS in degrees", crs: "EPSG:4326", reason: "EPSG:4326 is in degrees",
			// The track is short enough to pass for degrees; a longer one is refused.
			files: map[string][]byte{"Höhen.txt": good, "GeoRail.geo": spTrack(40, 100)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			crs := tc.crs
			if crs == "" {
				crs = "EPSG:25832"
			}

			projectDir := initSoundPlanProject(t, crs)
			output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, tc.files))

			wantText(t, output, "Imported 1 features", "Terrain: none made: ", tc.reason, "aconiq import --terrain")

			block := readSoundPlanReport(t, projectDir).Terrain
			if block.Status != soundPlanTerrainNotCreated || !strings.Contains(block.Reason, strings.TrimSpace(tc.reason)) {
				t.Errorf("terrain block = %+v, want not_created with %q", block, tc.reason)
			}

			if block.Raster != nil || block.Bounds != nil || block.Counts != nil || block.MinHeightM != nil || block.TerrainPath != "" {
				t.Errorf("terrain block = %+v, want nothing about a surface", block)
			}

			if report := readSoundPlanReport(t, projectDir); report.TerrainSource != "" || block.Source != "" || block.SourceFile != "" {
				t.Errorf("source = %q, %q, %q; want none, because none was used", report.TerrainSource, block.Source, block.SourceFile)
			}

			if listed := listedTerrain(t, projectDir); listed != "" {
				t.Errorf("the project lists a terrain, %s", listed)
			}

			wantNoProjectFile(t, projectDir, storedTerrainPath)
			wantNoProjectFile(t, projectDir, candidateTerrainPath)
		})
	}
}

// commandIn finds the command the import printed and splits it as a shell does.
func commandIn(t *testing.T, output string) []string {
	t.Helper()

	var line string

	for printed := range strings.SplitSeq(output, "\n") {
		for _, offer := range []string{"To use the new one: ", "To use it all the same: "} {
			if command, ok := strings.CutPrefix(printed, offer); ok {
				line = command
			}
		}
	}

	if line == "" {
		t.Fatalf("no command in:\n%s", output)
	}

	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("no shell to split the command with: %v", err)
	}

	split, err := exec.CommandContext(t.Context(), shell, "-c", "printf '%s\\n' "+line).Output()
	if err != nil {
		t.Fatalf("the shell does not take the command %s: %v", line, err)
	}

	words := strings.Split(strings.TrimSuffix(string(split), "\n"), "\n")
	if words[0] != "aconiq" {
		t.Fatalf("the command is %q, want one for aconiq", words)
	}

	return words[1:]
}

// projectWithOtherTerrain is a project with a terrain that is not the surface
// of slopeSamples, in a folder whose name a shell would split.
func projectWithOtherTerrain(t *testing.T) (string, []byte) {
	t.Helper()

	projectDir := filepath.Join(t.TempDir(), "it's a project")
	mustRunCLI(t, "--project", projectDir, "init", "--name", "SoundPLAN", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--terrain", writeSlopeDTM(t, t.TempDir(), 40))

	return projectDir, readProjectFile(t, projectDir, storedTerrainPath)
}

func slopeBundle(t *testing.T) string {
	t.Helper()

	return writeSoundPlanBundle(t, map[string][]byte{"GeoTmp.geo": spGeoTmpPoints(slopeSamples()...)})
}

// TestImportSoundPlanKeepsATerrain follows a project with a terrain through the
// whole offer: it is kept, the printed command puts the new one in its place,
// and the next import finds nothing left to do.
func TestImportSoundPlanKeepsATerrain(t *testing.T) {
	t.Parallel()

	projectDir, before := projectWithOtherTerrain(t)
	bundleDir := slopeBundle(t)

	output := importSoundPlan(t, projectDir, bundleDir)
	wantText(t, output, "Terrain: kept as it was; the one made from GeoTmp.geo is in "+candidateTerrainPath+"\n")

	if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), before) {
		t.Fatal("the import replaced the project's terrain")
	}

	block := readSoundPlanReport(t, projectDir).Terrain
	if block.Status != soundPlanTerrainKept || block.TerrainPath != storedTerrainPath || block.CandidatePath != candidateTerrainPath {
		t.Errorf("terrain block = %+v, want kept, with both paths", block)
	}

	if block.ReplaceCommand != "" {
		t.Errorf("the report holds the command %q, which names this machine's folder", block.ReplaceCommand)
	}

	candidate := readProjectFile(t, projectDir, candidateTerrainPath)

	mustRunCLI(t, commandIn(t, output)...)

	if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), candidate) {
		t.Fatal("the printed command did not put the new terrain in place")
	}

	output = importSoundPlan(t, projectDir, bundleDir)
	wantText(t, output,
		"Terrain: unchanged, "+storedTerrainPath+" is already the one made from GeoTmp.geo\n",
		"Removed the soundplan-terrain.tif of an earlier import\n")

	block = readSoundPlanReport(t, projectDir).Terrain
	if block.Status != soundPlanTerrainUnchanged || block.CandidatePath != "" || !block.RemovedCandidate {
		t.Errorf("terrain block = %+v, want unchanged, with the candidate removed", block)
	}

	wantNoProjectFile(t, projectDir, candidateTerrainPath)
}

// The printed command names no project when it was started in its folder.
// t.Chdir rules out a parallel test.
func TestImportSoundPlanReplaceCommandInTheProjectFolder(t *testing.T) {
	projectDir, _ := projectWithOtherTerrain(t)
	bundleDir := slopeBundle(t)

	t.Chdir(projectDir)

	output := runCLIOutput(t, "import", "--from-soundplan", bundleDir)
	wantText(t, output, "To use the new one: aconiq import --terrain "+candidateTerrainPath+"\n")

	mustRunCLI(t, commandIn(t, output)...)

	if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), readProjectFile(t, projectDir, candidateTerrainPath)) {
		t.Error("the printed command did not put the new terrain in place")
	}
}

// TestImportSoundPlanKeepsATerrainItCannotRead pins that a terrain the project
// lists counts as one even if its file is gone: the next run is refused, and
// the import says so instead of putting another terrain in its place.
func TestImportSoundPlanKeepsATerrainItCannotRead(t *testing.T) {
	t.Parallel()

	projectDir, _ := projectWithOtherTerrain(t)

	err := os.Remove(filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath)))
	if err != nil {
		t.Fatalf("remove terrain: %v", err)
	}

	// A receiver off the surface gives a second thing to say, which must not
	// push out the first.
	output := importSoundPlan(t, projectDir, receiverBundle(t, [2]float64{60, 20}))
	wantText(t, output, "Terrain: kept as it was", "Note: the terrain made from GeoTmp.geo has no height at any receiver",
		"; the project lists "+storedTerrainPath+", but it cannot be read")

	if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainKept || block.Reason == "" {
		t.Errorf("terrain block = %+v, want kept, with a reason", block)
	}

	wantNoProjectFile(t, projectDir, storedTerrainPath)

	mustRunCLI(t, commandIn(t, output)...)
	readProjectFile(t, projectDir, storedTerrainPath)
}

// TestImportSoundPlanTerrainConflict drives the compare-and-write: a terrain
// file that is there although the project lists none, which is what another
// import leaves between its rename and its manifest, is not overwritten.
func TestImportSoundPlanTerrainConflict(t *testing.T) {
	t.Parallel()

	projectDir := initSoundPlanProject(t, "EPSG:25832")
	stored := filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath))

	err := errors.Join(os.MkdirAll(filepath.Dir(stored), 0o750), os.WriteFile(stored, []byte("another import's"), 0o600))
	if err != nil {
		t.Fatalf("write terrain: %v", err)
	}

	output := importSoundPlan(t, projectDir, slopeBundle(t))
	wantText(t, output, "Terrain: kept as it was", "the project does not list it")

	if got := readProjectFile(t, projectDir, storedTerrainPath); string(got) != "another import's" {
		t.Error("the import overwrote the terrain file")
	}

	if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainKept || block.CandidatePath != candidateTerrainPath {
		t.Errorf("terrain block = %+v, want kept, with a candidate", block)
	}
}

// TestSettleSoundPlanTerrainAfterAnotherImport is the same conflict with the
// manifest saved as well: the caller's copy of the project is out of date.
func TestSettleSoundPlanTerrainAfterAnotherImport(t *testing.T) {
	t.Parallel()

	projectDir := initSoundPlanProject(t, "EPSG:25832")

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("open project: %v", err)
	}

	stale, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "import", "--terrain", writeSlopeDTM(t, t.TempDir(), 40))
	before := readProjectFile(t, projectDir, storedTerrainPath)

	data := soundplanimport.TerrainData{Source: soundplanimport.TerrainSourceHoehenTxt, SourceFile: "Höhen.txt"}
	for _, s := range slopeSamples() {
		data.ElevationPoints = append(data.ElevationPoints, soundplanimport.ElevationPoint{X: s[0], Y: s[1], Z: s[2]})
	}

	built := buildSoundPlanTerrain(&soundplanimport.ProjectBundle{Terrain: &data}, nil, "EPSG:25832", false)

	err = built.settle(store, &stale, "")
	if err != nil {
		t.Fatalf("settle: %v", err)
	}

	if built.report.Status != soundPlanTerrainKept || built.report.TerrainPath != storedTerrainPath || built.report.Reason != "" {
		t.Errorf("terrain block = %+v, want kept, as for any listed terrain", built.report)
	}

	if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), before) {
		t.Error("the other import's terrain was overwritten")
	}
}

// TestImportSoundPlanTerrainFlagWins pins that --terrain decides alone, also
// when it names the surface an earlier import left, and that the report claims
// nothing about a --terrain that fails after it was written.
func TestImportSoundPlanTerrainFlagWins(t *testing.T) {
	t.Parallel()

	t.Run("over the surface", func(t *testing.T) {
		t.Parallel()

		projectDir := initSoundPlanProject(t, "EPSG:25832")
		given := writeSlopeDTM(t, t.TempDir(), 40)

		output := importSoundPlan(t, projectDir, slopeBundle(t), "--terrain", given)
		wantText(t, output, "Terrain: none made from the SoundPLAN project, because --terrain was given\n", "Imported terrain DTM")

		want, err := os.ReadFile(given)
		if err != nil {
			t.Fatalf("read terrain: %v", err)
		}

		if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), want) {
			t.Error("the project's terrain is not the one given")
		}

		if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainFlagGiven || block.Raster != nil {
			t.Errorf("terrain block = %+v, want flag_given and no raster", block)
		}

		wantNoProjectFile(t, projectDir, candidateTerrainPath)
	})

	t.Run("naming the candidate", func(t *testing.T) {
		t.Parallel()

		projectDir, _ := projectWithOtherTerrain(t)
		bundleDir := slopeBundle(t)

		importSoundPlan(t, projectDir, bundleDir)
		candidate := readProjectFile(t, projectDir, candidateTerrainPath)

		importSoundPlan(t, projectDir, bundleDir, "--terrain", candidateTerrainPath)

		if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), candidate) {
			t.Error("the project's terrain is not the one given")
		}
	})

	t.Run("failing", func(t *testing.T) {
		t.Parallel()

		projectDir := initSoundPlanProject(t, "EPSG:25832")

		_, _, err := failCLI(t, "--project", projectDir, "import", "--from-soundplan", slopeBundle(t), "--terrain", "missing.tif")
		if !strings.Contains(err.Error(), "missing.tif") {
			t.Errorf("error = %v, want it to name the file", err)
		}

		if listed := listedTerrain(t, projectDir); listed != "" {
			t.Errorf("the project lists a terrain, %s", listed)
		}

		if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainFlagGiven || block.TerrainPath != "" {
			t.Errorf("terrain block = %+v, want flag_given and no path", block)
		}
	})
}

// TestImportSoundPlanRemovesAnOldCandidate pins that the surface of an earlier
// import does not outlive an import that makes none, and that a project which
// has a terrain is told that it keeps it.
func TestImportSoundPlanRemovesAnOldCandidate(t *testing.T) {
	t.Parallel()

	projectDir, _ := projectWithOtherTerrain(t)
	importSoundPlan(t, projectDir, slopeBundle(t))
	readProjectFile(t, projectDir, candidateTerrainPath)

	output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, nil))
	wantText(t, output, "Terrain: none made: ", "The project keeps "+storedTerrainPath, "Removed the soundplan-terrain.tif")

	block := readSoundPlanReport(t, projectDir).Terrain
	if block.Status != soundPlanTerrainNotCreated || block.TerrainPath != storedTerrainPath || !block.RemovedCandidate {
		t.Errorf("terrain block = %+v, want not_created beside the project's terrain", block)
	}

	wantNoProjectFile(t, projectDir, candidateTerrainPath)
}

// TestImportSoundPlanFailsWhenItCannotStoreTheTerrain pins that a failed write
// fails the command, and that the report then claims no terrain.
func TestImportSoundPlanFailsWhenItCannotStoreTheTerrain(t *testing.T) {
	t.Parallel()

	projectDir, _ := projectWithOtherTerrain(t)

	// A folder that is not empty is nothing a file can be renamed over.
	err := os.MkdirAll(filepath.Join(projectDir, filepath.FromSlash(candidateTerrainPath), "full"), 0o750)
	if err != nil {
		t.Fatalf("block the candidate: %v", err)
	}

	_, stderr, err := failCLI(t, "--project", projectDir, "import", "--from-soundplan", slopeBundle(t))
	if !strings.Contains(err.Error(), "write soundplan-terrain.tif") {
		t.Errorf("error = %v\n%s", err, stderr)
	}

	if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainUnfinished || block.Reason == "" {
		t.Errorf("terrain block = %+v, want unfinished, with a reason", block)
	}
}

// TestImportSoundPlanTerrainJSON pins the JSON result, and that what is the
// customer's, extent and heights, reaches neither it nor the log.
func TestImportSoundPlanTerrainJSON(t *testing.T) {
	t.Parallel()

	projectDir, _ := projectWithOtherTerrain(t)

	var stdout, stderr bytes.Buffer

	// Heights and extents no count, path or cell size contains by chance.
	cmd := newRootCommand(&app{})
	cmd.SetArgs([]string{"--project", projectDir, "--json", "import", "--from-soundplan", writeSoundPlanBundle(t, map[string][]byte{
		"Höhen.txt": spHoehen([3]float64{7770, 0, 333.25}, [3]float64{7810, 0, 334.75}, [3]float64{7810, 8886, 335.5}),
	})})
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	var result struct {
		Terrain soundPlanTerrainOutcome `json:"soundplan_terrain"`
	}

	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))

	err = decoder.Decode(&result)
	if err != nil {
		t.Fatalf("decode stdout: %v\n%s", err, stdout.String())
	}

	if decoder.More() {
		t.Errorf("stdout holds more than one document:\n%s", stdout.String())
	}

	if result.Terrain.Status != soundPlanTerrainKept || result.Terrain.Source != "Höhen.txt" || result.Terrain.Counts == nil ||
		result.Terrain.CandidatePath != candidateTerrainPath || !strings.HasSuffix(result.Terrain.ReplaceCommand, "import --terrain "+candidateTerrainPath) {
		t.Errorf("soundplan_terrain = %+v", result.Terrain)
	}

	if strings.Contains(stderr.String(), "max_height_spread") || strings.Contains(stderr.String(), "covered_share") {
		t.Errorf("the log says more than status, source and counts:\n%s", stderr.String())
	}

	wantText(t, stderr.String(), `"msg":"soundplan terrain"`, `"status":"kept"`, `"points":3`)

	// Whole words only: a temporary folder, a run id or a timestamp can hold any
	// four digits inside a longer run of them.
	for _, private := range []string{"7770", "7810", "8886", `333\.25`, `335\.5`, "bounds", "height_m"} {
		word := regexp.MustCompile(`\b` + private + `\b`)
		if word.MatchString(stdout.String()) || word.MatchString(stderr.String()) {
			t.Errorf("%q reached stdout or the log:\n%s\n%s", private, stdout.String(), stderr.String())
		}
	}

	wantText(t, string(readProjectFile(t, projectDir, ".noise/model/soundplan-import-report.json")), "333.25", "335.5", "8886")
}

// TestShellQuote covers what the folders of the other tests do not.
func TestShellQuote(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{
		"/home/user/projekt_ü-1.0": "/home/user/projekt_ü-1.0",
		"/a b":                     "'/a b'",
		"/$HOME":                   "'/$HOME'",
		"/it's":                    `'/it'\''s'`,
	} {
		if got := shellQuote(path); got != want {
			t.Errorf("shellQuote(%q) = %s, want %s", path, got, want)
		}
	}
}

// runImportedSchall03 imports a SoundPLAN project whose track lies at trackZ,
// adds the normative track data the import cannot give and a receiver, and
// runs Schall 03. It returns the levels and the run's log.
func runImportedSchall03(t *testing.T, trackZ float64, elevations, objects []byte) (map[string]float64, string) {
	t.Helper()

	files := map[string][]byte{"GeoRail.geo": spTrack(400, trackZ)}
	if elevations != nil {
		files["GeoTmp.geo"] = elevations
	}

	if objects != nil {
		files["GeoObjs.geo"] = objects
	}

	projectDir := initSoundPlanProject(t, "EPSG:25832")
	importSoundPlan(t, projectDir, writeSoundPlanBundle(t, files))

	var model map[string]any

	err := json.Unmarshal(readProjectFile(t, projectDir, ".noise/model/model.normalized.geojson"), &model)
	if err != nil {
		t.Fatalf("decode model: %v", err)
	}

	features, _ := model["features"].([]any)
	if len(features) == 0 {
		t.Fatal("the import gave no features, want the track")
	}

	track, _ := features[0].(map[string]any)
	properties, _ := track["properties"].(map[string]any)

	if properties["elevation_m"] != trackZ {
		t.Fatalf("elevation_m = %v, want the track's %v", properties["elevation_m"], trackZ)
	}

	properties["schall03_fahrbahn"] = "schwellengleis"
	properties["schall03_strecke_max_kph"] = 160
	properties["schall03_operations"] = []any{
		map[string]any{"zugart": "Nahverkehrszug-ET", "trains_per_hour_day": 4, "trains_per_hour_night": 1},
	}

	model["features"] = append(features[:1:1], map[string]any{
		"type":       "Feature",
		"properties": map[string]any{"id": "receiver", "kind": "receiver", "height_m": 3.5},
		"geometry":   map[string]any{"type": "Point", "coordinates": []any{200, 201}},
	})

	encoded, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode model: %v", err)
	}

	modelPath := filepath.Join(t.TempDir(), "model.geojson")

	err = os.WriteFile(modelPath, encoded, 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom", "--param", "schall03_engine=normative")

	_, runs := projectSnapshot(t, projectDir)
	if len(runs) != 1 {
		t.Fatalf("runs = %v, want one", runs)
	}

	runDir := ".noise/runs/" + runs[0]

	var table results.ReceiverTable

	err = json.Unmarshal(readProjectFile(t, projectDir, runDir+"/results/receivers.json"), &table)
	if err != nil || len(table.Records) != 1 {
		t.Fatalf("receiver table = %+v (%v), want one receiver", table, err)
	}

	return table.Records[0].Values, string(readProjectFile(t, projectDir, runDir+"/run.log"))
}

// TestImportedSoundPlanProjectRunsOnItsOwnGround is what the terrain is for. A
// site at 400 m computes like the same site at sea level, because the receiver
// stands on the imported ground. Without the terrain the track would run 400 m
// above the receiver's ground, and the level is another one.
func TestImportedSoundPlanProjectRunsOnItsOwnGround(t *testing.T) {
	t.Parallel()

	const (
		siteZ   = 400.0
		warning = "WARNING no terrain model"
	)

	ground := func(z float64) []byte {
		return spGeoTmpPoints([3]float64{-100, -100, z}, [3]float64{500, -100, z}, [3]float64{500, 300, z}, [3]float64{-100, 300, z})
	}

	onGround, groundLog := runImportedSchall03(t, siteZ, ground(siteZ), nil)
	atSeaLevel, _ := runImportedSchall03(t, 0, ground(0), nil)
	floating, floatingLog := runImportedSchall03(t, siteZ, nil, nil)
	inactive, inactiveLog := runImportedSchall03(t, siteZ, ground(siteZ), spReceivers([2]float64{200, 900}))

	wantText(t, groundLog, "terrain loaded from "+storedTerrainPath, "schall03_receiver_terrain_samples=1/1")
	wantText(t, floatingLog, warning)

	// A terrain under no receiver is not in use, and the run says it has none.
	wantText(t, inactiveLog, warning)

	if !maps.Equal(inactive, floating) {
		t.Errorf("levels = %v with a terrain that is not in use, want %v as without one", inactive, floating)
	}

	if strings.Contains(groundLog, warning) {
		t.Errorf("run.log still warns about a missing terrain:\n%s", groundLog)
	}

	for _, indicator := range []string{schall03.IndicatorLrDay, schall03.IndicatorLrNight} {
		t.Logf("%s: %.3f dB on the terrain, %.3f dB at sea level, %.3f dB without a terrain",
			indicator, onGround[indicator], atSeaLevel[indicator], floating[indicator])

		if onGround[indicator] <= 0 || math.Abs(onGround[indicator]-atSeaLevel[indicator]) > 1e-9 {
			t.Errorf("%s = %v on the terrain at %g m, want %v as at sea level", indicator, onGround[indicator], siteZ, atSeaLevel[indicator])
		}

		// The geometry alone is the larger part: 400 m up, the receiver 201 m
		// away is 446 m from the track, 7 dB further.
		if math.Abs(onGround[indicator]-floating[indicator]) < 1 {
			t.Errorf("%s = %v with the terrain and %v without, want them apart", indicator, onGround[indicator], floating[indicator])
		}
	}
}

// TestSouthFirst pins the order of the rows for a raster that is not square.
func TestSouthFirst(t *testing.T) {
	t.Parallel()

	if got := southFirst([]float64{1, 2, 3, 4, 5, 6}, 2); !slices.Equal(got, []float64{5, 6, 3, 4, 1, 2}) {
		t.Errorf("southFirst = %v", got)
	}
}

// The obstacle for a project CRS is its kind and not its spelling.
func TestBuildSoundPlanTerrainByCRS(t *testing.T) {
	t.Parallel()

	for crs, want := range map[string]string{
		"epsg:4258": "EPSG:4258 is in degrees", "EPSG:4326": "EPSG:4326 is in degrees", "EPSG:31467": "has no GeoTmp.geo",
	} {
		built := buildSoundPlanTerrain(&soundplanimport.ProjectBundle{}, nil, crs, false)
		if !strings.Contains(built.report.Reason, want) {
			t.Errorf("reason for %s = %q, want %q", crs, built.report.Reason, want)
		}
	}
}

// wantImportWarnings checks that the console counts the report's warnings
// right, and that each of wants is one of them, once.
func wantImportWarnings(t *testing.T, output string, report soundPlanImportReport, wants ...string) {
	t.Helper()

	wantText(t, output, fmt.Sprintf("Import warnings: %d\n", len(report.Warnings)))

	if !slices.IsSorted(report.Warnings) {
		t.Errorf("the report's warnings are not sorted: %q", report.Warnings)
	}

	for _, want := range wants {
		found := 0

		for _, warning := range report.Warnings {
			if strings.Contains(warning, want) {
				found++
			}
		}

		if found != 1 {
			t.Errorf("%d of the report's warnings hold %q, want one: %q", found, want, report.Warnings)
		}
	}
}

// importJSON imports under --json and returns the one document on stdout.
func importJSON(t *testing.T, projectDir, bundleDir string) soundPlanTerrainOutcome {
	t.Helper()

	var result struct {
		Terrain soundPlanTerrainOutcome `json:"soundplan_terrain"`
	}

	output := runCLIOutput(t, "--project", projectDir, "--json", "import", "--from-soundplan", bundleDir)

	err := json.Unmarshal([]byte(output), &result)
	if err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, output)
	}

	return result.Terrain
}

// TestImportSoundPlanLeavesImpossibleHeightsOut pins that a placeholder pulls
// no ground down, and that a line is not joined across one: the edge from a to b
// would cross the one from c to d.
func TestImportSoundPlanLeavesImpossibleHeightsOut(t *testing.T) {
	t.Parallel()

	a, b := [3]float64{0, 0, 10}, [3]float64{40, 40, 10}
	c, d := [3]float64{0, 40, 12}, [3]float64{40, 0, 12}

	bundleDir := writeSoundPlanBundle(t, map[string][]byte{"GeoTmp.geo": slices.Concat(
		spGeoTmpLine(a, [3]float64{20, 20, -9999}, b), spGeoTmpLine(c, d),
		spGeoTmpPoints([3]float64{10, 20, 88888}, [3]float64{20, 30, -600}),
	)})

	projectDir := initSoundPlanProject(t, "EPSG:25832")
	output := importSoundPlan(t, projectDir, bundleDir)
	report := readSoundPlanReport(t, projectDir)

	const warning = "GeoTmp.geo: 3 height(s) left out, because no ground lies below -500 m or above 9000 m"

	wantText(t, output, "Terrain: stored", "Warning: "+warning+"\n")
	wantImportWarnings(t, output, report, warning)

	want := soundPlanTerrainCounts{Points: 2, Lines: 1, LineVertices: 2, Positions: 4, LeftOutHeights: 3}
	if report.Terrain.Counts == nil || *report.Terrain.Counts != want {
		t.Errorf("counts = %+v, want %+v", report.Terrain.Counts, want)
	}

	if *report.Terrain.MinHeightM != 10 || *report.Terrain.MaxHeightM != 12 {
		t.Errorf("heights = %v to %v, want those used, 10 to 12", *report.Terrain.MinHeightM, *report.Terrain.MaxHeightM)
	}

	model, err := terrain.LoadFromBytes(readProjectFile(t, projectDir, storedTerrainPath))
	if err != nil {
		t.Fatalf("load the stored terrain: %v", err)
	}

	// On the edge from c to d the ground is 12 m; on one from a to b it would be 10.
	if z, ok := model.ElevationAt(21, 19); !ok || math.Abs(z-12) > 1e-9 {
		t.Errorf("elevation on the line = %v (%v), want 12", z, ok)
	}

	result := importJSON(t, initSoundPlanProject(t, "EPSG:25832"), bundleDir)
	if result.Counts == nil || result.Counts.LeftOutHeights != 3 || !slices.Equal(result.Warnings, []string{warning}) {
		t.Errorf("soundplan_terrain = %+v, want the count and the warning", result)
	}
}

// TestImportSoundPlanTakesTheNextSource pins that the first source that gives a
// surface is used, and that each one passed over is named with what is wrong
// with it.
func TestImportSoundPlanTakesTheNextSource(t *testing.T) {
	t.Parallel()

	slope := slopeSamples()
	twoPoints := spGeoTmpPoints(slope[:2]...)

	for _, tc := range []struct {
		name         string
		files        map[string][]byte
		source, file string
		warnings     []string
	}{
		{
			name:   "too few points, then the text",
			files:  map[string][]byte{"GeoTmp.geo": twoPoints, "Höhen.txt": spHoehen(slope...), "RDGM0001.dgm": spDGM(slope...)},
			source: "Höhen.txt", file: "Höhen.txt",
			warnings: []string{"GeoTmp.geo cannot be used as the terrain: the elevations have fewer than three different positions"},
		},
		{
			name: "two thin sources, then the ground model",
			files: map[string][]byte{
				"GeoTmp.geo": spGeoTmpLine([3]float64{0, 0, 1}, [3]float64{20, 20, 1}, [3]float64{40, 40, 1}),
				"Höhen.txt":  spHoehen([3]float64{0, 0, 1}, [3]float64{0.5, 0, 1}, [3]float64{0, 0.5, 1}), "RDGM0001.dgm": spDGM(slope...),
			},
			source: ".dgm", file: "RDGM0001.dgm",
			warnings: []string{
				"GeoTmp.geo cannot be used as the terrain: the elevations all lie on one line",
				"Höhen.txt cannot be used as the terrain: the surveyed area is too small or too narrow",
			},
		},
		{
			name: "a thin source, a broken one, then the ground model",
			files: map[string][]byte{
				"GeoTmp.geo": twoPoints, "Höhen.txt": []byte("X;Y;Z\n"), "RDGM0001.dgm": spDGM(slope...),
			},
			source: ".dgm", file: "RDGM0001.dgm",
			warnings: []string{"GeoTmp.geo cannot be used as the terrain: ", "Höhen.txt cannot be used as the terrain: hoehen.txt line 1"},
		},
		{
			name: "thin without its placeholders",
			files: map[string][]byte{
				"GeoTmp.geo": append(spGeoTmpPoints([3]float64{0, 40, -9999}), twoPoints...), "Höhen.txt": spHoehen(slope...),
			},
			source: "Höhen.txt", file: "Höhen.txt",
			warnings: []string{"GeoTmp.geo cannot be used as the terrain: the elevations have fewer than three different positions, without the 1 "},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			projectDir := initSoundPlanProject(t, "EPSG:25832")
			output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, tc.files))
			report := readSoundPlanReport(t, projectDir)

			wantText(t, output, "Terrain: stored as "+storedTerrainPath+", made from "+tc.file+" (2 m cells)\n")
			wantImportWarnings(t, output, report, tc.warnings...)

			for _, warning := range tc.warnings {
				wantText(t, output, "Warning: "+warning)
			}

			if len(report.Terrain.Warnings) != len(tc.warnings) {
				t.Errorf("terrain warnings = %q, want %d", report.Terrain.Warnings, len(tc.warnings))
			}

			if report.TerrainSource != tc.source || report.Terrain.Source != tc.source || report.Terrain.SourceFile != tc.file {
				t.Errorf("source = %q, %q, %q; want %q from %q", report.TerrainSource, report.Terrain.Source, report.Terrain.SourceFile, tc.source, tc.file)
			}

			model, err := terrain.LoadFromBytes(readProjectFile(t, projectDir, storedTerrainPath))
			if err != nil {
				t.Fatalf("load the stored terrain: %v", err)
			}

			if z, ok := model.ElevationAt(11, 31); !ok || math.Abs(z-slopeZ(11, 31)) > 1e-9 {
				t.Errorf("elevation = %v (%v), want %v from the source in use", z, ok, slopeZ(11, 31))
			}
		})
	}
}

// TestImportSoundPlanWhenNoSourceGivesATerrain pins that the reason covers every
// source that is there, in their order, and that the report warns of each once.
func TestImportSoundPlanWhenNoSourceGivesATerrain(t *testing.T) {
	t.Parallel()

	slope := slopeSamples()
	twoPoints := spGeoTmpPoints(slope[:2]...)

	for _, tc := range []struct {
		name, reason string
		files        map[string][]byte
		warnings     []string
	}{
		{
			name: "a thin source and several ground models",
			files: map[string][]byte{
				"GeoTmp.geo": twoPoints, "RDGM0001.dgm": spDGM(slope...), "RDGM0002.dgm": spDGM(slope...),
			},
			reason: "GeoTmp.geo (the elevations have fewer than three different positions); " +
				"RDGM0001.dgm, RDGM0002.dgm (several ground models, and nothing says how they belong together)\n",
			warnings: []string{"GeoTmp.geo cannot be used", "2 ground models"},
		},
		{
			name: "three sources",
			files: map[string][]byte{
				"GeoTmp.geo": twoPoints, "Höhen.txt": []byte("1;2;x\n"), "RDGM0001.dgm": spDGM(slope[0]),
			},
			reason: "GeoTmp.geo (the elevations have fewer than three different positions); " +
				"Höhen.txt (hoehen.txt line 1: field 3 is not a finite number); " +
				"RDGM0001.dgm (the elevations have fewer than three different positions)\n",
			warnings: []string{"GeoTmp.geo cannot be used", "Höhen.txt cannot be used", "RDGM0001.dgm cannot be used"},
		},
		{
			name: "a thin source and a broken one",
			files: map[string][]byte{
				"GeoTmp.geo": twoPoints, "Höhen.txt": []byte("1;2;x\n"),
			},
			reason: "GeoTmp.geo (the elevations have fewer than three different positions); " +
				"Höhen.txt (hoehen.txt line 1: field 3 is not a finite number)\n",
			warnings: []string{"GeoTmp.geo cannot be used", "Höhen.txt cannot be used"},
		},
		{
			name:     "nothing but placeholders",
			files:    map[string][]byte{"Höhen.txt": spHoehen([3]float64{0, 0, -9999}, [3]float64{40, 0, -9999}, [3]float64{0, 40, -9999})},
			reason:   "Höhen.txt (none of its 3 elevations is a possible ground height, -500 m to 9000 m)\n",
			warnings: []string{"hoehen=none of its 3 elevations"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			projectDir := initSoundPlanProject(t, "EPSG:25832")
			output := importSoundPlan(t, projectDir, writeSoundPlanBundle(t, tc.files))
			report := readSoundPlanReport(t, projectDir)

			wantText(t, output, "Terrain: none made: the elevations of the SoundPLAN project give none: "+tc.reason)
			wantImportWarnings(t, output, report, tc.warnings...)

			if strings.Contains(output, "Warning: ") {
				t.Errorf("the console repeats the reason as warnings:\n%s", output)
			}

			if report.TerrainSource != "" || report.Terrain.Source != "" || report.Terrain.Status != soundPlanTerrainNotCreated {
				t.Errorf("terrain block = %+v from %q, want not_created without a source", report.Terrain, report.TerrainSource)
			}

			wantNoProjectFile(t, projectDir, storedTerrainPath)
		})
	}
}

// receiverBundle is a SoundPLAN project with slopeSamples as its ground and
// receivers at the positions.
func receiverBundle(t *testing.T, positions ...[2]float64) string {
	t.Helper()

	return writeSoundPlanBundle(t, map[string][]byte{
		"GeoTmp.geo": spGeoTmpPoints(slopeSamples()...), "GeoObjs.geo": spReceivers(positions...),
	})
}

// TestImportSoundPlanDoesNotActivateATerrainWithoutReceivers pins that a
// surface that lies under no receiver is saved and offered, not put to use.
func TestImportSoundPlanDoesNotActivateATerrainWithoutReceivers(t *testing.T) {
	t.Parallel()

	const reason = "the terrain made from GeoTmp.geo has no height at any receiver of the model (2)"

	bundleDir := receiverBundle(t, [2]float64{60, 20}, [2]float64{20, 90})
	projectDir := initSoundPlanProject(t, "EPSG:25832")
	output := importSoundPlan(t, projectDir, bundleDir)
	report := readSoundPlanReport(t, projectDir)

	wantText(t, output, "Terrain: made but not put to use: "+reason+". It is in "+candidateTerrainPath+"\n",
		"A normative Schall 03 run refuses a terrain that reaches no receiver\n")
	wantImportWarnings(t, output, report, reason)

	if listed := listedTerrain(t, projectDir); listed != "" {
		t.Errorf("the project lists a terrain, %s", listed)
	}

	wantNoProjectFile(t, projectDir, storedTerrainPath)

	block := report.Terrain
	if block.Status != soundPlanTerrainNotActivated || block.Reason != reason || block.CandidatePath != candidateTerrainPath ||
		block.TerrainPath != "" || block.Source != "GeoTmp.geo" || report.TerrainSource != "GeoTmp.geo" {
		t.Errorf("terrain block = %+v, want not_activated with reason, source and candidate", block)
	}

	if block.Receivers == nil || *block.Receivers != (soundPlanTerrainReceivers{Total: 2}) {
		t.Errorf("receivers = %+v, want none of 2", block.Receivers)
	}

	result := importJSON(t, projectDir, bundleDir)
	if result.Status != soundPlanTerrainNotActivated || result.Reason != reason || result.ReplaceCommand == "" {
		t.Errorf("soundplan_terrain = %+v, want not_activated with the command", result)
	}

	candidate := readProjectFile(t, projectDir, candidateTerrainPath)

	mustRunCLI(t, commandIn(t, output)...)

	if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), candidate) || listedTerrain(t, projectDir) != storedTerrainPath {
		t.Error("the printed command did not put the terrain to use")
	}

	// Once the user has put it to use it stays, and the note stays with it.
	output = importSoundPlan(t, projectDir, bundleDir)
	wantText(t, output, "Terrain: unchanged", "Note: "+reason+"\n")
}

// TestImportSoundPlanCountsTheReceiversOnTheTerrain pins the rest of the
// receiver check: a surface under some of them is used, with a warning, and one
// under all or without any is used without.
func TestImportSoundPlanCountsTheReceiversOnTheTerrain(t *testing.T) {
	t.Parallel()

	t.Run("some", func(t *testing.T) {
		t.Parallel()

		const warning = "the terrain made from GeoTmp.geo has no height at 1 of the model's 3 receivers"

		projectDir := initSoundPlanProject(t, "EPSG:25832")
		output := importSoundPlan(t, projectDir, receiverBundle(t, [2]float64{11, 31}, [2]float64{60, 20}, [2]float64{31, 11}))
		report := readSoundPlanReport(t, projectDir)

		wantText(t, output, "Terrain: stored", "Warning: "+warning+"\n")
		wantImportWarnings(t, output, report, warning)

		if block := report.Terrain; block.Receivers == nil || *block.Receivers != (soundPlanTerrainReceivers{Total: 3, Covered: 2}) {
			t.Errorf("receivers = %+v, want 2 of 3", block.Receivers)
		}
	})

	t.Run("all", func(t *testing.T) {
		t.Parallel()

		projectDir := initSoundPlanProject(t, "EPSG:25832")
		output := importSoundPlan(t, projectDir, receiverBundle(t, [2]float64{11, 31}))

		if strings.Contains(output, "Warning: ") {
			t.Errorf("a warning about a receiver on the terrain:\n%s", output)
		}

		if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainStored || *block.Receivers != (soundPlanTerrainReceivers{Total: 1, Covered: 1}) {
			t.Errorf("terrain block = %+v, want stored, with 1 of 1 receivers", block)
		}
	})

	t.Run("none on the surface, and the project has a terrain", func(t *testing.T) {
		t.Parallel()

		projectDir, before := projectWithOtherTerrain(t)
		output := importSoundPlan(t, projectDir, receiverBundle(t, [2]float64{60, 20}))

		wantText(t, output, "Terrain: kept as it was", "Note: the terrain made from GeoTmp.geo has no height at any receiver")

		if block := readSoundPlanReport(t, projectDir).Terrain; block.Status != soundPlanTerrainKept {
			t.Errorf("terrain block = %+v, want kept", block)
		}

		if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), before) {
			t.Error("the project's terrain was replaced")
		}
	})
}

// TestImportSoundPlanWithAnOldCandidateItCannotRemove pins that an import whose
// model and terrain are saved does not fail over a file it wanted to tidy away.
// A folder that is not empty is nothing os.Remove removes on any platform.
func TestImportSoundPlanWithAnOldCandidateItCannotRemove(t *testing.T) {
	t.Parallel()

	const warning = candidateTerrainPath + " is still there and is not from this import; it could not be removed: "

	for name, files := range map[string]map[string][]byte{
		soundPlanTerrainStored:     {"GeoTmp.geo": spGeoTmpPoints(slopeSamples()...)},
		soundPlanTerrainNotCreated: nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			projectDir := initSoundPlanProject(t, "EPSG:25832")
			bundleDir := writeSoundPlanBundle(t, files)

			err := os.MkdirAll(filepath.Join(projectDir, filepath.FromSlash(candidateTerrainPath), "full"), 0o750)
			if err != nil {
				t.Fatalf("block the candidate: %v", err)
			}

			output := importSoundPlan(t, projectDir, bundleDir)
			report := readSoundPlanReport(t, projectDir)

			wantText(t, output, "Warning: "+warning)
			wantImportWarnings(t, output, report, warning)

			if report.Terrain.Status != name || report.Terrain.RemovedCandidate {
				t.Errorf("terrain block = %+v, want %s and no removed candidate", report.Terrain, name)
			}

			if strings.Contains(output, projectDir+"/.noise/model/soundplan") || strings.Contains(output, "Removed the") {
				t.Errorf("the warning names the project's folder, or the file counts as removed:\n%s", output)
			}

			result := importJSON(t, projectDir, bundleDir)
			if len(result.Warnings) != 1 || !strings.HasPrefix(result.Warnings[0], warning) {
				t.Errorf("soundplan_terrain = %+v, want the warning", result)
			}
		})
	}
}
