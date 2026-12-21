package terrain

import (
	"fmt"
	"math"
	"testing"
)

// An infinite cell is no height (owner, 2026-12-21): like a NaN it is a gap,
// whatever the file's tags say. Where it weighs in, ElevationAt misses rather
// than answering ±Inf, or NaN from a +Inf and a −Inf neighbour; at weight zero
// it takes nothing; and EachCell skips it.
func TestInfiniteCellsAreGaps(t *testing.T) {
	t.Parallel()

	for _, noData := range []string{"", "-9999"} {
		t.Run(fmt.Sprintf("nodata %q", noData), func(t *testing.T) {
			t.Parallel()

			// 2x2, +Inf at pixel (1,0), −Inf at pixel (0,1). PixelIsPoint: the
			// tie point is the centre of pixel (0,0), at (0, 10).
			values := []float64{10, math.Inf(1), math.Inf(-1), 13}

			model, err := LoadFromBytes(float32GeoTIFF(t, 2, 2, values, 0, 10, 10, noData))
			if err != nil {
				t.Fatalf("LoadFromBytes: %v", err)
			}

			if got, ok := model.ElevationAt(0, 10); !ok || got != 10 {
				t.Errorf("centre of pixel (0,0) = (%v, %t), want (10, true)", got, ok)
			}

			if got, ok := model.ElevationAt(10, 0); !ok || got != 13 {
				t.Errorf("centre of pixel (1,1) = (%v, %t), want (13, true)", got, ok)
			}

			for _, p := range [][2]float64{{5, 5}, {10, 10}, {0, 0}, {5, 10}} {
				if got, ok := model.ElevationAt(p[0], p[1]); ok {
					t.Errorf("(%v, %v) = (%v, true), want a miss where an infinite cell weighs in", p[0], p[1], got)
				}
			}

			var cells []float64

			err = EachCell(model, func(_, _, z float64) error {
				cells = append(cells, z)

				return nil
			})
			if err != nil {
				t.Fatalf("EachCell: %v", err)
			}

			if len(cells) != 2 || cells[0] != 10 || cells[1] != 13 {
				t.Errorf("EachCell yielded %v, want [10 13]", cells)
			}
		})
	}
}
