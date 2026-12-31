package terrain

import (
	"fmt"
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// How far the transform between two codes geo.SameCoordinates holds for moves a
// point at most, in metres. The datums of such a pair are ETRS89 on the GRS80
// ellipsoid and WGS84 on its own. Both have the same semi-major axis, and their
// semi-minor axes differ by 0.105 mm.
const (
	// A latitude moves by that difference times sin(2 lat), so never by more.
	maxGeographicShiftM = 0.000105
	// In UTM the meridian arc changes as well and takes most of it back: 0.032 mm
	// is the largest shift seen between 40 and 60 degrees north.
	maxMetricShiftM = 0.00005
)

// crsPair is a terrain's CRS and the one a run computes in.
type crsPair struct{ native, compute int }

func (p crsPair) String() string { return fmt.Sprintf("%d under %d", p.native, p.compute) }

func (p crsPair) ids() (string, string) {
	return fmt.Sprintf("EPSG:%d", p.native), fmt.Sprintf("EPSG:%d", p.compute)
}

// supportedPairs returns the pairs of different codes this build can transform
// between: those geo.SameCoordinates holds for, and the others.
func supportedPairs(t *testing.T) (same, different []crsPair) {
	t.Helper()

	for _, native := range geo.SupportedEPSGCodes() {
		for _, compute := range geo.SupportedEPSGCodes() {
			switch {
			case native == compute:
			case geo.SameCoordinates(native, compute):
				same = append(same, crsPair{native, compute})
			default:
				different = append(different, crsPair{native, compute})
			}
		}
	}

	if len(same) == 0 || len(different) == 0 {
		t.Fatalf("%d pairs with the same coordinates and %d without: there is nothing to compare", len(same), len(different))
	}

	return same, different
}

func pipelineBetween(t *testing.T, from, to int) geo.TransformPipeline {
	t.Helper()

	source, err := geo.ParseCRS(fmt.Sprintf("EPSG:%d", from))
	if err != nil {
		t.Fatal(err)
	}

	target, err := geo.ParseCRS(fmt.Sprintf("EPSG:%d", to))
	if err != nil {
		t.Fatal(err)
	}

	pipeline, err := geo.BuildTransformPipeline(target, source)
	if err != nil {
		t.Fatal(err)
	}

	return pipeline
}

// slopeSide is the number of cells along one side of slopedRaster.
const slopeSide = 40

// slopedRaster is a plane in the given CRS that rises by 2 m per 3 m cell to the
// east and to the south, a slope of 1:1.5 along each axis. A plane, because
// bilinear interpolation gives it back without an error of its own.
func slopedRaster(t *testing.T, epsg int, latDeg float64) Model {
	t.Helper()

	const cellM = 3.0

	// On the central meridian of zone 32, or 33 where that is the CRS's own.
	lonDeg := 9.0
	if epsg == 25833 || epsg == 32633 {
		lonDeg = 15
	}

	corner := geo.Point2D{X: lonDeg, Y: latDeg}
	metresPerUnit := 1.0

	if geographic(epsg) {
		// Metres in a degree of latitude, rounded down, so that the slope to the
		// south is no steeper than it says. The datum moves no longitude.
		metresPerUnit = 111_000
	} else {
		var err error

		corner, err = pipelineBetween(t, 4326, epsg).ApplyPoint(corner)
		if err != nil {
			t.Fatal(err)
		}
	}

	values := make([]float64, 0, slopeSide*slopeSide)

	for row := range slopeSide {
		for col := range slopeSide {
			values = append(values, float64(2*col+2*row))
		}
	}

	model, err := LoadFromBytes(float32GeoTIFF(t, slopeSide, slopeSide, values, corner.X, corner.Y, cellM/metresPerUnit, ""))
	if err != nil {
		t.Fatal(err)
	}

	return model
}

func geographic(epsg int) bool { return epsg == 4258 || epsg == 4326 }

// A terrain whose coordinates are the run's under another code is queried
// directly. Which pairs those are is geo.SameCoordinates's to say.
func TestInComputeCRSDoesNotWrapAModelWithTheSameCoordinates(t *testing.T) {
	t.Parallel()

	same, _ := supportedPairs(t)

	for _, pair := range same {
		inner := hamburgPatch()
		native, compute := pair.ids()

		got, err := InComputeCRS(inner, native, compute)
		if err != nil {
			t.Errorf("%s: %v", pair, err)
		} else if got != Model(inner) {
			t.Errorf("%s: the terrain was wrapped in %T although its coordinates are the run's", pair, got)
		}
	}
}

// Every other pair keeps its transform: skipping one would query the grid at
// another place, and every lookup would miss or answer for the wrong point.
func TestInComputeCRSWrapsAModelWithOtherCoordinates(t *testing.T) {
	t.Parallel()

	_, different := supportedPairs(t)

	for _, pair := range different {
		native, compute := pair.ids()

		got, err := InComputeCRS(hamburgPatch(), native, compute)
		if err != nil {
			t.Errorf("%s: %v", pair, err)
		} else if _, wrapped := got.(inComputeCRS); !wrapped {
			t.Errorf("%s: got a %T, want the terrain wrapped in a transform", pair, got)
		}
	}
}

// EPSG:3044 has the coordinates of 25832, but no transform is built for it. What
// is refused does not depend on whether the transform would have been needed.
func TestInComputeCRSRefusesAnUnsupportedCodeWithTheSameCoordinates(t *testing.T) {
	t.Parallel()

	if !geo.SameCoordinates(3044, 25832) || geo.IsSupportedEPSG(3044) {
		t.Fatal("EPSG:3044 is no unsupported code with the coordinates of 25832 any more; this test needs another")
	}

	for _, tc := range []struct{ native, compute, want string }{
		{
			"EPSG:3044", "EPSG:25832",
			"terrain: build transform EPSG:25832 -> EPSG:3044: target CRS: unsupported EPSG code 3044",
		},
		{
			"EPSG:25832", "EPSG:3044",
			"terrain: build transform EPSG:3044 -> EPSG:25832: source CRS: unsupported EPSG code 3044",
		},
	} {
		got, err := InComputeCRS(hamburgPatch(), tc.native, tc.compute)
		if err == nil {
			t.Errorf("a terrain in %s under a run in %s was accepted as a %T", tc.native, tc.compute, got)
		} else if err.Error() != tc.want {
			t.Errorf("a terrain in %s under a run in %s is refused with\n%v, want\n%s", tc.native, tc.compute, err, tc.want)
		}
	}
}

// What the direct query gives up: over a slope, an elevation differs from the one
// asked through the transform by no more than the transform moves the point,
// times the slope.
func TestDirectElevationsStayWithinTheShiftTimesTheSlope(t *testing.T) {
	t.Parallel()

	gradient := math.Hypot(2.0/3, 2.0/3)
	same, _ := supportedPairs(t)

	for _, pair := range same {
		shift := maxMetricShiftM
		if geographic(pair.native) {
			shift = maxGeographicShiftM
		}

		largest := 0.0

		for _, latDeg := range []float64{47.5, 52.4, 55} {
			grid := slopedRaster(t, pair.native, latDeg)
			native, compute := pair.ids()

			direct, err := InComputeCRS(grid, native, compute)
			if err != nil {
				t.Fatal(err)
			}

			transformed := inComputeCRS{inner: grid, toNative: pipelineBetween(t, pair.compute, pair.native)}
			largest = max(largest, largestDifferenceInside(t, direct, transformed))
		}

		if largest > shift*gradient {
			t.Errorf("%s: elevations differ by up to %g m, want at most %g m", pair, largest, shift*gradient)
		}

		// Equal elevations everywhere would mean that the transform was compared
		// with itself.
		if largest == 0 {
			t.Errorf("%s: no elevation differs at all, so the terrain was not queried directly", pair)
		}
	}
}

// largestDifferenceInside compares two models of one raster at points well inside
// it, on and between the cells' centres.
func largestDifferenceInside(t *testing.T, a, b Model) float64 {
	t.Helper()

	bounds := a.Bounds()
	largest := 0.0

	for i := 1; i < 50; i++ {
		for j := 1; j < 50; j++ {
			x := bounds[0] + (bounds[2]-bounds[0])*(0.05+0.9*float64(i)/50)
			y := bounds[1] + (bounds[3]-bounds[1])*(0.05+0.9*float64(j)/50)

			first, okFirst := a.ElevationAt(x, y)
			second, okSecond := b.ElevationAt(x, y)

			if !okFirst || !okSecond {
				t.Fatalf("(%v, %v) inside the raster has no height: %t and %t", x, y, okFirst, okSecond)
			}

			largest = max(largest, math.Abs(first-second))
		}
	}

	return largest
}

// A point on the raster's edge is on the raster, also for a run that names the
// same coordinates by the other code. A transform puts it up to 0.1 mm outside,
// where there is no height.
func TestATerrainWithTheSameCoordinatesCoversItsEdges(t *testing.T) {
	t.Parallel()

	same, _ := supportedPairs(t)

	for _, pair := range same {
		grid := slopedRaster(t, pair.native, 52.4)
		native, compute := pair.ids()

		model, err := InComputeCRS(grid, native, compute)
		if err != nil {
			t.Fatal(err)
		}

		bounds := grid.Bounds()
		midX, midY := (bounds[0]+bounds[2])/2, (bounds[1]+bounds[3])/2

		for _, edge := range []struct {
			name string
			x, y float64
		}{
			{"western", bounds[0], midY},
			{"eastern", bounds[2], midY},
			{"southern", midX, bounds[1]},
			{"northern", midX, bounds[3]},
		} {
			want, ok := grid.ElevationAt(edge.x, edge.y)
			if !ok {
				t.Fatalf("%s: the raster does not cover its own %s edge", pair, edge.name)
			}

			got, ok := model.ElevationAt(edge.x, edge.y)
			if !ok || math.Float64bits(got) != math.Float64bits(want) {
				t.Errorf("%s: a point on the %s edge reads %v (%t), want the raster's %v", pair, edge.name, got, ok, want)
			}
		}
	}
}

// A cell beside a gap has its height along the line through its centre, where the
// gap has no weight. A transform moves the point off that line and into the gap.
func TestATerrainWithTheSameCoordinatesKeepsTheCellsBesideAGap(t *testing.T) {
	t.Parallel()

	same, _ := supportedPairs(t)

	for _, pair := range same {
		// Numbers a float64 holds exactly, so that the middle row's centres are on
		// the line to the last bit.
		west, north, cell := 500000.0, 5800000.0, 8.0
		if geographic(pair.native) {
			west, north, cell = 9, 52.5, 0.5
		}

		gap := math.NaN()

		grid, err := LoadFromBytes(float32GeoTIFF(t, 3, 3, []float64{
			gap, gap, gap,
			31, 32, 33,
			gap, gap, gap,
		}, west, north, cell, ""))
		if err != nil {
			t.Fatal(err)
		}

		native, compute := pair.ids()

		model, err := InComputeCRS(grid, native, compute)
		if err != nil {
			t.Fatal(err)
		}

		if got, ok := model.ElevationAt(west+cell, north-cell); !ok || got != 32 {
			t.Errorf("%s: the centre of a cell between two gaps reads %v (%t), want its 32", pair, got, ok)
		}
	}
}
