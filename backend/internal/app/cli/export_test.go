package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/io/projectfs"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/report/reporting"
)

func TestExportGeneratesReportBundle(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase20", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(
		t,
		"--project", projectDir,
		"run",
		"--standard", "dummy-freefield",
		"--param", "grid_resolution_m=10",
		"--param", "grid_padding_m=0",
		"--param", "source_emission_db=90",
		"--param", "receiver_height_m=4",
		"--param", "chunk_size=3",
		"--param", "workers=2",
	)
	mustRunCLI(t, "--project", projectDir, "export")

	bundleDir := latestExportBundleDir(t, projectDir)
	assertFileExists(t, filepath.Join(bundleDir, "report.md"))
	assertFileExists(t, filepath.Join(bundleDir, "report.html"))
	assertFileExists(t, filepath.Join(bundleDir, "report.typ"))
	assertFileExists(t, filepath.Join(bundleDir, "report-context.json"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "receivers.json"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "run-summary.json"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "ldummy.json"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "ldummy.bin"))

	reportMarkdown, err := os.ReadFile(filepath.Join(bundleDir, "report.md"))
	if err != nil {
		t.Fatalf("read report markdown: %v", err)
	}

	reportText := string(reportMarkdown)
	for _, section := range []string{
		"## Input overview",
		"## Standard ID + version/profile + parameters",
		"## Maps/images",
		"## Tables (receiver stats)",
		"## QA status (which suites passed)",
	} {
		if !strings.Contains(reportText, section) {
			t.Fatalf("missing report section %q", section)
		}
	}

	summaryPayload, err := os.ReadFile(filepath.Join(bundleDir, "export-summary.json"))
	if err != nil {
		t.Fatalf("read export summary: %v", err)
	}

	var summary map[string]any

	err = json.Unmarshal(summaryPayload, &summary)
	if err != nil {
		t.Fatalf("decode export summary: %v", err)
	}

	generatedReports, ok := summary["generated_reports"].([]any)
	if !ok || len(generatedReports) < 3 {
		t.Fatalf("expected generated report files in summary, got %#v", summary["generated_reports"])
	}

	if projectCRS, ok := summary["project_crs"].(string); !ok || projectCRS != "EPSG:25832" {
		t.Fatalf("expected project_crs=EPSG:25832, got %v", summary["project_crs"])
	}

	if tier, ok := summary["evidence_tier"].(string); !ok || tier == "" {
		t.Fatalf("expected a non-empty evidence_tier in the export summary, got %#v", summary["evidence_tier"])
	}

	copiedFiles := anySliceToStrings(summary["copied_files"])
	for _, expected := range []string{"results/receivers.json", "results/run-summary.json", "provenance.json", "model/model.normalized.geojson"} {
		if !slices.Contains(copiedFiles, expected) {
			t.Fatalf("expected copied file %q in export summary", expected)
		}
	}

	assertFileExists(t, filepath.Join(bundleDir, "model", "model.normalized.geojson"))

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	foundHTMLArtifact := false
	foundTypstArtifact := false

	for _, artifact := range proj.Artifacts {
		if artifact.Kind == "export.report_html" {
			foundHTMLArtifact = true
		}

		if artifact.Kind == "export.report_typst" {
			foundTypstArtifact = true
		}
	}

	if !foundHTMLArtifact {
		t.Fatalf("expected export.report_html artifact in project manifest")
	}

	if !foundTypstArtifact {
		t.Fatalf("expected export.report_typst artifact in project manifest")
	}
}

func TestExportSkipReport(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase20Skip", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield")
	mustRunCLI(t, "--project", projectDir, "export", "--skip-report")

	bundleDir := latestExportBundleDir(t, projectDir)

	_, err := os.Stat(filepath.Join(bundleDir, "report.html"))
	if !os.IsNotExist(err) {
		t.Fatalf("expected report.html to be skipped")
	}

	_, err = os.Stat(filepath.Join(bundleDir, "report.typ"))
	if !os.IsNotExist(err) {
		t.Fatalf("expected report.typ to be skipped")
	}

	summaryPayload, err := os.ReadFile(filepath.Join(bundleDir, "export-summary.json"))
	if err != nil {
		t.Fatalf("read export summary: %v", err)
	}

	var summary map[string]any

	err = json.Unmarshal(summaryPayload, &summary)
	if err != nil {
		t.Fatalf("decode export summary: %v", err)
	}

	if generated, exists := summary["generated_reports"]; exists && len(anySliceToStrings(generated)) > 0 {
		t.Fatalf("expected generated_reports to be empty when --skip-report is set, got %#v", generated)
	}
}

func TestExportHandlesCustomReceiverRunsWithoutRasterArtifacts(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "rls19_custom_receivers.geojson")

	payload := []byte(`{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {"id": "rls19-rd-1", "kind": "source", "source_type": "line"},
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    },
    {
      "type": "Feature",
      "properties": {"id": "rcv-1", "kind": "receiver", "height_m": 4},
      "geometry": {"type": "Point", "coordinates": [20, 15]}
    }
  ]
}`)

	err := os.WriteFile(modelPath, payload, 0o600)
	if err != nil {
		t.Fatalf("write custom model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase30Export", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")
	mustRunCLI(t, "--project", projectDir, "export")

	bundleDir := latestExportBundleDir(t, projectDir)
	assertFileExists(t, filepath.Join(bundleDir, "report.md"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "receivers.json"))
	assertFileExists(t, filepath.Join(bundleDir, "results", "run-summary.json"))

	_, err = os.Stat(filepath.Join(bundleDir, "results", "rls19-road.json"))
	if !os.IsNotExist(err) {
		t.Fatalf("expected no raster metadata in export bundle, got err=%v", err)
	}

	reportMarkdown, err := os.ReadFile(filepath.Join(bundleDir, "report.md"))
	if err != nil {
		t.Fatalf("read report markdown: %v", err)
	}

	if !strings.Contains(string(reportMarkdown), "No map/image artifacts were available") {
		t.Fatalf("expected no-map note in report markdown")
	}
}

func TestExportTargetCRSReprojectsModelGeoJSON(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "CRSExport", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield")
	mustRunCLI(t, "--project", projectDir, "export", "--target-crs", "EPSG:4326")

	bundleDir := latestExportBundleDir(t, projectDir)
	geojsonPath := filepath.Join(bundleDir, "model", "model.normalized.geojson")
	assertFileExists(t, geojsonPath)

	data, err := os.ReadFile(geojsonPath)
	if err != nil {
		t.Fatalf("read exported geojson: %v", err)
	}

	var fc map[string]any

	err = json.Unmarshal(data, &fc)
	if err != nil {
		t.Fatalf("decode exported geojson: %v", err)
	}

	// Check that CRS metadata reflects the target CRS.
	crs, ok := fc["crs"].(map[string]any)
	if !ok {
		t.Fatalf("expected crs metadata in exported geojson")
	}

	crsProps, ok := crs["properties"].(map[string]any)
	if !ok {
		t.Fatalf("expected crs properties")
	}

	if crsProps["name"] != "EPSG:4326" {
		t.Fatalf("expected CRS name=EPSG:4326, got %v", crsProps["name"])
	}
}

func TestExportRejectsPDFWithSkipReport(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase20PDFConflict", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield")

	err := runCLI("--project", projectDir, "export", "--skip-report", "--pdf")
	if err == nil {
		t.Fatal("expected export command error")
	}

	if !strings.Contains(err.Error(), "--pdf cannot be used together with --skip-report") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestExportCarriesEvidenceTierFromProvenance pins the tier the bundle reports to
// the tier the run itself recorded, and checks that a scaffold-tier run is called
// out in the generated report.
func TestExportCarriesEvidenceTierFromProvenance(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase20Tier", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield")

	stampProvenanceEvidenceTier(t, projectDir, "scaffold")

	mustRunCLI(t, "--project", projectDir, "export")

	bundleDir := latestExportBundleDir(t, projectDir)

	summaryPayload, err := os.ReadFile(filepath.Join(bundleDir, "export-summary.json"))
	if err != nil {
		t.Fatalf("read export summary: %v", err)
	}

	var summary map[string]any

	err = json.Unmarshal(summaryPayload, &summary)
	if err != nil {
		t.Fatalf("decode export summary: %v", err)
	}

	if summary["evidence_tier"] != "scaffold" {
		t.Fatalf("unexpected evidence_tier in export summary: %#v", summary["evidence_tier"])
	}

	reportMarkdown, err := os.ReadFile(filepath.Join(bundleDir, "report.md"))
	if err != nil {
		t.Fatalf("read report markdown: %v", err)
	}

	reportText := string(reportMarkdown)
	if !strings.Contains(reportText, "- Evidence tier: scaffold") {
		t.Fatalf("expected the evidence tier row in the report: %s", reportText)
	}

	if !strings.Contains(reportText, "scaffold-tier standards module") {
		t.Fatalf("expected the scaffold disclosure note in the report: %s", reportText)
	}
}

// TestExportReportsUnknownEvidenceTierWithoutProvenanceMetadata covers runs whose
// provenance predates the evidence-tier disclosure: the export must still succeed
// and must not invent a tier.
func TestExportReportsUnknownEvidenceTierWithoutProvenanceMetadata(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := testdataPath(t, "phase8", "model.geojson")

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Phase20NoTier", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield")

	stampProvenanceEvidenceTier(t, projectDir, "")

	mustRunCLI(t, "--project", projectDir, "export")

	bundleDir := latestExportBundleDir(t, projectDir)

	summaryPayload, err := os.ReadFile(filepath.Join(bundleDir, "export-summary.json"))
	if err != nil {
		t.Fatalf("read export summary: %v", err)
	}

	var summary map[string]any

	err = json.Unmarshal(summaryPayload, &summary)
	if err != nil {
		t.Fatalf("decode export summary: %v", err)
	}

	if summary["evidence_tier"] != reporting.UnknownEvidenceTier {
		t.Fatalf("unexpected evidence_tier in export summary: %#v", summary["evidence_tier"])
	}
}

// stampProvenanceEvidenceTier rewrites the evidence tier in every run provenance
// file of a project. An empty tier removes the key, which reproduces provenance
// written before the tier was disclosed.
func stampProvenanceEvidenceTier(t *testing.T, projectDir string, tier string) {
	t.Helper()

	matches, err := filepath.Glob(filepath.Join(projectDir, ".noise", "runs", "*", "provenance.json"))
	if err != nil {
		t.Fatalf("glob provenance files: %v", err)
	}

	if len(matches) == 0 {
		t.Fatal("expected at least one provenance file")
	}

	for _, path := range matches {
		payload, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read provenance %s: %v", path, err)
		}

		var provenance map[string]any

		err = json.Unmarshal(payload, &provenance)
		if err != nil {
			t.Fatalf("decode provenance %s: %v", path, err)
		}

		metadata, ok := provenance["metadata"].(map[string]any)
		if !ok {
			metadata = map[string]any{}
		}

		if tier == "" {
			delete(metadata, reporting.ProvenanceEvidenceTierKey)
		} else {
			metadata[reporting.ProvenanceEvidenceTierKey] = tier
		}

		provenance["metadata"] = metadata

		updated, err := json.MarshalIndent(provenance, "", "  ")
		if err != nil {
			t.Fatalf("encode provenance %s: %v", path, err)
		}

		err = os.WriteFile(path, updated, 0o600)
		if err != nil {
			t.Fatalf("write provenance %s: %v", path, err)
		}
	}
}

func latestExportBundleDir(t *testing.T, projectDir string) string {
	t.Helper()

	exportRoot := filepath.Join(projectDir, ".noise", "exports")

	entries, err := os.ReadDir(exportRoot)
	if err != nil {
		t.Fatalf("read exports directory: %v", err)
	}

	if len(entries) == 0 {
		t.Fatal("expected at least one export bundle")
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		names = append(names, entry.Name())
	}

	if len(names) == 0 {
		t.Fatal("expected at least one export bundle directory")
	}

	slices.Sort(names)

	return filepath.Join(exportRoot, names[len(names)-1])
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()

	_, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected file %s: %v", path, err)
	}
}

func anySliceToStrings(value any) []string {
	rawSlice, ok := value.([]any)
	if !ok {
		return nil
	}

	out := make([]string, 0, len(rawSlice))
	for _, item := range rawSlice {
		text, ok := item.(string)
		if !ok {
			continue
		}

		out = append(out, text)
	}

	return out
}

// An interval too small for the run's levels is the user's to change, so it is
// refused as their input rather than as an internal failure. It used to keep the
// export running until the memory was gone.
func TestExportRefusesAContourIntervalThatGivesTooManyLevels(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Tiny interval", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", testdataPath(t, "phase8", "model.geojson"))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield",
		"--param", "grid_resolution_m=10", "--param", "grid_padding_m=0")

	for _, format := range []string{"contour-geojson", "contour-gpkg"} {
		err := runCLI("--project", projectDir, "export", "--format", format, "--contour-interval", "1e-300")

		var appErr *domainerrors.AppError
		if !errors.As(err, &appErr) || appErr.Kind != domainerrors.KindUserInput {
			t.Errorf("%s: error %v, want a user-input refusal", format, err)
		}
	}
}

// Every file `--format` writes has to reach the manifest. Before this it
// reached `export-summary.json` and nothing else: no ArtifactRef meant no id,
// and `GET /api/v1/artifacts/{id}/content` had nothing to serve, so the
// frontend had no URL for a GeoTIFF or a contour set.
func TestExportRegistersAnArtifactForEveryFormatFile(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Formats", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", testdataPath(t, "phase8", "model.geojson"))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield",
		"--param", "grid_resolution_m=10", "--param", "grid_padding_m=0")
	mustRunCLI(t, "--project", projectDir, "export",
		"--format", "geotiff,cog,gpkg,contour-geojson,contour-gpkg,soundplan-shp")

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("open project: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	byKind := map[string][]project.ArtifactRef{}

	for _, ref := range proj.Artifacts {
		if strings.HasPrefix(ref.Kind, "export.format_") {
			byKind[ref.Kind] = append(byKind[ref.Kind], ref)
		}
	}

	for _, kind := range []string{
		project.ArtifactKindExportFormatGeoTIFF,
		project.ArtifactKindExportFormatCOG,
		project.ArtifactKindExportFormatGeoPackage,
		project.ArtifactKindExportFormatContourGeoJSON,
		project.ArtifactKindExportFormatContourGPKG,
		project.ArtifactKindExportFormatSoundPLAN,
	} {
		if len(byKind[kind]) == 0 {
			t.Errorf("no artifact registered for %s", kind)
		}
	}

	seenIDs := map[string]string{}

	for kind, refs := range byKind {
		for _, ref := range refs {
			if previous, clash := seenIDs[ref.ID]; clash {
				t.Fatalf("artifact id %q is used by both %s and %s", ref.ID, previous, kind)
			}

			seenIDs[ref.ID] = kind

			if ref.RunID == "" {
				t.Errorf("%s artifact %q carries no run id", kind, ref.ID)
			}

			// The path must be project-root-relative, not bundle-relative:
			// that is the only form readProjectFile can resolve.
			assertFileExists(t, filepath.Join(store.Root(), filepath.FromSlash(ref.Path)))
		}
	}

	// GeoTIFF and COG write one file per raster band, so one ref per format
	// would silently drop every band after the first.
	if len(byKind[project.ArtifactKindExportFormatGeoPackage]) < 2 {
		t.Errorf("gpkg writes receivers.gpkg and model.gpkg; got %d refs",
			len(byKind[project.ArtifactKindExportFormatGeoPackage]))
	}
}

// `aconiq delete-run` drops every artifact ref belonging to the run and keeps
// the export bundle's bytes, reporting their paths as retained — a bundle may
// already have been delivered. The format artifacts have to be inside that
// promise, which is what the `export.` prefix on their kinds buys: a kind
// without it would have its files deleted along with the run directory.
func TestDeleteRunRetainsTheFormatExportFiles(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Formats", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", testdataPath(t, "phase8", "model.geojson"))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "dummy-freefield",
		"--param", "grid_resolution_m=10", "--param", "grid_padding_m=0")
	mustRunCLI(t, "--project", projectDir, "export", "--format", "geotiff")

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("open project: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	if len(proj.Runs) != 1 {
		t.Fatalf("expected exactly one run, got %d", len(proj.Runs))
	}

	tiffPaths := []string{}

	for _, ref := range proj.Artifacts {
		if ref.Kind == project.ArtifactKindExportFormatGeoTIFF {
			tiffPaths = append(tiffPaths, ref.Path)
		}
	}

	if len(tiffPaths) == 0 {
		t.Fatal("export registered no GeoTIFF artifacts to retain")
	}

	mustRunCLI(t, "--project", projectDir, "delete-run", "--run", proj.Runs[0].ID)

	for _, path := range tiffPaths {
		assertFileExists(t, filepath.Join(store.Root(), filepath.FromSlash(path)))
	}
}

// TestRasterExportErrorClassifiesTheClassicTIFFLimit pins that a raster too
// large for classic TIFF leaves `aconiq export` as user input - the grid is
// the user's to coarsen - while any other GeoTIFF or COG failure stays
// unclassified, for executeFormatExports to report as internal.
//
// A raster that large cannot be run in a test, so the refusal comes from
// EncodeGeoTIFF, which measures the file before it reads a cell: the same
// check, and the same sentinel, as ExportGeoTIFF and ExportCOG.
func TestRasterExportErrorClassifiesTheClassicTIFFLimit(t *testing.T) {
	t.Parallel()

	_, refusal := exportfmt.EncodeGeoTIFF(nil, 1<<29, 1, -9999,
		exportfmt.GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 10, PixelSizeY: -10}, "EPSG:25832")
	if !errors.Is(refusal, exportfmt.ErrRasterTooLargeForTIFF) {
		t.Fatalf("EncodeGeoTIFF of 2^29 cells = %v, want ErrRasterTooLargeForTIFF", refusal)
	}

	err := rasterExportError("cog export", refusal)
	if !domainerrors.IsUserError(err) {
		t.Errorf("the classic TIFF refusal is not classified as user input: %v", err)
	}

	if !errors.Is(err, exportfmt.ErrRasterTooLargeForTIFF) || !strings.Contains(err.Error(), "cog export") {
		t.Errorf("err = %v, want the refusal under the format's name", err)
	}

	other := rasterExportError("geotiff export", errors.New("disk full"))

	var appErr *domainerrors.AppError
	if errors.As(other, &appErr) {
		t.Errorf("an ordinary write failure was classified as %s: %v", appErr.Kind, other)
	}
}
