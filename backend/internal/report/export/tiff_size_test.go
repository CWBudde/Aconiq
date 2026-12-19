package export

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/results"
)

// tiffSizeCase is a raster shape the size functions must measure exactly.
type tiffSizeCase struct {
	name          string
	width, height int
	nodata        float64
	epsgCode      int
}

func tiffSizeCases() []tiffSizeCase {
	return []tiffSizeCase{
		{name: "one cell, short nodata, no CRS", width: 1, height: 1, nodata: -1},
		{name: "one cell, long nodata, projected", width: 1, height: 1, nodata: -9999, epsgCode: 25832},
		{name: "one full tile, geographic", width: 256, height: 256, nodata: -9999, epsgCode: 4326},
		{name: "two tiles in a row", width: 257, height: 1, nodata: -9999, epsgCode: 25832},
		{name: "two tiles in a column", width: 1, height: 257, nodata: 0, epsgCode: 25832},
		{name: "two tiles, no overview", width: 300, height: 200, nodata: -9999, epsgCode: 25832},
		{name: "one overview", width: 512, height: 3, nodata: -9999, epsgCode: 25832},
		{name: "six tiles over a two-tile overview", width: 600, height: 400, nodata: -9999, epsgCode: 25832},
		{name: "two overviews, odd sides", width: 1025, height: 513, nodata: -1.5, epsgCode: 3857},
	}
}

// TestClassicTIFFFileSizeIsTheWrittenLength pins the size functions to the
// files the encoders build. The refusal is only as good as the size it
// compares: a function that undercounts lets a file through whose offsets do
// not fit, and one that overcounts refuses a raster that would have.
func TestClassicTIFFFileSizeIsTheWrittenLength(t *testing.T) {
	t.Parallel()

	gt := GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 10, PixelSizeY: -10}

	for _, tc := range tiffSizeCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			data := make([]float64, tc.width*tc.height)

			geoTIFF := buildGeoTIFF(data, tc.width, tc.height, tc.nodata, gt, tc.epsgCode)
			if got := geoTIFFFileSize(tc.width, tc.height, tc.nodata, tc.epsgCode); got != uint64(len(geoTIFF)) {
				t.Errorf("geoTIFFFileSize = %d, the file is %d bytes", got, len(geoTIFF))
			}

			cog := buildCOG(data, tc.width, tc.height, tc.nodata, gt, tc.epsgCode)
			if got := cogFileSize(tc.width, tc.height, tc.nodata, tc.epsgCode); got != uint64(len(cog)) {
				t.Errorf("cogFileSize = %d, the file is %d bytes", got, len(cog))
			}
		})
	}
}

// rasterFormatsUnderTest are the two raster formats exportRasterBands writes.
var rasterFormatsUnderTest = []rasterFormat{geoTIFFFormat, cogFormat}

// largestFittingWidth is the widest raster of the given height whose file
// classic TIFF can still address. The size functions grow with the width, so a
// bisection finds it without building anything.
func largestFittingWidth(format rasterFormat, height int) int {
	low, high := 1, math.MaxUint32
	for low < high {
		mid := low + (high-low+1)/2
		if format.size(mid, height, -9999, 25832) <= maxClassicTIFFSize {
			low = mid
		} else {
			high = mid - 1
		}
	}

	return low
}

// TestClassicTIFFSizeLimitBoundary pins where the refusal starts: a raster
// whose file ends at or below the last byte a 32-bit offset reaches is
// written, one a column wider is refused - with the limit and its own size
// named, and the sentinel the CLI classifies as a user error.
func TestClassicTIFFSizeLimitBoundary(t *testing.T) {
	t.Parallel()

	for _, format := range rasterFormatsUnderTest {
		for _, height := range []int{1, 256, 1000} {
			t.Run(format.name+"/"+strconv.Itoa(height), func(t *testing.T) {
				t.Parallel()

				width := largestFittingWidth(format, height)

				if size := format.size(width, height, -9999, 25832); size > maxClassicTIFFSize {
					t.Fatalf("the widest fitting raster %dx%d measures %d bytes", width, height, size)
				}

				err := checkClassicTIFFSize(format, width, height, -9999, 25832)
				if err != nil {
					t.Fatalf("%dx%d, the widest raster that fits, is refused: %v", width, height, err)
				}

				err = checkClassicTIFFSize(format, width+1, height, -9999, 25832)
				if !errors.Is(err, ErrRasterTooLargeForTIFF) {
					t.Fatalf("%dx%d, one column wider, = %v, want ErrRasterTooLargeForTIFF", width+1, height, err)
				}

				dims := strconv.Itoa(width+1) + "x" + strconv.Itoa(height)
				for _, want := range []string{format.name, dims, "classic TIFF", "4 GiB", "32-bit", "BigTIFF"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("refusal %q does not mention %q", err, want)
					}
				}
			})
		}
	}
}

// TestClassicTIFFSizeRefusesAbsurdDimensions pins that dimensions whose
// products overflow an int are refused, not wrapped into a small size that
// passes, and not a panic.
func TestClassicTIFFSizeRefusesAbsurdDimensions(t *testing.T) {
	t.Parallel()

	for _, format := range rasterFormatsUnderTest {
		for _, dims := range [][2]int{
			{1 << 32, 1 << 32},
			{math.MaxUint32 + 1, 1},
			{1, math.MaxUint32 + 1},
			{math.MaxInt, math.MaxInt},
			{math.MaxInt, 1},
		} {
			err := checkClassicTIFFSize(format, dims[0], dims[1], -9999, 25832)
			if !errors.Is(err, ErrRasterTooLargeForTIFF) {
				t.Errorf("%s of %dx%d = %v, want ErrRasterTooLargeForTIFF", format.name, dims[0], dims[1], err)
			}
		}
	}
}

// TestExportRasterBandsChecksTheSizeFirst pins the order: the size check runs
// before the output directory is created, a band is gathered or a byte is
// written. A results.Raster allocates its cells, so a raster that is really
// too large cannot be built for this test; a format whose size function
// answers past the limit stands in for one, through the path ExportGeoTIFF and
// ExportCOG share.
func TestExportRasterBandsChecksTheSizeFirst(t *testing.T) {
	t.Parallel()

	bandNames := []string{"Lden", "Lnight"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: 3, Height: 2, Bands: 2, NoData: -9999,
		Units: results.UniformUnits(bandNames, results.UnitDecibel), BandNames: bandNames,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	tooLarge := rasterFormat{
		name: "test format",
		ext:  ".tif",
		size: func(int, int, float64, int) uint64 { return maxClassicTIFFSize + 1 },
		write: func(string, []float64, int, int, float64, GeoTransform, int) error {
			t.Error("a band was written past the size check")

			return nil
		},
	}

	outDir := filepath.Join(t.TempDir(), "formats")
	gt := GeoTransform{OriginX: 0, OriginY: 20, PixelSizeX: 10, PixelSizeY: -10}

	paths, err := exportRasterBands(filepath.Join(outDir, "raster"), raster, gt, "EPSG:25832", tooLarge)
	if !errors.Is(err, ErrRasterTooLargeForTIFF) {
		t.Fatalf("err = %v, want ErrRasterTooLargeForTIFF", err)
	}

	if paths != nil {
		t.Errorf("a refusal returned paths %v", paths)
	}

	if _, statErr := os.Stat(outDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the output directory was created before the refusal: %v", statErr)
	}
}
