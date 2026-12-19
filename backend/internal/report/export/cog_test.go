package export

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/results"
)

// cogCase is a raster ExportCOG writes, row-major from the south as a
// results.Raster counts its rows.
type cogCase struct {
	name          string
	width, height int
	nodataCells   []int
}

const cogTestNodata = -9999

// data is the case's raster. Every cell differs, not linearly in its
// neighbours and with a full mantissa, so that neither a misplaced tile nor a
// blend of cells reads back as the value written.
func (c cogCase) data() []float64 {
	data := make([]float64, c.width*c.height)
	for i := range data {
		data[i] = 60 + float64(i*i)/3
	}

	for _, i := range c.nodataCells {
		data[i] = cogTestNodata
	}

	return data
}

// cogTestGeoTransform places a case's north-west corner. The file's tie point
// is that corner: ExportCOG writes GTRasterTypeGeoKey = PixelIsArea, and the
// read-back expects each cell at origin + (index + 0.5) * size.
var cogTestGeoTransform = GeoTransform{OriginX: 500000, OriginY: 5800030, PixelSizeX: 10, PixelSizeY: -10}

// exportBytes writes the case through ExportCOG and reads the file back.
func (c cogCase) exportBytes(t *testing.T) []byte {
	t.Helper()

	bandNames := []string{"Lden"}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: c.width, Height: c.height, Bands: 1, NoData: cogTestNodata,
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

	paths, err := ExportCOG(filepath.Join(t.TempDir(), "out"), raster, cogTestGeoTransform, "EPSG:25832")
	if err != nil {
		t.Fatalf("ExportCOG: %v", err)
	}

	written, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	return written
}

// cogIFDOffsets follows the file's IFD chain: the full-resolution image first,
// then each overview.
func cogIFDOffsets(t *testing.T, data []byte) []uint32 {
	t.Helper()

	if string(data[:2]) != "II" || binary.LittleEndian.Uint16(data[2:]) != 42 {
		t.Fatalf("not a little-endian classic TIFF: % x", data[:4])
	}

	var offsets []uint32

	for next := binary.LittleEndian.Uint32(data[4:]); next != 0; {
		if len(offsets) > 64 {
			t.Fatal("the IFD chain does not end")
		}

		offsets = append(offsets, next)
		entries := int(binary.LittleEndian.Uint16(data[next:]))
		next = binary.LittleEndian.Uint32(data[int(next)+2+entries*12:])
	}

	return offsets
}

// TestExportCOGReadsBackEveryLevel pins that every level of a COG - the
// full-resolution image and each overview - reads back cell for cell through
// the terrain loader, which keeps a value of four bytes or fewer in the IFD
// entry itself, as classic TIFF does. A level that fits one 256x256 tile has
// one TileOffsets and one TileByteCounts value, so those are such values.
//
// The loader reads the first IFD only, so each level is reached by pointing
// the header at its IFD. The expected overviews are those buildCOGOverviews
// computes: the test is about where the file stores them, not how they are
// averaged.
func TestExportCOGReadsBackEveryLevel(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		cogCase

		levels int
		// oneTileAtTheEnd marks a case whose smallest level fits one tile.
		oneTileAtTheEnd bool
	}{
		{cogCase: cogCase{name: "one cell", width: 1, height: 1}, levels: 1, oneTileAtTheEnd: true},
		{cogCase: cogCase{name: "one nodata cell", width: 1, height: 1, nodataCells: []int{0}}, levels: 1, oneTileAtTheEnd: true},
		{cogCase: cogCase{name: "one row", width: 200, height: 1, nodataCells: []int{3}}, levels: 1, oneTileAtTheEnd: true},
		{cogCase: cogCase{name: "a padded tile with gaps", width: 7, height: 5, nodataCells: []int{0, 12, 34}}, levels: 1, oneTileAtTheEnd: true},
		{cogCase: cogCase{name: "exactly one tile", width: 256, height: 256, nodataCells: []int{255, 256 * 255}}, levels: 1, oneTileAtTheEnd: true},
		{
			cogCase: cogCase{name: "four tiles over a one-tile overview", width: 512, height: 512, nodataCells: []int{0, 1, 512, 513}},
			levels:  2, oneTileAtTheEnd: true,
		},
		{
			// 1023x513 -> 512x257 -> 256x129: odd sizes, and a 4x4 block of
			// nodata (columns 8-11, rows 4-7) that stays nodata in both
			// overviews.
			cogCase: cogCase{name: "many tiles down to a one-tile overview", width: 1023, height: 513, nodataCells: cogNodataBlock(1023, 8, 4, 4)},
			levels:  3, oneTileAtTheEnd: true,
		},
		{
			cogCase: cogCase{name: "no level fits one tile", width: 600, height: 400, nodataCells: []int{0, 601}},
			levels:  2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			written := tc.exportBytes(t)
			levels := buildCOGOverviews(tc.data(), tc.width, tc.height, cogTestNodata)

			ifds := cogIFDOffsets(t, written)
			if len(ifds) != tc.levels || len(levels) != tc.levels {
				t.Fatalf("the file has %d IFDs and buildCOGOverviews %d levels, want %d", len(ifds), len(levels), tc.levels)
			}

			smallest := levels[len(levels)-1]
			if fits := smallest.width <= cogTileSize && smallest.height <= cogTileSize; fits != tc.oneTileAtTheEnd {
				t.Fatalf("the smallest level is %dx%d; fits one tile = %v, want %v", smallest.width, smallest.height, fits, tc.oneTileAtTheEnd)
			}

			for i, level := range levels {
				t.Run(fmt.Sprintf("level %d, %dx%d", i, level.width, level.height), func(t *testing.T) {
					atLevel := append([]byte(nil), written...)
					binary.LittleEndian.PutUint32(atLevel[4:], ifds[i])

					model, err := terrain.LoadFromBytes(atLevel)
					if err != nil {
						t.Fatalf("LoadFromBytes: %v", err)
					}

					assertCellsReadBack(t, model, level.data, level.width, cogTestNodata, cogGeoTransformForLevel(cogTestGeoTransform, i))
				})
			}
		})
	}
}

// cogNodataBlock lists the cells of a size x size block whose south-west cell
// is (col, row), in a raster width cells wide.
func cogNodataBlock(width, col, row, size int) []int {
	cells := make([]int, 0, size*size)

	for y := row; y < row+size; y++ {
		for x := col; x < col+size; x++ {
			cells = append(cells, y*width+x)
		}
	}

	return cells
}

// TestExportCOGBytes pins COGs none of whose levels fits one tile. Their
// digests are those of the files ExportCOG wrote before a one-tile level kept
// its tile offset and byte count in the IFD entry, which does not touch them.
// The bytes are integers, copied float64 bits and averages of a sum, so they
// are the same on every architecture.
func TestExportCOGBytes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		cogCase

		sha256 string
	}{
		{cogCase: cogCase{name: "two tiles, no overview", width: 300, height: 200, nodataCells: []int{1}}, sha256: "a997468940b9f96518bcdad941a40e5fa02c31a6101f4b40eebcefcbcba56727"},
		{cogCase: cogCase{name: "six tiles over a two-tile overview", width: 600, height: 400, nodataCells: []int{0, 601}}, sha256: "544e96c8233318b95065fafeb8361bee3771df65696a82af3b5af24a3262d86e"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := fmt.Sprintf("%x", sha256.Sum256(tc.exportBytes(t)))
			if got != tc.sha256 {
				t.Errorf("sha256 = %s, want %s", got, tc.sha256)
			}
		})
	}
}
