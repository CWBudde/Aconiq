package soundplanimport

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

// unusableSource is a terrain source that gave no elevations, and why.
type unusableSource struct {
	label string // its name in the error LoadTerrainData returns
	file  string
	err   error
}

// LoadTerrainData reads a project's elevations from the first source that holds
// any: GeoTmp.geo, then Höhen.txt, then the one .dgm ground model. Sources are
// never combined, and the result names the one that was used.
//
// A better source that is there but cannot be used is a warning; one that is
// not there is not. Several ground models and no better source are no terrain
// but no error either: see TerrainData.UnresolvedDGMFiles. The error is for a
// project in which no source gives an elevation.
func LoadTerrainData(projectDir string) (*TerrainData, error) {
	terrain := &TerrainData{}
	unusable := terrain.loadBaseSource(projectDir)

	dgmNames, err := listDGMFiles(projectDir)
	if err != nil {
		unusable = append(unusable, unusableSource{label: "dgm", file: "*.dgm", err: err})
	}

	var dgmWarnings []string

	switch {
	case terrain.Source != TerrainSourceNone:
		dgmWarnings = terrain.loadSupplementalDGMs(projectDir, dgmNames)

	case len(dgmNames) == 1:
		dgm, dgmErr := ParseDGMFile(filepath.Join(projectDir, dgmNames[0]))
		if dgmErr != nil {
			unusable = append(unusable, unusableSource{label: "dgm", file: dgmNames[0], err: fmt.Errorf("%s: %w", dgmNames[0], dgmErr)})
			break
		}

		terrain.Source, terrain.SourceFile = TerrainSourceDGM, dgmNames[0]
		terrain.DGMFiles = []DGMData{*dgm}

	case len(dgmNames) > 1:
		terrain.UnresolvedDGMFiles = dgmNames
		dgmWarnings = []string{fmt.Sprintf(
			"the project has %d ground models (%s) and no better elevation source; it does not say how they belong together, so none is used",
			len(dgmNames), strings.Join(dgmNames, ", "),
		)}
	}

	if terrain.Source == TerrainSourceNone && len(terrain.UnresolvedDGMFiles) == 0 {
		return nil, noTerrainError(unusable)
	}

	terrain.Warnings = append(passedOverWarnings(unusable, terrain.SourceFile), dgmWarnings...)

	return terrain, nil
}

// loadBaseSource reads GeoTmp.geo, or Höhen.txt if that holds no elevations,
// and returns the ones it could not use.
func (terrain *TerrainData) loadBaseSource(projectDir string) []unusableSource {
	geoTmpFile, hoehenFile := string(TerrainSourceGeoTmp), string(TerrainSourceHoehenTxt)

	geoTmp, geoErr := ParseGeoTmpFile(filepath.Join(projectDir, geoTmpFile))
	if geoErr == nil && len(geoTmp.ElevationPoints) == 0 && len(geoTmp.ContourLines) == 0 {
		geoErr = errors.New("no terrain features found")
	}

	if geoErr == nil {
		terrain.Source, terrain.SourceFile = TerrainSourceGeoTmp, geoTmpFile
		terrain.ElevationPoints, terrain.ContourLines = geoTmp.ElevationPoints, geoTmp.ContourLines

		return nil
	}

	unusable := []unusableSource{{label: "geotmp", file: geoTmpFile, err: geoErr}}

	points, txtErr := ParseHoehenTxtFile(filepath.Join(projectDir, hoehenFile))
	if txtErr != nil {
		return append(unusable, unusableSource{label: "hoehen", file: hoehenFile, err: txtErr})
	}

	terrain.Source, terrain.SourceFile = TerrainSourceHoehenTxt, hoehenFile
	terrain.ElevationPoints = points

	return unusable
}

// loadSupplementalDGMs reads the ground models beside a better source. They are
// not the terrain, so one that cannot be read is only a warning.
func (terrain *TerrainData) loadSupplementalDGMs(projectDir string, names []string) []string {
	var warnings []string

	for _, name := range names {
		dgm, err := ParseDGMFile(filepath.Join(projectDir, name))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, err))
			continue
		}

		terrain.DGMFiles = append(terrain.DGMFiles, *dgm)
	}

	return warnings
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

// passedOverWarnings says which better sources were there and could not be
// used, and what is used instead, if anything is.
func passedOverWarnings(unusable []unusableSource, usedFile string) []string {
	var warnings []string

	for _, source := range unusable {
		if errors.Is(source.err, fs.ErrNotExist) {
			continue
		}

		warning := fmt.Sprintf("%s cannot be used as the terrain: %v", source.file, source.err)
		if usedFile != "" {
			warning += "; using " + usedFile + " instead"
		}

		warnings = append(warnings, warning)
	}

	return warnings
}

func noTerrainError(unusable []unusableSource) error {
	reasons := make([]string, 0, len(unusable))
	for _, source := range unusable {
		reasons = append(reasons, fmt.Sprintf("%s=%v", source.label, source.err))
	}

	return fmt.Errorf("soundplan: load terrain data: %s", strings.Join(reasons, "; "))
}
