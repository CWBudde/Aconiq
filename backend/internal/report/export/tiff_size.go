package export

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
)

// maxClassicTIFFSize is the largest file classic TIFF can address. Every
// offset in it - to an IFD, a tag's out-of-line value, a strip or a tile - is
// 32 bits wide, so no byte past this one can be pointed at.
const maxClassicTIFFSize = math.MaxUint32

// ErrRasterTooLargeForTIFF is the refusal of a raster whose GeoTIFF or COG
// would be larger than classic TIFF can address.
//
// BigTIFF, the 64-bit variant, is deliberately not written. The raster's size
// follows from the run's grid, which is the user's to choose, so the CLI
// classifies this as a user error rather than a failure of the exporter.
var ErrRasterTooLargeForTIFF = errors.New("raster too large for a classic TIFF")

// rasterFormat is one of the raster files exportRasterBands writes per band.
type rasterFormat struct {
	name string // as the refusal names it
	ext  string

	// size answers the length of the file write would produce, without
	// building it. It saturates rather than wrapping, so it is safe to call
	// on any positive dimensions.
	size func(width, height int, nodata float64, epsgCode int) uint64

	write func(path string, data []float64, width, height int, nodata float64, gt GeoTransform, epsgCode int) error
}

// tiffExtension is the extension of a GeoTIFF; a COG adds ".cog" before it.
const tiffExtension = ".tif"

var (
	geoTIFFFormat = rasterFormat{name: "GeoTIFF", ext: tiffExtension, size: geoTIFFFileSize, write: writeGeoTIFFFile}
	cogFormat     = rasterFormat{name: "COG", ext: ".cog" + tiffExtension, size: cogFileSize, write: writeCOGFile}
)

// checkClassicTIFFSize refuses a raster whose file in format would be larger
// than classic TIFF can address.
//
// It runs before anything is allocated or written. Once it has passed, every
// offset, byte count and dimension the encoders narrow through mustUint32 is
// below the file's size, and so within uint32: those panics are unreachable
// from ExportGeoTIFF, ExportCOG and EncodeGeoTIFF.
func checkClassicTIFFSize(format rasterFormat, width, height int, nodata float64, epsgCode int) error {
	size := format.size(width, height, nodata, epsgCode)
	if size <= maxClassicTIFFSize {
		return nil
	}

	return fmt.Errorf("%w: the %s of a %dx%d raster would be %s, and classic TIFF addresses at most 4 GiB (%d bytes) "+
		"through its 32-bit offsets; BigTIFF is not written, so export a coarser or smaller grid",
		ErrRasterTooLargeForTIFF, format.name, width, height, describeFileSize(size), uint64(maxClassicTIFFSize))
}

// describeFileSize renders a size from the functions below, which saturate.
func describeFileSize(size uint64) string {
	if size == math.MaxUint64 {
		return "more than 16 EiB"
	}

	return fmt.Sprintf("%d bytes (%.1f GiB)", size, float64(size)/(1<<30))
}

// geoTIFFFileSize is the length of the file buildGeoTIFF assembles: the header,
// one IFD, its out-of-line values and the one strip of float64 cells.
func geoTIFFFileSize(width, height int, nodata float64, epsgCode int) uint64 {
	// The tags, and the values that do not fit into them, do not depend on
	// the dimensions; one cell builds them without the narrowing a large
	// raster would trip.
	entries, extras := buildGeoTIFFIFD(1, 1, nodata, GeoTransform{}, epsgCode)

	size := uint64(8) + ifdSize(len(entries)) + extraBlocksSize(extras)

	return addSat(size, mulSat(mulSat(nonNegative(width), nonNegative(height)), 8))
}

// cogFileSize is the length of the file buildCOG assembles: the header, then
// per level an IFD, its out-of-line values - with the tile offsets and byte
// counts once a level has more than one tile - and its padded tiles.
func cogFileSize(width, height int, nodata float64, epsgCode int) uint64 {
	geoEntries, geoExtras := buildGeoIFDEntries(GeoTransform{}, epsgCode, nodata, 0)

	// Image tags, TileWidth and TileLength, TileOffsets and TileByteCounts,
	// then the geo tags: as buildCOGIFD lists them.
	entries := len(buildFloat64ImageTags(1, 1)) + 2 + 2 + len(geoEntries)
	levelOverhead := ifdSize(entries) + extraBlocksSize(geoExtras)

	const tileBytes = cogTileSize * cogTileSize * 8

	size := uint64(8)

	for _, dims := range cogLevelDims(width, height) {
		tileCount := mulSat(tilesAlong(dims[0]), tilesAlong(dims[1]))

		size = addSat(size, levelOverhead)
		if tileCount > 1 {
			// TileOffsets and TileByteCounts, four bytes per tile each.
			size = addSat(size, mulSat(tileCount, 8))
		}

		size = addSat(size, mulSat(tileCount, tileBytes))
	}

	return size
}

// tilesAlong is the number of tiles that cover n cells.
func tilesAlong(n int) uint64 {
	return nonNegative(n/cogTileSize) + boolToUint64(n%cogTileSize != 0)
}

func ifdSize(entries int) uint64 {
	return 2 + nonNegative(entries)*12 + 4
}

func extraBlocksSize(extras []extraBlock) uint64 {
	var size uint64
	for _, block := range extras {
		size += nonNegative(len(block.data))
	}

	return size
}

func nonNegative(n int) uint64 {
	if n < 0 {
		return 0
	}

	return uint64(n)
}

func boolToUint64(b bool) uint64 {
	if b {
		return 1
	}

	return 0
}

// addSat and mulSat saturate at math.MaxUint64 instead of wrapping, so that
// dimensions no file could hold measure as too large rather than as small.
func addSat(a, b uint64) uint64 {
	sum, carry := bits.Add64(a, b, 0)
	if carry != 0 {
		return math.MaxUint64
	}

	return sum
}

func mulSat(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	if hi != 0 {
		return math.MaxUint64
	}

	return lo
}
