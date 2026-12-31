package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/io/citygmlimport"
	"github.com/aconiq/backend/internal/io/csvimport"
	"github.com/aconiq/backend/internal/io/fgbimport"
	"github.com/aconiq/backend/internal/io/gpkgimport"
	"github.com/aconiq/backend/internal/io/osmimport"
	"github.com/aconiq/backend/internal/io/projectfs"
	overpass "github.com/cwbudde/go-overpass"
	"github.com/spf13/cobra"
)

func newImportCommand(a *app) *cobra.Command {
	var (
		inputPath     string
		soundPlanPath string
		layerName     string
		inputCRS      string
		trafficPath   string
		terrainPath   string
		osmBBox       string
		osmEndpoint   string
		lglnBBox      string
		windowsPath   string
	)

	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import GeoJSON, GeoPackage, FlatGeobuf, CityGML, SoundPLAN, OSM or LGLN LoD2 model data into the project",
		RunE: func(cmd *cobra.Command, _ []string) error {
			sources := importSources{
				inputPath: inputPath, soundPlanPath: soundPlanPath, osmBBox: osmBBox, lglnBBox: lglnBBox,
				windowsPath: windowsPath,
			}

			return runImport(cmd, a, sources, layerName, inputCRS, trafficPath, terrainPath, osmEndpoint)
		},
	}

	cmd.Flags().StringVar(&inputPath, "input", "", "Path to GeoJSON, GeoPackage (.gpkg), FlatGeobuf (.fgb), or CityGML (.gml/.citygml) input file")
	cmd.Flags().StringVar(&soundPlanPath, "from-soundplan", "", "Path to a SoundPLAN project directory containing Project.sp and related files")
	cmd.Flags().StringVar(&layerName, "layer", "", "Layer name to import from a GeoPackage file (required for .gpkg)")
	cmd.Flags().StringVar(&inputCRS, "input-crs", "", "CRS of the input data (e.g. EPSG:25832); auto-detected from GeoPackage/FlatGeobuf/CityGML if omitted")
	cmd.Flags().StringVar(&trafficPath, "traffic", "", "Path to CSV attribute table for merging into the model")
	cmd.Flags().StringVar(&terrainPath, "terrain", "", "Path to GeoTIFF DTM file for terrain elevation data")
	cmd.Flags().StringVar(&osmBBox, "from-osm", "", "Bounding box for OSM import: \"south,west,north,east\" in WGS84 degrees")
	cmd.Flags().StringVar(&osmEndpoint, "overpass-endpoint", "", "Overpass API endpoint (optional, defaults to overpass-api.de)")
	cmd.Flags().StringVar(&windowsPath, "windows", "", "Path to a window list (.csv or .json) in the facade frame; its windows are merged into the existing model, replacing windows of the same id")
	cmd.Flags().StringVar(&lglnBBox, "from-lgln", "", "Bounding box for LGLN LoD2 buildings (Lower Saxony): \"south,west,north,east\" in WGS84 degrees; merged into the existing model, replacing the OSM buildings in the box")

	return cmd
}

// importSources are the mutually exclusive primary sources of an import,
// and the window list merged after whichever of them ran.
type importSources struct {
	inputPath     string
	soundPlanPath string
	osmBBox       string
	lglnBBox      string
	windowsPath   string
}

func runImport(cmd *cobra.Command, a *app, sources importSources, layerName, inputCRS, trafficPath, terrainPath, osmEndpoint string) error {
	inputPath, soundPlanPath, osmBBox := sources.inputPath, sources.soundPlanPath, sources.osmBBox

	err := validateImportFlags(sources, trafficPath, terrainPath)
	if err != nil {
		return err
	}

	store, err := projectfs.New(a.Config.ProjectPath)
	if err != nil {
		return fmt.Errorf("open project %s: %w", a.Config.ProjectPath, err)
	}

	proj, err := store.Load()
	if err != nil {
		return fmt.Errorf("load project manifest: %w", err)
	}

	traffic, err := checkBeforeImport(store.Root(), trafficPath, terrainPath, proj.CRS)
	if err != nil {
		return err
	}

	// The store owns the model artifact names: `aconiq run` reads them by
	// default and the HTTP API writes the same files, so they are not chosen here.
	modelPaths := store.ModelArtifactPaths()
	normalizedPath := modelPaths.Normalized
	dumpPath := modelPaths.Dump
	reportPath := modelPaths.Validation
	soundPlanReportPath := filepath.Join(filepath.Dir(normalizedPath), "soundplan-import-report.json")

	// When JSON output is enabled, suppress human-readable output from
	// sub-functions and emit a single JSON object at the end.
	jsonMode := a.Config.JSONLogs

	var origOut io.Writer
	if jsonMode {
		origOut = cmd.OutOrStdout()
		cmd.SetOut(io.Discard)
	}

	var (
		lglnSummary      *lglnImportSummary
		soundPlanTerrain *soundPlanTerrainOutcome
	)

	if sources.lglnBBox != "" {
		var summary lglnImportSummary

		summary, err = runLGLNImport(cmd, a, store, &proj, sources.lglnBBox, normalizedPath)
		lglnSummary = &summary
	} else {
		soundPlanTerrain, err = runPrimaryImport(
			cmd, a, store, &proj,
			inputPath, soundPlanPath, layerName, inputCRS, osmBBox, osmEndpoint, terrainPath,
			normalizedPath, dumpPath, reportPath, soundPlanReportPath,
		)
	}

	var windowResult map[string]any
	if err == nil {
		windowResult, err = mergeIntoModel(cmd, a, store, traffic, sources.windowsPath)
	}

	terrainCRS, err := importTerrainAfterModel(cmd, a, store, &proj, terrainPath, err)

	if jsonMode && err == nil {
		cmd.SetOut(origOut)

		result := buildImportJSONResult(store.Root(), inputPath, soundPlanPath, osmBBox, trafficPath, terrainPath, normalizedPath, dumpPath, reportPath, soundPlanReportPath, soundPlanTerrain)
		addLGLNResult(result, sources.lglnBBox, lglnSummary)
		addTerrainCRSResult(result, terrainPath, terrainCRS)
		maps.Copy(result, windowResult)

		return writeCommandOutput(cmd.OutOrStdout(), true, result)
	}

	return err
}

// checkBeforeImport refuses, before anything is imported, a traffic table that
// cannot be merged and a terrain in another CRS than the project's, so that
// neither leaves the project with half of what was asked for. It returns the
// table.
func checkBeforeImport(root, trafficPath, terrainPath, projectCRS string) (trafficTable, error) {
	traffic, err := readTrafficTable(root, trafficPath)
	if err != nil {
		return trafficTable{}, err
	}

	return traffic, refuseTerrainInAnotherCRS(root, terrainPath, projectCRS)
}

// importTerrainAfterModel imports the terrain, when one is given, and adds its
// failure to modelErr, what the import of the model came to.
//
// By now the model is imported, and only it could tell that the traffic table
// names none of its features. Stopping there would leave it over the terrain of
// the project before.
func importTerrainAfterModel(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	terrainPath string,
	modelErr error,
) (terrain.CRSCheck, error) {
	if terrainPath == "" || modelErr != nil && !errors.Is(modelErr, errNoTrafficMatch) {
		return terrain.CRSCheck{}, modelErr
	}

	crs, err := runTerrainImport(cmd, a, store, proj, terrainPath)

	return crs, errors.Join(modelErr, err)
}

// mergeIntoModel merges the traffic table and then the window list into the
// model, each when given, and returns what the JSON result reports about the
// window list. A traffic table that names no feature is reported once the window
// list is merged.
func mergeIntoModel(cmd *cobra.Command, a *app, store projectfs.Store, traffic trafficTable, windowsPath string) (map[string]any, error) {
	var trafficErr error

	if len(traffic.records) > 0 {
		paths := store.ModelArtifactPaths()

		trafficErr = mergeTrafficCSV(cmd, a, traffic, paths.Normalized, paths.Dump, store.Root())
		if trafficErr != nil && !errors.Is(trafficErr, errNoTrafficMatch) {
			return nil, trafficErr
		}
	}

	windowResult, err := mergeWindowListIfGiven(cmd, a, store, windowsPath)

	return windowResult, errors.Join(trafficErr, err)
}

// addLGLNResult adds what an LGLN import reports to the JSON result; it adds
// nothing when no LGLN import ran.
func addLGLNResult(result map[string]any, bbox string, summary *lglnImportSummary) {
	if summary == nil {
		return
	}

	result["lgln_bbox"] = bbox
	result["lgln"] = *summary
}

// runPrimaryImport dispatches to the importer selected by the mutually exclusive
// source flags. It returns nil when no primary source was requested, which happens
// for --traffic/--terrain-only invocations. The outcome is the terrain of a
// SoundPLAN import, nil for every other source; terrainPath only tells that import
// that another terrain follows.
func runPrimaryImport(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	inputPath, soundPlanPath, layerName, inputCRS, osmBBox, osmEndpoint, terrainPath string,
	normalizedPath, dumpPath, reportPath, soundPlanReportPath string,
) (*soundPlanTerrainOutcome, error) {
	switch {
	case osmBBox != "":
		return nil, runOSMImport(cmd, a, store, proj, osmBBox, osmEndpoint, normalizedPath, dumpPath, reportPath)
	case soundPlanPath != "":
		if layerName != "" {
			return nil, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--layer is not supported with --from-soundplan", nil)
		}

		if inputCRS != "" {
			return nil, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--input-crs is not supported with --from-soundplan", nil)
		}

		outcome, err := runSoundPlanImport(cmd, a, store, proj, soundPlanPath, normalizedPath, dumpPath, reportPath, soundPlanReportPath, terrainPath)

		return &outcome, err
	case inputPath != "":
		return nil, runGeometryImport(cmd, a, store, proj, inputPath, layerName, inputCRS, normalizedPath, dumpPath, reportPath)
	default:
		return nil, nil //nolint:nilnil // no primary source is a valid command, and it has no terrain to speak of
	}
}

// buildImportJSONResult constructs the JSON payload for `aconiq --json import`.
// It reads back artifact files already written to disk to populate counts.
func buildImportJSONResult(root, inputPath, soundPlanPath, osmBBox, trafficPath, terrainPath, normalizedPath, dumpPath, reportPath, soundPlanReportPath string, soundPlanTerrain *soundPlanTerrainOutcome) map[string]any {
	result := map[string]any{"command": "import"}

	if inputPath != "" {
		result["input"] = projectio.RelativePath(root, projectio.ResolvePath(root, inputPath))
	}

	if soundPlanPath != "" {
		result["soundplan_source"] = projectio.RelativePath(root, projectio.ResolvePath(root, soundPlanPath))
		result["soundplan_report_path"] = projectio.RelativePath(root, soundPlanReportPath)
		result["soundplan_terrain"] = soundPlanTerrain
	}

	if osmBBox != "" {
		result["osm_bbox"] = osmBBox
	}

	result["normalized_path"] = projectio.RelativePath(root, normalizedPath)
	result["dump_path"] = projectio.RelativePath(root, dumpPath)
	result["report_path"] = projectio.RelativePath(root, reportPath)

	// Read feature count from the normalized model on disk.
	data, readErr := os.ReadFile(normalizedPath)
	if readErr == nil {
		var fc struct {
			Features []json.RawMessage `json:"features"`
		}

		if json.Unmarshal(data, &fc) == nil {
			result["feature_count"] = len(fc.Features)
		}
	}

	if trafficPath != "" {
		result["traffic_input"] = projectio.RelativePath(root, projectio.ResolvePath(root, trafficPath))
	}

	if terrainPath != "" {
		result["terrain_input"] = projectio.RelativePath(root, projectio.ResolvePath(root, terrainPath))
		result["terrain_stored_path"] = defaultTerrainPath
	}

	return result
}

func validateImportFlags(sources importSources, trafficPath, terrainPath string) error {
	given := make([]string, 0, 4)

	for _, source := range []struct{ flag, value string }{
		{"--input", sources.inputPath},
		{"--from-soundplan", sources.soundPlanPath},
		{"--from-osm", sources.osmBBox},
		{"--from-lgln", sources.lglnBBox},
	} {
		if source.value != "" {
			given = append(given, source.flag)
		}
	}

	if len(given) > 1 {
		return domainerrors.New(domainerrors.KindUserInput, "cli.import", "cannot use "+strings.Join(given, " together with "), nil)
	}

	if len(given) == 0 && trafficPath == "" && terrainPath == "" && sources.windowsPath == "" {
		return domainerrors.New(domainerrors.KindUserInput, "cli.import",
			"--input, --from-soundplan, --from-osm, --from-lgln, --terrain, --traffic, or --windows is required", nil)
	}

	return nil
}

// parseOSMBBox parses a "south,west,north,east" string into a BBox.
func parseOSMBBox(s string) (osmimport.BBox, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return osmimport.BBox{}, fmt.Errorf("expected 4 comma-separated values (south,west,north,east), got %d", len(parts))
	}

	vals := make([]float64, 4)

	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return osmimport.BBox{}, fmt.Errorf("invalid coordinate at position %d: %w", i+1, err)
		}

		vals[i] = v
	}

	return osmimport.BBox{South: vals[0], West: vals[1], North: vals[2], East: vals[3]}, nil
}

func runOSMImport(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	osmBBox string,
	osmEndpoint string,
	normalizedPath string,
	dumpPath string,
	reportPath string,
) error {
	model, report, err := fetchAndNormalizeOSM(cmd, proj, osmBBox, osmEndpoint)
	if err != nil {
		return err
	}

	return writeOSMImportArtifacts(cmd, a, store, proj, model, report, osmBBox, normalizedPath, dumpPath, reportPath)
}

// validateOSMEndpoint refuses an --overpass-endpoint nothing can be sent to.
// Empty is the default server.
func validateOSMEndpoint(endpoint string) error {
	if endpoint == "" {
		return nil
	}

	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return domainerrors.New(domainerrors.KindUserInput, "cli.import",
			fmt.Sprintf("--overpass-endpoint %q must be an absolute http or https URL", endpoint), err)
	}

	if parsed.Port() == "" {
		return nil
	}

	// url.Parse takes any digits for a port.
	port, err := strconv.ParseUint(parsed.Port(), 10, 16)
	if err != nil || port == 0 {
		return domainerrors.New(domainerrors.KindUserInput, "cli.import",
			fmt.Sprintf("--overpass-endpoint %q must name a port from 1 to 65535", endpoint), nil)
	}

	return nil
}

// overpassFailureMessage names the upstream status when there is one.
//
// "OSM/Overpass query failed" was the whole message for every cause, so a
// blocked client, a rate limit and a server outage read identically — and only
// one of the three is worth retrying unchanged. go-overpass carries the status
// in a *overpass.ServerError, which survives osmimport's wrapping, so this
// costs a type assertion and nothing else.
func overpassFailureMessage(err error) string {
	var serverErr *overpass.ServerError
	if errors.As(err, &serverErr) {
		return fmt.Sprintf("OSM/Overpass query failed with status %d", serverErr.StatusCode)
	}

	return "OSM/Overpass query failed"
}

// fetchAndNormalizeOSM fetches OSM data and normalizes it into the model.
func fetchAndNormalizeOSM(
	cmd *cobra.Command,
	proj *project.Project,
	osmBBox string,
	osmEndpoint string,
) (modelgeojson.Model, modelgeojson.ValidationReport, error) {
	bbox, err := parseOSMBBox(osmBBox)
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "invalid --from-osm bbox: "+err.Error(), err)
	}

	// Checked here rather than by the server, whose failures are not the
	// user's.
	err = bbox.Validate()
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "invalid --from-osm bbox", err)
	}

	err = validateOSMEndpoint(osmEndpoint)
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, err
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = cmd.Root().Context()
	}

	fc, err := osmimport.Fetch(ctx, osmimport.Config{
		BBox:             bbox,
		OverpassEndpoint: osmEndpoint,
	})
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindInternal, "cli.import", overpassFailureMessage(err), err)
	}

	payload, err := json.Marshal(fc)
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindInternal, "cli.import", "marshal OSM FeatureCollection", err)
	}

	model, err := modelgeojson.NormalizeWithCRS(payload, proj.CRS, "EPSG:4326", "osm:"+osmBBox)
	if err != nil {
		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindValidation, "cli.import", "invalid geojson from OSM import", err)
	}

	report := modelgeojson.Validate(model)
	if report.ErrorCount() > 0 {
		messages := make([]string, 0, len(report.Errors))
		for _, issue := range report.Errors {
			messages = append(messages, issue.Code+": "+issue.Message)
		}

		return modelgeojson.Model{}, modelgeojson.ValidationReport{}, domainerrors.New(domainerrors.KindValidation, "cli.import", projectio.SummarizeValidationErrors(messages, 3), nil)
	}

	return model, report, nil
}

// writeOSMImportArtifacts writes model artifacts to disk, updates the project manifest,
// and prints a summary.
func writeOSMImportArtifacts(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	model modelgeojson.Model,
	report modelgeojson.ValidationReport,
	osmBBox string,
	normalizedPath string,
	dumpPath string,
	reportPath string,
) error {
	err := store.SaveModel(proj, model, report)
	if err != nil {
		return fmt.Errorf("persist model artifacts: %w", err)
	}

	a.Logger.Info(
		"OSM import completed",
		"bbox", osmBBox,
		"feature_count", len(model.Features),
		outputFieldWarnings, report.WarningCount(),
		"normalized", projectio.RelativePath(store.Root(), normalizedPath),
	)

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Imported %d features from OSM bbox %s\n", len(model.Features), osmBBox)
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Normalized GeoJSON: %s\n", projectio.RelativePath(store.Root(), normalizedPath))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Model dump: %s\n", projectio.RelativePath(store.Root(), dumpPath))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Validation report: %s\n", projectio.RelativePath(store.Root(), reportPath))

	if report.WarningCount() > 0 {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Validation warnings: %d\n", report.WarningCount())
	}

	return nil
}

func runGeometryImport(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	inputPath string,
	layerName string,
	inputCRS string,
	normalizedPath string,
	dumpPath string,
	reportPath string,
) error {
	absoluteInput := projectio.ResolvePath(store.Root(), inputPath)
	relInput := projectio.RelativePath(store.Root(), absoluteInput)

	result, err := loadInputPayload(cmd.Context(), absoluteInput, layerName)
	if err != nil {
		return err
	}

	// Determine effective import CRS: explicit flag > auto-detected > empty.
	effectiveCRS := inputCRS
	if effectiveCRS == "" && result.detectedCRS != "" {
		effectiveCRS = result.detectedCRS
	}

	model, err := modelgeojson.NormalizeWithCRS(result.payload, proj.CRS, effectiveCRS, relInput)
	if err != nil {
		return domainerrors.New(domainerrors.KindValidation, "cli.import", "invalid geojson input", err)
	}

	if len(result.openings) > 0 {
		model, err = placeCityGMLOpenings(model, result.openings, effectiveCRS, result.sourceSHA256, result.citygmlReport.Openings)
		if err != nil {
			return domainerrors.New(domainerrors.KindValidation, "cli.import", "place the CityGML windows", err)
		}
	}

	report := modelgeojson.Validate(model)
	if report.ErrorCount() > 0 {
		messages := make([]string, 0, len(report.Errors))
		for _, issue := range report.Errors {
			messages = append(messages, issue.Code+": "+issue.Message)
		}

		return domainerrors.New(domainerrors.KindValidation, "cli.import", projectio.SummarizeValidationErrors(messages, 3), nil)
	}

	err = store.SaveModel(proj, model, report)
	if err != nil {
		return fmt.Errorf("persist model artifacts: %w", err)
	}

	if result.citygmlReport != nil {
		citygmlReportPath := filepath.Join(filepath.Dir(normalizedPath), "citygml-import-report.json")

		err = projectio.WriteJSONFile(citygmlReportPath, result.citygmlReport)
		if err != nil {
			return fmt.Errorf("%w", err)
		}

		printCityGMLImportReport(cmd, *result.citygmlReport)
	}

	printImportSummary(cmd, a, model, report, relInput, effectiveCRS, store.Root(), normalizedPath, dumpPath, reportPath)

	return nil
}

func printImportSummary(
	cmd *cobra.Command, a *app,
	model modelgeojson.Model, report modelgeojson.ValidationReport,
	relInput, effectiveCRS, root, normalizedPath, dumpPath, reportPath string,
) {
	logFields := []any{
		"input", relInput,
		"feature_count", len(model.Features),
		outputFieldWarnings, report.WarningCount(),
		"normalized", projectio.RelativePath(root, normalizedPath),
	}

	if model.TransformApplied {
		logFields = append(logFields, "import_crs", model.ImportCRS, "project_crs", model.ProjectCRS)
	}

	a.Logger.Info("import completed", logFields...)

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Imported %d features from %s\n", len(model.Features), relInput)

	if model.TransformApplied {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "CRS transform: %s -> %s\n", model.ImportCRS, model.ProjectCRS)
	} else if effectiveCRS != "" {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Input CRS: %s (matches project CRS, no transform needed)\n", effectiveCRS)
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Normalized GeoJSON: %s\n", projectio.RelativePath(root, normalizedPath))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Model dump: %s\n", projectio.RelativePath(root, dumpPath))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Validation report: %s\n", projectio.RelativePath(root, reportPath))

	if report.WarningCount() > 0 {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Validation warnings: %d\n", report.WarningCount())
	}
}

func printCityGMLImportReport(cmd *cobra.Command, r citygmlimport.ImportReport) {
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "CityGML: imported %d/%d buildings", r.Imported, r.Total)
	if r.Skipped > 0 {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), ", %d skipped", r.Skipped)
	}

	_, _ = fmt.Fprintln(cmd.OutOrStdout())

	for _, s := range r.Details {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  skipped %s: %s\n", s.ID, s.Reason)
	}

	if o := r.Openings; o != nil {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "CityGML: imported %d/%d windows (proposed, not sensitive); %d doors not imported\n",
			o.Imported, o.Windows, o.Doors)

		for _, s := range o.Skipped {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  skipped window %s: %s\n", s.ID, s.Reason)
		}

		for _, s := range o.SkippedDoors {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  skipped door %s: %s\n", s.ID, s.Reason)
		}
	}
}

// inputPayload holds the raw GeoJSON bytes and optional auto-detected CRS.
type inputPayload struct {
	payload       []byte
	detectedCRS   string                      // e.g. "EPSG:25832", empty if not detected
	citygmlReport *citygmlimport.ImportReport // non-nil for CityGML imports
	openings      []citygmlimport.Opening     // a CityGML document's LoD3 windows, in its CRS
	sourceSHA256  string                      // the CityGML file's, for the windows' evidence
}

func epsgToString(code int) string {
	if code <= 0 {
		return ""
	}

	return fmt.Sprintf("EPSG:%d", code)
}

// loadInputPayload reads the input file as GeoJSON bytes with optional CRS auto-detection.
// For .gpkg files it uses gpkgimport; for .fgb files it uses fgbimport;
// for .gml/.citygml files it uses citygmlimport; for all others it reads the file directly as GeoJSON.
func loadInputPayload(ctx context.Context, absoluteInput string, layerName string) (inputPayload, error) {
	ext := strings.ToLower(filepath.Ext(absoluteInput))

	switch ext {
	case ".gpkg":
		return readGPKGAsGeoJSON(ctx, absoluteInput, layerName)
	case ".fgb":
		return readFGBAsGeoJSON(absoluteInput, layerName)
	case ".gml", ".citygml", ".xml":
		return readCityGMLAsGeoJSON(absoluteInput, layerName)
	default:
		if layerName != "" {
			return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--layer is only valid for GeoPackage (.gpkg) files", nil)
		}

		payload, err := os.ReadFile(absoluteInput)
		if err != nil {
			return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read input file: "+absoluteInput, err)
		}

		return inputPayload{payload: payload}, nil
	}
}

// readGPKGAsGeoJSON opens a GeoPackage file and returns its layer as marshalled GeoJSON bytes.
func readGPKGAsGeoJSON(ctx context.Context, path string, layerName string) (inputPayload, error) {
	if layerName == "" {
		layers, err := gpkgimport.ListLayersContext(ctx, path)
		if err != nil {
			return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "list GeoPackage layers", err)
		}

		names := make([]string, 0, len(layers))
		for _, l := range layers {
			names = append(names, l.Name)
		}

		msg := "--layer is required for GeoPackage files; available layers: " + strings.Join(names, ", ")

		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", msg, nil)
	}

	result, err := gpkgimport.ReadLayerWithCRSContext(ctx, path, layerName)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read GeoPackage layer "+layerName, err)
	}

	payload, err := json.Marshal(result.Collection)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindInternal, "cli.import", "marshal GeoPackage layer to GeoJSON", err)
	}

	return inputPayload{payload: payload, detectedCRS: epsgToString(result.EPSGCode)}, nil
}

// readFGBAsGeoJSON opens a FlatGeobuf file and returns its features as marshalled GeoJSON bytes.
func readFGBAsGeoJSON(path string, layerName string) (inputPayload, error) {
	if layerName != "" {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--layer is not supported for FlatGeobuf (.fgb) files", nil)
	}

	result, err := fgbimport.ReadWithCRS(path)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read FlatGeobuf file", err)
	}

	payload, err := json.Marshal(result.Collection)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindInternal, "cli.import", "marshal FlatGeobuf to GeoJSON", err)
	}

	return inputPayload{payload: payload, detectedCRS: epsgToString(result.EPSGCode)}, nil
}

// readCityGMLAsGeoJSON opens a CityGML file and returns supported features as marshalled GeoJSON bytes.
func readCityGMLAsGeoJSON(path string, layerName string) (inputPayload, error) {
	if layerName != "" {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--layer is not supported for CityGML files", nil)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read CityGML file: "+path, err)
	}

	result, err := citygmlimport.ReadWithCRS(raw)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read CityGML file", err)
	}

	encoded, err := json.Marshal(result.Collection)
	if err != nil {
		return inputPayload{}, domainerrors.New(domainerrors.KindInternal, "cli.import", "marshal CityGML to GeoJSON", err)
	}

	report := result.Report
	sum := sha256.Sum256(raw)

	return inputPayload{
		payload: encoded, detectedCRS: epsgToString(result.EPSGCode), citygmlReport: &report,
		openings: result.Openings, sourceSHA256: hex.EncodeToString(sum[:]),
	}, nil
}

const defaultTerrainPath = ".noise/model/terrain.tif"

// runTerrainImport validates a GeoTIFF DTM, copies it into the project, and registers it as an artifact.
func runTerrainImport(
	cmd *cobra.Command,
	a *app,
	store projectfs.Store,
	proj *project.Project,
	terrainPath string,
) (terrain.CRSCheck, error) {
	absoluteTerrain := projectio.ResolvePath(store.Root(), terrainPath)

	ext := strings.ToLower(filepath.Ext(absoluteTerrain))
	if ext != ".tif" && ext != ".tiff" {
		return terrain.CRSCheck{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "--terrain requires a GeoTIFF (.tif/.tiff) file", nil)
	}

	// Validate: load to check it's a readable elevation raster.
	tm, err := terrain.Load(absoluteTerrain)
	if err != nil {
		return terrain.CRSCheck{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "invalid terrain GeoTIFF", err)
	}

	bounds := tm.Bounds()

	srcData, err := os.ReadFile(absoluteTerrain)
	if err != nil {
		return terrain.CRSCheck{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read terrain file", err)
	}

	// Held again on the bytes that are stored, which are read after the model was
	// imported.
	crs, err := checkTerrainCRS(absoluteTerrain, bytes.NewReader(srcData), int64(len(srcData)), proj.CRS)
	if err != nil {
		return terrain.CRSCheck{}, err
	}

	// The store's one terrain write, shared with POST /api/v1/import/terrain:
	// it replaces the DTM through a rename, because a run - possibly one the
	// HTTP API started - may be reading the previous one, and registers the
	// artifact in the same locked manifest save. The CLI replaces
	// unconditionally; only API clients send a precondition.
	err = store.SaveTerrain(proj, srcData, "")
	if err != nil {
		return terrain.CRSCheck{}, fmt.Errorf("persist terrain artifact: %w", err)
	}

	a.Logger.Info(
		"terrain import completed",
		"input", projectio.RelativePath(store.Root(), absoluteTerrain),
		"bounds", fmt.Sprintf("[%.2f, %.2f, %.2f, %.2f]", bounds[0], bounds[1], bounds[2], bounds[3]),
		"dest", defaultTerrainPath,
		"crs", crs.Named,
	)

	if !crs.Checked {
		a.Logger.Warn("terrain CRS not checked", "file_crs", crs.Named, "project_crs", crs.Project)
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Imported terrain DTM from %s\n", projectio.RelativePath(store.Root(), absoluteTerrain))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Bounds: [%.2f, %.2f, %.2f, %.2f]\n", bounds[0], bounds[1], bounds[2], bounds[3])
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Terrain CRS: %s\n", terrainCRSText(crs))
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Stored: %s\n", defaultTerrainPath)

	return crs, nil
}

// errNoTrafficMatch is a traffic table none of whose rows names a feature of
// the model.
var errNoTrafficMatch = errors.New("no feature_id of the traffic table is in the model")

// trafficTable is the table --traffic names. It has no records only when the
// flag is not given.
type trafficTable struct {
	path    string
	records []csvimport.Record
}

func readTrafficTable(root, trafficPath string) (trafficTable, error) {
	if trafficPath == "" {
		return trafficTable{}, nil
	}

	path := projectio.ResolvePath(root, trafficPath)

	records, err := readCSVRecords(path)
	if err != nil {
		return trafficTable{}, err
	}

	return trafficTable{path: path, records: records}, nil
}

// mergeTrafficCSV merges the table's properties into the normalized model.
func mergeTrafficCSV(cmd *cobra.Command, a *app, traffic trafficTable, normalizedPath string, dumpPath string, root string) error {
	fc, err := loadNormalizedModel(normalizedPath)
	if err != nil {
		return err
	}

	matched, unmatched := applyCSVRecords(fc, traffic.records)
	if matched == 0 {
		return domainerrors.Mark(domainerrors.New(domainerrors.KindUserInput, "cli.import",
			fmt.Sprintf("traffic CSV %s names no feature of the model; none of its %d feature_id values is one, so nothing was merged", traffic.path, unmatched), nil), errNoTrafficMatch)
	}

	err = projectio.WriteModelJSONFile(normalizedPath, fc)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	refreshDump(a, fc, dumpPath)

	a.Logger.Info(
		"traffic CSV merged",
		"csv", projectio.RelativePath(root, traffic.path),
		"matched", matched,
		"unmatched", unmatched,
	)

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Traffic CSV merged: %d matched, %d unmatched features\n", matched, unmatched)

	return nil
}

func readCSVRecords(absPath string) ([]csvimport.Record, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.import", "open traffic CSV: "+absPath, err)
	}

	defer func() { _ = f.Close() }()

	records, err := csvimport.ReadTable(f)
	if err != nil {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read traffic CSV", err)
	}

	if len(records) == 0 {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.import", "traffic CSV "+absPath+" has no row with a feature_id", nil)
	}

	return records, nil
}

func loadNormalizedModel(normalizedPath string) (modelgeojson.FeatureCollection, error) {
	payload, err := os.ReadFile(normalizedPath)
	if err != nil {
		return modelgeojson.FeatureCollection{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", "read normalized model (run import --input first)", err)
	}

	var fc modelgeojson.FeatureCollection

	err = json.Unmarshal(payload, &fc)
	if err != nil {
		return modelgeojson.FeatureCollection{}, domainerrors.New(domainerrors.KindInternal, "cli.import", "decode normalized model", err)
	}

	return fc, nil
}

func applyCSVRecords(fc modelgeojson.FeatureCollection, records []csvimport.Record) (matched, unmatched int) {
	idToIdx := make(map[string]int, len(fc.Features))
	for i, feat := range fc.Features {
		fid := featID(feat)
		if fid != "" {
			idToIdx[fid] = i
		}
	}

	for _, rec := range records {
		idx, ok := idToIdx[rec.FeatureID]
		if !ok {
			unmatched++

			continue
		}

		if fc.Features[idx].Properties == nil {
			fc.Features[idx].Properties = make(map[string]any)
		}

		maps.Copy(fc.Features[idx].Properties, rec.Properties)

		matched++
	}

	return matched, unmatched
}

func refreshDump(a *app, fc modelgeojson.FeatureCollection, dumpPath string) {
	updatedPayload, err := json.Marshal(fc)
	if err != nil {
		a.Logger.Warn("could not re-marshal model for dump update", "error", err)

		return
	}

	model, err := modelgeojson.Normalize(updatedPayload, "", "")
	if err != nil {
		a.Logger.Warn("could not re-normalize model for dump update", "error", err)

		return
	}

	writeErr := projectio.WriteJSONFile(dumpPath, model.ToDump())
	if writeErr != nil {
		a.Logger.Warn("could not update model dump after traffic merge", "error", writeErr)
	}
}

// featID extracts the feature ID from a GeoJSON feature.
func featID(feat modelgeojson.GeoJSONFeature) string {
	if feat.Properties != nil {
		if id, ok := feat.Properties["id"]; ok {
			if s, ok2 := id.(string); ok2 && s != "" {
				return s
			}
		}
	}

	if feat.ID != nil {
		switch v := feat.ID.(type) {
		case string:
			return v
		case float64:
			return fmt.Sprintf("%g", v)
		}
	}

	return ""
}
