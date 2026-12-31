package terrain

import (
	"fmt"
	"io"

	"github.com/aconiq/backend/internal/geo"
)

// CRSCheck is the CRS a terrain file names, held against its project's. The
// terrain is stored and queried in the project's CRS, whatever its file says.
type CRSCheck struct {
	// Named is the CRS the file names, or empty when it names none.
	Named   string
	Project string
	// Checked says that the two could be compared. They could not when the file
	// names none, or when the project's CRS is no EPSG code.
	Checked bool
}

// CRSMismatchError is a terrain file that names another CRS than its project's.
type CRSMismatchError struct {
	Named   string
	Project string
}

func (e *CRSMismatchError) Error() string {
	return fmt.Sprintf("the terrain is in %s, but the project is in %s", e.Named, e.Project)
}

// CheckCRS holds the CRS a GeoTIFF of size bytes names against the project's,
// for every import into a project. Its error is a *CRSMismatchError: the file
// names another CRS. It reads the file's tags only. Two codes with the same
// coordinates are one CRS here (geo.SameCoordinates).
func CheckCRS(file io.ReaderAt, size int64, projectCRS string) (CRSCheck, error) {
	check := CRSCheck{Project: projectCRS}

	projectCode := 0

	parsed, err := geo.ParseCRS(projectCRS)
	if err == nil {
		check.Project, projectCode = parsed.ID, parsed.EPSGCode()
	}

	code, named := NamedEPSGIn(file, size)
	if !named {
		return check, nil
	}

	check.Named = fmt.Sprintf("EPSG:%d", code)
	if projectCode == 0 {
		return check, nil
	}

	if !geo.SameCoordinates(code, projectCode) {
		return CRSCheck{}, &CRSMismatchError{Named: check.Named, Project: check.Project}
	}

	check.Checked = true

	return check, nil
}
