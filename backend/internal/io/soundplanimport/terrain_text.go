package soundplanimport

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ParseHoehenTxtFile reads Höhen.txt elevation-point exports.
// Each non-empty line is expected to contain at least X;Y;Z using German decimals.
// A line that does not, a header line included, makes the file unusable: a
// point read as 0 would be a hole in the terrain. The error names the line but
// not its content, because it reaches the log and a project's coordinates must
// not.
func ParseHoehenTxtFile(path string) ([]ElevationPoint, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("soundplan: read hoehen.txt: %w", err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	points := make([]ElevationPoint, 0, 1024)
	lineNo := 0

	for scanner.Scan() {
		lineNo++

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		parts := strings.Split(line, ";")
		if len(parts) < 3 {
			return nil, fmt.Errorf("soundplan: hoehen.txt line %d: expected at least 3 semicolon-separated fields", lineNo)
		}

		var point ElevationPoint

		for i, target := range [...]*float64{&point.X, &point.Y, &point.Z} {
			value, ok := parseDecimal(parts[i])
			if !ok {
				return nil, fmt.Errorf("soundplan: hoehen.txt line %d: field %d is not a finite number", lineNo, i+1)
			}

			*target = value
		}

		points = append(points, point)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("soundplan: scan hoehen.txt: %w", err)
	}

	if len(points) == 0 {
		return nil, errors.New("soundplan: hoehen.txt: no elevation points found")
	}

	return points, nil
}

// MinGroundHeightM and MaxGroundHeightM bound what can be ground, in metres
// above sea level. Dry land lies between the shore of the Dead Sea, at about
// -430 m, and 8849 m, and opencast mines stay well above the lower bound too. A
// height outside is a placeholder such as -9999, or damage, and one of them
// would pull the terrain around it down with it.
const (
	MinGroundHeightM = -500.0
	MaxGroundHeightM = 9000.0
)

// UnusableTerrainSource is a terrain source that is there but cannot be used.
type UnusableTerrainSource struct {
	File string
	Err  error
}

// Reason says why the source cannot be used, in words for the user: without the
// folder a file could not be read from, and without a coordinate.
func (source UnusableTerrainSource) Reason() string {
	var pathErr *fs.PathError
	if errors.As(source.Err, &pathErr) {
		return "the file cannot be read: " + pathErr.Err.Error()
	}

	return strings.TrimPrefix(source.Err.Error(), "soundplan: ")
}

// Warning is the import warning for a source that had to be passed over.
func (source UnusableTerrainSource) Warning() string {
	return source.File + " cannot be used as the terrain: " + source.Reason()
}

// NoTerrainError is returned when no source gives an elevation. Unusable names
// the sources that are there; the message also has those that are not.
type NoTerrainError struct {
	Unusable []UnusableTerrainSource

	reasons []string
}

func (e *NoTerrainError) Error() string {
	if len(e.reasons) == 0 {
		return "soundplan: load terrain data: no source left"
	}

	return "soundplan: load terrain data: " + strings.Join(e.reasons, "; ")
}

// terrainSourceLoader reads one source. file is the name of what it read, also
// when that failed.
type terrainSourceLoader struct {
	source TerrainSource
	label  string // its name in the message of a NoTerrainError
	load   func(projectDir string) (terrain *TerrainData, file string, err error)
}

// terrainSourceLoaders are the sources, best first.
func terrainSourceLoaders() []terrainSourceLoader {
	return []terrainSourceLoader{
		{source: TerrainSourceGeoTmp, label: "geotmp=", load: loadGeoTmpSource},
		{source: TerrainSourceHoehenTxt, label: "hoehen=", load: loadHoehenSource},
		{source: TerrainSourceDGM, label: "dgm=", load: loadDGMSource},
	}
}

// LoadTerrainData reads a project's elevations from the first source that holds
// any: GeoTmp.geo, then Höhen.txt, then the one .dgm ground model. Sources are
// never combined, and the result names the one that was used. The other ground
// models are read for information when one of the first two is.
//
// A better source that is there but cannot be used is a warning; one that is
// not there is not. Several ground models and no better source are no terrain
// but no error either: see TerrainData.UnresolvedDGMFiles. The error, a
// *NoTerrainError, is for a project in which no source gives an elevation.
//
// Whether the elevations span a surface is for the caller to find out. If they
// do not, LoadTerrainDataAfter gives the next source.
func LoadTerrainData(projectDir string) (*TerrainData, error) {
	terrain, err := LoadTerrainDataAfter(projectDir, TerrainSourceNone)
	if err != nil {
		return nil, err
	}

	if terrain.Source == TerrainSourceGeoTmp || terrain.Source == TerrainSourceHoehenTxt {
		terrain.loadSupplementalDGMs(projectDir)
	}

	return terrain, nil
}

// LoadTerrainDataAfter is LoadTerrainData for the sources that come after the
// given one, for a caller that could not use that. It reads no ground models
// for information.
func LoadTerrainDataAfter(projectDir string, after TerrainSource) (*TerrainData, error) {
	loaders := terrainSourceLoaders()
	loaders = loaders[1+slices.IndexFunc(loaders, func(loader terrainSourceLoader) bool { return loader.source == after }):]

	var none NoTerrainError

	for _, loader := range loaders {
		terrain, file, err := loader.load(projectDir)
		if err == nil {
			err = terrain.leaveOutImpossibleHeights()
		}

		if err != nil {
			label := loader.label
			if file != string(loader.source) {
				label += file + ": "
			}

			none.reasons = append(none.reasons, label+err.Error())

			if !errors.Is(err, fs.ErrNotExist) {
				none.Unusable = append(none.Unusable, UnusableTerrainSource{File: file, Err: err})
			}

			continue
		}

		terrain.Unusable = none.Unusable
		terrain.Warnings = terrain.sourceWarnings()

		return terrain, nil
	}

	return nil, &none
}

func (terrain *TerrainData) sourceWarnings() []string {
	var warnings []string

	for _, source := range terrain.Unusable {
		warnings = append(warnings, source.Warning())
	}

	if terrain.LeftOutHeights > 0 {
		warnings = append(warnings, terrain.LeftOutWarning())
	}

	if len(terrain.UnresolvedDGMFiles) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"the project has %d ground models (%s) and no other usable elevation source; it does not say how they belong together, so none is used",
			len(terrain.UnresolvedDGMFiles), strings.Join(terrain.UnresolvedDGMFiles, ", "),
		))
	}

	return warnings
}

// LeftOutWarning is the import warning for the elevations LeftOutHeights
// counts.
func (terrain *TerrainData) LeftOutWarning() string {
	return fmt.Sprintf("%s: %d height(s) left out, because no ground lies below %g m or above %g m",
		terrain.SourceFile, terrain.LeftOutHeights, MinGroundHeightM, MaxGroundHeightM)
}

// leaveOutImpossibleHeights takes the elevations that can be no ground out of
// the source and counts them. A line that loses a vertex is cut there, because
// nothing is known about the ground between the two that are left; what remains
// of it as a single vertex becomes a point. It fails if nothing is left.
func (terrain *TerrainData) leaveOutImpossibleHeights() error {
	impossible := func(z float64) bool { return z < MinGroundHeightM || z > MaxGroundHeightM }

	points, lines := terrain.SourceGeometry()
	total := len(points)

	possible := make([]ElevationPoint, 0, len(points))

	for _, point := range points {
		if !impossible(point.Z) {
			possible = append(possible, point)
		}
	}

	leftOut := len(points) - len(possible)

	var pieces []ContourLine

	for _, line := range lines {
		total += len(line.Points)

		if !slices.ContainsFunc(line.Points, func(point Point3D) bool { return impossible(point.Z) }) {
			pieces = append(pieces, line)
			continue
		}

		for rest := line.Points; len(rest) > 0; {
			end := slices.IndexFunc(rest, func(point Point3D) bool { return impossible(point.Z) })
			piece := rest

			if end < 0 {
				rest = nil
			} else {
				piece, rest = rest[:end], rest[end+1:]
				leftOut++
			}

			switch len(piece) {
			case 0:
			case 1:
				possible = append(possible, ElevationPoint(piece[0]))
			default:
				pieces = append(pieces, ContourLine{Points: piece})
			}
		}
	}

	if leftOut == 0 {
		return nil
	}

	if leftOut == total {
		return fmt.Errorf("none of its %d elevations is a possible ground height, %g m to %g m", total, MinGroundHeightM, MaxGroundHeightM)
	}

	terrain.LeftOutHeights = leftOut

	if terrain.Source == TerrainSourceDGM {
		terrain.DGMFiles[0].Points = possible
	} else {
		terrain.ElevationPoints, terrain.ContourLines = possible, pieces
	}

	return nil
}

func loadGeoTmpSource(projectDir string) (*TerrainData, string, error) {
	file := string(TerrainSourceGeoTmp)

	terrain, err := ParseGeoTmpFile(filepath.Join(projectDir, file))
	if err != nil {
		return nil, file, err
	}

	if len(terrain.ElevationPoints) == 0 && len(terrain.ContourLines) == 0 {
		return nil, file, errors.New("no terrain features found")
	}

	terrain.Source, terrain.SourceFile = TerrainSourceGeoTmp, file

	return terrain, file, nil
}

func loadHoehenSource(projectDir string) (*TerrainData, string, error) {
	file := string(TerrainSourceHoehenTxt)

	points, err := ParseHoehenTxtFile(filepath.Join(projectDir, file))
	if err != nil {
		return nil, file, err
	}

	return &TerrainData{Source: TerrainSourceHoehenTxt, SourceFile: file, ElevationPoints: points}, file, nil
}

// loadDGMSource reads the ground model if there is one. Several are named in
// the result and not read.
func loadDGMSource(projectDir string) (*TerrainData, string, error) {
	names, err := listDGMFiles(projectDir)

	switch {
	case err != nil:
		return nil, string(TerrainSourceDGM), err
	case len(names) == 0:
		return nil, string(TerrainSourceDGM), fmt.Errorf("no ground model: %w", fs.ErrNotExist)
	case len(names) > 1:
		return &TerrainData{UnresolvedDGMFiles: names}, string(TerrainSourceDGM), nil
	}

	dgm, err := ParseDGMFile(filepath.Join(projectDir, names[0]))
	if err != nil {
		return nil, names[0], err
	}

	return &TerrainData{Source: TerrainSourceDGM, SourceFile: names[0], DGMFiles: []DGMData{*dgm}}, names[0], nil
}

// loadSupplementalDGMs reads the ground models beside a better source. They are
// not the terrain, so one that cannot be read is only a warning.
func (terrain *TerrainData) loadSupplementalDGMs(projectDir string) {
	names, err := listDGMFiles(projectDir)
	if err != nil {
		terrain.Warnings = append(terrain.Warnings, err.Error())
	}

	for _, name := range names {
		dgm, dgmErr := ParseDGMFile(filepath.Join(projectDir, name))
		if dgmErr != nil {
			terrain.Warnings = append(terrain.Warnings, fmt.Sprintf("%s: %v", name, dgmErr))
			continue
		}

		terrain.DGMFiles = append(terrain.DGMFiles, *dgm)
	}
}

// listDGMFiles names the ground models in projectDir, sorted. It reads the
// directory instead of matching a pattern: a pattern would misread a directory
// name with brackets and miss an extension in capitals, and a ground model that
// is overlooked turns several into one.
func listDGMFiles(projectDir string) ([]string, error) {
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		return nil, fmt.Errorf("soundplan: list ground models: %w", err)
	}

	var names []string

	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), string(TerrainSourceDGM)) {
			names = append(names, entry.Name())
		}
	}

	return names, nil
}
