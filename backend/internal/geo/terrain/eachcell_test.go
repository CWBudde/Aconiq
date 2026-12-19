package terrain

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

// EachCell answers what the raster stores, at the centres the tie point and
// pixel scale place, north-west first — and skips nodata without dropping the
// valid cells beside it, which ElevationAt could at a centre computed a hair
// off, where the gap weighs in.
func TestEachCellYieldsStoredValuesAtCellCentres(t *testing.T) {
	t.Parallel()

	values := []float64{
		1, 2, 3,
		4, -9999, 6,
	}

	model, err := LoadFromBytes(float32GeoTIFF(t, 3, 2, values, 100, 220, 10, "-9999"))
	if err != nil {
		t.Fatal(err)
	}

	type cell struct{ x, y, z float64 }

	var got []cell

	err = EachCell(model, func(x, y, z float64) error {
		got = append(got, cell{x, y, z})

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []cell{{100, 220, 1}, {110, 220, 2}, {120, 220, 3}, {100, 210, 4}, {120, 210, 6}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestEachCellRefusesAModelWithNoCells(t *testing.T) {
	t.Parallel()

	wrapped, err := InComputeCRS(hamburgPatch(), "EPSG:4326", "EPSG:25832")
	if err != nil {
		t.Fatal(err)
	}

	for _, model := range []Model{wrapped, hamburgPatch()} {
		if EachCell(model, func(_, _, _ float64) error { return nil }) == nil {
			t.Errorf("%T was enumerated as if it were a grid", model)
		}
	}
}

func TestEachCellStopsAtTheFirstError(t *testing.T) {
	t.Parallel()

	model, err := LoadFromBytes(float32GeoTIFF(t, 2, 2, []float64{1, 2, 3, 4}, 0, 10, 10, ""))
	if err != nil {
		t.Fatal(err)
	}

	stop := errors.New("stop")
	calls := 0

	err = EachCell(model, func(_, _, _ float64) error {
		calls++

		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("err %v after %d calls", err, calls)
	}
}

// EachCell and ElevationAt agree on which cells are heights: at a cell's centre
// its neighbours carry no weight, so ElevationAt answers exactly the cells
// EachCell yields, with their stored values. A NaN is no height whatever the
// tags say; the declared nodata value is none only where it is declared.
func TestEachCellAndElevationAtAgreeOnWhatIsAHeight(t *testing.T) {
	t.Parallel()

	for _, noData := range []string{"", "-9999", "nan"} {
		t.Run(fmt.Sprintf("nodata %q", noData), func(t *testing.T) {
			t.Parallel()

			// PixelIsPoint: the tie point is the centre of pixel (0,0), at
			// (0, 20), and pixel (c,r) is centred at (10c, 20-10r).
			values := []float64{
				1, math.NaN(), 3, 4,
				5, 6, -9999, 8,
				math.NaN(), 10, 11, 12,
			}

			model, err := LoadFromBytes(float32GeoTIFF(t, 4, 3, values, 0, 20, 10, noData))
			if err != nil {
				t.Fatal(err)
			}

			yielded := map[[2]float64]float64{}

			err = EachCell(model, func(x, y, z float64) error {
				yielded[[2]float64{x, y}] = z

				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			for index, value := range values {
				x, y := float64(index%4)*10, 20-float64(index/4)*10
				isHeight := !math.IsNaN(value) && (noData != "-9999" || value != -9999)

				z, yieldedHere := yielded[[2]float64{x, y}]
				if yieldedHere != isHeight || yieldedHere && z != value {
					t.Errorf("EachCell at (%v, %v): (%v, %t), stored %v", x, y, z, yieldedHere, value)
				}

				elevation, ok := model.ElevationAt(x, y)
				if ok != isHeight || ok && elevation != value {
					t.Errorf("ElevationAt(%v, %v) = (%v, %t), stored %v", x, y, elevation, ok, value)
				}
			}
		})
	}
}
