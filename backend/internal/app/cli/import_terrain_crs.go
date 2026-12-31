package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
)

// terrainFileCRS is the CRS a terrain file names, held against the project's.
// The terrain is stored and queried in the project's CRS, whatever its file says.
type terrainFileCRS struct {
	// named is the CRS the file names, or empty when it names none.
	named   string
	project string
	// checked says that the two could be compared. They could not when the file
	// names none, or when the project's CRS is no EPSG code.
	checked bool
}

// String says what the import's output says about it.
func (c terrainFileCRS) String() string {
	switch {
	case c.named == "":
		return "the file names none, so it could not be checked. It is taken to be the project's, " + c.project
	case !c.checked:
		return fmt.Sprintf("%s, which could not be checked against the project's, %s. It is taken to be the same", c.named, c.project)
	case c.named != c.project:
		return fmt.Sprintf("%s, the same coordinates as the project's %s", c.named, c.project)
	default:
		return c.named
	}
}

// refuseTerrainInAnotherCRS holds the file --terrain names to the project's CRS
// before anything is imported, so that a refusal leaves nothing behind. An import
// cannot change the project's CRS.
//
// It says nothing about a file it cannot open: runTerrainImport reports that
// one, after the model is imported.
func refuseTerrainInAnotherCRS(root, terrainPath, projectCRS string) error {
	if terrainPath == "" {
		return nil
	}

	path := projectio.ResolvePath(root, terrainPath)

	file, err := os.Open(path)
	if err != nil {
		return nil // reported by runTerrainImport, in the words it always had
	}

	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil // as above
	}

	_, err = checkTerrainCRS(path, file, info.Size(), projectCRS)

	return err
}

// checkTerrainCRS refuses a GeoTIFF that names another CRS than the project's.
// It reads the file's tags only. Two codes with the same coordinates are one CRS here (geo.SameCoordinates).
func checkTerrainCRS(path string, file io.ReaderAt, size int64, projectCRS string) (terrainFileCRS, error) {
	crs := terrainFileCRS{project: projectCRS}

	projectCode := 0

	parsed, err := geo.ParseCRS(projectCRS)
	if err == nil {
		crs.project, projectCode = parsed.ID, parsed.EPSGCode()
	}

	code, named := terrain.NamedEPSGIn(file, size)
	if !named {
		return crs, nil
	}

	crs.named = epsgToString(code)
	if projectCode == 0 {
		return crs, nil
	}

	if !geo.SameCoordinates(code, projectCode) {
		return terrainFileCRS{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", fmt.Sprintf(
			"the terrain %s is in %s, but the project is in %s. Convert the file first, for example with gdalwarp -t_srs %s, "+
				"or correct the CRS it names if that is wrong, with gdal_edit.py -a_srs %s",
			path, crs.named, crs.project, crs.project, crs.project,
		), nil)
	}

	crs.checked = true

	return crs, nil
}

// addTerrainCRSResult adds the CRS of an imported terrain to the JSON result:
// terrain_crs is null when the file names none.
func addTerrainCRSResult(result map[string]any, terrainPath string, crs terrainFileCRS) {
	if terrainPath == "" {
		return
	}

	result["terrain_crs"] = nil
	if crs.named != "" {
		result["terrain_crs"] = crs.named
	}

	result["terrain_crs_checked"] = crs.checked
}
