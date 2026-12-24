package contour

import (
	"errors"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/results"
)

// flatRaster holds value in every cell, so its level range is a point.
func flatRaster(t *testing.T, value float64) *results.Raster {
	t.Helper()

	raster := rampWithHole(t, value)
	meta := raster.Metadata()

	for y := range meta.Height {
		for x := range meta.Width {
			err := raster.Set(x, y, 0, value)
			if err != nil {
				t.Fatalf("set cell: %v", err)
			}
		}
	}

	return raster
}

// Each of these ran without end, or until the memory was gone, before the cap.
func TestGenerateContoursRefusesARangeItCouldNotFinish(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		raster *results.Raster
		opts   Options
	}{
		{"a tiny interval", rampWithHole(t, 55), Options{Interval: 1e-300}},
		{"one damaged cell", rampWithHole(t, 1e300), Options{Interval: 5}},
		{"the largest finite cell", rampWithHole(t, 1.7e308), Options{Interval: 5}},
		// A range of zero counts as one level, but 1e300 + 5 is 1e300 again.
		{"every cell damaged alike", flatRaster(t, 1e300), Options{Interval: 5}},
		// The first and the last level advance by 1; the one between them does not.
		{"a stall inside the range", rampWithHole(t, 55), Options{Interval: 1, MinLevel: 1<<53 + 2, MaxLevel: 1<<53 + 6}},
		{"a requested range", rampWithHole(t, 55), Options{Interval: 5, MinLevel: -1e300}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lines, err := FromRaster(tc.raster, tc.opts, "EPSG:25832")
			if !errors.Is(err, ErrTooManyLevels) {
				t.Fatalf("got %d lines and error %v, want ErrTooManyLevels", len(lines.Lines), err)
			}

			if !strings.Contains(err.Error(), `"LrDay"`) {
				t.Errorf("refusal %q does not name the band", err)
			}
		})
	}
}

// The cap itself: a thousand levels are traced, one more is refused.
func TestGenerateContoursTracesUpToTheCap(t *testing.T) {
	t.Parallel()

	raster := rampWithHole(t, 55)

	_, err := FromRaster(raster, Options{Interval: 1, MinLevel: 1, MaxLevel: MaxLevels}, "EPSG:25832")
	if err != nil {
		t.Errorf("%d levels were refused: %v", MaxLevels, err)
	}

	_, err = FromRaster(raster, Options{Interval: 1, MinLevel: 1, MaxLevel: MaxLevels + 1}, "EPSG:25832")
	if !errors.Is(err, ErrTooManyLevels) {
		t.Errorf("%d levels: error %v, want ErrTooManyLevels", MaxLevels+1, err)
	}
}
