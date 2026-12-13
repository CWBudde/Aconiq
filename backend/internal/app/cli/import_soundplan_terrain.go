package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/aconiq/backend/internal/atomicfile"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/geo/tin"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/io/soundplanimport"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/spf13/cobra"
)

const (
	// soundPlanTerrainCellM is the cell size of the terrain an import makes.
	soundPlanTerrainCellM = 2.0

	// soundPlanTerrainMaxCells limits the terrain to about 32 MB, which at 2 m
	// covers 4 km by 4 km. Above it the cells grow until the area fits.
	soundPlanTerrainMaxCells = 4_000_000

	// soundPlanTerrainFileName is the surface of the last import when the
	// project kept another terrain. No run reads it. The name belongs to the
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

	// Source and SourceFile name what the elevations were read from; they are
	// empty when the project holds no usable ones.
	Source     string `json:"source,omitempty"`
	SourceFile string `json:"source_file,omitempty"`

	// Reason says why there is no surface, or what is wrong with the terrain
	// that was kept.
	Reason string `json:"reason,omitempty"`

	Counts *soundPlanTerrainCounts `json:"counts,omitempty"`
	Raster *soundPlanTerrainRaster `json:"raster,omitempty"`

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

	// MinHeightM and MaxHeightM are the lowest and the highest elevation read,
	// not the raster's: a placeholder such as 0 or -9999 shows here.
	MinHeightM *float64 `json:"min_height_m,omitempty"`
	MaxHeightM *float64 `json:"max_height_m,omitempty"`
}

// soundPlanTerrain is the terrain of one import: what is reported about it, and
// the surface, if there is one, as the bytes of a GeoTIFF.
type soundPlanTerrain struct {
	report  soundPlanTerrainReport
	geotiff []byte
}

// buildSoundPlanTerrain makes the terrain from the elevations of a SoundPLAN
// project. It writes nothing. Whatever prevents a surface is a reason in the
// report and not an error, because the model is worth importing without one.
func buildSoundPlanTerrain(data *soundplanimport.TerrainData, projectCRS string, flagGiven bool) soundPlanTerrain {
	var built soundPlanTerrain

	if data != nil {
		built.report.Source, built.report.SourceFile = string(data.Source), data.SourceFile
	}

	if flagGiven {
		built.report.Status = soundPlanTerrainFlagGiven
		built.report.Reason = "--terrain was given, so no terrain was made from the elevations of the SoundPLAN project"

		return built
	}

	reason := soundPlanTerrainObstacle(data, projectCRS)
	if reason == "" {
		reason = built.fill(data, projectCRS)
	}

	if reason != "" {
		built.report.Status, built.report.Reason = soundPlanTerrainNotCreated, reason
		built.geotiff = nil
	}

	return built
}

// soundPlanTerrainObstacle says why a project cannot have a surface, before one
// is tried, or answers "".
func soundPlanTerrainObstacle(data *soundplanimport.TerrainData, projectCRS string) string {
	if data == nil {
		return "the SoundPLAN project holds no usable elevations in GeoTmp.geo, Höhen.txt or a .dgm file; " +
			"the warnings in the import report say what was found"
	}

	if len(data.UnresolvedDGMFiles) > 0 {
		return fmt.Sprintf("the SoundPLAN project has several ground models (%s) and does not say how they belong together",
			strings.Join(data.UnresolvedDGMFiles, ", "))
	}

	crs, err := geo.ParseCRS(projectCRS)
	if err == nil && crs.Kind == geo.CRSKindGeographic {
		return fmt.Sprintf("the project CRS %s is in degrees, and the terrain needs one in metres", crs.ID)
	}

	return ""
}

// fill triangulates the elevations, samples the surface and encodes it. It
// answers why that failed, or "".
func (built *soundPlanTerrain) fill(data *soundplanimport.TerrainData, projectCRS string) string {
	points, lines := soundPlanTerrainSamples(data)
	built.report.MinHeightM, built.report.MaxHeightM = soundPlanHeightRange(points, lines)

	surface, err := tin.Build(points, lines)
	if err != nil {
		return soundPlanSurfaceFailure(err)
	}

	stats := surface.Stats()
	built.report.Counts = &soundPlanTerrainCounts{
		Points:                stats.InputPoints - stats.LineVertices,
		Lines:                 stats.Lines,
		LineVertices:          stats.LineVertices,
		Positions:             stats.Vertices,
		SharedPositionSamples: stats.MergedDuplicates,
		ConflictingHeights:    stats.ConflictingHeights,
		MaxHeightSpreadM:      stats.MaxHeightSpreadM,
		UnenforcedCrossings:   stats.UnenforcedCrossings,
	}

	grid, err := surface.Rasterize(tin.RasterOptions{CellSizeM: soundPlanTerrainCellM, MaxCells: soundPlanTerrainMaxCells})
	if err != nil {
		return soundPlanSurfaceFailure(err)
	}

	if grid.CoveredCells == 0 {
		return fmt.Sprintf("the surveyed area is too small or too narrow: no cell of %g m has its centre in it", grid.CellSizeM)
	}

	built.report.Raster = &soundPlanTerrainRaster{
		CellSizeM: grid.CellSizeM, Coarsened: grid.Coarsened, Width: grid.Width, Height: grid.Height,
		CoveredShare: float64(grid.CoveredCells) / float64(len(grid.Values)),
	}

	built.geotiff, err = exportfmt.EncodeGeoTIFF(southFirst(grid.Values, grid.Width), grid.Width, grid.Height, grid.NoData,
		exportfmt.GeoTransform{
			OriginX: grid.OriginX, OriginY: grid.OriginY, PixelSizeX: grid.CellSizeM, PixelSizeY: -grid.CellSizeM,
		}, projectCRS)
	if err != nil {
		return "the terrain could not be encoded: " + err.Error()
	}

	// What is stored is what every later run reads, so it has to be readable.
	model, err := terrain.LoadFromBytes(built.geotiff)
	if err != nil {
		return "the terrain could not be read back: " + err.Error()
	}

	bounds := model.Bounds()
	built.report.Bounds = &soundPlanBounds{MinX: bounds[0], MinY: bounds[1], MaxX: bounds[2], MaxY: bounds[3]}

	return ""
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
		return "the elevations lie too far apart, or a coordinate or height is too large to be one"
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

// settle stores the surface as the project's terrain if the project has none,
// and beside it if it has one. Its errors are failures to write; everything
// else is in the report. flagPath is the --terrain of the same command, if any.
func (built *soundPlanTerrain) settle(store projectfs.Store, proj *project.Project, flagPath string) error {
	if built.report.Status == soundPlanTerrainFlagGiven {
		return built.removeCandidate(store, flagPath)
	}

	if built.geotiff == nil {
		built.report.TerrainPath = terrainArtifactPath(*proj)

		return built.removeCandidate(store, "")
	}

	if terrainArtifactPath(*proj) != "" {
		return built.keepExisting(store, *proj)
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
	built.report.TerrainPath = terrainArtifactPath(*proj)

	return built.removeCandidate(store, "")
}

// keepExisting leaves the project's terrain alone and writes the surface into
// the candidate file, unless the two are the same.
func (built *soundPlanTerrain) keepExisting(store projectfs.Store, proj project.Project) error {
	built.report.Status = soundPlanTerrainKept
	built.report.TerrainPath = terrainArtifactPath(proj)

	if built.report.TerrainPath == "" {
		built.report.Reason = fmt.Sprintf("there is a %s, but the project does not list it, so no run reads it",
			relativePath(store.Root(), store.TerrainPath()))
	} else {
		existing, err := os.ReadFile(resolvePath(store.Root(), filepath.FromSlash(built.report.TerrainPath)))
		if err != nil {
			built.report.Reason = fmt.Sprintf("the project lists %s, but it cannot be read, and runs are refused until it is replaced",
				built.report.TerrainPath)
		} else if bytes.Equal(existing, built.geotiff) {
			built.report.Status = soundPlanTerrainUnchanged

			return built.removeCandidate(store, "")
		}
	}

	candidate := soundPlanCandidatePath(store)

	err := atomicfile.WriteFile(candidate, built.geotiff)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.import", "write "+soundPlanTerrainFileName, err)
	}

	built.report.CandidatePath = relativePath(store.Root(), candidate)

	return nil
}

func soundPlanCandidatePath(store projectfs.Store) string {
	return filepath.Join(filepath.Dir(store.TerrainPath()), soundPlanTerrainFileName)
}

// removeCandidate removes the candidate file an earlier import left, because
// this one writes none and the old one would pass for its surface. It leaves
// the file that the --terrain of this command is about to read.
func (built *soundPlanTerrain) removeCandidate(store projectfs.Store, flagPath string) error {
	candidate := soundPlanCandidatePath(store)

	info, err := os.Lstat(candidate)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.import", "look for an old "+soundPlanTerrainFileName, err)
	}

	if !info.Mode().IsRegular() {
		return nil
	}

	if flagPath != "" {
		given, statErr := os.Stat(resolvePath(store.Root(), flagPath))
		if statErr == nil && os.SameFile(given, info) {
			return nil
		}
	}

	err = os.Remove(candidate)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.import", "remove the old "+soundPlanTerrainFileName, err)
	}

	built.report.RemovedCandidate = true

	return nil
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
		)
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
	if isWorkingDirectory(store.Root()) {
		return "aconiq import --terrain " + candidatePath
	}

	return "aconiq --project " + shellQuote(store.Root()) + " import --terrain " + candidatePath
}

func isWorkingDirectory(path string) bool {
	here, hereErr := os.Stat(".")
	there, thereErr := os.Stat(path)

	return hereErr == nil && thereErr == nil && os.SameFile(here, there)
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
