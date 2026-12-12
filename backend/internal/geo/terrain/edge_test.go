package terrain

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

// edgeRaster is an integer ramp with no shape to it but its extent: the
// corner (west, north), width x height cells of cell.
func edgeRaster(t *testing.T, rasterType uint16, west, north, cell float64, width, height int) *gridModel {
	t.Helper()

	pixels, _ := float32Pixels(binary.LittleEndian, width, height)

	spec := tiffSpec{
		width: width, height: height,
		bitsPerSample: 32,
		sampleFormat:  sampleFormatFloat,
		pixels:        pixels,
		pixelSizeX:    cell, pixelSizeY: cell,
		geoKeys:  rasterTypeKeys(rasterType),
		tiepoint: []float64{0, 0, 0, west, north, 0},
	}

	if rasterType == rasterPixelIsPoint {
		spec.tiepoint = []float64{0, 0, 0, west + cell/2, north - cell/2, 0}
	}

	grid, err := parseGeoTIFF(buildGeoTIFF(t, spec))
	if err != nil {
		t.Fatalf("parseGeoTIFF: %v", err)
	}

	return grid
}

type edgeSite struct {
	west, north float64
	cells       []float64
}

// edgeSites pairs corners with the cell sizes found there: metres for UTM and
// local coordinates, arc seconds and the like for degrees.
func edgeSites() []edgeSite {
	metres := []float64{0.1, 0.25, 0.3, 0.4, 0.5, 0.9, 1, 5, 10, 30}
	degrees := []float64{1.0 / 3600, 1.0 / 1200, 0.001, 0.0001}

	return []edgeSite{
		{west: 440000, north: 5800000, cells: metres},
		{west: 32440000.3, north: 5934021.7, cells: metres},
		{west: -0.1, north: 0.2, cells: metres},
		// The origin inside the raster, where a coordinate is far smaller than
		// the extent it is measured across.
		{west: -33.3, north: 20.1, cells: metres},
		{west: 9.99, north: 53.56, cells: degrees},
		{west: -0.01, north: 0.01, cells: degrees},
		{west: -179.9, north: -33.3, cells: degrees},
	}
}

// A point on the edge of the raster is on the raster, whichever edge, cell
// size and raster type, though neither the edge nor the centre of the first
// pixel is a number the cell size can be halved and added to without rounding.
func TestElevationAtCoversItsEdgesUpToRounding(t *testing.T) {
	t.Parallel()

	for _, site := range edgeSites() {
		for _, cell := range site.cells {
			for _, rasterType := range []uint16{rasterPixelIsArea, rasterPixelIsPoint} {
				for _, size := range [][2]int{{1, 1}, {7, 5}, {1000, 333}} {
					name := fmt.Sprintf("%v,%v/%v/type %d/%dx%d", site.west, site.north, cell, rasterType, size[0], size[1])

					t.Run(name, func(t *testing.T) {
						t.Parallel()

						width, height := size[0], size[1]
						grid := edgeRaster(t, rasterType, site.west, site.north, cell, width, height)

						east := site.west + float64(width)*cell
						south := site.north - float64(height)*cell

						assertEnvelopeCovered(t, grid, [4]float64{site.west, south, east, site.north})
						// What Bounds says is covered is covered.
						assertEnvelopeCovered(t, grid, grid.Bounds())
					})
				}
			}
		}
	}
}

// assertEnvelopeCovered asks for the corners and for points along each edge of
// [minX, minY, maxX, maxY], which must read the cell they are on, and for
// points a thousandth and a hundred-thousandth of a cell beyond, which must
// miss.
func assertEnvelopeCovered(t *testing.T, grid *gridModel, bounds [4]float64) {
	t.Helper()

	minX, minY, maxX, maxY := bounds[0], bounds[1], bounds[2], bounds[3]

	corners := []struct {
		name     string
		x, y     float64
		col, row int
	}{
		{name: "north-west", x: minX, y: maxY, col: 0, row: 0},
		{name: "north-east", x: maxX, y: maxY, col: grid.width - 1, row: 0},
		{name: "south-west", x: minX, y: minY, col: 0, row: grid.height - 1},
		{name: "south-east", x: maxX, y: minY, col: grid.width - 1, row: grid.height - 1},
	}

	for _, corner := range corners {
		got, ok := grid.ElevationAt(corner.x, corner.y)
		if !ok {
			t.Errorf("the %s corner (%v, %v) is outside", corner.name, corner.x, corner.y)
		} else if math.Abs(got-grid.at(corner.col, corner.row)) > 1e-6*float64(grid.width) {
			t.Errorf("the %s corner reads %v, want its cell's %v", corner.name, got, grid.at(corner.col, corner.row))
		}
	}

	for _, beyond := range []float64{1e-3, 1e-5} {
		dx, dy := beyond*grid.pixelSizeX, beyond*grid.pixelSizeY

		for _, f := range []float64{0, 0.1, 0.5, 0.77, 1} {
			x := minX + f*(maxX-minX)
			y := minY + f*(maxY-minY)

			for _, edge := range []struct {
				name       string
				x, y       float64
				outX, outY float64
			}{
				{name: "west", x: minX, y: y, outX: -dx},
				{name: "east", x: maxX, y: y, outX: dx},
				{name: "south", x: x, y: minY, outY: -dy},
				{name: "north", x: x, y: maxY, outY: dy},
			} {
				if _, ok := grid.ElevationAt(edge.x, edge.y); !ok {
					t.Errorf("(%v, %v) on the %s edge is outside", edge.x, edge.y, edge.name)
				}

				if _, ok := grid.ElevationAt(edge.x+edge.outX, edge.y+edge.outY); ok {
					t.Errorf("%v of a cell beyond the %s edge is inside", beyond, edge.name)
				}
			}
		}
	}
}

// The allowance for rounding never becomes a piece of a cell. Cells so small
// that their coordinates cannot tell them apart are nonsense a header can
// still declare, and there the raster ends where it says.
func TestEdgeToleranceStaysAFractionOfACell(t *testing.T) {
	t.Parallel()

	for _, cell := range []float64{1e-9, 1e-12, 0.3, 1000} {
		for _, west := range []float64{440000, math.MaxFloat64, math.Inf(1), math.Inf(-1), math.NaN()} {
			grid := edgeRaster(t, rasterPixelIsArea, west, 5800000, cell, 3, 3)

			// Written to fail on NaN too, against which nothing is outside.
			if !(grid.edgeTolX <= maxEdgeTolerance && grid.edgeTolY <= maxEdgeTolerance) {
				t.Errorf("%v m cells at %v: tolerances %v and %v of a cell, want at most %v",
					cell, west, grid.edgeTolX, grid.edgeTolY, maxEdgeTolerance)
			}
		}
	}

	// A raster at infinity covers nothing.
	if _, ok := edgeRaster(t, rasterPixelIsArea, math.Inf(1), 5800000, 1, 3, 3).ElevationAt(440000, 5799999); ok {
		t.Error("a raster whose tie point is infinite covers a point")
	}
}

// The tolerance decides only whether a point is covered. Where the strict
// bounds answered, the answer is the same to the bit.
func TestEdgeToleranceMovesNoElevation(t *testing.T) {
	t.Parallel()

	for _, site := range edgeSites() {
		for _, cell := range site.cells {
			grid := edgeRaster(t, rasterPixelIsArea, site.west, site.north, cell, 7, 5)

			strict := *grid
			strict.edgeTolX, strict.edgeTolY = 0, 0

			for i := range 80 {
				for j := range 60 {
					x := site.west + (float64(i)/10-0.5)*cell
					y := site.north - (float64(j)/10-0.5)*cell

					want, covered := strict.ElevationAt(x, y)
					if !covered {
						continue
					}

					got, ok := grid.ElevationAt(x, y)
					if !ok || math.Float64bits(got) != math.Float64bits(want) {
						t.Fatalf("(%v, %v) on %v cells reads %v (%t), the strict bounds read %v", x, y, cell, got, ok, want)
					}
				}
			}
		}
	}
}
