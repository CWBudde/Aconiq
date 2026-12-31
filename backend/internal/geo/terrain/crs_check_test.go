package terrain

import (
	"bytes"
	"errors"
	"testing"
)

func checkCRS(data []byte, projectCRS string) (CRSCheck, error) {
	return CheckCRS(bytes.NewReader(data), int64(len(data)), projectCRS)
}

func TestCheckCRSHoldsTheNamedCRSAgainstTheProjects(t *testing.T) {
	t.Parallel()

	const wkt = "WKT:LOCAL_CS[SITE]"

	in := func(code uint16) []uint16 {
		return crsKeys(geoKeyGTModelType, modelTypeProjected, geoKeyProjectedCS, code)
	}

	for _, tc := range []struct {
		name    string
		keys    []uint16
		project string
		want    CRSCheck
	}{
		{"the same code", in(25832), "EPSG:25832", CRSCheck{Named: "EPSG:25832", Project: "EPSG:25832", Checked: true}},
		{"another code, the same coordinates", in(32632), "EPSG:25832", CRSCheck{Named: "EPSG:32632", Project: "EPSG:25832", Checked: true}},
		{"no code", nil, "EPSG:25832", CRSCheck{Project: "EPSG:25832"}},
		{"a project without an EPSG code", in(25832), wkt, CRSCheck{Named: "EPSG:25832", Project: wkt}},
		{"neither", nil, wkt, CRSCheck{Project: wkt}},
		{"a project CRS that cannot be read", in(25832), "nope", CRSCheck{Named: "EPSG:25832", Project: "nope"}},
		{"a project CRS spelled another way", in(25832), " epsg:25832 ", CRSCheck{Named: "EPSG:25832", Project: "EPSG:25832", Checked: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := checkCRS(buildGeoTIFF(t, crsSpec(tc.keys)), tc.project)
			if err != nil || got != tc.want {
				t.Errorf("CheckCRS() = %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// A caller tells the mismatch from other errors by its type, and words its
// answer from the two CRS.
func TestCheckCRSAnswersAnotherCRSWithBothOfThem(t *testing.T) {
	t.Parallel()

	data := buildGeoTIFF(t, crsSpec(crsKeys(geoKeyGTModelType, modelTypeProjected, geoKeyProjectedCS, 31467)))

	_, err := checkCRS(data, "EPSG:25832")

	var mismatch *CRSMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("err = %v, want a CRSMismatchError", err)
	}

	if mismatch.Named != "EPSG:31467" || mismatch.Project != "EPSG:25832" {
		t.Errorf("mismatch = %+v", mismatch)
	}

	if want := "the terrain is in EPSG:31467, but the project is in EPSG:25832"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
}
