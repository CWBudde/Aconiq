package terrain

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

// elevationAtBeforeZeroWeights is ElevationAt as it stood before a neighbour of
// weight zero stopped being read: any of the four nodata, whatever its weight,
// and the answer is a miss. It is kept as the reference the bits are held to.
func elevationAtBeforeZeroWeights(g *gridModel, x, y float64) (float64, bool) {
	px := (x - g.originX) / g.pixelSizeX
	py := (g.originY - y) / g.pixelSizeY

	if px < -0.5-g.edgeTolX || px > float64(g.width)-0.5+g.edgeTolX ||
		py < -0.5-g.edgeTolY || py > float64(g.height)-0.5+g.edgeTolY {
		return 0, false
	}

	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	x1 := x0 + 1
	y1 := y0 + 1

	x0 = clampInt(x0, g.width-1)
	x1 = clampInt(x1, g.width-1)
	y0 = clampInt(y0, g.height-1)
	y1 = clampInt(y1, g.height-1)

	fx := px - math.Floor(px)
	fy := py - math.Floor(py)

	v00 := g.at(x0, y0)
	v10 := g.at(x1, y0)
	v01 := g.at(x0, y1)
	v11 := g.at(x1, y1)

	// The nodata test of that time: a NaN was a gap only in a file that
	// declared a nodata value.
	isNoData := func(v float64) bool { return v == g.noData || math.IsNaN(v) }

	if g.hasNoData && (isNoData(v00) || isNoData(v10) || isNoData(v01) || isNoData(v11)) {
		return 0, false
	}

	v := v00*(1-fx)*(1-fy) + v10*fx*(1-fy) + v01*(1-fx)*fy + v11*fx*fy

	return v, true
}

// A cell's centre, and the lines from it to its eastern and southern
// neighbours' centres, give those neighbours a weight of zero, so a gap there
// takes nothing from them. Before, the last cells west and north of a gap were
// lost: their centres read the gap at weight zero and answered no height.
func TestElevationAtReadsNoNeighbourOfZeroWeight(t *testing.T) {
	t.Parallel()

	// 5x5, nodata at pixel (2,2). The file is PixelIsPoint: its tie point is
	// the centre of pixel (0,0), at (0, 40), and pixel (c,r) is centred at
	// (10c, 40-10r).
	values := []float64{
		10, 11, 12, 13, 14,
		15, 16, 17, 18, 19,
		20, 21, -9999, 23, 24,
		25, 26, 27, 28, 29,
		30, 31, 32, 33, 34,
	}

	model, err := LoadFromBytes(float32GeoTIFF(t, 5, 5, values, 0, 40, 10, "-9999"))
	if err != nil {
		t.Fatalf("LoadFromBytes: %v", err)
	}

	answered := []struct {
		name string
		x, y float64
		want float64
	}{
		{name: "centre of the cell west of the gap", x: 10, y: 20, want: 21},
		{name: "centre of the cell north of the gap", x: 20, y: 30, want: 17},
		{name: "centre of the cell north-west of the gap", x: 10, y: 30, want: 16},
		{name: "between the centres north-west and west of the gap", x: 10, y: 25, want: (16 + 21) / 2.0},
		{name: "between the centres north and north-east of the gap", x: 25, y: 30, want: (17 + 18) / 2.0},
		{name: "near the cell west of the gap, on its column", x: 10, y: 21, want: 16*0.1 + 21*0.9},
		// East and south of the gap, the gap is the north-western neighbour,
		// which a centre does not read: these answered before as well.
		{name: "centre of the cell east of the gap", x: 30, y: 20, want: 23},
		{name: "centre of the cell south of the gap", x: 20, y: 10, want: 27},
	}

	for _, testCase := range answered {
		got, ok := model.ElevationAt(testCase.x, testCase.y)
		if !ok {
			t.Errorf("%s (%v, %v): no height, although the gap's weight there is zero", testCase.name, testCase.x, testCase.y)

			continue
		}

		if math.Abs(got-testCase.want) > 1e-12 {
			t.Errorf("%s (%v, %v) = %v, want %v", testCase.name, testCase.x, testCase.y, got, testCase.want)
		}
	}

	// Wherever the gap carries any weight, there is still no height.
	missed := []struct {
		name string
		x, y float64
	}{
		{name: "the gap's centre", x: 20, y: 20},
		{name: "between the gap and the cell west of it", x: 15, y: 20},
		{name: "between the gap and the cell north of it", x: 20, y: 25},
		{name: "inside the cell north-west of the gap", x: 12, y: 22},
		{name: "a hair east of the centre west of the gap", x: math.Nextafter(10, 20), y: 20},
		{name: "a hair south of the centre north of the gap", x: 20, y: math.Nextafter(30, 20)},
	}

	for _, testCase := range missed {
		if got, ok := model.ElevationAt(testCase.x, testCase.y); ok {
			t.Errorf("%s (%v, %v) = %v, although the gap has a weight there", testCase.name, testCase.x, testCase.y, got)
		}
	}
}

// A NaN cell is a gap too, whether or not the file declares a nodata value. At
// weight zero it must not turn the answer into NaN.
func TestElevationAtReadsNoNaNNeighbourOfZeroWeight(t *testing.T) {
	t.Parallel()

	for _, noData := range []string{"", "-9999"} {
		t.Run(fmt.Sprintf("nodata %q", noData), func(t *testing.T) {
			t.Parallel()

			// 2x2, NaN at pixel (1,1). PixelIsPoint: the tie point is the
			// centre of pixel (0,0), at (0, 10).
			values := []float64{10, 11, 12, math.NaN()}

			model, err := LoadFromBytes(float32GeoTIFF(t, 2, 2, values, 0, 10, 10, noData))
			if err != nil {
				t.Fatalf("LoadFromBytes: %v", err)
			}

			got, ok := model.ElevationAt(0, 10)
			if !ok || got != 10 {
				t.Fatalf("centre of pixel (0,0) = (%v, %t), want (10, true)", got, ok)
			}
		})
	}
}

// Wherever the grid has no gap, the answer keeps its bits: on terrains without
// gaps everywhere, and on terrains with gaps wherever the old rule answered.
func TestElevationAtKeepsItsBitsWhereNothingWasMissing(t *testing.T) {
	t.Parallel()

	grids := []struct {
		name                   string
		width, height          int
		originX, originY       float64
		pixelSizeX, pixelSizeY float64
		noData                 float64
		hasNoData              bool
		gaps                   float64 // share of nodata cells
	}{
		{name: "metres, no tag", width: 7, height: 5, originX: 0, originY: 40, pixelSizeX: 10, pixelSizeY: 10},
		{name: "UTM, tag unused", width: 31, height: 17, originX: 440000.5, originY: 5800000.5, pixelSizeX: 1, pixelSizeY: 1, noData: -9999, hasNoData: true},
		{name: "UTM, anisotropic", width: 12, height: 23, originX: 32440000.3, originY: 5934021.7, pixelSizeX: 0.25, pixelSizeY: 0.4, noData: -9999, hasNoData: true},
		{name: "degrees", width: 9, height: 9, originX: 9.99, originY: 53.56, pixelSizeX: 1.0 / 3600, pixelSizeY: 1.0 / 3600, noData: -32768, hasNoData: true},
		{name: "one column", width: 1, height: 6, originX: 100, originY: 200, pixelSizeX: 5, pixelSizeY: 5, noData: -9999, hasNoData: true},
		{name: "one cell", width: 1, height: 1, originX: 100, originY: 200, pixelSizeX: 5, pixelSizeY: 5},
		{name: "with gaps", width: 15, height: 11, originX: 1000, originY: 2000, pixelSizeX: 2, pixelSizeY: 2, noData: -9999, hasNoData: true, gaps: 0.2},
		{name: "with NaN gaps", width: 15, height: 11, originX: 1000, originY: 2000, pixelSizeX: 2, pixelSizeY: 2, noData: math.NaN(), hasNoData: true, gaps: 0.2},
		{name: "UTM, no tag", width: 19, height: 13, originX: 32440000.3, originY: 5934021.7, pixelSizeX: 0.5, pixelSizeY: 0.5},
		// Without a tag the old rule read a NaN as a height and answered NaN
		// wherever one was among the four; everywhere else it answered a
		// height, and that keeps its bits.
		{name: "with NaN gaps, no tag", width: 15, height: 11, originX: 1000, originY: 2000, pixelSizeX: 2, pixelSizeY: 2, noData: math.NaN(), gaps: 0.2},
	}

	for index, spec := range grids {
		t.Run(spec.name, func(t *testing.T) {
			t.Parallel()

			rng := rand.New(rand.NewPCG(19, uint64(index)))

			grid := bitsTestGrid(rng, spec.width, spec.height, spec.noData, spec.hasNoData, spec.gaps)
			grid.originX, grid.originY = spec.originX, spec.originY
			grid.pixelSizeX, grid.pixelSizeY = spec.pixelSizeX, spec.pixelSizeY
			grid = withEdgeTolerance(*grid)

			for _, point := range bitsTestPoints(rng, grid) {
				want, wantOK := elevationAtBeforeZeroWeights(grid, point[0], point[1])
				if spec.gaps > 0 && (!wantOK || math.IsNaN(want)) {
					continue
				}

				got, ok := grid.ElevationAt(point[0], point[1])
				if ok != wantOK || math.Float64bits(got) != math.Float64bits(want) {
					t.Fatalf("(%v, %v) = (%v, %t), was (%v, %t)", point[0], point[1], got, ok, want, wantOK)
				}
			}
		})
	}
}

// bitsTestGrid fills a grid with float32 elevations from a deep pit to a high
// peak, zeros of both signs among them, and a share of gaps.
func bitsTestGrid(rng *rand.Rand, width, height int, noData float64, hasNoData bool, gaps float64) *gridModel {
	data := make([]float64, width*height)

	for i := range data {
		switch draw := rng.Float64(); {
		case draw < gaps:
			data[i] = noData
		case draw < gaps+0.03:
			data[i] = math.Copysign(0, -1)
		case draw < gaps+0.06:
			data[i] = 0
		default:
			data[i] = float64(float32(rng.Float64()*9000 - 500))
		}
	}

	return &gridModel{data: data, width: width, height: height, noData: noData, hasNoData: hasNoData}
}

// bitsTestPoints are the centres of every cell, the points a quarter and a
// third of the way between them, the edges and the skirt, and random points.
func bitsTestPoints(rng *rand.Rand, grid *gridModel) [][2]float64 {
	var points [][2]float64

	for _, step := range []float64{1, 0.25, 1.0 / 3} {
		for py := -0.5; py <= float64(grid.height)-0.5; py += step {
			for px := -0.5; px <= float64(grid.width)-0.5; px += step {
				points = append(points, [2]float64{
					grid.originX + px*grid.pixelSizeX,
					grid.originY - py*grid.pixelSizeY,
				})
			}
		}
	}

	for row := range grid.height {
		for col := range grid.width {
			points = append(points, [2]float64{
				grid.originX + float64(col)*grid.pixelSizeX,
				grid.originY - float64(row)*grid.pixelSizeY,
			})
		}
	}

	bounds := grid.Bounds()
	for range 5000 {
		points = append(points, [2]float64{
			bounds[0] + rng.Float64()*(bounds[2]-bounds[0]),
			bounds[1] + rng.Float64()*(bounds[3]-bounds[1]),
		})
	}

	return points
}
