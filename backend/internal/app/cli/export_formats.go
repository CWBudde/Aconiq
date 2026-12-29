// GIS format exports for `aconiq export --format`.
//
// Split out of export.go, which carries the command, the bundle staging and
// the manifest write. These are the georeferenced outputs — GeoTIFF, COG,
// GeoPackage and contours — the manifest entries their files get, plus the
// one decision they all depend on: where the raster sits on the ground.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/report/contour"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/modules"
)

// formatExportContext holds the data shared by all per-format export helpers.
//
// A bundle can legitimately hold two CRS. The model GeoJSON is the project's
// stored model and is in projectCRS; the receiver table, the raster and the
// contours derived from it come out of a run and are in resultsCRS, which
// differs whenever the run had to project a geographic project CRS into a
// metric one before computing. Labelling each file with the CRS it is actually
// in is what lets a GIS overlay them; one shared label would be wrong for one
// of the two.
type formatExportContext struct {
	bundleDir        string
	formatsDir       string
	projectCRS       string
	epsgCode         int
	resultsCRS       string
	resultsEPSG      int
	contourInterval  float64
	modelGeoJSONPath string
	receiverTable    *results.ReceiverTable
	raster           *results.Raster
	geoTransform     exportfmt.GeoTransform
	hasGeoTransform  bool
	// Why a run result could not be read, held rather than raised.
	//
	// Held, because a format that never touches the artifact must not fail over
	// it: `--format gpkg` reads the receiver table and the model, never the
	// raster, and a corrupt raster sidecar is no reason to refuse it a
	// GeoPackage it can write correctly. Each format asks for what it reads,
	// and gets the reason if that one thing is unreadable.
	//
	// Rather than raised, because the alternative was to drop these on the
	// floor — which left `ctx.raster` nil, which every raster format refuses as
	// "the run has no raster". That names the wrong reason for a raster that is
	// there and unreadable.
	rasterErr        error
	receiverTableErr error
	// Why the declared georeference could not be used, where one was declared.
	// Held rather than swallowed: a declaration that will not convert is a
	// refusal, not a cue to infer.
	geoTransformErr error
	// Why a CRS string could not be resolved to an EPSG code.
	//
	// Both codes used to come from `_, _ = fmt.Sscanf(crs, "EPSG:%d", &code)`,
	// with the error discarded, so a project CRS that is a typo became code 0
	// — which a GeoPackage spells "Undefined geographic SRS" — and the export
	// succeeded with every geometry claiming a CRS the model is not in.
	//
	// Held rather than raised here for the reason the loads above are: only
	// the GeoPackage formats read an EPSG code, and the raster formats get
	// their own refusal from `report/export.parseEPSGCode`.
	//
	// One reason per CRS, not one shared between them, because the two label
	// different files and no format reads both: `model.gpkg` carries the
	// project CRS, `receivers.gpkg` and `contours.gpkg` the results CRS. A
	// single field made an unreadable project CRS refuse the contours, which
	// never look at it. The two can diverge — the results CRS is the metric
	// one a geographic project was projected into before computing.
	projectCRSErr error
	resultsCRSErr error
	// What the SoundPLAN format reads beyond the bundle.
	model modelExportInputs
}

func executeFormatExports(
	ctx context.Context,
	formats []exportfmt.Format,
	bundleDir string,
	projectCRS string,
	resultsCRS string,
	copiedResults copiedRunResults,
	contourInterval float64,
	modelGeoJSONPath string,
	model modelExportInputs,
) (map[string][]string, error) {
	fc := newFormatExportContext(bundleDir, projectCRS, resultsCRS, copiedResults, contourInterval, modelGeoJSONPath)
	fc.model = model

	out := make(map[string][]string)

	for _, f := range formats {
		err := fc.exportFormat(ctx, f, out)
		if err != nil {
			return nil, err
		}
	}

	return out, nil
}

// newFormatExportContext loads what the formats read, and records why anything
// it could not read is missing.
//
// It does not refuse here. The refusal belongs to the format that needs the
// artifact — see `rasterErr` on the struct — so a corrupt raster sidecar costs
// the GeoTIFF and the contours, not the GeoPackage that never opens it.
func newFormatExportContext(
	bundleDir string,
	projectCRS string,
	resultsCRS string,
	copiedResults copiedRunResults,
	contourInterval float64,
	modelGeoJSONPath string,
) formatExportContext {
	if strings.TrimSpace(resultsCRS) == "" {
		resultsCRS = projectCRS
	}

	ctx := formatExportContext{
		bundleDir:        bundleDir,
		formatsDir:       filepath.Join(bundleDir, "formats"),
		projectCRS:       projectCRS,
		resultsCRS:       resultsCRS,
		contourInterval:  contourInterval,
		modelGeoJSONPath: modelGeoJSONPath,
	}

	ctx.epsgCode, ctx.projectCRSErr = epsgCodeForExport(projectCRS)
	ctx.resultsEPSG, ctx.resultsCRSErr = epsgCodeForExport(resultsCRS)

	// Load receiver table if available (needed for GeoPackage + geo-transform inference).
	if copiedResults.ReceiverTableJSON != "" {
		table, err := results.LoadReceiverTableJSON(copiedResults.ReceiverTableJSON)
		if err != nil {
			ctx.receiverTableErr = fmt.Errorf("read the run's receiver table for export: %w", err)
		} else {
			ctx.receiverTable = &table
		}
	}

	// Load raster if available (needed for GeoTIFF + contours).
	if len(copiedResults.RasterMetadataList) > 0 {
		r, err := results.LoadRaster(copiedResults.RasterMetadataList[0])
		if err != nil {
			ctx.rasterErr = fmt.Errorf("read the run's raster for export: %w", err)
		} else {
			ctx.raster = r
		}
	}

	ctx.resolveGeoTransform()

	return ctx
}

// epsgCodeForExport resolves a CRS string to its EPSG code through
// geo.ParseCRS, the one parser in this repository that validates one.
//
// An empty CRS is not an error: it means no projection was declared, which is
// a state a project can legitimately be in, and it resolves to 0 exactly as
// before. A non-empty value that is not a CRS is the case that used to become
// 0 silently.
func epsgCodeForExport(crs string) (int, error) {
	if strings.TrimSpace(crs) == "" {
		return 0, nil
	}

	parsed, err := geo.ParseCRS(crs)
	if err != nil {
		return 0, fmt.Errorf("read the CRS %q this export is labelled with: %w", crs, err)
	}

	return parsed.EPSGCode(), nil
}

// rasterForExport returns the run's raster, or why there is none to export. A
// run without one is refused as user input: the format was asked for by name,
// and skipping it would report an export that lacks the file.
func (c *formatExportContext) rasterForExport(format exportfmt.Format) (*results.Raster, error) {
	if c.rasterErr != nil {
		return nil, c.rasterErr
	}

	if c.raster == nil {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.export",
			fmt.Sprintf("the run has no raster to export as %s; only a completed run with --receiver-mode auto-grid writes one", format), nil)
	}

	return c.raster, nil
}

// receiverTableForExport returns the run's receiver table, the reason it is
// unreadable, or nil for a run that wrote none, which is a skip.
func (c *formatExportContext) receiverTableForExport() (*results.ReceiverTable, error) {
	return c.receiverTable, c.receiverTableErr
}

// resolveGeoTransform settles where this run's raster sits on the ground.
//
// The sidecar's own georeference wins. It is what the run recorded, it
// distinguishes a grid from a scatter of receivers, and it needs no second
// file. Inference from the receiver table is the fallback for a run written
// before the sidecar carried one — it cannot tell those two cases apart, so it
// is never preferred where a declaration exists.
func (c *formatExportContext) resolveGeoTransform() {
	if c.raster == nil {
		return
	}

	meta := c.raster.Metadata()

	// A declaration is the answer or it is a refusal — never a reason to go
	// looking for a second opinion. Falling through to inference would answer
	// an unreadable row order with a guess, and a north-up raster guessed
	// south-up is a vertically mirrored noise map that looks entirely
	// plausible. `results.NewRaster` validates the georeference on load, so a
	// sidecar that reaches here with an invalid one cannot exist today; the
	// branch is what keeps "declared, not assumed" true of this function
	// rather than of a check three packages away.
	if meta.Geo != nil {
		declared, err := exportfmt.GeoTransformFromGeoreference(*meta.Geo, meta.Height)
		if err != nil {
			c.geoTransformErr = err

			return
		}

		c.geoTransform = declared
		c.hasGeoTransform = true

		return
	}

	// Only now does the receiver table matter to a raster format: without a
	// declaration, inference is the one thing left that can place the raster,
	// so a table that will not load is the reason a georeferenced format has to
	// refuse rather than a detail of a different export.
	if c.receiverTableErr != nil {
		c.geoTransformErr = c.receiverTableErr

		return
	}

	if c.receiverTable == nil {
		return
	}

	xs := make([]float64, 0, len(c.receiverTable.Records))
	ys := make([]float64, 0, len(c.receiverTable.Records))

	for _, r := range c.receiverTable.Records {
		xs = append(xs, r.X)
		ys = append(ys, r.Y)
	}

	// One point has a place but no spacing, so the size of its cell would be
	// invented.
	if len(xs) != meta.Width*meta.Height || len(xs) == 1 {
		return
	}

	inferred, err := exportfmt.InferGeoTransformFromReceivers(xs, ys, meta.Width, meta.Height)
	if err == nil {
		c.geoTransform = inferred
		c.hasGeoTransform = true
	}
}

// errNoGeoTransform refuses a georeferenced format for a raster whose position
// on the ground is unknown.
//
// This used to be an identity transform — origin (0, height), one unit per
// pixel — written silently. A GeoTIFF carrying it opens in any GIS, sits off
// the coast of Africa, and says nothing about being wrong. A refusal naming
// the run is the only honest answer, and it is reachable: the raster of a
// beb-exposure run holds the totals of all buildings in one cell.
var errNoGeoTransform = errors.New(
	"the run's raster carries no georeference and none could be inferred from its receivers, " +
		"so a georeferenced format would have to invent one; the totals of a beb-exposure run never have one, " +
		"and a receiver grid computed by an older version gets one when it is run again",
)

// rasterGeoTransform returns the resolved transform, or refuses.
func (c *formatExportContext) rasterGeoTransform() (exportfmt.GeoTransform, error) {
	if c.hasGeoTransform {
		return c.geoTransform, nil
	}

	if c.geoTransformErr != nil {
		return exportfmt.GeoTransform{}, fmt.Errorf(
			"the run's raster declares a georeference this build cannot read, and a georeferenced format "+
				"would have to reinterpret it: %w", c.geoTransformErr,
		)
	}

	return exportfmt.GeoTransform{}, domainerrors.New(domainerrors.KindUserInput, "cli.export", "", errNoGeoTransform)
}

func (c *formatExportContext) exportFormat(ctx context.Context, f exportfmt.Format, out map[string][]string) error {
	switch f {
	case exportfmt.FormatGeoTIFF:
		return c.exportGeoTIFF(out)
	case exportfmt.FormatCOG:
		return c.exportCOG(out)
	case exportfmt.FormatGeoPackage:
		return c.exportGeoPackage(ctx, out)
	case exportfmt.FormatContourGeoJSON:
		return c.exportContourGeoJSON(out)
	case exportfmt.FormatContourGeoPackage:
		return c.exportContourGeoPackage(ctx, out)
	case exportfmt.FormatSoundPLANShapefile:
		return c.exportSoundPLAN(out)
	}

	return nil
}

func (c *formatExportContext) exportGeoTIFF(out map[string][]string) error {
	raster, err := c.rasterForExport(exportfmt.FormatGeoTIFF)
	if err != nil {
		return fmt.Errorf("geotiff export: %w", err)
	}

	geoTransform, err := c.rasterGeoTransform()
	if err != nil {
		return fmt.Errorf("geotiff export: %w", err)
	}

	basePath := filepath.Join(c.formatsDir, "raster")

	paths, err := exportfmt.ExportGeoTIFF(basePath, raster, geoTransform, c.resultsCRS)
	if err != nil {
		return rasterExportError("geotiff export", err)
	}

	relPaths := make([]string, len(paths))
	for i, p := range paths {
		relPaths[i] = projectio.RelativePath(c.bundleDir, p)
	}

	out[string(exportfmt.FormatGeoTIFF)] = relPaths

	return nil
}

func (c *formatExportContext) exportCOG(out map[string][]string) error {
	raster, err := c.rasterForExport(exportfmt.FormatCOG)
	if err != nil {
		return fmt.Errorf("cog export: %w", err)
	}

	geoTransform, err := c.rasterGeoTransform()
	if err != nil {
		return fmt.Errorf("cog export: %w", err)
	}

	cogBasePath := filepath.Join(c.formatsDir, "raster")

	cogPaths, err := exportfmt.ExportCOG(cogBasePath, raster, geoTransform, c.resultsCRS)
	if err != nil {
		return rasterExportError("cog export", err)
	}

	cogRelPaths := make([]string, len(cogPaths))
	for i, p := range cogPaths {
		cogRelPaths[i] = projectio.RelativePath(c.bundleDir, p)
	}

	out[string(exportfmt.FormatCOG)] = cogRelPaths

	return nil
}

// rasterExportError names the format a GeoTIFF or COG export failed in.
//
// A raster too large for classic TIFF is refused as user input, exit 2: its
// size is the run's grid, which the user chose and can coarsen, and BigTIFF is
// deliberately not written. Any other failure stays unclassified, so that
// executeFormatExports reports it as internal.
func rasterExportError(format string, err error) error {
	if errors.Is(err, exportfmt.ErrRasterTooLargeForTIFF) {
		return domainerrors.New(domainerrors.KindUserInput, "cli.export", format, err)
	}

	return fmt.Errorf("%s: %w", format, err)
}

func (c *formatExportContext) exportGeoPackage(ctx context.Context, out map[string][]string) error {
	var gpkgPaths []string

	receiverTable, err := c.receiverTableForExport()
	if err != nil {
		return fmt.Errorf("geopackage export: %w", err)
	}

	if receiverTable != nil {
		if c.resultsCRSErr != nil {
			return fmt.Errorf("geopackage export: %w", c.resultsCRSErr)
		}

		gpkgPath := filepath.Join(c.formatsDir, "receivers.gpkg")

		err := exportfmt.ExportReceiverGeoPackageContext(ctx, gpkgPath, *receiverTable, c.resultsCRS, c.resultsEPSG)
		if err != nil {
			return fmt.Errorf("geopackage export: %w", err)
		}

		gpkgPaths = append(gpkgPaths, projectio.RelativePath(c.bundleDir, gpkgPath))
	}

	modelPath, err := c.exportModelGeoPackage(ctx)
	if err != nil {
		return err
	}

	if modelPath != "" {
		gpkgPaths = append(gpkgPaths, modelPath)
	}

	if len(gpkgPaths) > 0 {
		out[string(exportfmt.FormatGeoPackage)] = gpkgPaths
	}

	return nil
}

// geoJSONCRS is the only CRS a GeoJSON file may be in. RFC 7946 §4 fixes it:
// a consumer reads a bare FeatureCollection as WGS84 whatever produced it.
const geoJSONCRS = "EPSG:4326"

// contoursInWGS84 moves contour vertices out of the CRS the results are in and
// into the one GeoJSON is defined in.
//
// The other formats in this bundle carry their CRS in their own metadata and
// so can stay in the results' CRS; GeoJSON cannot, which is why this format
// alone is reprojected rather than labelled.
//
// A results CRS with no EPSG code — a WKT: identifier — is left alone. There
// is nothing to transform through, and failing the export would break bundles
// that are produced today in exchange for nothing.
func contoursInWGS84(contours []exportfmt.ContourLine, resultsCRS string) ([]exportfmt.ContourLine, error) {
	if strings.EqualFold(strings.TrimSpace(resultsCRS), geoJSONCRS) {
		return contours, nil
	}

	from, ok := modules.EPSGCRS(resultsCRS)
	if !ok {
		return contours, nil
	}

	to, err := geo.ParseCRS(geoJSONCRS)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", geoJSONCRS, err)
	}

	// The loop itself is contour.Reproject, shared with the two wire boundaries
	// so a vertex moves the same way whichever asked. The two guard clauses
	// above are what is *not* shared: they are this function's policy, and
	// contour.FromRaster deliberately makes the opposite call.
	moved, err := contour.Reproject(contours, from, to)
	if err != nil {
		return nil, fmt.Errorf("reproject contours: %w", err)
	}

	return moved, nil
}

// exportModelGeoPackage writes `model.gpkg` and answers its bundle-relative
// path, or "" where the bundle carries no model to write.
//
// Split out of exportGeoPackage because the two halves write different files
// under different CRS - `model.gpkg` carries the project CRS, `receivers.gpkg`
// the results CRS - and holding both in one function nested three deep.
func (c *formatExportContext) exportModelGeoPackage(ctx context.Context) (string, error) {
	if c.modelGeoJSONPath == "" {
		return "", nil
	}

	// Refused rather than skipped, for the reason the two loads in
	// `newFormatExportContext` are. The path is only set once the model
	// GeoJSON has been copied into the bundle, so a load failure here is a
	// file that is present and will not parse — and skipping it writes a
	// bundle quietly missing `model.gpkg`, with one artifact ref where the
	// caller asked for two. An empty model is a different thing and stays
	// a skip: nothing to write is a legitimate answer.
	modelFeatures, err := loadModelFeaturesFromGeoJSON(c.modelGeoJSONPath)
	if err != nil {
		return "", fmt.Errorf("read the bundle's model GeoJSON for export: %w", err)
	}

	if len(modelFeatures) == 0 {
		return "", nil
	}

	if c.projectCRSErr != nil {
		return "", fmt.Errorf("model geopackage export: %w", c.projectCRSErr)
	}

	modelGpkgPath := filepath.Join(c.formatsDir, "model.gpkg")

	err = exportfmt.ExportModelFeaturesGeoPackageContext(ctx, modelGpkgPath, modelFeatures, c.projectCRS, c.epsgCode)
	if err != nil {
		return "", fmt.Errorf("model geopackage export: %w", err)
	}

	return projectio.RelativePath(c.bundleDir, modelGpkgPath), nil
}

// generateContours traces the raster at the requested interval. An interval too
// small for the raster's range is the user's to change, so it is refused as
// their input; every other failure is left for the caller to classify.
func (c *formatExportContext) generateContours(raster *results.Raster, geoTransform exportfmt.GeoTransform) ([]exportfmt.ContourLine, error) {
	contours, err := exportfmt.GenerateContours(raster, geoTransform, exportfmt.ContourOptions{
		Interval: c.contourInterval,
	})
	if errors.Is(err, contour.ErrTooManyLevels) {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.export", err.Error(), nil)
	}

	if err != nil {
		return nil, fmt.Errorf("contour generation: %w", err)
	}

	return contours, nil
}

func (c *formatExportContext) exportContourGeoJSON(out map[string][]string) error {
	raster, err := c.rasterForExport(exportfmt.FormatContourGeoJSON)
	if err != nil {
		return fmt.Errorf("contour generation: %w", err)
	}

	geoTransform, err := c.rasterGeoTransform()
	if err != nil {
		return fmt.Errorf("contour generation: %w", err)
	}

	contours, err := c.generateContours(raster, geoTransform)
	if err != nil {
		return err
	}

	contours, err = contoursInWGS84(contours, c.resultsCRS)
	if err != nil {
		return fmt.Errorf("contour reprojection: %w", err)
	}

	contourPath := filepath.Join(c.formatsDir, "contours.geojson")

	err = exportfmt.ExportContourGeoJSON(contourPath, contours)
	if err != nil {
		return fmt.Errorf("contour geojson export: %w", err)
	}

	out[string(exportfmt.FormatContourGeoJSON)] = []string{projectio.RelativePath(c.bundleDir, contourPath)}

	return nil
}

func (c *formatExportContext) exportContourGeoPackage(ctx context.Context, out map[string][]string) error {
	if c.resultsCRSErr != nil {
		return fmt.Errorf("contour geopackage export: %w", c.resultsCRSErr)
	}

	raster, err := c.rasterForExport(exportfmt.FormatContourGeoPackage)
	if err != nil {
		return fmt.Errorf("contour generation: %w", err)
	}

	geoTransform, err := c.rasterGeoTransform()
	if err != nil {
		return fmt.Errorf("contour generation: %w", err)
	}

	contours, err := c.generateContours(raster, geoTransform)
	if err != nil {
		return err
	}

	contourGpkgPath := filepath.Join(c.formatsDir, "contours.gpkg")

	err = exportfmt.ExportContourGeoPackageContext(ctx, contourGpkgPath, contours, c.resultsCRS, c.resultsEPSG)
	if err != nil {
		return fmt.Errorf("contour geopackage export: %w", err)
	}

	out[string(exportfmt.FormatContourGeoPackage)] = []string{projectio.RelativePath(c.bundleDir, contourGpkgPath)}

	return nil
}

// formatArtifactInputs is what an artifact ref needs beyond the file itself.
type formatArtifactInputs struct {
	storeRoot string
	runID     string
	exportID  string
	createdAt time.Time
}

// formatArtifactKinds maps a format name to the artifact kind its files get.
//
// A format missing from this map produces no ref rather than a generic one: a
// consumer switching on `Kind` would render an unlabelled row, and the export
// page's kind table is explicitly required to carry a row per kind.
var formatArtifactKinds = map[string]string{
	string(exportfmt.FormatGeoTIFF):            project.ArtifactKindExportFormatGeoTIFF,
	string(exportfmt.FormatCOG):                project.ArtifactKindExportFormatCOG,
	string(exportfmt.FormatGeoPackage):         project.ArtifactKindExportFormatGeoPackage,
	string(exportfmt.FormatContourGeoJSON):     project.ArtifactKindExportFormatContourGeoJSON,
	string(exportfmt.FormatContourGeoPackage):  project.ArtifactKindExportFormatContourGPKG,
	string(exportfmt.FormatSoundPLANShapefile): project.ArtifactKindExportFormatSoundPLAN,
}

// formatExportArtifacts turns the written format files into manifest entries.
//
// Until now these files existed only in `export-summary.json`'s
// `exported_formats` — reachable by reading that one file and by nothing else.
// No `ArtifactRef` meant no id, so `GET /api/v1/artifacts/{id}/content` could
// not serve them and the frontend had no URL for a GeoTIFF or a contour set.
//
// The paths arrive bundle-relative, because that is what the summary records;
// an `ArtifactRef.Path` is project-root-relative, so each is rejoined to the
// bundle and re-relativised. One ref per file, not per format: GeoTIFF and COG
// write one file per raster band.
func formatExportArtifacts(
	exportedPaths map[string][]string,
	bundleDir string,
	in formatArtifactInputs,
) []project.ArtifactRef {
	// Map iteration order must not reach the manifest: the artifact list is
	// part of a file this project hashes and diffs.
	formatNames := slices.Sorted(maps.Keys(exportedPaths))

	refs := make([]project.ArtifactRef, 0, len(exportedPaths))

	for _, formatName := range formatNames {
		kind, ok := formatArtifactKinds[formatName]
		if !ok {
			continue
		}

		for index, bundleRelative := range exportedPaths[formatName] {
			absolute := filepath.Join(bundleDir, filepath.FromSlash(bundleRelative))

			refs = append(refs, project.ArtifactRef{
				// The export id makes the ref unique per bundle and the index
				// unique per file within it, so re-exporting one run replaces
				// nothing and collides with nothing.
				ID:        fmt.Sprintf("artifact-export-%s-%s-%d", in.exportID, formatName, index),
				RunID:     in.runID,
				Kind:      kind,
				Path:      projectio.RelativePath(in.storeRoot, absolute),
				CreatedAt: in.createdAt,
			})
		}
	}

	return refs
}

// loadModelFeaturesFromGeoJSON reads a normalized model GeoJSON file and converts
// its features into export.ModelFeature values for GeoPackage export.
func loadModelFeaturesFromGeoJSON(geojsonPath string) ([]exportfmt.ModelFeature, error) {
	data, err := os.ReadFile(geojsonPath)
	if err != nil {
		return nil, fmt.Errorf("read model geojson: %w", err)
	}

	return modelFeaturesFromGeoJSON(data)
}

// modelFeaturesFromGeoJSON is loadModelFeaturesFromGeoJSON over bytes already
// read, for the SoundPLAN export, which may project the model first.
func modelFeaturesFromGeoJSON(data []byte) ([]exportfmt.ModelFeature, error) {
	var fc struct {
		Features []struct {
			Properties map[string]any `json:"properties"`
			Geometry   struct {
				Type        string `json:"type"`
				Coordinates any    `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}

	err := json.Unmarshal(data, &fc)
	if err != nil {
		return nil, fmt.Errorf("parse model geojson: %w", err)
	}

	out := make([]exportfmt.ModelFeature, 0, len(fc.Features))

	for _, f := range fc.Features {
		mf := exportfmt.ModelFeature{
			GeometryType: f.Geometry.Type,
			Coordinates:  f.Geometry.Coordinates,
			Properties:   f.Properties,
		}

		if id, ok := f.Properties["id"].(string); ok {
			mf.ID = id
		}

		if kind, ok := f.Properties["kind"].(string); ok {
			mf.Kind = kind
		}

		if st, ok := f.Properties["source_type"].(string); ok {
			mf.SourceType = st
		}

		if h, ok := f.Properties["height_m"].(float64); ok {
			mf.HeightM = h
		}

		out = append(out, mf)
	}

	return out, nil
}
