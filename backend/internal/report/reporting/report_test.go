package reporting

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	typst "github.com/Dadido3/go-typst"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/jsonio"
	"github.com/aconiq/backend/internal/results"
)

func TestBuildRunReportGeneratesRequiredSections(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	provenancePath := filepath.Join(bundleDir, "provenance.json")
	runSummaryPath := filepath.Join(bundleDir, "results", "run-summary.json")
	receiverPath := filepath.Join(bundleDir, "results", "receivers.json")
	rasterMetaPath := filepath.Join(bundleDir, "results", "lden.json")
	modelDumpPath := filepath.Join(bundleDir, "model", "model.dump.json")
	assessmentPath := filepath.Join(bundleDir, "assessment", "16bimschv-assessment.json")

	err := os.MkdirAll(filepath.Dir(runSummaryPath), 0o750)
	if err != nil {
		t.Fatalf("create results dir: %v", err)
	}

	err = os.MkdirAll(filepath.Dir(modelDumpPath), 0o750)
	if err != nil {
		t.Fatalf("create model dir: %v", err)
	}

	err = os.MkdirAll(filepath.Dir(assessmentPath), 0o750)
	if err != nil {
		t.Fatalf("create assessment dir: %v", err)
	}

	provenance := map[string]any{
		"standard": map[string]any{
			"id":      "cnossos-road",
			"version": "2021.1",
			"profile": "eu-default",
		},
		"parameters": map[string]string{
			"grid_resolution_m": "10",
			"min_distance_m":    "1",
		},
		"metadata": map[string]string{
			"evidence_tier": "scaffold",
		},
		"input_hashes": map[string]string{
			".noise/model/model.normalized.geojson": "abc123",
			"traffic/road.geojson":                  "def456",
		},
		"standard_data": map[string]any{
			"algorithm":     "sha256",
			"digest":        "d00d",
			"evidence_tier": "scaffold",
			"tables": []map[string]string{
				{"name": "preview-road/speed-corrections", "digest": "cafe"},
				{"name": "preview-road/base-levels", "digest": "beef"},
			},
		},
	}

	err = writeJSONFile(provenancePath, provenance)
	if err != nil {
		t.Fatalf("write provenance: %v", err)
	}

	runSummary := map[string]any{
		"source_count":   2,
		"receiver_count": 3,
		"grid_width":     3,
		"grid_height":    1,
		"output_hash":    "hash-001",
	}

	err = writeJSONFile(runSummaryPath, runSummary)
	if err != nil {
		t.Fatalf("write run summary: %v", err)
	}

	tableIndicators := []string{"Lden", "Lnight"}

	table := results.ReceiverTable{
		IndicatorOrder: tableIndicators,
		Units:          results.UniformUnits(tableIndicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-1", X: 0, Y: 0, HeightM: 4, Values: map[string]float64{"Lden": 50, "Lnight": 40}},
			{ID: "rx-2", X: 1, Y: 0, HeightM: 4, Values: map[string]float64{"Lden": 55, "Lnight": 45}},
			{ID: "rx-3", X: 2, Y: 0, HeightM: 4, Values: map[string]float64{"Lden": 53, "Lnight": 43}},
		},
	}

	err = results.SaveReceiverTableJSON(receiverPath, table)
	if err != nil {
		t.Fatalf("write receiver table: %v", err)
	}

	err = writeJSONFile(rasterMetaPath, map[string]any{
		"width":      3,
		"height":     1,
		"bands":      1,
		"unit":       "dB",
		"band_names": []string{"Lden"},
		"data_file":  "lden.bin",
	})
	if err != nil {
		t.Fatalf("write raster metadata: %v", err)
	}

	err = os.WriteFile(filepath.Join(bundleDir, "results", "lden.bin"), []byte{1, 2, 3, 4}, 0o600)
	if err != nil {
		t.Fatalf("write raster binary: %v", err)
	}

	err = writeJSONFile(modelDumpPath, map[string]any{
		"source_path":   "traffic/road.geojson",
		"feature_count": 4,
		"counts_by_kind": map[string]int{
			"source":   2,
			"building": 1,
			"barrier":  1,
		},
	})
	if err != nil {
		t.Fatalf("write model dump: %v", err)
	}

	err = writeJSONFile(assessmentPath, map[string]any{
		"law":                "16. BImSchV",
		"source_standard_id": "rls19-road",
		"assessed_count":     2,
		"exceeding_count":    1,
		"category_counts": map[string]int{
			"residential": 2,
		},
		"skipped": []map[string]any{
			{"receiver_id": "rx-3", "reason": "missing 16. BImSchV area category property"},
		},
		"results": []map[string]any{
			{"summary_de": "Empfänger rx-1: Die Immissionsgrenzwerte werden eingehalten."},
			{"summary_de": "Empfänger rx-2: Die Immissionsgrenzwerte werden tags um 2 dB überschritten."},
		},
	})
	if err != nil {
		t.Fatalf("write assessment: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:         bundleDir,
		Project:           project.Project{ProjectID: "proj-1", Name: "Demo", CRS: "EPSG:25832"},
		Run:               project.Run{ID: "run-1", ScenarioID: "default", Status: "completed", StartedAt: time.Unix(100, 0), FinishedAt: time.Unix(200, 0)},
		ProvenancePath:    provenancePath,
		RunSummaryPath:    runSummaryPath,
		ReceiverTablePath: receiverPath,
		RasterMetaPaths:   []string{rasterMetaPath},
		ModelDumpPath:     modelDumpPath,
		AssessmentPath:    assessmentPath,
		QASuites: []QASuiteStatus{
			{Name: "golden", Status: "passed", Details: "phase8 fixture"},
		},
		GeneratedAt: time.Unix(300, 0),
	})
	if err != nil {
		t.Fatalf("build run report: %v", err)
	}

	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown report: %v", err)
	}

	markdownText := string(markdown)
	for _, section := range []string{
		"## Input overview",
		"## Standard ID + version/profile + parameters",
		"## Maps/images",
		"## Tables (receiver stats)",
		"## 16. BImSchV assessment",
		"## QA status (which suites passed)",
	} {
		if !strings.Contains(markdownText, section) {
			t.Fatalf("expected markdown to contain section %q", section)
		}
	}

	for _, row := range []string{
		"- Standard profile: eu-default",
		"- Evidence tier: scaffold",
		"- Standard data digest: sha256:d00d",
		"`preview-road/base-levels` (sha256=beef)",
	} {
		if !strings.Contains(markdownText, row) {
			t.Fatalf("expected markdown to contain row %q: %s", row, markdownText)
		}
	}

	if !strings.Contains(markdownText, "scaffold-tier standards module") {
		t.Fatalf("expected the scaffold disclosure note in markdown: %s", markdownText)
	}

	// The unit is a column of the stats table, so it sits between the
	// indicator and its numbers: a row that lost it would still read as a row.
	if !strings.Contains(markdownText, "Lden | dB | 50.000 | 52.667 | 55.000") {
		t.Fatalf("expected receiver stats row in markdown: %s", markdownText)
	}

	html, err := os.ReadFile(report.HTMLPath)
	if err != nil {
		t.Fatalf("read html report: %v", err)
	}

	htmlText := string(html)
	if !strings.Contains(htmlText, "<h2>QA status (which suites passed)</h2>") {
		t.Fatalf("expected QA section in html report")
	}

	if !strings.Contains(htmlText, "<h2>16. BImSchV assessment</h2>") {
		t.Fatalf("expected assessment section in html report")
	}

	if !strings.Contains(htmlText, "<li>Evidence tier: scaffold</li>") {
		t.Fatalf("expected evidence tier row in html report: %s", htmlText)
	}

	if !strings.Contains(htmlText, "<li>Standard data digest: <code>sha256:d00d</code></li>") {
		t.Fatalf("expected standard data digest row in html report: %s", htmlText)
	}

	if !strings.Contains(htmlText, "<td><code>preview-road/speed-corrections</code></td><td><code>cafe</code></td>") {
		t.Fatalf("expected standard data table row in html report: %s", htmlText)
	}

	if !strings.Contains(htmlText, "scaffold-tier standards module") {
		t.Fatalf("expected the scaffold disclosure note in html report: %s", htmlText)
	}

	typstSource, err := os.ReadFile(report.TypstPath)
	if err != nil {
		t.Fatalf("read typst report: %v", err)
	}

	if !strings.Contains(string(typstSource), "#show: doc => template(report)") {
		t.Fatalf("expected typst template entrypoint")
	}

	if !strings.Contains(string(typstSource), "[== 16. BImSchV assessment]") {
		t.Fatalf("expected assessment section in typst source")
	}

	if !strings.Contains(string(typstSource), "[Evidence tier: #report.EvidenceTier]") {
		t.Fatalf("expected evidence tier row in typst source")
	}

	if !strings.Contains(string(typstSource), "\"EvidenceTier\": \"scaffold\"") {
		t.Fatalf("expected evidence tier value in typst source: %s", typstSource)
	}

	if !strings.Contains(string(typstSource), "[Standard data digest: #report.StandardDataDigest]") {
		t.Fatalf("expected standard data digest row in typst source")
	}

	if !strings.Contains(string(typstSource), "\"StandardDataDigest\": \"sha256:d00d\"") {
		t.Fatalf("expected standard data digest value in typst source: %s", typstSource)
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	indicators, ok := context["indicators"].([]any)
	if !ok || len(indicators) != 2 {
		t.Fatalf("expected two indicator stats in context, got %#v", context["indicators"])
	}

	assessment, ok := context["assessment"].(map[string]any)
	if !ok {
		t.Fatalf("expected assessment block in context, got %#v", context["assessment"])
	}

	if assessment["law"] != "16. BImSchV" {
		t.Fatalf("unexpected assessment law: %#v", assessment["law"])
	}

	if context["evidence_tier"] != "scaffold" {
		t.Fatalf("unexpected evidence tier in context: %#v", context["evidence_tier"])
	}

	if context["standard_data_digest"] != "sha256:d00d" {
		t.Fatalf("unexpected standard data digest in context: %#v", context["standard_data_digest"])
	}

	// The tables are rendered sorted by name regardless of the order the
	// manifest listed them in, so a digest mismatch is attributable.
	tables, ok := context["standard_data_tables"].([]any)
	if !ok || len(tables) != 2 {
		t.Fatalf("expected two standard data tables in context, got %#v", context["standard_data_tables"])
	}

	first, ok := tables[0].(map[string]any)
	if !ok || first["name"] != "preview-road/base-levels" {
		t.Fatalf("standard data tables are not sorted by name: %#v", tables)
	}
}

func TestBuildRunReportReportsUnknownEvidenceTierWithoutProvenance(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()

	report, err := BuildRunReport(BuildOptions{
		BundleDir: bundleDir,
		Project:   project.Project{ProjectID: "proj-4", Name: "NoProvenance"},
		Run:       project.Run{ID: "run-4", ScenarioID: "default", Status: "completed"},
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown: %v", err)
	}

	markdownText := string(markdown)
	if !strings.Contains(markdownText, "- Evidence tier: "+UnknownEvidenceTier) {
		t.Fatalf("expected the unknown evidence tier row, got: %s", markdownText)
	}

	if strings.Contains(markdownText, "scaffold-tier standards module") {
		t.Fatalf("unexpected scaffold disclosure for an unknown tier: %s", markdownText)
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if context["evidence_tier"] != UnknownEvidenceTier {
		t.Fatalf("unexpected evidence tier in context: %#v", context["evidence_tier"])
	}
}

// TestBuildRunReportRendersAbsentStandardDataCleanly covers a run against a
// module that carries no coefficient data at all, such as dummy-freefield. The
// row must say so rather than render blank, which a reader could mistake for a
// missing value rather than an absent one.
func TestBuildRunReportRendersAbsentStandardDataCleanly(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	provenancePath := filepath.Join(bundleDir, "provenance.json")

	err := writeJSONFile(provenancePath, map[string]any{
		"standard": map[string]any{
			"id":      "dummy-freefield",
			"version": "v0",
			"profile": "default",
		},
		"metadata":     map[string]string{"evidence_tier": "test-fixture"},
		"input_hashes": map[string]string{},
	})
	if err != nil {
		t.Fatalf("write provenance: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:      bundleDir,
		Project:        project.Project{ProjectID: "proj-5", Name: "NoStandardData"},
		Run:            project.Run{ID: "run-5", ScenarioID: "default", Status: "completed"},
		ProvenancePath: provenancePath,
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown: %v", err)
	}

	markdownText := string(markdown)
	if !strings.Contains(markdownText, "- Standard data digest: "+NoStandardData) {
		t.Fatalf("expected the absent standard data row, got: %s", markdownText)
	}

	if strings.Contains(markdownText, "- Standard data tables:") {
		t.Fatalf("unexpected standard data table list for a module carrying none: %s", markdownText)
	}

	html, err := os.ReadFile(report.HTMLPath)
	if err != nil {
		t.Fatalf("read html: %v", err)
	}

	if !strings.Contains(string(html), "<li>Standard data digest: <code>"+NoStandardData+"</code></li>") {
		t.Fatalf("expected the absent standard data row in html: %s", html)
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if context["standard_data_digest"] != NoStandardData {
		t.Fatalf("unexpected standard data digest in context: %#v", context["standard_data_digest"])
	}

	tables, ok := context["standard_data_tables"].([]any)
	if !ok || len(tables) != 0 {
		t.Fatalf("expected an empty standard data table list, got %#v", context["standard_data_tables"])
	}
}

func TestBuildRunReportUsesDefaultQABaseline(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()

	report, err := BuildRunReport(BuildOptions{
		BundleDir: bundleDir,
		Project:   project.Project{ProjectID: "proj-2", Name: "NoData"},
		Run:       project.Run{ID: "run-2", ScenarioID: "default", Status: "completed"},
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown: %v", err)
	}

	text := string(markdown)
	if !strings.Contains(text, "acceptance-baseline") {
		t.Fatalf("expected default QA suite row, got: %s", text)
	}
}

func TestBuildRunReportCompilesPDFWhenRequested(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	compiler := &stubPDFCompiler{}
	generatedAt := time.Unix(300, 0)

	report, err := BuildRunReport(BuildOptions{
		BundleDir:   bundleDir,
		Project:     project.Project{ProjectID: "proj-3", Name: "PDFDemo", CRS: "EPSG:25832"},
		Run:         project.Run{ID: "run-3", ScenarioID: "default", Status: "completed"},
		GeneratedAt: generatedAt,
		GeneratePDF: true,
		PDFCompiler: compiler,
	})
	if err != nil {
		t.Fatalf("build pdf report: %v", err)
	}

	assertFileContents(t, report.PDFPath, "%PDF-stub")

	if compiler.compileCalls != 1 {
		t.Fatalf("expected one compile call, got %d", compiler.compileCalls)
	}

	if compiler.options == nil {
		t.Fatal("expected compile options to be captured")
	}

	if compiler.options.Format != typst.OutputFormatPDF {
		t.Fatalf("unexpected format: %v", compiler.options.Format)
	}

	if !compiler.options.IgnoreSystemFonts {
		t.Fatal("expected deterministic embedded-font mode")
	}

	if compiler.options.Jobs != 1 {
		t.Fatalf("expected single-job compilation, got %d", compiler.options.Jobs)
	}

	if !compiler.options.CreationTime.Equal(generatedAt.UTC()) {
		t.Fatalf("unexpected creation time: %s", compiler.options.CreationTime)
	}

	if !strings.Contains(compiler.input, "\"TemplateVersion\": \"report-pdf-v1\"") {
		t.Fatalf("expected template version in typst input: %s", compiler.input)
	}
}

// failingPDFCompiler stops half-way, as a Typst process that dies does.
type failingPDFCompiler struct{}

func (failingPDFCompiler) Compile(_ io.Reader, output io.Writer, _ *typst.OptionsCompile) error {
	_, err := io.WriteString(output, "%PDF-half")
	if err != nil {
		return err
	}

	return errors.New("typst died")
}

// A compile that fails part-way leaves the previous PDF, and no half of a new one.
func TestAFailedPDFCompileLeavesThePreviousReport(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "report.pdf")

	err := os.WriteFile(path, []byte("%PDF-previous"), 0o600)
	if err != nil {
		t.Fatalf("seed the previous report: %v", err)
	}

	err = writePDF(path, reportContext{}, time.Unix(300, 0), BuildOptions{PDFCompiler: failingPDFCompiler{}})
	if err == nil || !strings.Contains(err.Error(), "typst died") {
		t.Fatalf("error = %v, want the compiler's", err)
	}

	assertFileContents(t, path, "%PDF-previous")

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("the failed compile left %v behind", entries)
	}
}

type stubPDFCompiler struct {
	compileCalls int
	input        string
	options      *typst.OptionsCompile
}

func (s *stubPDFCompiler) Compile(input io.Reader, output io.Writer, options *typst.OptionsCompile) error {
	s.compileCalls++
	s.options = options

	payload, err := io.ReadAll(input)
	if err != nil {
		return err
	}

	s.input = string(payload)

	_, err = bytes.NewBufferString("%PDF-stub").WriteTo(output)

	return err
}

func assertFileContents(t *testing.T, path string, expected string) {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file %s: %v", path, err)
	}

	if string(payload) != expected {
		t.Fatalf("unexpected file contents for %s: %q", path, string(payload))
	}
}

func writeJSONFile(path string, value any) error {
	encoded, err := jsonio.Marshal(value)
	if err != nil {
		return err
	}

	return os.WriteFile(path, encoded, 0o600)
}

// TestBuildRunReportCountsParkingSourcesSeparately pins the audit report against
// a run that carries only RLS-19 Parkplätze. source_count counts road sources,
// so such a run reports zero of them; without the parking row beside it the
// report would state "Source count: 0" for a run that computed a source.
func TestBuildRunReportCountsParkingSourcesSeparately(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	provenancePath := filepath.Join(bundleDir, "provenance.json")
	runSummaryPath := filepath.Join(bundleDir, "run-summary.json")

	err := writeJSONFile(provenancePath, map[string]any{
		"standard": map[string]any{
			"id":      "rls19-road",
			"version": "2019",
			"profile": "default",
		},
		"metadata":     map[string]string{"evidence_tier": "normative"},
		"input_hashes": map[string]string{},
	})
	if err != nil {
		t.Fatalf("write provenance: %v", err)
	}

	err = writeJSONFile(runSummaryPath, map[string]any{
		"source_count":         0,
		"parking_source_count": 1,
		"receiver_count":       1,
	})
	if err != nil {
		t.Fatalf("write run summary: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:      bundleDir,
		Project:        project.Project{ProjectID: "proj-6", Name: "ParkingOnly"},
		Run:            project.Run{ID: "run-6", ScenarioID: "default", Status: "completed"},
		ProvenancePath: provenancePath,
		RunSummaryPath: runSummaryPath,
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown: %v", err)
	}

	if !strings.Contains(string(markdown), "- Parking source count: 1") {
		t.Fatalf("expected the parking source row in markdown, got: %s", markdown)
	}

	html, err := os.ReadFile(report.HTMLPath)
	if err != nil {
		t.Fatalf("read html: %v", err)
	}

	if !strings.Contains(string(html), "<li>Parking source count: 1</li>") {
		t.Fatalf("expected the parking source row in html: %s", html)
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if context["parking_source_count"] != "1" {
		t.Fatalf("unexpected parking source count in context: %#v", context["parking_source_count"])
	}
}

// A run exported after upgrading, whose artifacts were written before the unit
// was per indicator.
//
// This broke: loadReceiverTable decoded the artifact itself rather than going
// through results.LoadReceiverTableJSON, so the scalar "unit" was dropped and
// Validate then refused the table for carrying no units at all — `aconiq
// export` aborted on every run already on disk. The fix is that reporting owns
// no second decoder; the legacy expansion lives in one place and every reader
// goes through it.
func TestBuildRunReportReadsAReceiverTableWrittenBeforePerIndicatorUnits(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	receiverPath := filepath.Join(bundleDir, "receivers.json")

	// Written by hand in the old shape: a scalar "unit", no "units".
	legacy := `{
		"indicator_order": ["Lden", "Lnight"],
		"unit": "dB",
		"records": [
			{"id": "rx-1", "x": 1, "y": 2, "height_m": 4, "values": {"Lden": 55, "Lnight": 45}}
		]
	}`

	err := os.WriteFile(receiverPath, []byte(legacy), 0o600)
	if err != nil {
		t.Fatalf("write legacy receiver table: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:         bundleDir,
		Project:           project.Project{ProjectID: "proj-1", Name: "Demo", CRS: "EPSG:25832"},
		Run:               project.Run{ID: "run-1", ScenarioID: "default", Status: "completed"},
		ReceiverTablePath: receiverPath,
		GeneratedAt:       time.Unix(300, 0),
	})
	if err != nil {
		t.Fatalf("build run report over a legacy table: %v", err)
	}

	// And the expansion reached the rendered table, not just the validation.
	markdown, err := os.ReadFile(report.MarkdownPath)
	if err != nil {
		t.Fatalf("read markdown: %v", err)
	}

	if !strings.Contains(string(markdown), "| Lden | dB |") {
		t.Fatalf("markdown does not name the expanded unit:\n%s", markdown)
	}
}

// A run over facade receivers nobody confirmed carries that caveat to a reader
// who never sees the model: the counts reach the report context and a note in
// every rendering.
func TestBuildRunReportStatesUnconfirmedFacadeReceivers(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	provenancePath := filepath.Join(bundleDir, "provenance.json")
	runSummaryPath := filepath.Join(bundleDir, "run-summary.json")

	err := writeJSONFile(provenancePath, map[string]any{
		"standard": map[string]any{
			"id":      "rls19-road",
			"version": "2019",
			"profile": "default",
		},
		"metadata":     map[string]string{"evidence_tier": "normative", "allow_unconfirmed": "true"},
		"input_hashes": map[string]string{},
	})
	if err != nil {
		t.Fatalf("write provenance: %v", err)
	}

	err = writeJSONFile(runSummaryPath, map[string]any{
		"receiver_count":              48,
		"facade_proposed_count":       48,
		"facade_assumed_height_count": 24,
		"facade_rejected_count":       2,
	})
	if err != nil {
		t.Fatalf("write run summary: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:      bundleDir,
		Project:        project.Project{ProjectID: "proj-7", Name: "Facade"},
		Run:            project.Run{ID: "run-7", ScenarioID: "default", Status: "completed"},
		ProvenancePath: provenancePath,
		RunSummaryPath: runSummaryPath,
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	for _, path := range []string{report.MarkdownPath, report.HTMLPath, report.TypstPath} {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		for _, part := range []string{"48 proposed facade receiver", "24 facade receiver(s) with an assumed slab height", "--allow-unconfirmed", "2 rejected"} {
			if !strings.Contains(string(rendered), part) {
				t.Fatalf("%s does not state %q:\n%s", filepath.Base(path), part, rendered)
			}
		}
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if context["facade_proposed_count"] != "48" || context["facade_assumed_height_count"] != "24" ||
		context["facade_rejected_count"] != "2" || context["allow_unconfirmed"] != true {
		t.Fatalf("report context = %v", context)
	}
}

// The note states only the counts a run has. A run over confirmed points that
// left rejected ones out computed at nothing unconfirmed, and must not read as
// if it had.
func TestUnconfirmedFacadeNoteStatesOnlyItsCounts(t *testing.T) {
	t.Parallel()

	const caveat = "nobody has confirmed"

	for _, tc := range []struct {
		name       string
		ctx        reportContext
		want       []string
		wantNoneOf []string
	}{
		{name: "nothing", ctx: reportContext{}},
		{
			name:       "rejected only",
			ctx:        reportContext{FacadeRejectedCount: "2", AllowUnconfirmed: true},
			want:       []string{"2 rejected facade receiver(s) were left out."},
			wantNoneOf: []string{caveat, "proposed", "assumed", "--allow-unconfirmed"},
		},
		{
			name:       "assumed only",
			ctx:        reportContext{FacadeAssumedHeightCount: "6"},
			want:       []string{"computed at 6 facade receiver(s) with an assumed slab height:", caveat},
			wantNoneOf: []string{"proposed", "rejected"},
		},
		{
			name:       "proposed only",
			ctx:        reportContext{FacadeProposedCount: "4", AllowUnconfirmed: true},
			want:       []string{"computed at 4 proposed facade receiver(s):", caveat, "--allow-unconfirmed"},
			wantNoneOf: []string{"assumed", "rejected"},
		},
	} {
		note := unconfirmedFacadeNote(tc.ctx)

		if len(tc.want) == 0 && note != "" {
			t.Fatalf("%s: note = %q, want none", tc.name, note)
		}

		for _, part := range tc.want {
			if !strings.Contains(note, part) {
				t.Fatalf("%s: note %q does not state %q", tc.name, note, part)
			}
		}

		for _, part := range tc.wantNoneOf {
			if strings.Contains(note, part) {
				t.Fatalf("%s: note %q states %q", tc.name, note, part)
			}
		}
	}
}

// Sources mapped from imagery get their own sentence (P18 E2). The opt-in is
// named once per report: when the facade note already names it, the source
// note does not again.
func TestUnconfirmedSourceNoteStatesOnlyItsCounts(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		ctx        reportContext
		want       []string
		wantNoneOf []string
	}{
		{name: "nothing", ctx: reportContext{}},
		{
			name:       "rejected only",
			ctx:        reportContext{SourceRejectedCount: "3"},
			want:       []string{"3 rejected source(s) were left out."},
			wantNoneOf: []string{"nobody has confirmed", "--allow-unconfirmed"},
		},
		{
			name: "proposed",
			ctx:  reportContext{SourceProposedCount: "2", AllowUnconfirmed: true},
			want: []string{
				"This run computed 2 proposed source(s): nobody has confirmed these sources",
				"The run was started with --allow-unconfirmed.",
			},
		},
		{
			name:       "proposed beside facade points",
			ctx:        reportContext{SourceProposedCount: "2", FacadeProposedCount: "4", AllowUnconfirmed: true},
			want:       []string{"2 proposed source(s)"},
			wantNoneOf: []string{"--allow-unconfirmed"},
		},
	} {
		note := unconfirmedSourceNote(tc.ctx)

		if len(tc.want) == 0 && note != "" {
			t.Fatalf("%s: note = %q, want none", tc.name, note)
		}

		for _, part := range tc.want {
			if !strings.Contains(note, part) {
				t.Fatalf("%s: note %q does not state %q", tc.name, note, part)
			}
		}

		for _, part := range tc.wantNoneOf {
			if strings.Contains(note, part) {
				t.Fatalf("%s: note %q states %q", tc.name, note, part)
			}
		}
	}
}

// A Schall 03 run over a Rangier- oder Umschlagbahnhof states its yard in
// every rendering: how L_r is formed from the shares, the counts, the K_L each
// source is computed with, the notes, and how the chain is checked. The
// sources it left out are the run's, counted at the summary's top level and
// stated once, beside the source count, not again in the yard section.
func TestBuildRunReportStatesASchall03Yard(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	runSummaryPath := filepath.Join(bundleDir, "run-summary.json")

	err := writeJSONFile(runSummaryPath, map[string]any{
		"source_count":          6,
		"receiver_count":        2,
		"left_out_source_count": 3,
		"schall03_rangier": map[string]any{
			"verification":         "checked by hand calculation only",
			"combination":          "L_r per Gl. 35/36, K_S = 0 dB on the Strecke share only",
			"share_indicators":     []string{"LpAeqDayStrecke", "LpAeqNightStrecke", "LpAeqDayRangier", "LpAeqNightRangier"},
			"no_contribution_db":   -999,
			"source_count":         2,
			"sources_by_kind":      map[string]int{"gleisbremse": 1, "kurvenfahrgeraeusch": 1},
			"movement_track_count": 1,
			"corrections": []map[string]any{
				{"source_id": "curve", "kind": "kurvenfahrgeraeusch", "tabelle11_row": 4, "k_l_db": 6, "k_la_db": -3},
				{"source_id": "brake", "kind": "gleisbremse", "k_l_db": 0, "k_la_db": 0},
			},
			"notes": []map[string]any{
				{"source_id": "brake", "code": "gummiwalkbremse_no_tabelle11_row", "message": "computed with K_L = 0 dB"},
			},
		},
	})
	if err != nil {
		t.Fatalf("write run summary: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:      bundleDir,
		Project:        project.Project{ProjectID: "proj-8", Name: "Yard"},
		Run:            project.Run{ID: "run-8", ScenarioID: "default", Status: "completed"},
		RunSummaryPath: runSummaryPath,
		GeneratedAt:    time.Unix(400, 0),
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	for path, parts := range map[string][]string{
		report.MarkdownPath: {
			"## Schall 03 Rangier- und Umschlagbahnhof",
			"- Verification: checked by hand calculation only",
			"- L_r per Gl. 35/36, K_S = 0 dB on the Strecke share only",
			"- Shares beside L_r: LpAeqDayStrecke, LpAeqNightStrecke, LpAeqDayRangier, LpAeqNightRangier (-999 dB: no contribution at that receiver)",
			"- Rangier sources: 2",
			"  - gleisbremse: 1",
			"- Yard movement tracks: 1",
			"- Sources of other standards left out: 3",
			"| curve | kurvenfahrgeraeusch | 4 | 6 | -3 |",
			"| brake | gleisbremse | none | 0 | 0 |",
			"- brake `gummiwalkbremse_no_tabelle11_row`: computed with K_L = 0 dB",
		},
		report.HTMLPath: {
			"<h2>Schall 03 Rangier- und Umschlagbahnhof</h2>",
			"<li>Verification: checked by hand calculation only</li>",
			"<tr><td>curve</td><td>kurvenfahrgeraeusch</td><td>4</td><td>6</td><td>-3</td></tr>",
			"<li>brake <code>gummiwalkbremse_no_tabelle11_row</code>: computed with K_L = 0 dB</li>",
		},
		report.TypstPath: {
			"== Schall 03 Rangier- und Umschlagbahnhof",
			"checked by hand calculation only",
		},
	} {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		for _, part := range parts {
			if !strings.Contains(string(rendered), part) {
				t.Errorf("%s does not contain %q:\n%s", filepath.Base(path), part, rendered)
			}
		}
	}

	assertLeftOutSourceCount(t, report, "3")

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context struct {
		Rangier *struct {
			Verification string `json:"verification"`
			SourceCount  int    `json:"source_count"`
		} `json:"schall03_rangier"`
	}

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if context.Rangier == nil || context.Rangier.Verification != "checked by hand calculation only" || context.Rangier.SourceCount != 2 {
		t.Fatalf("report context yard = %+v", context.Rangier)
	}
}

// Without a yard the report has no yard section, and its context no key.
func TestBuildRunReportWithoutAYardStatesNone(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	runSummaryPath := filepath.Join(bundleDir, "run-summary.json")

	err := writeJSONFile(runSummaryPath, map[string]any{"source_count": 1, "receiver_count": 2})
	if err != nil {
		t.Fatalf("write run summary: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:      bundleDir,
		Project:        project.Project{ProjectID: "proj-9", Name: "Strecke"},
		Run:            project.Run{ID: "run-9", ScenarioID: "default", Status: "completed"},
		RunSummaryPath: runSummaryPath,
		GeneratedAt:    time.Unix(400, 0),
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	for _, path := range []string{report.MarkdownPath, report.HTMLPath, report.ContextPath} {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		if strings.Contains(string(rendered), "Umschlagbahnhof") || strings.Contains(string(rendered), "schall03_rangier") {
			t.Errorf("%s states a yard:\n%s", filepath.Base(path), rendered)
		}
	}
}

// The sources a run left out as another standard's are stated beside its
// source count, once. A summary counts them at its top level (an RLS-19 run's
// rail lines, a Schall 03 run's roads, with or without a yard); a Schall 03
// yard summary written before that key counts them in its yard block alone,
// and one written while both were written counts them in both. The ids are in
// run.log alone, so the report carries the count.
func TestBuildRunReportStatesLeftOutSources(t *testing.T) {
	t.Parallel()

	// yard is a yard block as a run summary writes it now, without a count of
	// its own; legacyYard as one written before the count moved to the top
	// level.
	yard := func() map[string]any {
		return map[string]any{
			"verification": "checked by hand calculation only", "combination": "L_r per Gl. 35/36",
			"source_count": 1, "sources_by_kind": map[string]int{"gleisbremse": 1}, "movement_track_count": 1,
			"corrections": []any{}, "notes": []any{},
		}
	}
	legacyYard := func(leftOut int) map[string]any {
		block := yard()
		block["left_out_source_count"] = leftOut

		return block
	}

	for name, test := range map[string]struct {
		summary map[string]any
		want    string
	}{
		"top level":                      {summary: map[string]any{"source_count": 1, "left_out_source_count": 22}, want: "22"},
		"top level beside a yard":        {summary: map[string]any{"source_count": 3, "left_out_source_count": 4, "schall03_rangier": yard()}, want: "4"},
		"yard that left none out":        {summary: map[string]any{"source_count": 3, "schall03_rangier": yard()}},
		"legacy yard block only":         {summary: map[string]any{"source_count": 3, "schall03_rangier": legacyYard(3)}, want: "3"},
		"top level beside a legacy yard": {summary: map[string]any{"source_count": 3, "left_out_source_count": 4, "schall03_rangier": legacyYard(4)}, want: "4"},
		"legacy yard that left none out": {summary: map[string]any{"source_count": 3, "schall03_rangier": legacyYard(0)}},
		"none":                           {summary: map[string]any{"source_count": 1}},
		"explicit top-level zero":        {summary: map[string]any{"source_count": 1, "left_out_source_count": 0}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bundleDir := t.TempDir()
			runSummaryPath := filepath.Join(bundleDir, "run-summary.json")

			err := writeJSONFile(runSummaryPath, test.summary)
			if err != nil {
				t.Fatalf("write run summary: %v", err)
			}

			report, err := BuildRunReport(BuildOptions{
				BundleDir:      bundleDir,
				Project:        project.Project{ProjectID: "proj-12", Name: "Mixed"},
				Run:            project.Run{ID: "run-12", ScenarioID: "default", Status: "completed"},
				RunSummaryPath: runSummaryPath,
				GeneratedAt:    time.Unix(600, 0),
			})
			if err != nil {
				t.Fatalf("build report: %v", err)
			}

			assertLeftOutSourceCount(t, report, test.want)
		})
	}
}

// assertLeftOutSourceCount checks the run-level left-out line of every
// rendering, and its absence where want is "": it sits right below the source
// count, and no rendering states the count anywhere else, the yard section
// included.
func assertLeftOutSourceCount(t *testing.T, report GeneratedReport, want string) {
	t.Helper()

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context map[string]any

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	got, present := context["left_out_source_count"]
	if want == "" && present || want != "" && got != want {
		t.Errorf("report context left_out_source_count = %#v (present %v), want %q", got, present, want)
	}

	sourceLine := map[string]string{
		report.MarkdownPath: "- Source count: ",
		report.HTMLPath:     "<li>Source count: ",
	}
	leftOutLine := map[string]string{
		report.MarkdownPath: "- Sources of other standards left out: " + want,
		report.HTMLPath:     "<li>Sources of other standards left out: " + want + "</li>",
	}

	for path, prefix := range sourceLine {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		overview, _, _ := strings.Cut(string(rendered), "Standard ID + version/profile")
		if !strings.Contains(overview, prefix) {
			t.Fatalf("%s has no source count in its input overview:\n%s", filepath.Base(path), overview)
		}

		stated := strings.Contains(overview, "Sources of other standards left out")
		if want == "" && stated || want != "" && !strings.Contains(overview, leftOutLine[path]) {
			t.Errorf("%s input overview, want left-out count %q:\n%s", filepath.Base(path), want, overview)
		}

		if n := strings.Count(string(rendered), "Sources of other standards left out"); n > 1 {
			t.Errorf("%s states the left-out count %d times, want once at most:\n%s", filepath.Base(path), n, rendered)
		}
	}

	typstSource, err := os.ReadFile(report.TypstPath)
	if err != nil {
		t.Fatalf("read typst: %v", err)
	}

	if !strings.Contains(string(typstSource), `[Sources of other standards left out: #report.LeftOutSourceCount]`) {
		t.Errorf("typst template does not state the left-out count")
	}

	if n := strings.Count(string(typstSource), "Sources of other standards left out"); n != 1 {
		t.Errorf("typst template states the left-out count %d times, want once", n)
	}

	if !strings.Contains(string(typstSource), `"LeftOutSourceCount": "`+want+`"`) {
		t.Errorf("typst values do not carry left-out count %q:\n%s", want, typstSource)
	}
}

// A receiver with no contribution carries the -999 dB silence sentinel, not a
// level: the stats are taken over the levels only, the silent receivers are
// counted per indicator in every rendering, and an indicator silent at every
// receiver has no min, mean or max at all.
func TestBuildRunReportLeavesSilentReceiversOutOfStats(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	receiverPath := filepath.Join(bundleDir, "receivers.json")

	indicators := []string{"LrDay", "LpAeqDayRangier", "LpAeqNightRangier"}
	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-1", HeightM: 4, Values: map[string]float64{"LrDay": 50, "LpAeqDayRangier": 48, "LpAeqNightRangier": -999}},
			{ID: "rx-2", HeightM: 4, Values: map[string]float64{"LrDay": 56, "LpAeqDayRangier": -999, "LpAeqNightRangier": -999}},
			{ID: "rx-3", HeightM: 4, Values: map[string]float64{"LrDay": 53, "LpAeqDayRangier": 44, "LpAeqNightRangier": -999}},
		},
	}

	err := results.SaveReceiverTableJSON(receiverPath, table)
	if err != nil {
		t.Fatalf("write receiver table: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:         bundleDir,
		Project:           project.Project{ProjectID: "proj-10", Name: "Yard"},
		Run:               project.Run{ID: "run-10", ScenarioID: "default", Status: "completed"},
		ReceiverTablePath: receiverPath,
		GeneratedAt:       time.Unix(500, 0),
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	silentNote := "Silent receivers (no contribution, written as -999 dB) are left out of Min, Mean and Max: LpAeqDayRangier 1 of 3, LpAeqNightRangier 3 of 3."

	for path, parts := range map[string][]string{
		report.MarkdownPath: {
			"| LrDay | dB | 50.000 | 53.000 | 56.000 |",
			"| LpAeqDayRangier | dB | 44.000 | 46.000 | 48.000 |",
			"| LpAeqNightRangier | dB | – | – | – |",
			silentNote,
		},
		report.HTMLPath: {
			"<tr><td>LpAeqDayRangier</td><td>dB</td><td>44.000</td><td>46.000</td><td>48.000</td></tr>",
			"<tr><td>LpAeqNightRangier</td><td>dB</td><td>–</td><td>–</td><td>–</td></tr>",
			silentNote,
		},
		report.TypstPath: {
			silentNote,
		},
	} {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		if strings.Contains(string(rendered), "-999.000") {
			t.Errorf("%s counts the silence sentinel as a level:\n%s", filepath.Base(path), rendered)
		}

		for _, part := range parts {
			if !strings.Contains(string(rendered), part) {
				t.Errorf("%s does not contain %q:\n%s", filepath.Base(path), part, rendered)
			}
		}
	}

	payload, err := os.ReadFile(report.ContextPath)
	if err != nil {
		t.Fatalf("read report context: %v", err)
	}

	var context struct {
		Indicators []struct {
			Indicator   string   `json:"indicator"`
			Min         *float64 `json:"min"`
			Mean        *float64 `json:"mean"`
			Max         *float64 `json:"max"`
			SilentCount int      `json:"silent_count"`
		} `json:"indicators"`
		SilentNote string `json:"indicator_silent_note"`
	}

	err = json.Unmarshal(payload, &context)
	if err != nil {
		t.Fatalf("decode context json: %v", err)
	}

	if len(context.Indicators) != 3 {
		t.Fatalf("report context indicators = %+v", context.Indicators)
	}

	day := context.Indicators[1]
	if day.Min == nil || *day.Min != 44 || day.Mean == nil || *day.Mean != 46 || day.Max == nil || *day.Max != 48 || day.SilentCount != 1 {
		t.Errorf("LpAeqDayRangier stats = %+v", day)
	}

	night := context.Indicators[2]
	if night.Min != nil || night.Mean != nil || night.Max != nil || night.SilentCount != 3 {
		t.Errorf("LpAeqNightRangier stats = %+v, want null figures and 3 silent", night)
	}

	if context.Indicators[0].SilentCount != 0 {
		t.Errorf("LrDay silent count = %d, want 0", context.Indicators[0].SilentCount)
	}

	if context.SilentNote != silentNote {
		t.Errorf("report context silent note = %q, want %q", context.SilentNote, silentNote)
	}
}

// A run without a silent receiver writes the report it always wrote: no
// silent count in the context and no silence note in any rendering.
func TestBuildRunReportWithoutSilentReceiversStatesNone(t *testing.T) {
	t.Parallel()

	bundleDir := t.TempDir()
	receiverPath := filepath.Join(bundleDir, "receivers.json")

	indicators := []string{"LrDay"}
	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-1", HeightM: 4, Values: map[string]float64{"LrDay": 50}},
		},
	}

	err := results.SaveReceiverTableJSON(receiverPath, table)
	if err != nil {
		t.Fatalf("write receiver table: %v", err)
	}

	report, err := BuildRunReport(BuildOptions{
		BundleDir:         bundleDir,
		Project:           project.Project{ProjectID: "proj-11", Name: "Strecke"},
		Run:               project.Run{ID: "run-11", ScenarioID: "default", Status: "completed"},
		ReceiverTablePath: receiverPath,
		GeneratedAt:       time.Unix(500, 0),
	})
	if err != nil {
		t.Fatalf("build report: %v", err)
	}

	for _, path := range []string{report.MarkdownPath, report.HTMLPath, report.TypstPath, report.ContextPath} {
		rendered, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		if strings.Contains(string(rendered), "Silent receivers") || strings.Contains(string(rendered), "silent_") {
			t.Errorf("%s states silent receivers:\n%s", filepath.Base(path), rendered)
		}
	}
}
