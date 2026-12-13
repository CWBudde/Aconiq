package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/results"
)

func TestExportGeoTIFF(t *testing.T) {
	t.Parallel()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     4,
		Height:    3,
		Bands:     1,
		NoData:    -9999,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
		CRS:       "EPSG:25832",
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	// Fill with test values.
	for y := range 3 {
		for x := range 4 {
			err := raster.Set(x, y, 0, 45.0+float64(x)+float64(y)*10)
			if err != nil {
				t.Fatalf("set raster: %v", err)
			}
		}
	}

	outDir := t.TempDir()
	basePath := filepath.Join(outDir, "test-raster")

	gt := GeoTransform{
		OriginX:    500000,
		OriginY:    5700030,
		PixelSizeX: 10.0,
		PixelSizeY: -10.0,
	}

	paths, err := ExportGeoTIFF(basePath, raster, gt, "EPSG:25832")
	if err != nil {
		t.Fatalf("export geotiff: %v", err)
	}

	if len(paths) != 1 {
		t.Fatalf("expected 1 output file, got %d", len(paths))
	}

	expectedPath := filepath.Join(outDir, "test-raster_Lden.tif")
	if paths[0] != expectedPath {
		t.Fatalf("path = %q, want %q", paths[0], expectedPath)
	}

	// Verify the file is a valid TIFF.
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read geotiff: %v", err)
	}

	// TIFF header: "II" (little-endian), magic 42.
	if len(data) < 8 {
		t.Fatalf("file too small: %d bytes", len(data))
	}

	if data[0] != 'I' || data[1] != 'I' {
		t.Fatalf("not little-endian TIFF")
	}

	magic := binary.LittleEndian.Uint16(data[2:])
	if magic != 42 {
		t.Fatalf("TIFF magic = %d, want 42", magic)
	}

	ifdOffset := binary.LittleEndian.Uint32(data[4:])
	if ifdOffset != 8 {
		t.Fatalf("IFD offset = %d, want 8", ifdOffset)
	}

	// Read IFD entry count.
	entryCount := binary.LittleEndian.Uint16(data[8:])
	if entryCount < 10 {
		t.Fatalf("expected >= 10 IFD entries, got %d", entryCount)
	}

	// Verify ImageWidth and ImageLength tags.
	assertIFDTag(t, data, 10, entryCount, tiffTagImageWidth, 4)
	assertIFDTag(t, data, 10, entryCount, tiffTagImageLength, 3)
}

func TestExportGeoTIFFMultiBand(t *testing.T) {
	t.Parallel()

	bandNames := []string{"Lden", "Lnight"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     2,
		Height:    2,
		Bands:     2,
		NoData:    -9999,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for band := range 2 {
		for y := range 2 {
			for x := range 2 {
				_ = raster.Set(x, y, band, float64(band*10+y*2+x))
			}
		}
	}

	outDir := t.TempDir()
	gt := GeoTransform{OriginX: 0, OriginY: 20, PixelSizeX: 10, PixelSizeY: -10}

	paths, err := ExportGeoTIFF(filepath.Join(outDir, "multi"), raster, gt, "EPSG:4326")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	if len(paths) != 2 {
		t.Fatalf("expected 2 files, got %d", len(paths))
	}

	for _, p := range paths {
		_, err := os.Stat(p)
		if err != nil {
			t.Fatalf("file %s missing: %v", p, err)
		}
	}
}

func TestExportGeoTIFFNilRaster(t *testing.T) {
	t.Parallel()

	_, err := ExportGeoTIFF("/tmp/test", nil, GeoTransform{}, "")
	if err == nil {
		t.Fatal("expected error for nil raster")
	}
}

func TestExportGeoTIFFRowFlip(t *testing.T) {
	t.Parallel()

	// Create a 2x2 raster where row 0 (bottom) has value 10, row 1 (top) has value 20.
	bandNames := []string{"test"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: 2, Height: 2, Bands: 1, NoData: -9999,
		Units: results.UniformUnits(bandNames, results.UnitDecibel), BandNames: bandNames,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	_ = raster.Set(0, 0, 0, 10.0) // bottom-left
	_ = raster.Set(1, 0, 0, 11.0) // bottom-right
	_ = raster.Set(0, 1, 0, 20.0) // top-left
	_ = raster.Set(1, 1, 0, 21.0) // top-right

	outDir := t.TempDir()
	gt := GeoTransform{OriginX: 0, OriginY: 20, PixelSizeX: 10, PixelSizeY: -10}

	paths, err := ExportGeoTIFF(filepath.Join(outDir, "flip"), raster, gt, "")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	// Find image data offset from StripOffsets tag.
	ifdOffset := int(binary.LittleEndian.Uint32(data[4:]))
	entryCount := int(binary.LittleEndian.Uint16(data[ifdOffset:]))

	var imageOffset int

	for i := range entryCount {
		pos := ifdOffset + 2 + i*12
		tag := binary.LittleEndian.Uint16(data[pos:])

		if tag == tiffTagStripOffsets {
			imageOffset = int(binary.LittleEndian.Uint32(data[pos+8:]))
			break
		}
	}

	if imageOffset == 0 {
		t.Fatal("could not find StripOffsets")
	}

	// Read first row in TIFF (should be the top row = raster row 1 = values 20, 21).
	v0 := math.Float64frombits(binary.LittleEndian.Uint64(data[imageOffset:]))
	v1 := math.Float64frombits(binary.LittleEndian.Uint64(data[imageOffset+8:]))

	if v0 != 20.0 || v1 != 21.0 {
		t.Fatalf("first TIFF row = [%v, %v], want [20, 21]", v0, v1)
	}

	// Read second row in TIFF (should be the bottom row = raster row 0 = values 10, 11).
	v2 := math.Float64frombits(binary.LittleEndian.Uint64(data[imageOffset+16:]))
	v3 := math.Float64frombits(binary.LittleEndian.Uint64(data[imageOffset+24:]))

	if v2 != 10.0 || v3 != 11.0 {
		t.Fatalf("second TIFF row = [%v, %v], want [10, 11]", v2, v3)
	}
}

func TestExportCOG(t *testing.T) {
	t.Parallel()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     300,
		Height:    200,
		Bands:     1,
		NoData:    -9999,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
		CRS:       "EPSG:25832",
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for y := range 200 {
		for x := range 300 {
			err := raster.Set(x, y, 0, 45.0+float64(x)*0.1+float64(y)*0.05)
			if err != nil {
				t.Fatalf("set raster: %v", err)
			}
		}
	}

	outDir := t.TempDir()
	basePath := filepath.Join(outDir, "test-cog")

	gt := GeoTransform{
		OriginX:    500000,
		OriginY:    5700020,
		PixelSizeX: 10.0,
		PixelSizeY: -10.0,
	}

	paths, err := ExportCOG(basePath, raster, gt, "EPSG:25832")
	if err != nil {
		t.Fatalf("export cog: %v", err)
	}

	if len(paths) != 1 {
		t.Fatalf("expected 1 output file, got %d", len(paths))
	}

	expectedPath := filepath.Join(outDir, "test-cog_Lden.cog.tif")
	if paths[0] != expectedPath {
		t.Fatalf("path = %q, want %q", paths[0], expectedPath)
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read cog: %v", err)
	}

	// Verify TIFF header.
	if len(data) < 8 {
		t.Fatalf("file too small: %d bytes", len(data))
	}

	if data[0] != 'I' || data[1] != 'I' {
		t.Fatal("not little-endian TIFF")
	}

	magic := binary.LittleEndian.Uint16(data[2:])
	if magic != 42 {
		t.Fatalf("TIFF magic = %d, want 42", magic)
	}

	ifdOffset := int(binary.LittleEndian.Uint32(data[4:]))
	if ifdOffset != 8 {
		t.Fatalf("IFD offset = %d, want 8", ifdOffset)
	}

	// Read IFD and verify tile tags.
	entryCount := binary.LittleEndian.Uint16(data[ifdOffset:])
	ifdStart := ifdOffset + 2

	assertIFDTag(t, data, ifdStart, entryCount, tiffTagTileWidth, 256)
	assertIFDTag(t, data, ifdStart, entryCount, tiffTagTileLength, 256)
	assertIFDTag(t, data, ifdStart, entryCount, tiffTagImageWidth, 300)
	assertIFDTag(t, data, ifdStart, entryCount, tiffTagImageLength, 200)

	// Verify TileOffsets tag exists (count = tilesX * tilesY = 2*1 = 2).
	assertIFDTagExists(t, data, ifdStart, entryCount, tiffTagTileOffsets)
	assertIFDTagExists(t, data, ifdStart, entryCount, tiffTagTileByteCounts)
}

func TestExportCOGNilRaster(t *testing.T) {
	t.Parallel()

	_, err := ExportCOG("/tmp/test", nil, GeoTransform{}, "")
	if err == nil {
		t.Fatal("expected error for nil raster")
	}
}

func TestExportCOGOverviews(t *testing.T) {
	t.Parallel()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     600,
		Height:    400,
		Bands:     1,
		NoData:    -9999,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
		CRS:       "EPSG:25832",
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for y := range 400 {
		for x := range 600 {
			err := raster.Set(x, y, 0, 50.0+float64(x)*0.01+float64(y)*0.02)
			if err != nil {
				t.Fatalf("set raster: %v", err)
			}
		}
	}

	outDir := t.TempDir()
	basePath := filepath.Join(outDir, "cog-overview")

	gt := GeoTransform{
		OriginX:    500000,
		OriginY:    5700040,
		PixelSizeX: 10.0,
		PixelSizeY: -10.0,
	}

	paths, err := ExportCOG(basePath, raster, gt, "EPSG:25832")
	if err != nil {
		t.Fatalf("export cog: %v", err)
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read cog: %v", err)
	}

	// Follow IFD chain and count IFDs (should have > 1 for overviews).
	ifdCount := 0
	nextIFD := int(binary.LittleEndian.Uint32(data[4:]))

	for nextIFD != 0 {
		ifdCount++
		entryCount := int(binary.LittleEndian.Uint16(data[nextIFD:]))
		// Next IFD pointer is after all entries.
		nextIFDPos := nextIFD + 2 + entryCount*12
		nextIFD = int(binary.LittleEndian.Uint32(data[nextIFDPos:]))
	}

	if ifdCount < 2 {
		t.Fatalf("expected at least 2 IFDs (full-res + overview), got %d", ifdCount)
	}

	t.Logf("COG has %d IFDs (1 full-res + %d overviews)", ifdCount, ifdCount-1)
}

// assertIFDTagExists checks that a tag exists in the IFD.
func assertIFDTagExists(t *testing.T, data []byte, ifdStart int, entryCount uint16, tagID uint16) {
	t.Helper()

	for i := range int(entryCount) {
		pos := ifdStart + i*12
		tag := binary.LittleEndian.Uint16(data[pos:])

		if tag == tagID {
			return
		}
	}

	t.Fatalf("tag %d not found in IFD", tagID)
}

// assertIFDTag checks that a tag exists in the IFD with the expected value.
func assertIFDTag(t *testing.T, data []byte, ifdStart int, entryCount uint16, tagID uint16, expectedValue uint32) {
	t.Helper()

	for i := range int(entryCount) {
		pos := ifdStart + i*12
		tag := binary.LittleEndian.Uint16(data[pos:])

		if tag == tagID {
			val := binary.LittleEndian.Uint32(data[pos+8:])
			if val != expectedValue {
				t.Fatalf("tag %d value = %d, want %d", tagID, val, expectedValue)
			}

			return
		}
	}

	t.Fatalf("tag %d not found in IFD", tagID)
}

func TestExportGeoTIFFRefusesAnEPSGCodeNoGeoKeyCanHold(t *testing.T) {
	t.Parallel()

	// EPSG:102100 is the ESRI spelling of Web Mercator. classifyEPSG calls
	// anything >= 2000 projected, and BuildTransformPipeline short-circuits to
	// identity when the import CRS matches, so a project can be created, run
	// and only then reach the exporter - where the code used to panic.
	for _, export := range []struct {
		name string
		call func(string, *results.Raster, GeoTransform, string) ([]string, error)
	}{
		{"geotiff", ExportGeoTIFF},
		{"cog", ExportCOG},
	} {
		t.Run(export.name, func(t *testing.T) {
			t.Parallel()

			raster := singleValueRaster(t, "EPSG:102100")

			_, err := export.call(filepath.Join(t.TempDir(), "out"), raster, GeoTransform{
				OriginX: 0, OriginY: 10, PixelSizeX: 1, PixelSizeY: -1,
			}, "EPSG:102100")
			if err == nil {
				t.Fatal("expected an error for an EPSG code outside uint16")
			}

			if !strings.Contains(err.Error(), "102100") {
				t.Fatalf("error does not name the offending code: %v", err)
			}
		})
	}
}

// singleValueRaster builds the smallest raster the exporters accept.
func singleValueRaster(t *testing.T, crs string) *results.Raster {
	t.Helper()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     2,
		Height:    2,
		Bands:     1,
		NoData:    -9999,
		Units:     results.UniformUnits(bandNames, results.UnitDecibel),
		BandNames: bandNames,
		CRS:       crs,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for y := range 2 {
		for x := range 2 {
			if setErr := raster.Set(x, y, 0, 50.0); setErr != nil {
				t.Fatalf("set raster: %v", setErr)
			}
		}
	}

	return raster
}

func TestExportGeoTIFFRefusesACRSItCannotParse(t *testing.T) {
	t.Parallel()

	// parseEPSGCode used to answer 0 for anything Sscanf could not read, and
	// buildGeoKeys omits the ProjectedCSTypeGeoKey for a code <= 0 - so a
	// project whose CRS is a typo exported a GeoTIFF carrying no CRS at all,
	// with nothing said. Empty is still legal and still means "no CRS
	// declared"; only a non-empty value that is not a CRS is refused.
	for _, export := range []struct {
		name string
		call func(string, *results.Raster, GeoTransform, string) ([]string, error)
	}{
		{"geotiff", ExportGeoTIFF},
		{"cog", ExportCOG},
	} {
		t.Run(export.name, func(t *testing.T) {
			t.Parallel()

			raster := singleValueRaster(t, "EPSG:two-five-eight-three-two")

			_, err := export.call(filepath.Join(t.TempDir(), "out"), raster, GeoTransform{
				OriginX: 0, OriginY: 10, PixelSizeX: 1, PixelSizeY: -1,
			}, "EPSG:two-five-eight-three-two")
			if err == nil {
				t.Fatal("expected an error for a CRS that is not parseable")
			}

			if !strings.Contains(err.Error(), "two-five-eight-three-two") {
				t.Fatalf("error does not name the offending CRS: %v", err)
			}
		})
	}
}

func TestExportGeoTIFFStillAcceptsAnAbsentCRS(t *testing.T) {
	t.Parallel()

	// The other half of the contract above: an empty CRS is not an error, it
	// is a raster that declares no projection, and the GeoTIFF is written
	// without a ProjectedCSTypeGeoKey exactly as before.
	raster := singleValueRaster(t, "")

	paths, err := ExportGeoTIFF(filepath.Join(t.TempDir(), "out"), raster, GeoTransform{
		OriginX: 0, OriginY: 10, PixelSizeX: 1, PixelSizeY: -1,
	}, "")
	if err != nil {
		t.Fatalf("export with no CRS: %v", err)
	}

	if len(paths) != 1 {
		t.Fatalf("wrote %d files, want 1", len(paths))
	}
}

// geoTIFFByteCases are rasters whose files differ in every part of the layout
// that depends on the input: the GeoKeys (projected, geographic, none) and a
// nodata value that fits into its tag entry or does not. The digests are those
// of the files ExportGeoTIFF wrote before the encoding was split from the
// writing. The bytes are integers and copied float64 bits, so they are the
// same on every architecture.
func geoTIFFByteCases() []geoTIFFByteCase {
	return []geoTIFFByteCase{
		{
			name: "projected CRS", width: 4, height: 3, nodata: -9999, crs: "EPSG:25832",
			gt:     GeoTransform{OriginX: 500000, OriginY: 5700030, PixelSizeX: 10, PixelSizeY: -10},
			sha256: "32d67ac58801608df4ed5c69b060250b7f45c907dbaceb421dce46a7abed9410",
		},
		{
			name: "geographic CRS", width: 3, height: 2, nodata: -9999, crs: "EPSG:4326",
			gt:     GeoTransform{OriginX: 9.5, OriginY: 52.5, PixelSizeX: 0.25, PixelSizeY: -0.125},
			sha256: "31f1a3e09d8d59599ae63ce8096583ea62c982b12cca0175bbc43ffd5f1f82c7",
		},
		{
			name: "no CRS and a nodata value inside its tag", width: 2, height: 5, nodata: -1, crs: "",
			gt:     GeoTransform{OriginX: -16, OriginY: 4, PixelSizeX: 1, PixelSizeY: -2},
			sha256: "9cf1fa0efd35d9ed1f1983fd90d879fe768ac534cde3102f3584ffda3d058376",
		},
	}
}

type geoTIFFByteCase struct {
	name          string
	width, height int
	nodata        float64
	crs           string
	gt            GeoTransform
	sha256        string
}

// data is the case's raster, row-major from the south. Every cell differs, and
// the cell after the first is nodata.
func (c geoTIFFByteCase) data() []float64 {
	data := make([]float64, c.width*c.height)
	for i := range data {
		data[i] = 45.5 + float64(i*i)
	}

	data[1] = c.nodata

	return data
}

// exportBytes writes the case through ExportGeoTIFF and reads the file back.
func (c geoTIFFByteCase) exportBytes(t *testing.T) []byte {
	t.Helper()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: c.width, Height: c.height, Bands: 1, NoData: c.nodata,
		Units: results.UniformUnits(bandNames, results.UnitDecibel), BandNames: bandNames,
	})
	if err != nil {
		t.Fatalf("create raster: %v", err)
	}

	for i, value := range c.data() {
		err = raster.Set(i%c.width, i/c.width, 0, value)
		if err != nil {
			t.Fatalf("set raster: %v", err)
		}
	}

	paths, err := ExportGeoTIFF(filepath.Join(t.TempDir(), "out"), raster, c.gt, c.crs)
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	written, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	return written
}

// TestExportGeoTIFFBytes pins the exported file to the byte.
func TestExportGeoTIFFBytes(t *testing.T) {
	t.Parallel()

	for _, tc := range geoTIFFByteCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := fmt.Sprintf("%x", sha256.Sum256(tc.exportBytes(t)))
			if got != tc.sha256 {
				t.Errorf("sha256 = %s, want %s", got, tc.sha256)
			}
		})
	}
}

// TestEncodeGeoTIFFIsTheExportedFile pins that a caller who takes the bytes
// gets the file ExportGeoTIFF writes for the same raster.
func TestEncodeGeoTIFFIsTheExportedFile(t *testing.T) {
	t.Parallel()

	for _, tc := range geoTIFFByteCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			encoded, err := EncodeGeoTIFF(tc.data(), tc.width, tc.height, tc.nodata, tc.gt, tc.crs)
			if err != nil {
				t.Fatalf("EncodeGeoTIFF: %v", err)
			}

			if !bytes.Equal(encoded, tc.exportBytes(t)) {
				t.Error("the encoded bytes are not those of the exported file")
			}
		})
	}
}

// TestEncodeGeoTIFFRoundTrip pins that the terrain loader reads every encoded
// cell back at its centre, for the shapes that could trip it as well: one cell,
// one row, one column.
func TestEncodeGeoTIFFRoundTrip(t *testing.T) {
	t.Parallel()

	const nodata = -9999

	for _, tc := range []struct {
		name          string
		width, height int
		cellX, cellY  float64
		nodataCells   []int
	}{
		{name: "one cell", width: 1, height: 1, cellX: 2, cellY: 2},
		{name: "one nodata cell", width: 1, height: 1, cellX: 2, cellY: 2, nodataCells: []int{0}},
		{name: "one row", width: 5, height: 1, cellX: 2, cellY: 2, nodataCells: []int{2}},
		{name: "one column", width: 1, height: 5, cellX: 2, cellY: 2, nodataCells: []int{2}},
		{name: "a grid with gaps", width: 7, height: 6, cellX: 2, cellY: 2, nodataCells: []int{0, 17, 41}},
		{name: "cells that are not square", width: 4, height: 3, cellX: 2.5, cellY: 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			data := make([]float64, tc.width*tc.height)
			for i := range data {
				// Not linear in the neighbours, and with a full mantissa, so
				// that neither a blend of cells nor a rounded value passes.
				data[i] = 60 + float64(i*i)/3
			}

			for _, i := range tc.nodataCells {
				data[i] = nodata
			}

			gt := GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: tc.cellX, PixelSizeY: -tc.cellY}

			encoded, err := EncodeGeoTIFF(data, tc.width, tc.height, nodata, gt, "EPSG:25832")
			if err != nil {
				t.Fatalf("EncodeGeoTIFF: %v", err)
			}

			model, err := terrain.LoadFromBytes(encoded)
			if err != nil {
				t.Fatalf("LoadFromBytes: %v", err)
			}

			assertCellsReadBack(t, model, data, tc.width, nodata, gt)
		})
	}
}

// assertCellsReadBack checks the loaded model against data, row-major from the
// south: the cells it enumerates, and the height it answers at their centres.
func assertCellsReadBack(t *testing.T, model terrain.Model, data []float64, width int, nodata float64, gt GeoTransform) {
	t.Helper()

	height := len(data) / width

	if got := model.Info().GridSize; got != [2]int{width, height} {
		t.Fatalf("GridSize = %v, want %dx%d", got, width, height)
	}

	stored := make(map[[2]float64]float64, len(data))

	err := terrain.EachCell(model, func(x, y, z float64) error {
		stored[[2]float64{x, y}] = z

		return nil
	})
	if err != nil {
		t.Fatalf("EachCell: %v", err)
	}

	holds := func(col, row int) bool {
		return col >= width || row < 0 || data[row*width+col] != nodata
	}

	for i, want := range data {
		col, row := i%width, i/width
		x := gt.OriginX + (float64(col)+0.5)*gt.PixelSizeX
		y := gt.OriginY + (float64(height-1-row)+0.5)*gt.PixelSizeY

		z, isStored := stored[[2]float64{x, y}]
		elevation, isAnswered := model.ElevationAt(x, y)

		if want == nodata {
			if isStored || isAnswered {
				t.Errorf("nodata cell (%d, %d) reads %v (%v) and %v (%v)", col, row, z, isStored, elevation, isAnswered)
			}

			continue
		}

		if !isStored || z != want {
			t.Errorf("cell (%d, %d) is stored as %v (%v), want %v", col, row, z, isStored, want)
		}

		// ElevationAt answers nothing as soon as one of the four cells it reads
		// is nodata, and at a centre those are the cell and its neighbours to
		// the east and south, though they weigh nothing there.
		if !holds(col+1, row) || !holds(col, row-1) || !holds(col+1, row-1) {
			continue
		}

		if !isAnswered || elevation != want {
			t.Errorf("cell (%d, %d) reads %v (%v) at its centre, want %v", col, row, elevation, isAnswered, want)
		}
	}
}

// TestEncodeGeoTIFFRefusals pins the input checks. The bytes reach a caller
// that stores them, so a raster that cannot be placed or does not fit the
// format must fail here and not as a panic or an unreadable file.
func TestEncodeGeoTIFFRefusals(t *testing.T) {
	t.Parallel()

	good := GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 2, PixelSizeY: -2}

	with := func(change func(*GeoTransform)) GeoTransform {
		gt := good
		change(&gt)

		return gt
	}

	for _, tc := range []struct {
		name          string
		cells         int
		width, height int
		gt            GeoTransform
		crs           string
		wantText      string
	}{
		{name: "no columns", width: 0, height: 2, gt: good, wantText: "0x2"},
		{name: "negative rows", width: 2, height: -1, gt: good, wantText: "2x-1"},
		{name: "fewer cells than declared", cells: 3, width: 2, height: 2, gt: good, wantText: "3 cells"},
		{name: "more cells than declared", cells: 5, width: 2, height: 2, gt: good, wantText: "5 cells"},
		{name: "a cell count that wraps to zero", width: 1 << 32, height: 1 << 32, gt: good, wantText: "too large"},
		{name: "a strip past its 32-bit byte count", width: 1 << 29, height: 1, gt: good, wantText: "too large"},
		{
			name: "zero cell width", cells: 4, width: 2, height: 2, wantText: "cell size",
			gt: with(func(gt *GeoTransform) { gt.PixelSizeX = 0 }),
		},
		{
			name: "rows counted northwards", cells: 4, width: 2, height: 2, wantText: "cell size",
			gt: with(func(gt *GeoTransform) { gt.PixelSizeY = 2 }),
		},
		{
			name: "cell width not a number", cells: 4, width: 2, height: 2, wantText: "cell size",
			gt: with(func(gt *GeoTransform) { gt.PixelSizeX = math.NaN() }),
		},
		{
			name: "infinite cell height", cells: 4, width: 2, height: 2, wantText: "cell size",
			gt: with(func(gt *GeoTransform) { gt.PixelSizeY = math.Inf(-1) }),
		},
		{
			name: "origin not a number", cells: 4, width: 2, height: 2, wantText: "origin",
			gt: with(func(gt *GeoTransform) { gt.OriginX = math.NaN() }),
		},
		{
			name: "infinite origin", cells: 4, width: 2, height: 2, wantText: "origin",
			gt: with(func(gt *GeoTransform) { gt.OriginY = math.Inf(1) }),
		},
		{name: "an EPSG code no GeoKey can hold", cells: 4, width: 2, height: 2, gt: good, crs: "EPSG:102100", wantText: "102100"},
		{name: "a CRS that is none", cells: 4, width: 2, height: 2, gt: good, crs: "EPSG:two", wantText: "EPSG:two"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			encoded, err := EncodeGeoTIFF(make([]float64, tc.cells), tc.width, tc.height, -9999, tc.gt, tc.crs)
			if err == nil {
				t.Fatal("got nil error, want a refusal")
			}

			if encoded != nil {
				t.Error("a refusal came with bytes")
			}

			if !strings.Contains(err.Error(), tc.wantText) {
				t.Errorf("error = %q, want it to mention %q", err, tc.wantText)
			}
		})
	}
}
