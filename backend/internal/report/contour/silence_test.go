package contour

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/results"
)

// silenceTestNoData is the raster nodata the standards modules write.
const silenceTestNoData = -9999.0

// rampWithHole builds a 5x4 single-band south-up raster rising east and north,
// with one interior cell set to hole. Every other cell is a level between 50
// and 70 dB, so a contour at 55, 60 or 65 dB runs past the hole.
func rampWithHole(t *testing.T, hole float64) *results.Raster {
	t.Helper()

	const (
		width  = 5
		height = 4
		holeX  = 2
		holeY  = 1
	)

	bandNames := []string{"LrDay"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     width,
		Height:    height,
		Bands:     1,
		NoData:    silenceTestNoData,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
		CRS:       "EPSG:25832",
		Geo:       southUp(),
	})
	if err != nil {
		t.Fatalf("new raster: %v", err)
	}

	for y := range height {
		for x := range width {
			value := 50 + float64(x)*3.5 + float64(y)*2.25
			if x == holeX && y == holeY {
				value = hole
			}

			if err := raster.Set(x, y, 0, value); err != nil {
				t.Fatalf("set cell: %v", err)
			}
		}
	}

	return raster
}

func contoursOf(t *testing.T, raster *results.Raster) Result {
	t.Helper()

	result, err := FromRaster(raster, Options{Interval: 5}, "EPSG:25832")
	if err != nil {
		t.Fatalf("FromRaster: %v", err)
	}

	return result
}

// A silent receiver is not a level, so the tracer must not interpolate a
// contour towards it: beside it, a line has to land exactly where it lands
// beside a building-masked (nodata) cell. Before the fix -999 dB was read as a
// level, which bent every line next to it and, through the auto-detected range,
// added a level every 5 dB from -1000 dB upwards.
func TestFromRasterTreatsASilentCellAsNoData(t *testing.T) {
	t.Parallel()

	masked := contoursOf(t, rampWithHole(t, silenceTestNoData))

	// Not vacuous: the hole has to change the answer, or a tracer that read
	// silence as a level could pass by accident.
	unmasked := contoursOf(t, rampWithHole(t, 58))
	if reflect.DeepEqual(masked, unmasked) {
		t.Fatal("the nodata hole does not change the contours; the fixture cannot tell silence from a level")
	}

	cases := map[string]float64{
		"the silence sentinel":                     acoustics.SilenceDB,
		"the threshold itself, which is inclusive": acoustics.SilenceThresholdDB,
		"a sentinel attenuated along a path":       acoustics.SilenceDB - 12.5,
		"a sentinel lifted by a correction":        acoustics.SilenceDB + 60,
		"a value below the raster's nodata":        -20000,
	}

	for name, silent := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := contoursOf(t, rampWithHole(t, silent))
			if !reflect.DeepEqual(got, masked) {
				t.Fatalf("a %g dB cell traced differently from a nodata cell:\n got  %+v\n want %+v", silent, got, masked)
			}

			for _, line := range got.Lines {
				if line.Level <= acoustics.SilenceThresholdDB {
					t.Fatalf("contour at %g dB: silence entered the level range", line.Level)
				}
			}
		})
	}
}

// rampWithNonFiniteHole is rampWithHole with a non-finite value in the hole.
// Raster.Set refuses one, so it goes in the way a payload from disk or from the
// browser does: through results.DecodeRaster, which reads it as nodata.
func rampWithNonFiniteHole(t *testing.T, hole float64) *results.Raster {
	t.Helper()

	// Every other cell is a multiple of 0.25 dB, so the marker finds the hole.
	const marker = 58.125

	base := rampWithHole(t, marker)
	values := base.Values()
	payload := make([]byte, len(values)*8)
	found := 0

	for i, value := range values {
		if value == marker {
			value = hole
			found++
		}

		binary.LittleEndian.PutUint64(payload[i*8:], math.Float64bits(value))
	}

	if found != 1 {
		t.Fatalf("expected exactly one hole cell, found %d", found)
	}

	raster, err := results.DecodeRaster(base.Metadata(), payload)
	if err != nil {
		t.Fatalf("decode raster: %v", err)
	}

	return raster
}

// The frontend reads any non-finite value as no level (frontend/src/results/
// level.ts), and a payload from the browser or the disk can hold a NaN or ±Inf
// cell. results.DecodeRaster reads it as nodata, and the tracer has no guard of
// its own, so this pins the two together: no line is interpolated towards such a
// cell, and the finite cells around it keep their contours bit for bit. A NaN
// that reached the tracer would get past the nodata test in marching squares,
// and a +Inf would become the top of the level range, so the level loop would
// never end.
func TestFromRasterTreatsANonFiniteCellAsNoData(t *testing.T) {
	t.Parallel()

	masked := contoursOf(t, rampWithHole(t, silenceTestNoData))

	cases := map[string]float64{
		"NaN":  math.NaN(),
		"+Inf": math.Inf(1),
		"-Inf": math.Inf(-1),
	}

	for name, hole := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := contoursOf(t, rampWithNonFiniteHole(t, hole))
			if !reflect.DeepEqual(got, masked) {
				t.Fatalf("a %s cell traced differently from a nodata cell:\n got  %+v\n want %+v", name, got, masked)
			}
		})
	}
}

// GenerateContours, the export path, reads a non-finite cell the same way.
func TestGenerateContoursTreatsANonFiniteCellAsNoData(t *testing.T) {
	t.Parallel()

	gt := GeoTransform{OriginX: 100, OriginY: 400, PixelSizeX: 10, PixelSizeY: -10}

	masked, err := GenerateContours(rampWithHole(t, silenceTestNoData), gt, Options{Interval: 5})
	if err != nil {
		t.Fatalf("nodata: %v", err)
	}

	got, err := GenerateContours(rampWithNonFiniteHole(t, math.NaN()), gt, Options{Interval: 5})
	if err != nil {
		t.Fatalf("NaN: %v", err)
	}

	if !reflect.DeepEqual(got, masked) {
		t.Fatalf("a NaN cell traced differently from a nodata cell:\n got  %+v\n want %+v", got, masked)
	}
}

// The threshold is a boundary, not a band: a value just above it is a level
// (an implausible one, but the tracer is not the place to judge that), and it
// is traced as one.
func TestFromRasterTracesAValueAboveTheSilenceThresholdAsALevel(t *testing.T) {
	t.Parallel()

	masked := contoursOf(t, rampWithHole(t, silenceTestNoData))
	quiet := contoursOf(t, rampWithHole(t, acoustics.SilenceThresholdDB+0.5))

	if reflect.DeepEqual(quiet, masked) {
		t.Fatal("a value above the silence threshold was traced as nodata")
	}
}

// GenerateContours is what `aconiq export --format contour-*` calls, without
// FromRaster's georeference and reprojection around it; it must read silence
// the same way.
func TestGenerateContoursTreatsASilentCellAsNoData(t *testing.T) {
	t.Parallel()

	gt := GeoTransform{OriginX: 100, OriginY: 400, PixelSizeX: 10, PixelSizeY: -10}

	masked, err := GenerateContours(rampWithHole(t, silenceTestNoData), gt, Options{Interval: 5})
	if err != nil {
		t.Fatalf("nodata: %v", err)
	}

	silent, err := GenerateContours(rampWithHole(t, acoustics.SilenceDB), gt, Options{Interval: 5})
	if err != nil {
		t.Fatalf("silence: %v", err)
	}

	if !reflect.DeepEqual(silent, masked) {
		t.Fatalf("a silent cell traced differently from a nodata cell:\n got  %+v\n want %+v", silent, masked)
	}
}

// A band that is silent everywhere has no level to contour, exactly as a band
// that is nodata everywhere has none.
func TestGenerateContoursAllSilent(t *testing.T) {
	t.Parallel()

	bandNames := []string{"LrNight"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: 3, Height: 3, Bands: 1, NoData: silenceTestNoData,
		Units: results.UniformUnits(bandNames, results.UnitDecibel), BandNames: bandNames,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for y := range 3 {
		for x := range 3 {
			if err := raster.Set(x, y, 0, acoustics.SilenceDB); err != nil {
				t.Fatalf("set cell: %v", err)
			}
		}
	}

	contours, err := GenerateContours(raster, GeoTransform{PixelSizeX: 1, PixelSizeY: -1}, Options{Interval: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(contours) != 0 {
		t.Fatalf("expected no contours for an all-silent band, got %d", len(contours))
	}
}
