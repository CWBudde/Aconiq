package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/aconiq/backend/internal/app/projectio"
	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/atomicfile"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/geo/tin"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/io/soundplanimport"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/spf13/cobra"
)

const (
	// soundPlanTerrainCellM is the cell size of the terrain an import makes.
	soundPlanTerrainCellM = 2.0

	// soundPlanTerrainMaxCells limits the terrain to about 32 MB, which at 2 m
	// covers 4 km by 4 km. Above it the cells grow until the area fits.
	soundPlanTerrainMaxCells = 4_000_000

	// soundPlanTerrainFileName is the surface of the last import when it did not
	// become the project's terrain. No run reads it. The name belongs to the
	// import, which replaces the file and removes it when it is out of date.
	soundPlanTerrainFileName = "soundplan-terrain.tif"
)

// What became of the terrain of a SoundPLAN import.
const (
	// soundPlanTerrainStored: the surface is now the project's terrain.
	soundPlanTerrainStored = "stored"

	// soundPlanTerrainKept: the project had a terrain and keeps it. The surface
	// is in the candidate file.
	soundPlanTerrainKept = "kept"

	// soundPlanTerrainUnchanged: the project's terrain is this very surface.
	soundPlanTerrainUnchanged = "unchanged"

	// soundPlanTerrainNotActivated: the project has no terrain and gets none,
	// because the surface has a height at none of the model's receivers. A run
	// over it would be refused or compute on ground it does not know. The
	// surface is in the candidate file.
	soundPlanTerrainNotActivated = "not_activated"

	// soundPlanTerrainNotCreated: there is no surface; Reason says why.
	soundPlanTerrainNotCreated = "not_created"

	// soundPlanTerrainFlagGiven: --terrain was given, so no surface was made. It
	// says nothing about whether that file was stored, which happens later and
	// can fail.
	soundPlanTerrainFlagGiven = "flag_given"

	// soundPlanTerrainUnfinished stands in the report from before the model is
	// saved until the terrain is settled, so an import that fails in between
	// leaves no claim about a terrain behind.
	soundPlanTerrainUnfinished = "unfinished"
)

// soundPlanTerrainOutcome is what a SoundPLAN import says about the terrain on
// the console and in its JSON result. It holds no coordinate and no height of
// the project's.
type soundPlanTerrainOutcome struct {
	Status string `json:"status"`

	// Source and SourceFile name what the surface was made from; they are empty
	// when there is none.
	Source     string `json:"source,omitempty"`
	SourceFile string `json:"source_file,omitempty"`

	// Reason says why there is no surface, why it is not in use, or what is
	// wrong with the terrain that is.
	Reason string `json:"reason,omitempty"`

	Counts *soundPlanTerrainCounts `json:"counts,omitempty"`
	Raster *soundPlanTerrainRaster `json:"raster,omitempty"`

	// Receivers says how many of the model's receivers the surface has a height
	// at. It is nil without a surface or without receivers.
	Receivers *soundPlanTerrainReceivers `json:"receivers,omitempty"`

	// Warnings are what the user should know that Reason does not say. They are
	// among the warnings of the import report too.
	Warnings []string `json:"warnings,omitempty"`

	// TerrainPath is the terrain the project lists after the import. It is
	// empty when it lists none, and under flag_given.
	TerrainPath string `json:"terrain_path,omitempty"`

	// CandidatePath is the surface that was made but is not in use.
	CandidatePath string `json:"candidate_path,omitempty"`

	// RemovedCandidate reports that the candidate file of an earlier import was
	// out of date and has been removed.
	RemovedCandidate bool `json:"removed_candidate,omitempty"`

	// ReplaceCommand puts the candidate to use. It is for the console and the
	// JSON result and not in the report: it can name the project's absolute
	// path, which is wrong once the folder moves.
	ReplaceCommand string `json:"replace_command,omitempty"`
}

// soundPlanTerrainCounts counts what the surface was made of.
type soundPlanTerrainCounts struct {
	// Points are the single elevation points, Lines the contour and break
	// lines, LineVertices the vertices of those.
	Points       int `json:"points"`
	Lines        int `json:"lines"`
	LineVertices int `json:"line_vertices"`

	// Positions are the distinct positions the surface has a corner at.
	// SharedPositionSamples counts the samples beyond the first at each. That is
	// no fault: a closed contour line gives its first point twice.
	Positions             int `json:"positions"`
	SharedPositionSamples int `json:"shared_position_samples"`

	// ConflictingHeights counts the positions with samples of different height,
	// where the mean is used; MaxHeightSpreadM is the largest difference.
	ConflictingHeights int     `json:"conflicting_heights"`
	MaxHeightSpreadM   float64 `json:"max_height_spread_m"`

	// UnenforcedCrossings counts the line segments that cross another one and
	// are therefore no edges of the surface. Their end points still count.
	UnenforcedCrossings int `json:"unenforced_crossings"`

	// LeftOutHeights counts the elevations that can be no ground and are in none
	// of the other counts, see soundplanimport.MinGroundHeightM.
	LeftOutHeights int `json:"left_out_heights"`
}

// soundPlanTerrainReceivers counts the model's receivers, and those among them
// at which a run would find a height in the surface.
type soundPlanTerrainReceivers struct {
	Total   int `json:"total"`
	Covered int `json:"covered"`
}

// soundPlanTerrainRaster describes the raster the surface was sampled to.
type soundPlanTerrainRaster struct {
	CellSizeM float64 `json:"cell_size_m"`

	// Coarsened reports that the cells are larger than soundPlanTerrainCellM,
	// to keep their number within soundPlanTerrainMaxCells.
	Coarsened bool `json:"coarsened"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`

	// CoveredShare is the share of the cells that have a height, 0 to 1. The
	// others lie outside the surveyed area, and nothing is extrapolated there.
	CoveredShare float64 `json:"covered_share"`
}

// soundPlanTerrainReport is the terrain block of the import report.
//
// The extent and the heights are the customer's data. They are in this file,
// which stays in the project folder, and nowhere else: not in the log, not on
// the console and not in the JSON result.
type soundPlanTerrainReport struct {
	soundPlanTerrainOutcome

	Bounds *soundPlanBounds `json:"bounds,omitempty"`

	// MinHeightM and MaxHeightM are the lowest and the highest elevation used,
	// not the raster's. A placeholder that could be a height, such as 0, shows
	// here; the others are left out and counted.
	MinHeightM *float64 `json:"min_height_m,omitempty"`
	MaxHeightM *float64 `json:"max_height_m,omitempty"`
}

// soundPlanTerrain is the terrain of one import: what is reported about it, and
// the surface, if there is one, as the bytes of a GeoTIFF.
type soundPlanTerrain struct {
	report  soundPlanTerrainReport
	geotiff []byte

	// importWarnings are for the warnings of the import report. Some repeat
	// what the report's Reason says, so that the list is complete.
	importWarnings []string
}

// soundPlanSurface is the surface of the source that gave one.
type soundPlanSurface struct {
	data   *soundplanimport.TerrainData
	points []tin.Point
	lines  [][]tin.Point
	stats  tin.Stats
	grid   tin.Grid
}

// buildSoundPlanTerrain makes the terrain from the elevations of a SoundPLAN
// project and checks it against the receivers of the imported model. It writes
// nothing. Whatever prevents a surface is a reason in the report and not an
// error, because the model is worth importing without one.
func buildSoundPlanTerrain(bundle *soundplanimport.ProjectBundle, receivers []geo.Point2D, projectCRS string, flagGiven bool) soundPlanTerrain {
	var built soundPlanTerrain

	if flagGiven {
		built.report.Status = soundPlanTerrainFlagGiven
		built.report.Reason = "--terrain was given, so no terrain was made from the elevations of the SoundPLAN project"

		return built
	}

	crs, err := geo.ParseCRS(projectCRS)
	if err == nil && crs.Kind == geo.CRSKindGeographic {
		built.notCreated(fmt.Sprintf("the project CRS %s is in degrees, and the terrain needs one in metres", crs.ID))

		return built
	}

	surface, unusable, warnings := firstSoundPlanSurface(bundle)
	built.importWarnings = warnings

	if surface == nil {
		built.notCreated(soundPlanSourcesReason(unusable))

		return built
	}

	model, reason := built.encode(surface, projectCRS)
	if reason != "" {
		built.notCreated(reason)

		return built
	}

	for _, source := range unusable {
		built.warn(source.Warning())
	}

	if surface.data.LeftOutHeights > 0 {
		built.warn(surface.data.LeftOutWarning())
	}

	built.checkReceivers(model, receivers)

	return built
}

func (built *soundPlanTerrain) notCreated(reason string) {
	built.geotiff = nil
	built.report = soundPlanTerrainReport{soundPlanTerrainOutcome: soundPlanTerrainOutcome{
		Status: soundPlanTerrainNotCreated, Reason: reason,
	}}
}

// warn tells the user something that no other part of the outcome does.
func (built *soundPlanTerrain) warn(warning string) {
	built.report.Warnings = append(built.report.Warnings, warning)
	built.importWarnings = append(built.importWarnings, warning)
}

// firstSoundPlanSurface triangulates the project's best source, and the next
// one whenever that gives no surface. It answers nil if none does. unusable are
// the sources that are there and were passed over, and warnings what the import
// report says about the sources that were read.
func firstSoundPlanSurface(bundle *soundplanimport.ProjectBundle) (
	surface *soundPlanSurface, unusable []soundplanimport.UnusableTerrainSource, warnings []string,
) {
	data, err := bundle.Terrain, bundle.TerrainError

	for data != nil {
		unusable = append(unusable, data.Unusable...)
		warnings = append(warnings, data.Warnings...)

		if data.Source == soundplanimport.TerrainSourceNone {
			return nil, append(unusable, soundplanimport.UnusableTerrainSource{
				File: strings.Join(data.UnresolvedDGMFiles, ", "),
				Err:  errors.New("several ground models, and nothing says how they belong together"),
			}), warnings
		}

		surface, surfaceErr := newSoundPlanSurface(data)
		if surfaceErr == nil {
			return surface, unusable, warnings
		}

		passedOver := soundplanimport.UnusableTerrainSource{File: data.SourceFile, Err: surfaceErr}
		unusable = append(unusable, passedOver)
		warnings = append(warnings, passedOver.Warning())

		data, err = soundplanimport.LoadTerrainDataAfter(bundle.ProjectDir, data.Source)
	}

	var none *soundplanimport.NoTerrainError
	if errors.As(err, &none) {
		unusable = append(unusable, none.Unusable...)

		// The bundle's own error is a warning of the bundle already.
		if bundle.Terrain != nil {
			for _, source := range none.Unusable {
				warnings = append(warnings, source.Warning())
			}
		}
	}

	return nil, unusable, warnings
}

// soundPlanSourcesReason says what is wrong with each of the sources that are
// there.
func soundPlanSourcesReason(unusable []soundplanimport.UnusableTerrainSource) string {
	if len(unusable) == 0 {
		return "the SoundPLAN project has no GeoTmp.geo, Höhen.txt or .dgm file"
	}

	parts := make([]string, len(unusable))
	for i, source := range unusable {
		parts[i] = source.File + " (" + source.Reason() + ")"
	}

	return "the elevations of the SoundPLAN project give none: " + strings.Join(parts, "; ")
}

// newSoundPlanSurface triangulates the elevations and samples the surface. Its
// error says in words for the user why they give none.
func newSoundPlanSurface(data *soundplanimport.TerrainData) (*soundPlanSurface, error) {
	surface := &soundPlanSurface{data: data}
	surface.points, surface.lines = soundPlanTerrainSamples(data)

	fail := func(reason string) (*soundPlanSurface, error) {
		if data.LeftOutHeights > 0 {
			reason += fmt.Sprintf(", without the %d that can be no ground height", data.LeftOutHeights)
		}

		return nil, errors.New(reason)
	}

	triangulation, err := tin.Build(surface.points, surface.lines)
	if err != nil {
		return fail(soundPlanSurfaceFailure(err))
	}

	surface.stats = triangulation.Stats()

	surface.grid, err = triangulation.Rasterize(tin.RasterOptions{CellSizeM: soundPlanTerrainCellM, MaxCells: soundPlanTerrainMaxCells})
	if err != nil {
		return fail(soundPlanSurfaceFailure(err))
	}

	if surface.grid.CoveredCells == 0 {
		return fail(fmt.Sprintf("the surveyed area is too small or too narrow: no cell of %g m has its centre in it", surface.grid.CellSizeM))
	}

	return surface, nil
}

// encode turns the surface into a GeoTIFF, describes it in the report and
// answers it as a run reads it, or why that failed.
func (built *soundPlanTerrain) encode(surface *soundPlanSurface, projectCRS string) (terrain.Model, string) {
	grid, stats := surface.grid, surface.stats

	encoded, err := exportfmt.EncodeGeoTIFF(southFirst(grid.Values, grid.Width), grid.Width, grid.Height, grid.NoData,
		exportfmt.GeoTransform{
			OriginX: grid.OriginX, OriginY: grid.OriginY, PixelSizeX: grid.CellSizeM, PixelSizeY: -grid.CellSizeM,
		}, projectCRS)
	if err != nil {
		return nil, "the terrain could not be encoded: " + err.Error()
	}

	// What is stored is what every later run reads, so it has to be readable.
	model, err := terrain.LoadFromBytes(encoded)
	if err != nil {
		return nil, "the terrain could not be read back: " + err.Error()
	}

	built.geotiff = encoded
	built.report.Source, built.report.SourceFile = string(surface.data.Source), surface.data.SourceFile
	built.report.Counts = &soundPlanTerrainCounts{
		Points:                stats.InputPoints - stats.LineVertices,
		Lines:                 stats.Lines,
		LineVertices:          stats.LineVertices,
		Positions:             stats.Vertices,
		SharedPositionSamples: stats.MergedDuplicates,
		ConflictingHeights:    stats.ConflictingHeights,
		MaxHeightSpreadM:      stats.MaxHeightSpreadM,
		UnenforcedCrossings:   stats.UnenforcedCrossings,
		LeftOutHeights:        surface.data.LeftOutHeights,
	}
	built.report.Raster = &soundPlanTerrainRaster{
		CellSizeM: grid.CellSizeM, Coarsened: grid.Coarsened, Width: grid.Width, Height: grid.Height,
		CoveredShare: float64(grid.CoveredCells) / float64(len(grid.Values)),
	}

	bounds := model.Bounds()
	built.report.Bounds = &soundPlanBounds{MinX: bounds[0], MinY: bounds[1], MaxX: bounds[2], MaxY: bounds[3]}
	built.report.MinHeightM, built.report.MaxHeightM = soundPlanHeightRange(surface.points, surface.lines)

	return model, ""
}

// checkReceivers asks the surface for the ground under each receiver, as a run
// does.
func (built *soundPlanTerrain) checkReceivers(model terrain.Model, receivers []geo.Point2D) {
	if len(receivers) == 0 {
		return
	}

	covered := 0

	for _, receiver := range receivers {
		if _, ok := model.ElevationAt(receiver.X, receiver.Y); ok {
			covered++
		}
	}

	built.report.Receivers = &soundPlanTerrainReceivers{Total: len(receivers), Covered: covered}

	switch {
	case covered == 0:
		built.report.Reason = fmt.Sprintf("the terrain made from %s has no height at any receiver of the model (%d)",
			built.report.SourceFile, len(receivers))
		built.importWarnings = append(built.importWarnings, built.report.Reason)
	case covered < len(receivers):
		built.warn(fmt.Sprintf("the terrain made from %s has no height at %d of the model's %d receivers",
			built.report.SourceFile, len(receivers)-covered, len(receivers)))
	}
}

// missesAllReceivers reports that a run would find no ground under any receiver.
func (built *soundPlanTerrain) missesAllReceivers() bool {
	return built.report.Receivers != nil && built.report.Receivers.Covered == 0
}

// soundPlanReceiverPoints are the positions of the model's receivers.
func soundPlanReceiverPoints(model modelgeojson.Model) ([]geo.Point2D, error) {
	var points []geo.Point2D

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindReceiver {
			continue
		}

		point, err := modules.ParsePointCoordinate(feature.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("receiver %q: %w", feature.ID, err)
		}

		points = append(points, point)
	}

	return points, nil
}

// soundPlanSurfaceFailure puts a failure of the triangulation in words for the
// user.
func soundPlanSurfaceFailure(err error) string {
	switch {
	case errors.Is(err, tin.ErrTooFewPoints):
		return "the elevations have fewer than three different positions"
	case errors.Is(err, tin.ErrCollinear):
		return "the elevations all lie on one line"
	case errors.Is(err, tin.ErrExtentTooLarge):
		return "the elevations lie too far apart, or a coordinate is too large to be one"
	default:
		return "the elevations give no surface: " + err.Error()
	}
}

func soundPlanTerrainSamples(data *soundplanimport.TerrainData) ([]tin.Point, [][]tin.Point) {
	sourcePoints, sourceLines := data.SourceGeometry()

	points := make([]tin.Point, len(sourcePoints))
	for i, point := range sourcePoints {
		points[i] = tin.Point(point)
	}

	lines := make([][]tin.Point, len(sourceLines))
	for i, line := range sourceLines {
		lines[i] = make([]tin.Point, len(line.Points))
		for j, point := range line.Points {
			lines[i][j] = tin.Point(point)
		}
	}

	return points, lines
}

func soundPlanHeightRange(points []tin.Point, lines [][]tin.Point) (*float64, *float64) {
	var lowest, highest *float64

	for _, samples := range append([][]tin.Point{points}, lines...) {
		for _, sample := range samples {
			if lowest == nil {
				lowest, highest = float64Ptr(sample.Z), float64Ptr(sample.Z)
			}

			*lowest, *highest = min(*lowest, sample.Z), max(*highest, sample.Z)
		}
	}

	return lowest, highest
}

// southFirst turns rows that run from north to south, as tin.Grid has them,
// into the order EncodeGeoTIFF takes.
func southFirst(values []float64, width int) []float64 {
	flipped := make([]float64, 0, len(values))
	for end := len(values); end > 0; end -= width {
		flipped = append(flipped, values[end-width:end]...)
	}

	return flipped
}

// unfinishedSoundPlanTerrain is the terrain block of the report until settle is
// through.
func unfinishedSoundPlanTerrain() *soundPlanTerrainReport {
	return &soundPlanTerrainReport{soundPlanTerrainOutcome: soundPlanTerrainOutcome{
		Status: soundPlanTerrainUnfinished,
		Reason: "the import stopped before the terrain was settled; import the SoundPLAN project again",
	}}
}

// settle stores the surface as the project's terrain if the project has none
// and the surface lies under a receiver, and beside it otherwise. Its errors are
// failures to write; everything else is in the report. flagPath is the --terrain
// of the same command, if any.
func (built *soundPlanTerrain) settle(store projectfs.Store, proj *project.Project, flagPath string) error {
	if built.report.Status == soundPlanTerrainFlagGiven {
		built.removeCandidate(store, flagPath)

		return nil
	}

	if built.geotiff == nil {
		built.report.TerrainPath = run.TerrainArtifactPath(*proj)
		built.removeCandidate(store, "")

		return nil
	}

	if run.TerrainArtifactPath(*proj) != "" {
		return built.keepExisting(store, *proj)
	}

	if built.missesAllReceivers() {
		built.report.Status = soundPlanTerrainNotActivated

		return built.writeCandidate(store)
	}

	// ExpectNone, because *proj is as old as the model's save: a terrain that
	// another process has imported since is kept like any other.
	err := store.SaveTerrain(proj, built.geotiff, projectfs.ExpectNone)

	var mismatch *projectfs.HashMismatchError

	switch {
	case errors.As(err, &mismatch):
		current, loadErr := store.Load()
		if loadErr != nil {
			return fmt.Errorf("load project manifest: %w", loadErr)
		}

		*proj = current

		return built.keepExisting(store, current)
	case err != nil:
		return fmt.Errorf("store the terrain of the SoundPLAN project: %w", err)
	}

	built.report.Status = soundPlanTerrainStored
	built.report.TerrainPath = run.TerrainArtifactPath(*proj)
	built.removeCandidate(store, "")

	return nil
}

// keepExisting leaves the project's terrain alone and writes the surface into
// the candidate file, unless the two are the same.
func (built *soundPlanTerrain) keepExisting(store projectfs.Store, proj project.Project) error {
	built.report.Status = soundPlanTerrainKept
	built.report.TerrainPath = run.TerrainArtifactPath(proj)

	if built.report.TerrainPath == "" {
		built.addReason(fmt.Sprintf("there is a %s, but the project does not list it, so no run reads it",
			projectio.RelativePath(store.Root(), store.TerrainPath())))

		return built.writeCandidate(store)
	}

	existing, err := os.ReadFile(projectio.ResolvePath(store.Root(), filepath.FromSlash(built.report.TerrainPath)))

	switch {
	case err != nil:
		built.addReason(fmt.Sprintf("the project lists %s, but it cannot be read, and runs are refused until it is replaced",
			built.report.TerrainPath))
	case bytes.Equal(existing, built.geotiff):
		built.report.Status = soundPlanTerrainUnchanged
		built.removeCandidate(store, "")

		return nil
	}

	return built.writeCandidate(store)
}

// addReason adds to what checkReceivers may have said.
func (built *soundPlanTerrain) addReason(reason string) {
	if built.report.Reason != "" {
		reason = built.report.Reason + "; " + reason
	}

	built.report.Reason = reason
}

// writeCandidate puts the surface where the user can look at it and where the
// printed command takes it from.
func (built *soundPlanTerrain) writeCandidate(store projectfs.Store) error {
	candidate := soundPlanCandidatePath(store)

	err := atomicfile.WriteFile(candidate, built.geotiff)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.import", "write "+soundPlanTerrainFileName, err)
	}

	built.report.CandidatePath = projectio.RelativePath(store.Root(), candidate)

	return nil
}

func soundPlanCandidatePath(store projectfs.Store) string {
	return filepath.Join(filepath.Dir(store.TerrainPath()), soundPlanTerrainFileName)
}

// removeCandidate removes the candidate file an earlier import left, because
// this one writes none and the old one would pass for its surface. It leaves
// the file that the --terrain of this command is about to read. The model and
// its terrain are saved by now, so a file that cannot be removed is a warning.
func (built *soundPlanTerrain) removeCandidate(store projectfs.Store, flagPath string) {
	candidate := soundPlanCandidatePath(store)

	if flagPath != "" && isSameFile(projectio.ResolvePath(store.Root(), flagPath), candidate) {
		return
	}

	err := os.Remove(candidate)

	switch {
	case err == nil:
		built.report.RemovedCandidate = true
	case !errors.Is(err, os.ErrNotExist):
		cause := err

		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			cause = pathErr.Err
		}

		built.warn(fmt.Sprintf("%s is still there and is not from this import; it could not be removed: %v",
			projectio.RelativePath(store.Root(), candidate), cause))
	}
}

func isSameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// soundPlanTerrainLogFields are the attributes of the log record: status,
// source and counts. Extent and heights do not go into the log.
func soundPlanTerrainLogFields(outcome soundPlanTerrainOutcome) []any {
	fields := []any{"status", outcome.Status, "source", outcome.Source}

	if counts := outcome.Counts; counts != nil {
		fields = append(
			fields,
			"points", counts.Points, "lines", counts.Lines, "line_vertices", counts.LineVertices,
			"conflicting_heights", counts.ConflictingHeights, "unenforced_crossings", counts.UnenforcedCrossings,
			"left_out_heights", counts.LeftOutHeights,
		)
	}

	if receivers := outcome.Receivers; receivers != nil {
		fields = append(fields, "receivers", receivers.Total, "receivers_covered", receivers.Covered)
	}

	return fields
}

// printSoundPlanTerrain says on the console what became of the terrain.
func printSoundPlanTerrain(cmd *cobra.Command, outcome soundPlanTerrainOutcome) {
	out := cmd.OutOrStdout()

	switch outcome.Status {
	case soundPlanTerrainStored:
		_, _ = fmt.Fprintf(out, "Terrain: stored as %s, made from %s (%s)\n", outcome.TerrainPath, outcome.SourceFile, soundPlanCellText(*outcome.Raster))
	case soundPlanTerrainUnchanged:
		_, _ = fmt.Fprintf(out, "Terrain: unchanged, %s is already the one made from %s\n", outcome.TerrainPath, outcome.SourceFile)

		if outcome.Reason != "" {
			_, _ = fmt.Fprintf(out, "Note: %s\n", outcome.Reason)
		}
	case soundPlanTerrainNotActivated:
		_, _ = fmt.Fprintf(out, "Terrain: made but not put to use: %s. It is in %s\n", outcome.Reason, outcome.CandidatePath)
		_, _ = fmt.Fprintf(out, "To use it all the same: %s\n", outcome.ReplaceCommand)
		_, _ = fmt.Fprintln(out, "A normative Schall 03 run refuses a terrain that reaches no receiver")
	case soundPlanTerrainKept:
		_, _ = fmt.Fprintf(out, "Terrain: kept as it was; the one made from %s is in %s\n", outcome.SourceFile, outcome.CandidatePath)

		if outcome.Reason != "" {
			_, _ = fmt.Fprintf(out, "Note: %s\n", outcome.Reason)
		}

		_, _ = fmt.Fprintf(out, "To use the new one: %s\n", outcome.ReplaceCommand)
	case soundPlanTerrainFlagGiven:
		_, _ = fmt.Fprintf(out, "Terrain: none made from the SoundPLAN project, because --terrain was given\n")
	case soundPlanTerrainNotCreated:
		_, _ = fmt.Fprintf(out, "Terrain: none made: %s\n", outcome.Reason)

		if outcome.TerrainPath != "" {
			_, _ = fmt.Fprintf(out, "The project keeps %s; to replace it, use aconiq import --terrain\n", outcome.TerrainPath)
		} else {
			_, _ = fmt.Fprintln(out, "To give the project one, use aconiq import --terrain")
		}
	}

	for _, warning := range outcome.Warnings {
		_, _ = fmt.Fprintf(out, "Warning: %s\n", warning)
	}

	if outcome.RemovedCandidate {
		_, _ = fmt.Fprintf(out, "Removed the %s of an earlier import\n", soundPlanTerrainFileName)
	}
}

func soundPlanCellText(raster soundPlanTerrainRaster) string {
	if raster.Coarsened {
		return fmt.Sprintf("%g m cells, coarser than %g m because of the size of the area", raster.CellSizeM, soundPlanTerrainCellM)
	}

	return fmt.Sprintf("%g m cells", raster.CellSizeM)
}

// soundPlanReplaceCommand is the command that makes the candidate the project's
// terrain, to be run where this one was. --terrain takes a relative path from
// the project folder, so only the project itself has to be named, and only when
// the command was not started in it.
func soundPlanReplaceCommand(store projectfs.Store, candidatePath string) string {
	if isSameFile(".", store.Root()) {
		return "aconiq import --terrain " + candidatePath
	}

	return "aconiq --project " + shellQuote(store.Root()) + " import --terrain " + candidatePath
}

// shellQuote quotes a path for the shell if it has to be.
func shellQuote(path string) string {
	onWindows := runtime.GOOS == "windows"

	special := strings.ContainsFunc(path, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("/._-+:,", r) && (!onWindows || r != '\\')
	})

	switch {
	case !special:
		return path
	case onWindows:
		return `"` + path + `"`
	default:
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
}
