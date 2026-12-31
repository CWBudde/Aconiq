package geo

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// samplePoints are places a DTM of this project's region may lie, in degrees.
func samplePoints() []Point2D {
	points := make([]Point2D, 0, 24)

	for _, lon := range []float64{1, 5, 8, 9, 13, 20} {
		for _, lat := range []float64{45, 48.5, 52.4, 55} {
			points = append(points, Point2D{X: lon, Y: lat})
		}
	}

	return points
}

func mustPipeline(t *testing.T, to, from int) TransformPipeline {
	t.Helper()

	target, err := ParseCRS(fmt.Sprintf("EPSG:%d", to))
	if err != nil {
		t.Fatal(err)
	}

	source, err := ParseCRS(fmt.Sprintf("EPSG:%d", from))
	if err != nil {
		t.Fatal(err)
	}

	pipeline, err := BuildTransformPipeline(target, source)
	if err != nil {
		t.Fatal(err)
	}

	return pipeline
}

// largestShiftM is how far the transform between two codes moves a sample point
// at most, in metres.
func largestShiftM(t *testing.T, from, to int) float64 {
	t.Helper()

	place := mustPipeline(t, from, 4326)
	move := mustPipeline(t, to, from)

	unit := 1.0
	if from == 4326 || from == 4258 {
		unit = 111_320 // metres in a degree of latitude, the longer one
	}

	largest := 0.0

	for _, sample := range samplePoints() {
		point, err := place.ApplyPoint(sample)
		if err != nil {
			t.Fatal(err)
		}

		moved, err := move.ApplyPoint(point)
		if err != nil {
			t.Fatal(err)
		}

		largest = max(largest, math.Hypot(moved.X-point.X, moved.Y-point.Y)*unit)
	}

	return largest
}

// The table is held to the transforms: two codes this build can transform have
// the same coordinates exactly when the transform between them moves no point by
// more than 0.1 mm, rounded: the two ellipsoids' semi-minor axes differ by
// 0.105 mm.
func TestSameCoordinatesIsWhatTheTransformsSay(t *testing.T) {
	t.Parallel()

	const toleranceM = 0.00011

	pairs := 0

	for _, from := range SupportedEPSGCodes() {
		for _, to := range SupportedEPSGCodes() {
			if from == to {
				continue
			}

			shift := largestShiftM(t, from, to)
			if same := shift <= toleranceM; SameCoordinates(from, to) != same {
				t.Errorf("SameCoordinates(%d, %d) = %v, but the transform moves a point by %g m", from, to, !same, shift)
			}

			if shift <= toleranceM {
				pairs++
			}
		}
	}

	if pairs != 6 { // 25832/32632, 25833/32633 and 4258/4326, both ways
		t.Errorf("%d of the transforms keep the coordinates, want 6", pairs)
	}
}

// The codes no transform here can check: the names and parameters are the EPSG
// registry's (https://epsg.io/<code>).
func TestSameCoordinatesOfCodesWithoutATransform(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		a, b int
		want bool
	}{
		{25831, 32631, true},
		{25834, 32634, true},
		// ETRS89 / UTM zone 31N..34N (N-E).
		{3043, 25831, true},
		{3044, 25832, true},
		{3045, 25833, true},
		{3046, 25834, true},
		{3044, 32632, true},
		// DHDN / 3-degree Gauss-Kruger zone 2..5 (E-N).
		{5676, 31466, true},
		{5677, 31467, true},
		{5678, 31468, true},
		{5679, 31469, true},
		// ETRS89 / UTM zone 32N (zE-N): its eastings carry the zone.
		{4647, 25832, false},
		{3044, 25833, false},
		{5676, 31467, false},
		{31466, 31467, false},
		// Known to nobody here, and still the same as itself.
		{2056, 2056, true},
		{2056, 25832, false},
		{0, 0, false},
	} {
		if got := SameCoordinates(tc.a, tc.b); got != tc.want {
			t.Errorf("SameCoordinates(%d, %d) = %v, want %v", tc.a, tc.b, got, tc.want)
		}

		if got := SameCoordinates(tc.b, tc.a); got != tc.want {
			t.Errorf("SameCoordinates(%d, %d) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}

func TestSupportedEPSGWithCoordinatesOf(t *testing.T) {
	t.Parallel()

	for code, want := range map[int][]int{
		25832: {25832, 32632},
		32632: {32632, 25832},
		32631: {25831},
		3044:  {25832, 32632},
		5677:  {31467},
		4326:  {4326, 4258},
		3857:  {3857},
		4647:  {},
		2056:  {},
	} {
		got := SupportedEPSGWithCoordinatesOf(code)
		if got == nil || !slices.Equal(got, want) {
			t.Errorf("SupportedEPSGWithCoordinatesOf(%d) = %v, want %v", code, got, want)
		}
	}
}
