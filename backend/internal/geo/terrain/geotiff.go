package terrain

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
)

// TIFF tag IDs.
const (
	tagImageWidth      = 256
	tagImageLength     = 257
	tagBitsPerSample   = 258
	tagCompression     = 259
	tagStripOffsets    = 273
	tagStripByteCounts = 279
	tagSampleFormat    = 339
	tagTileWidth       = 322
	tagTileLength      = 323
	tagTileOffsets     = 324
	tagTileByteCounts  = 325
	tagGDALNoData      = 42113

	// GeoTIFF tags.
	tagModelPixelScale = 33550
	tagModelTiepoint   = 33922
	tagGeoKeyDirectory = 34735
)

// The one GeoKey a raster is loaded by, GTRasterTypeGeoKey, and its values. It
// says what a raster coordinate (I, J) of the tie point is: the upper-left
// corner of pixel (I, J) under RasterPixelIsArea, its centre under
// RasterPixelIsPoint.
const (
	geoKeyGTRasterType = 1025

	rasterTypeUndefined = 0
	rasterPixelIsArea   = 1
	rasterPixelIsPoint  = 2
)

// Layout of the GeoKeyDirectory: a header of four SHORTs (version, revision,
// minor revision, key count), then four per key (id, TIFFTagLocation, count,
// value or offset).
const (
	geoKeyDirectoryVersion = 1
	geoKeyEntryShorts      = 4
)

// TIFF type IDs.
const (
	tiffTypeByte   = 1
	tiffTypeShort  = 3
	tiffTypeLong   = 4
	tiffTypeDouble = 12
	tiffTypeLong8  = 16
)

// Compression types.
const (
	compressionNone         = 1
	compressionDeflate      = 8
	compressionAdobeDeflate = 32946
)

// Sample format.
const (
	sampleFormatUInt  = 1
	sampleFormatInt   = 2
	sampleFormatFloat = 3
)

// Resource limits for untrusted GeoTIFF input.
//
// A TIFF header is a handful of bytes that declares how much data the decoder
// should allocate, so every allocation derived from it has to be bounded before
// it is made. The numbers below are policy choices: generous enough for any
// real digital terrain model, small enough that a malformed header cannot
// request an allocation the runtime cannot refuse.
const (
	// maxRasterDimension caps ImageWidth and ImageLength individually.
	// 2^20 samples per side is a 1000 km edge at 1 m resolution.
	maxRasterDimension = 1 << 20

	// maxRasterPixels caps width*height. At 8 bytes per decoded sample this is
	// a 2 GiB elevation grid, well beyond any tile the engine loads in practice.
	maxRasterPixels = 1 << 28

	// maxIFDEntries caps the entries in a single image file directory. Classic
	// TIFF encodes the count in 16 bits; BigTIFF uses 64 bits, so the cap is
	// what keeps a BigTIFF IFD count from driving the entry allocation.
	maxIFDEntries = 1 << 16

	// maxTagValueCount caps the element count of a single IFD entry, such as
	// StripOffsets or TileOffsets. A raster with more strips than it has rows,
	// or more tiles than a 16x16-tiled maxRasterPixels image, is malformed.
	maxTagValueCount = 1 << 20

	// maxCompressionRatio bounds the declared raster payload against the size
	// of the file that declares it. DEFLATE cannot expand data by much more
	// than 1000:1, so a header promising more than this is lying no matter what
	// the pixel-count limit allows. This is what keeps a few-hundred-byte
	// upload from sizing a gigabyte-scale buffer.
	maxCompressionRatio = 1024

	// decompressionSlackBytes is added to the expected payload size when
	// bounding decompressed strip/tile data. Some encoders pad the final strip
	// to a full strip height, so the decoded stream may legitimately exceed the
	// image payload by a little; it may never exceed it by orders of magnitude
	// (which is what a deflate bomb would do).
	decompressionSlackBytes = 1 << 20
)

// bitsPerSampleSupported reports whether bps is a sample width the pixel
// decoders understand. Anything else -- including a missing BitsPerSample tag,
// which reads back as 0 -- must be rejected before sizing an allocation.
func bitsPerSampleSupported(bps uint64) bool {
	switch bps {
	case 8, 16, 32, 64:
		return true
	default:
		return false
	}
}

// validateRasterGeometry rejects a raster header whose declared geometry would
// drive an unreasonable allocation. It runs before any allocation derived from
// width, height, or bits-per-sample, and uses uint64 arithmetic throughout so
// that no intermediate can overflow or go negative.
func validateRasterGeometry(width, height, bps uint64) error {
	if width == 0 || height == 0 {
		return errors.New("missing or zero image dimensions")
	}

	if width > maxRasterDimension || height > maxRasterDimension {
		return fmt.Errorf("image dimensions %dx%d exceed the per-side limit of %d", width, height, maxRasterDimension)
	}

	if !bitsPerSampleSupported(bps) {
		return fmt.Errorf("unsupported or missing BitsPerSample: %d", bps)
	}

	// Both factors are at most 2^20 here, so the product cannot overflow.
	if width*height > maxRasterPixels {
		return fmt.Errorf("image has %d pixels, exceeding the limit of %d", width*height, maxRasterPixels)
	}

	return nil
}

type ifdEntry struct {
	tag      uint16
	dataType uint16
	count    uint64
	data     []byte // raw value bytes, nil while they are only known by place
	offset   uint64 // where they are in the file, when the entry does not hold them
	size     uint64
}

// readGeoTIFF reads a single-band GeoTIFF elevation raster into a gridModel.
func readGeoTIFF(path string) (*gridModel, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open geotiff %s: %w", path, err)
	}

	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	return parseGeoTIFF(data)
}

func parseGeoTIFF(data []byte) (*gridModel, error) {
	order, entries, err := readTags(bytes.NewReader(data), uint64(len(data)))
	if err != nil {
		return nil, err
	}

	for i := range entries {
		if e := &entries[i]; e.data == nil {
			e.data = data[e.offset : e.offset+e.size]
		}
	}

	return buildGrid(data, order, entries)
}

// readTags reads the header of a TIFF of size bytes and the entries of its first
// directory, which describes the raster this package reads. An entry whose value
// lies elsewhere in the file has no data yet, only its place, which is inside
// the file. So the tags of a large raster cost no more than the directory.
func readTags(r io.ReaderAt, size uint64) (binary.ByteOrder, []ifdEntry, error) {
	if size < 8 {
		return nil, nil, errors.New("file too short for TIFF header")
	}

	header, err := readRange(r, 0, min(size, 16))
	if err != nil {
		return nil, nil, err
	}

	var order binary.ByteOrder

	switch string(header[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, nil, fmt.Errorf("invalid TIFF byte order: %q", string(header[:2]))
	}

	magic := order.Uint16(header[2:4])

	var ifdOffset uint64

	var bigtiff bool

	switch magic {
	case 42: // Classic TIFF
		ifdOffset = uint64(order.Uint32(header[4:8]))
	case 43: // BigTIFF
		bigtiff = true

		if len(header) < 16 {
			return nil, nil, errors.New("file too short for BigTIFF header")
		}

		ifdOffset = order.Uint64(header[8:16])
	default:
		return nil, nil, fmt.Errorf("unsupported TIFF magic: %d", magic)
	}

	entries, err := readIFD(r, size, order, ifdOffset, bigtiff)
	if err != nil {
		return nil, nil, fmt.Errorf("read IFD: %w", err)
	}

	return order, entries, nil
}

// readRange reads n bytes at offset. The caller has held the range to the size
// of the file, so n is no more than the file has.
func readRange(r io.ReaderAt, offset, n uint64) ([]byte, error) {
	buf := make([]byte, n)

	_, err := io.ReadFull(io.NewSectionReader(r, int64(offset), int64(n)), buf) //nolint:gosec // inside the file, whose size is an int64
	if err != nil {
		return nil, fmt.Errorf("read %d bytes at %d: %w", n, offset, err)
	}

	return buf, nil
}

func readIFD(r io.ReaderAt, size uint64, order binary.ByteOrder, offset uint64, bigtiff bool) ([]ifdEntry, error) {
	// An offset near 2^64 would wrap in the sums below.
	if offset >= size {
		return nil, errors.New("IFD offset beyond file")
	}

	countSize, entrySize := uint64(2), uint64(12)
	if bigtiff {
		countSize, entrySize = 8, 20
	}

	if size-offset < countSize {
		if bigtiff {
			return nil, errors.New("truncated BigTIFF IFD count")
		}

		return nil, errors.New("truncated IFD count")
	}

	rawCount, err := readRange(r, offset, countSize)
	if err != nil {
		return nil, err
	}

	var numEntries uint64
	if bigtiff {
		numEntries = order.Uint64(rawCount)
	} else {
		numEntries = uint64(order.Uint16(rawCount))
	}

	// Bound the count before it sizes an allocation: it is attacker-controlled
	// (64 bits wide in BigTIFF) and the entries it promises must actually fit
	// in the remaining bytes of the file.
	if numEntries > maxIFDEntries {
		return nil, fmt.Errorf("IFD declares %d entries, exceeding the limit of %d", numEntries, maxIFDEntries)
	}

	pos := offset + countSize
	if numEntries > (size-pos)/entrySize {
		return nil, fmt.Errorf("IFD declares %d entries but only %d bytes remain", numEntries, size-pos)
	}

	directory, err := readRange(r, pos, numEntries*entrySize)
	if err != nil {
		return nil, err
	}

	entries := make([]ifdEntry, 0, numEntries)

	for raw := range slices.Chunk(directory, int(entrySize)) {
		e, err := parseIFDEntry(raw, size, order, bigtiff)
		if err != nil {
			return nil, err
		}

		entries = append(entries, e)
	}

	return entries, nil
}

// parseIFDEntry reads the raw bytes of one entry of a file of size bytes.
func parseIFDEntry(raw []byte, size uint64, order binary.ByteOrder, bigtiff bool) (ifdEntry, error) {
	tag := order.Uint16(raw[0:2])
	dataType := order.Uint16(raw[2:4])

	var (
		count      uint64
		valueBytes []byte
	)

	if bigtiff {
		count = order.Uint64(raw[4:12])
		valueBytes = raw[12:20]
	} else {
		count = uint64(order.Uint32(raw[4:8]))
		valueBytes = raw[8:12]
	}

	elemSize := typeSize(dataType)

	// count is attacker-controlled (32 or 64 bits wide); reject a product that
	// would wrap before it is used as a length or an end offset.
	if count > math.MaxUint64/elemSize {
		return ifdEntry{}, fmt.Errorf("tag %d: value count %d overflows", tag, count)
	}

	totalSize := count * elemSize
	entry := ifdEntry{tag: tag, dataType: dataType, count: count}

	if totalSize <= uint64(len(valueBytes)) {
		entry.data = valueBytes[:totalSize:totalSize]

		return entry, nil
	}

	var offset uint64
	if bigtiff {
		offset = order.Uint64(valueBytes)
	} else {
		offset = uint64(order.Uint32(valueBytes))
	}

	end := offset + totalSize
	if end < offset || end > size {
		return ifdEntry{}, fmt.Errorf("tag %d: data offset %d+%d exceeds file size %d", tag, offset, totalSize, size)
	}

	entry.offset, entry.size = offset, totalSize

	return entry, nil
}

func typeSize(dataType uint16) uint64 {
	switch dataType {
	case tiffTypeByte:
		return 1
	case tiffTypeShort:
		return 2
	case tiffTypeLong:
		return 4
	case tiffTypeDouble, tiffTypeLong8:
		return 8
	default:
		return 1
	}
}

func buildGrid(data []byte, order binary.ByteOrder, entries []ifdEntry) (*gridModel, error) {
	tags := make(map[uint16]ifdEntry, len(entries))
	for _, e := range entries {
		tags[e.tag] = e
	}

	width := getUint(tags, tagImageWidth, order)
	height := getUint(tags, tagImageLength, order)
	bps := getUint(tags, tagBitsPerSample, order)

	// Must happen before anything sized by these values is allocated.
	err := validateRasterGeometry(width, height, bps)
	if err != nil {
		return nil, err
	}

	sampleFmt := getUint(tags, tagSampleFormat, order)

	if sampleFmt == 0 {
		sampleFmt = sampleFormatUInt // default per TIFF spec
	}

	compression := getUint(tags, tagCompression, order)
	if compression == 0 {
		compression = compressionNone
	}

	// Read pixel data.
	var (
		rawPixels []byte
		readErr   error
	)

	//nolint:gosec // dimensions and bits-per-sample validated by validateRasterGeometry
	iWidth, iHeight, iBps, iSampleFmt := int(width), int(height), int(bps), int(sampleFmt)
	iCompression := int(compression)

	// Bounded by maxRasterPixels * 8, i.e. 2 GiB.
	payloadBytes := iWidth * iHeight * (iBps / 8)

	// Division rather than multiplication so the comparison cannot overflow.
	if payloadBytes/maxCompressionRatio > len(data) {
		return nil, fmt.Errorf("header declares %d bytes of pixel data, implausible for a %d byte file", payloadBytes, len(data))
	}

	if _, hasTiles := tags[tagTileOffsets]; hasTiles {
		rawPixels, readErr = readTiledData(data, order, tags, iWidth, iHeight, iBps/8)
	} else {
		rawPixels, readErr = readStrippedData(data, order, tags, iCompression, payloadBytes)
	}

	if readErr != nil {
		return nil, fmt.Errorf("read pixel data: %w", readErr)
	}

	grid, err := decodePixels(rawPixels, order, iWidth, iHeight, iBps, iSampleFmt)
	if err != nil {
		return nil, err
	}

	// Parse GeoTIFF transform.
	originX, originY, pxSizeX, pxSizeY, err := parseGeoTransform(tags, order)
	if err != nil {
		return nil, fmt.Errorf("parse geotransform: %w", err)
	}

	g := withEdgeTolerance(gridModel{
		data:       grid,
		width:      iWidth,
		height:     iHeight,
		originX:    originX,
		originY:    originY,
		pixelSizeX: pxSizeX,
		pixelSizeY: pxSizeY,
	})

	// Parse nodata.
	if nd, ok := tags[tagGDALNoData]; ok {
		s := string(bytes.TrimRight(nd.data, "\x00"))

		var ndVal float64

		_, err := fmt.Sscanf(s, "%f", &ndVal)
		if err == nil {
			g.noData = ndVal
			g.hasNoData = true
		}
	}

	return g, nil
}

func readStrippedData(data []byte, order binary.ByteOrder, tags map[uint16]ifdEntry, compression, payloadBytes int) ([]byte, error) {
	offsets, err := getUintSlice(tags, tagStripOffsets, order)
	if err != nil {
		return nil, fmt.Errorf("strip offsets: %w", err)
	}

	counts, err := getUintSlice(tags, tagStripByteCounts, order)
	if err != nil {
		return nil, fmt.Errorf("strip byte counts: %w", err)
	}

	if len(offsets) != len(counts) {
		return nil, fmt.Errorf("strip offsets (%d) != byte counts (%d)", len(offsets), len(counts))
	}

	budget := payloadBytes + decompressionSlackBytes

	var result []byte

	for i := range offsets {
		chunk, sliceErr := sliceChunk(data, offsets[i], counts[i])
		if sliceErr != nil {
			return nil, fmt.Errorf("strip %d: %w", i, sliceErr)
		}

		decoded, decErr := decompressChunk(chunk, compression, budget-len(result))
		if decErr != nil {
			return nil, fmt.Errorf("strip %d: %w", i, decErr)
		}

		if len(result)+len(decoded) > budget {
			return nil, fmt.Errorf("strip %d: decoded pixel data exceeds the %d byte budget", i, budget)
		}

		result = append(result, decoded...)
	}

	return result, nil
}

// sliceChunk bounds-checks an attacker-controlled (offset, count) pair against
// the file before converting it to int. The comparison is done in uint64 so a
// count near 2^63 cannot become a negative int and slip past the check.
func sliceChunk(data []byte, offset, count uint64) ([]byte, error) {
	size := uint64(len(data))

	if offset > size || count > size-offset {
		return nil, fmt.Errorf("offset %d + count %d exceeds file size %d", offset, count, size)
	}

	return data[offset : offset+count], nil
}

func readTiledData(data []byte, order binary.ByteOrder, tags map[uint16]ifdEntry, imgWidth, imgHeight, bytesPerSample int) ([]byte, error) {
	rawTileW := getUint(tags, tagTileWidth, order)
	rawTileH := getUint(tags, tagTileLength, order)

	if rawTileW == 0 || rawTileH == 0 {
		return nil, errors.New("missing tile dimensions")
	}

	if rawTileW > maxRasterDimension || rawTileH > maxRasterDimension {
		return nil, fmt.Errorf("tile dimensions %dx%d exceed the per-side limit of %d", rawTileW, rawTileH, maxRasterDimension)
	}

	tileW := int(rawTileW)
	tileH := int(rawTileH)

	compression := int(getUint(tags, tagCompression, order)) //nolint:gosec // TIFF compression code bounded by uint16

	offsets, err := getUintSlice(tags, tagTileOffsets, order)
	if err != nil {
		return nil, fmt.Errorf("tile offsets: %w", err)
	}

	counts, err := getUintSlice(tags, tagTileByteCounts, order)
	if err != nil {
		return nil, fmt.Errorf("tile byte counts: %w", err)
	}

	tilesAcross := (imgWidth + tileW - 1) / tileW
	tilesDown := (imgHeight + tileH - 1) / tileH
	rowBytes := imgWidth * bytesPerSample
	// imgWidth, imgHeight and bytesPerSample all passed validateRasterGeometry,
	// so this product is bounded by maxRasterPixels * 8.
	result := make([]byte, imgHeight*rowBytes)
	tileBudget := tileW*tileH*bytesPerSample + decompressionSlackBytes

	for ty := range tilesDown {
		for tx := range tilesAcross {
			idx := ty*tilesAcross + tx

			if idx >= len(offsets) || idx >= len(counts) {
				return nil, fmt.Errorf("tile index %d out of range", idx)
			}

			chunk, sliceErr := sliceChunk(data, offsets[idx], counts[idx])
			if sliceErr != nil {
				return nil, fmt.Errorf("tile %d: %w", idx, sliceErr)
			}

			decoded, decErr := decompressChunk(chunk, compression, tileBudget)
			if decErr != nil {
				return nil, fmt.Errorf("tile %d: %w", idx, decErr)
			}

			copyTileToImage(result, decoded, tx, ty, tileW, tileH, imgWidth, imgHeight, bytesPerSample, rowBytes)
		}
	}

	return result, nil
}

// copyTileToImage copies decoded tile pixel rows into the full image buffer,
// handling edge tiles that extend beyond the image boundary.
func copyTileToImage(dst, src []byte, tx, ty, tileW, tileH, imgWidth, imgHeight, bytesPerSample, rowBytes int) {
	tileRowBytes := tileW * bytesPerSample

	for row := range tileH {
		imgRow := ty*tileH + row
		if imgRow >= imgHeight {
			break
		}

		srcStart := row * tileRowBytes
		dstStart := imgRow*rowBytes + tx*tileW*bytesPerSample
		copyLen := tileW * bytesPerSample

		if tx*tileW+tileW > imgWidth {
			copyLen = (imgWidth - tx*tileW) * bytesPerSample
		}

		if srcStart+copyLen > len(src) {
			break
		}

		copy(dst[dstStart:dstStart+copyLen], src[srcStart:srcStart+copyLen])
	}
}

// decompressChunk expands one strip or tile. limitBytes bounds the decoded
// output so that a highly compressible payload (a deflate bomb) cannot expand
// past the size the validated raster geometry accounts for.
func decompressChunk(chunk []byte, compression, limitBytes int) ([]byte, error) {
	if limitBytes < 0 {
		limitBytes = 0
	}

	switch compression {
	case compressionNone:
		return chunk, nil
	case compressionDeflate, compressionAdobeDeflate:
		r, err := zlib.NewReader(bytes.NewReader(chunk))
		if err != nil {
			return nil, fmt.Errorf("deflate init: %w", err)
		}

		defer func() { _ = r.Close() }()

		// Read one byte past the limit so an oversized stream is detectable.
		out, err := io.ReadAll(io.LimitReader(r, int64(limitBytes)+1))
		if err != nil {
			return nil, fmt.Errorf("deflate read: %w", err)
		}

		if len(out) > limitBytes {
			return nil, fmt.Errorf("deflate output exceeds the %d byte budget", limitBytes)
		}

		return out, nil
	default:
		return nil, fmt.Errorf("unsupported compression: %d", compression)
	}
}

func decodePixels(raw []byte, order binary.ByteOrder, width, height, bps, sampleFmt int) ([]float64, error) {
	// Resolving the decoder first pins bps to one of the supported widths, so
	// bytesPerSample below is at least 2. That matters: when BitsPerSample is
	// missing the tag reads back as 0, and a zero bytesPerSample turns the
	// "enough pixel data?" guard into a comparison against 0 that any width and
	// height would pass.
	decode, err := pixelDecoder(sampleFmt, bps)
	if err != nil {
		return nil, err
	}

	n := width * height
	bytesPerSample := bps / 8

	if len(raw) < n*bytesPerSample {
		return nil, fmt.Errorf("pixel data too short: got %d bytes, expected %d", len(raw), n*bytesPerSample)
	}

	grid := make([]float64, n)
	decode(grid, raw, order, n)

	return grid, nil
}

// pixelDecoder returns the sample decoder for a (sample format, bits per
// sample) pair, or an error when the combination is unsupported.
func pixelDecoder(sampleFmt, bps int) (func([]float64, []byte, binary.ByteOrder, int), error) {
	switch {
	case sampleFmt == sampleFormatFloat && bps == 32:
		return decodeFloat32, nil
	case sampleFmt == sampleFormatFloat && bps == 64:
		return decodeFloat64, nil
	case sampleFmt == sampleFormatInt && bps == 16:
		return decodeInt16, nil
	case sampleFmt == sampleFormatUInt && bps == 16:
		return decodeUint16, nil
	case sampleFmt == sampleFormatInt && bps == 32:
		return decodeInt32, nil
	case sampleFmt == sampleFormatUInt && bps == 32:
		return decodeUint32, nil
	default:
		return nil, fmt.Errorf("unsupported sample format %d with %d bits per sample", sampleFmt, bps)
	}
}

func decodeFloat32(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 4
		grid[i] = float64(math.Float32frombits(order.Uint32(raw[off : off+4])))
	}
}

func decodeFloat64(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 8
		grid[i] = math.Float64frombits(order.Uint64(raw[off : off+8]))
	}
}

func decodeInt16(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 2
		grid[i] = float64(int16(order.Uint16(raw[off : off+2]))) //nolint:gosec // intentional reinterpretation of uint16 as int16
	}
}

func decodeUint16(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 2
		grid[i] = float64(order.Uint16(raw[off : off+2]))
	}
}

func decodeInt32(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 4
		grid[i] = float64(int32(order.Uint32(raw[off : off+4]))) //nolint:gosec // intentional reinterpretation of uint32 as int32
	}
}

func decodeUint32(grid []float64, raw []byte, order binary.ByteOrder, n int) {
	for i := range n {
		off := i * 4
		grid[i] = float64(order.Uint32(raw[off : off+4]))
	}
}

func parseGeoTransform(tags map[uint16]ifdEntry, order binary.ByteOrder) (originX, originY, pixelSizeX, pixelSizeY float64, err error) {
	scaleEntry, hasScale := tags[tagModelPixelScale]
	tpEntry, hasTiepoint := tags[tagModelTiepoint]

	if !hasScale || !hasTiepoint {
		return 0, 0, 0, 0, errors.New("missing ModelPixelScale or ModelTiepoint tags")
	}

	if len(scaleEntry.data) < 16 {
		return 0, 0, 0, 0, errors.New("ModelPixelScale data too short")
	}

	pixelSizeX = math.Float64frombits(order.Uint64(scaleEntry.data[0:8]))
	pixelSizeY = math.Float64frombits(order.Uint64(scaleEntry.data[8:16]))

	if pixelSizeX <= 0 || pixelSizeY <= 0 {
		return 0, 0, 0, 0, fmt.Errorf("invalid pixel scale: %f x %f", pixelSizeX, pixelSizeY)
	}

	if len(tpEntry.data) < 48 {
		return 0, 0, 0, 0, errors.New("ModelTiepoint data too short")
	}

	// Tiepoint: [pixelI, pixelJ, pixelK, geoX, geoY, geoZ]
	pixelI := math.Float64frombits(order.Uint64(tpEntry.data[0:8]))
	pixelJ := math.Float64frombits(order.Uint64(tpEntry.data[8:16]))
	geoX := math.Float64frombits(order.Uint64(tpEntry.data[24:32]))
	geoY := math.Float64frombits(order.Uint64(tpEntry.data[32:40]))

	rasterType, err := readRasterType(tags, order)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	// The raster coordinate of the centre of pixel (0,0), in both axes.
	centre := 0.5
	if rasterType == rasterPixelIsPoint {
		centre = 0
	}

	// Origin is the pixel center of pixel (0,0), derived from the tiepoint.
	originX = geoX + (centre-pixelI)*pixelSizeX
	originY = geoY - (centre-pixelJ)*pixelSizeY

	return originX, originY, pixelSizeX, pixelSizeY, nil
}

// readRasterType answers the file's GTRasterTypeGeoKey, RasterPixelIsArea or
// RasterPixelIsPoint. A file that names none, or the undefined type 0, is
// PixelIsArea, the GeoTIFF default.
//
// A directory that cannot be read is refused, not taken for a missing one: the
// two readings are half a cell apart, and nothing downstream could tell. The CRS
// keys have no part in this: NamedEPSG reads them, and refuses nothing.
func readRasterType(tags map[uint16]ifdEntry, order binary.ByteOrder) (uint16, error) {
	entry, ok := tags[tagGeoKeyDirectory]
	if !ok {
		return rasterPixelIsArea, nil
	}

	keys, err := readGeoKeys(entry, order)
	if err != nil {
		return 0, err
	}

	key, ok := findGeoKey(keys, geoKeyGTRasterType)
	if !ok {
		return rasterPixelIsArea, nil
	}

	if key.location != 0 {
		return 0, fmt.Errorf("GTRasterTypeGeoKey has its value in tag %d, want it in the GeoKeyDirectory", key.location)
	}

	if key.count != 1 {
		return 0, fmt.Errorf("GTRasterTypeGeoKey has %d values, want 1", key.count)
	}

	return checkRasterType(key.value)
}

// geoKey is one entry of the GeoKeyDirectory. location is the tag that holds the
// key's values, or 0 when value is the only one, as it is for every key whose
// value is one SHORT.
type geoKey struct {
	id, location, count, value uint16
}

// short returns the value of a key that holds one SHORT, and false for any other.
func (k geoKey) short() (uint16, bool) {
	if k.location != 0 || k.count != 1 {
		return 0, false
	}

	return k.value, true
}

// findGeoKey returns the first key with an id.
func findGeoKey(keys []geoKey, id uint16) (geoKey, bool) {
	for _, key := range keys {
		if key.id == id {
			return key, true
		}
	}

	return geoKey{}, false
}

// readGeoKeys reads the entries of a GeoKeyDirectory, and refuses one that is
// not what its header says.
func readGeoKeys(entry ifdEntry, order binary.ByteOrder) ([]geoKey, error) {
	if entry.dataType != tiffTypeShort {
		return nil, fmt.Errorf("GeoKeyDirectory has type %d, want SHORT (%d)", entry.dataType, tiffTypeShort)
	}

	// The header and every key are one entry of four SHORTs. The length is that
	// of the bytes the tag really has, so no declared count can index past it.
	const entrySize = geoKeyEntryShorts * 2

	entries := len(entry.data) / entrySize
	if entries == 0 {
		return nil, fmt.Errorf("GeoKeyDirectory is too short for its header: %d bytes", len(entry.data))
	}

	version := order.Uint16(entry.data[0:2])
	if version != geoKeyDirectoryVersion {
		return nil, fmt.Errorf("unsupported GeoKeyDirectory version %d", version)
	}

	numKeys := int(order.Uint16(entry.data[6:8]))
	if numKeys > entries-1 {
		return nil, fmt.Errorf("GeoKeyDirectory declares %d keys but holds %d", numKeys, entries-1)
	}

	if len(entry.data)%entrySize != 0 {
		return nil, fmt.Errorf("GeoKeyDirectory is %d bytes, not whole keys of %d", len(entry.data), entrySize)
	}

	keys := make([]geoKey, numKeys)
	for i := range keys {
		raw := entry.data[(i+1)*entrySize : (i+2)*entrySize]
		keys[i] = geoKey{
			id:       order.Uint16(raw[0:2]),
			location: order.Uint16(raw[2:4]),
			count:    order.Uint16(raw[4:6]),
			value:    order.Uint16(raw[6:8]),
		}
	}

	return keys, nil
}

// checkRasterType maps a GTRasterTypeGeoKey value to the raster type it means.
func checkRasterType(value uint16) (uint16, error) {
	switch value {
	case rasterTypeUndefined, rasterPixelIsArea:
		return rasterPixelIsArea, nil
	case rasterPixelIsPoint:
		return rasterPixelIsPoint, nil
	default:
		return 0, fmt.Errorf("unsupported GTRasterTypeGeoKey value %d", value)
	}
}

// getUint reads a single unsigned integer value from an IFD entry.
func getUint(tags map[uint16]ifdEntry, tag uint16, order binary.ByteOrder) uint64 {
	e, ok := tags[tag]
	if !ok {
		return 0
	}

	return readUintValue(e, order)
}

func readUintValue(e ifdEntry, order binary.ByteOrder) uint64 {
	switch e.dataType {
	case tiffTypeShort:
		if len(e.data) >= 2 {
			return uint64(order.Uint16(e.data[:2]))
		}
	case tiffTypeLong:
		if len(e.data) >= 4 {
			return uint64(order.Uint32(e.data[:4]))
		}
	case tiffTypeLong8:
		if len(e.data) >= 8 {
			return order.Uint64(e.data[:8])
		}
	case tiffTypeByte:
		if len(e.data) >= 1 {
			return uint64(e.data[0])
		}
	}

	return 0
}

func getUintSlice(tags map[uint16]ifdEntry, tag uint16, order binary.ByteOrder) ([]uint64, error) {
	e, ok := tags[tag]
	if !ok {
		return nil, fmt.Errorf("tag %d not found", tag)
	}

	switch e.dataType {
	case tiffTypeShort, tiffTypeLong, tiffTypeLong8:
	default:
		return nil, fmt.Errorf("unsupported type %d for uint slice", e.dataType)
	}

	// e.count is attacker-controlled; bound it and confirm the entry actually
	// carries that many elements before sizing the result slice.
	if e.count > maxTagValueCount {
		return nil, fmt.Errorf("tag %d declares %d values, exceeding the limit of %d", tag, e.count, maxTagValueCount)
	}

	elemSize := typeSize(e.dataType)
	if uint64(len(e.data)) < e.count*elemSize {
		return nil, fmt.Errorf("tag %d: %d values need %d bytes, entry has %d", tag, e.count, e.count*elemSize, len(e.data))
	}

	result := make([]uint64, e.count)

	for i := range e.count {
		off := i * elemSize

		switch e.dataType {
		case tiffTypeShort:
			result[i] = uint64(order.Uint16(e.data[off : off+2]))
		case tiffTypeLong:
			result[i] = uint64(order.Uint32(e.data[off : off+4]))
		case tiffTypeLong8:
			result[i] = order.Uint64(e.data[off : off+8])
		}
	}

	return result, nil
}
