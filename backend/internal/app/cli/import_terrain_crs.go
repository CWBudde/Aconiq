package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo/terrain"
)

// terrainCRSText is what the import's output says about the terrain's CRS.
func terrainCRSText(crs terrain.CRSCheck) string {
	switch {
	case crs.Named == "":
		return "the file names none, so it could not be checked. It is taken to be the project's, " + crs.Project
	case !crs.Checked:
		return fmt.Sprintf("%s, which could not be checked against the project's, %s. It is taken to be the same", crs.Named, crs.Project)
	case crs.Named != crs.Project:
		return fmt.Sprintf("%s, the same coordinates as the project's %s", crs.Named, crs.Project)
	default:
		return crs.Named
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

// checkTerrainCRS refuses a GeoTIFF that names another CRS than the project's
// (terrain.CheckCRS), in the words of the command.
func checkTerrainCRS(path string, file io.ReaderAt, size int64, projectCRS string) (terrain.CRSCheck, error) {
	crs, err := terrain.CheckCRS(file, size, projectCRS)
	if err == nil {
		return crs, nil
	}

	var mismatch *terrain.CRSMismatchError
	if !errors.As(err, &mismatch) {
		return terrain.CRSCheck{}, fmt.Errorf("check the CRS of the terrain %s: %w", path, err)
	}

	return terrain.CRSCheck{}, domainerrors.New(domainerrors.KindUserInput, "cli.import", fmt.Sprintf(
		"the terrain %s is in %s, but the project is in %s. Convert the file first, for example with gdalwarp -t_srs %s, "+
			"or correct the CRS it names if that is wrong, with gdal_edit.py -a_srs %s",
		path, mismatch.Named, mismatch.Project, mismatch.Project, mismatch.Project,
	), nil)
}

// addTerrainCRSResult adds the CRS of an imported terrain to the JSON result:
// terrain_crs is null when the file names none.
func addTerrainCRSResult(result map[string]any, terrainPath string, crs terrain.CRSCheck) {
	if terrainPath == "" {
		return
	}

	result["terrain_crs"] = nil
	if crs.Named != "" {
		result["terrain_crs"] = crs.Named
	}

	result["terrain_crs_checked"] = crs.Checked
}
