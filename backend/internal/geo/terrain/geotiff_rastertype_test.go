package terrain

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

// The tests in this file are about where a raster's cells are: whether the
// tie point names the centre of its pixel or the pixel's upper-left corner,
// which the GTRasterTypeGeoKey says and which is half a cell of difference.

// The surface every raster below samples: a plane that slopes differently in
// X and Y, so that a shift along either axis, in either direction, shows. Its
// coefficients and the cell sizes are powers of two, so nothing rounds.
func rasterTypePlane(x, y float64) float64 {
	return 100 + x/64 - y/16
}

const (
	rasterTypeWidth  = 5
	rasterTypeHeight = 4

	// Not square: a half cell taken from the wrong axis must show.
	rasterTypeCellX = 8.0
	rasterTypeCellY = 2.0

	// The centre of pixel (0,0).
	rasterTypeCentreX = 1004.0
	rasterTypeCentreY = 2007.0
)

// rasterTypeBounds is the outer edge of the cells, half a cell beyond the
// outermost centres.
func rasterTypeBounds() [4]float64 {
	return [4]float64{1000, 2000, 1040, 2008}
}

// rasterTypeSpec is the plane sampled at the cell centres, as float64.
func rasterTypeSpec(order binary.ByteOrder) tiffSpec {
	values := make([]float64, 0, rasterTypeWidth*rasterTypeHeight)

	for row := range rasterTypeHeight {
		for col := range rasterTypeWidth {
			values = append(values, rasterTypePlane(
				rasterTypeCentreX+float64(col)*rasterTypeCellX,
				rasterTypeCentreY-float64(row)*rasterTypeCellY,
			))
		}
	}

	return tiffSpec{
		width: rasterTypeWidth, height: rasterTypeHeight,
		bitsPerSample: 64,
		sampleFormat:  sampleFormatFloat,
		pixels: encodeSamples(order, values, 8, func(o binary.ByteOrder, b []byte, v float64) {
			o.PutUint64(b, math.Float64bits(v))
		}),
		bigEndian:  order == binary.BigEndian,
		pixelSizeX: rasterTypeCellX, pixelSizeY: rasterTypeCellY,
	}
}

// asArea describes the raster by the upper-left corner of pixel (i, j).
func asArea(spec tiffSpec, i, j float64) tiffSpec {
	spec.geoKeys = rasterTypeKeys(rasterPixelIsArea)
	spec.tiepoint = []float64{
		i, j, 0,
		rasterTypeCentreX + (i-0.5)*rasterTypeCellX,
		rasterTypeCentreY - (j-0.5)*rasterTypeCellY,
		0,
	}

	return spec
}

// asPoint describes the same raster by the centre of pixel (i, j).
func asPoint(spec tiffSpec, i, j float64) tiffSpec {
	spec.geoKeys = rasterTypeKeys(rasterPixelIsPoint)
	spec.tiepoint = []float64{
		i, j, 0,
		rasterTypeCentreX + i*rasterTypeCellX,
		rasterTypeCentreY - j*rasterTypeCellY,
		0,
	}

	return spec
}

// assertOnPlane checks the model's extent, its cells, and its elevations off
// the centres too, against the plane's formula.
func assertOnPlane(t *testing.T, data []byte) {
	t.Helper()

	model, err := LoadFromBytes(data)
	if err != nil {
		t.Fatalf("LoadFromBytes: %v", err)
	}

	if model.Bounds() != rasterTypeBounds() {
		t.Errorf("Bounds() = %v, want %v", model.Bounds(), rasterTypeBounds())
	}

	if model.Info().Bounds != rasterTypeBounds() {
		t.Errorf("Info().Bounds = %v, want %v", model.Info().Bounds, rasterTypeBounds())
	}

	cells := 0

	err = EachCell(model, func(x, y, z float64) error {
		cells++

		if z != rasterTypePlane(x, y) {
			t.Errorf("cell at (%v, %v) holds %v, want %v", x, y, z, rasterTypePlane(x, y))
		}

		return nil
	})
	if err != nil {
		t.Fatalf("EachCell: %v", err)
	}

	if cells != rasterTypeWidth*rasterTypeHeight {
		t.Errorf("EachCell visited %d cells, want %d", cells, rasterTypeWidth*rasterTypeHeight)
	}

	// Quarter-cell steps between the outermost centres, where the bilinear
	// interpolation of a plane is the plane.
	for stepY := range 4*(rasterTypeHeight-1) + 1 {
		for stepX := range 4*(rasterTypeWidth-1) + 1 {
			x := rasterTypeCentreX + float64(stepX)*rasterTypeCellX/4
			y := rasterTypeCentreY - float64(stepY)*rasterTypeCellY/4

			got, ok := model.ElevationAt(x, y)
			if !ok {
				t.Fatalf("(%v, %v) is outside the raster", x, y)
			}

			if got != rasterTypePlane(x, y) {
				t.Fatalf("elevation at (%v, %v) = %v, want %v", x, y, got, rasterTypePlane(x, y))
			}
		}
	}
}

// A PixelIsArea and a PixelIsPoint file of one surface are one surface, in
// every layout the loader reads and for a tie point on any pixel.
func TestLoadFromBytesPlacesTheCellsByTheRasterType(t *testing.T) {
	t.Parallel()

	layouts := []struct {
		name  string
		apply func(tiffSpec) tiffSpec
	}{
		{name: "one strip", apply: func(s tiffSpec) tiffSpec { return s }},
		{name: "strips", apply: func(s tiffSpec) tiffSpec { s.stripRows = 3; return s }},
		{name: "tiles", apply: func(s tiffSpec) tiffSpec { s.tileWidth, s.tileHeight = 2, 3; return s }},
		{name: "deflated tiles", apply: func(s tiffSpec) tiffSpec {
			s.tileWidth, s.tileHeight, s.deflate = 2, 3, true

			return s
		}},
	}

	types := []struct {
		name  string
		apply func(tiffSpec, float64, float64) tiffSpec
	}{
		{name: "area", apply: asArea},
		{name: "point", apply: asPoint},
	}

	// (2, 1) is a pixel inside the raster; (5, 4) is its lower-right corner,
	// one past the last pixel; (0.5, 0.5) is the centre of the first pixel
	// when the raster space is PixelIsArea.
	tiepoints := [][2]float64{{0, 0}, {2, 1}, {5, 4}, {0.5, 0.5}}

	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, bigTIFF := range []bool{false, true} {
			for _, layout := range layouts {
				for _, rasterType := range types {
					name := strings.Join([]string{
						order.String(), map[bool]string{false: "TIFF", true: "BigTIFF"}[bigTIFF], layout.name, rasterType.name,
					}, "/")

					t.Run(name, func(t *testing.T) {
						t.Parallel()

						spec := layout.apply(rasterTypeSpec(order))
						spec.bigTIFF = bigTIFF

						for _, tie := range tiepoints {
							assertOnPlane(t, buildGeoTIFF(t, rasterType.apply(spec, tie[0], tie[1])))
						}
					})
				}
			}
		}
	}
}

// A file that does not say reads as PixelIsArea, the GeoTIFF default. All of
// these are ways of not saying.
func TestLoadFromBytesReadsAFileWithoutARasterTypeAsPixelIsArea(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		apply func(tiffSpec) tiffSpec
	}{
		{name: "no directory", apply: func(s tiffSpec) tiffSpec { s.omitGeoKeys = true; return s }},
		{name: "no keys", apply: func(s tiffSpec) tiffSpec { s.geoKeys = []uint16{1, 1, 0, 0}; return s }},
		{name: "other keys only", apply: func(s tiffSpec) tiffSpec {
			// The value 2 is ModelTypeGeographic here, not a raster type.
			s.geoKeys = []uint16{1, 1, 0, 2, 1024, 0, 1, 2, 2048, 0, 1, 4326}

			return s
		}},
		{name: "undefined", apply: func(s tiffSpec) tiffSpec {
			s.geoKeys = rasterTypeKeys(rasterTypeUndefined)

			return s
		}},
		// What lies behind the declared keys is not a key.
		{name: "beyond the key count", apply: func(s tiffSpec) tiffSpec {
			s.geoKeys = []uint16{1, 1, 0, 1, 1024, 0, 1, 1, geoKeyGTRasterType, 0, 1, rasterPixelIsPoint}

			return s
		}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			for _, bigTIFF := range []bool{false, true} {
				spec := testCase.apply(asArea(rasterTypeSpec(binary.LittleEndian), 0, 0))
				spec.bigTIFF = bigTIFF

				assertOnPlane(t, buildGeoTIFF(t, spec))
			}
		})
	}
}

// The raster type is found among the other keys a real file carries, in
// whatever place, and the others are not read: an ASCII or double key points
// into another tag.
func TestLoadFromBytesFindsTheRasterTypeAmongOtherKeys(t *testing.T) {
	t.Parallel()

	spec := asPoint(rasterTypeSpec(binary.LittleEndian), 0, 0)
	spec.geoKeys = []uint16{
		1, 1, 0, 4,
		1024, 0, 1, 1,
		geoKeyGTRasterType, 0, 1, rasterPixelIsPoint,
		1026, 34737, 22, 0,
		3072, 0, 1, 25832,
	}

	assertOnPlane(t, buildGeoTIFF(t, spec))
}

// A directory that cannot be read is refused rather than taken as silent: the
// answer it hides is worth half a cell.
func TestLoadFromBytesRefusesAMalformedGeoKeyDirectory(t *testing.T) {
	t.Parallel()

	const rasterTypeGeoKey = "GTRasterTypeGeoKey"

	cases := []struct {
		name  string
		keys  []uint16
		wants string
	}{
		{name: "empty", keys: []uint16{}, wants: "too short"},
		{name: "header cut short", keys: []uint16{1, 1, 0}, wants: "too short"},
		{name: "unknown version", keys: []uint16{2, 1, 0, 1, geoKeyGTRasterType, 0, 1, 1}, wants: "version 2"},
		{name: "one key declared, none present", keys: []uint16{1, 1, 0, 1}, wants: "declares 1 keys"},
		{name: "last key cut short", keys: []uint16{1, 1, 0, 2, 1024, 0, 1, 1, geoKeyGTRasterType, 0, 1}, wants: "declares 2 keys"},
		{name: "most keys a SHORT can declare", keys: []uint16{1, 1, 0, 65535, geoKeyGTRasterType, 0, 1, 1}, wants: "declares 65535 keys"},
		{name: "half a key behind the declared ones", keys: []uint16{1, 1, 0, 1, geoKeyGTRasterType, 0, 1, 1, 1024, 0}, wants: "not whole keys"},
		{name: "header and a stray SHORT", keys: []uint16{1, 1, 0, 0, 1}, wants: "not whole keys"},
		{name: "raster type without a value", keys: []uint16{1, 1, 0, 1, geoKeyGTRasterType, 0, 0, 1}, wants: rasterTypeGeoKey + " has 0 values"},
		{name: "two raster types", keys: []uint16{1, 1, 0, 1, geoKeyGTRasterType, 0, 2, 1}, wants: rasterTypeGeoKey + " has 2 values"},
		{name: "value in another tag", keys: []uint16{1, 1, 0, 1, geoKeyGTRasterType, 34736, 1, 1}, wants: rasterTypeGeoKey},
		{name: "unknown raster type", keys: rasterTypeKeys(3), wants: rasterTypeGeoKey},
		{name: "user-defined raster type", keys: rasterTypeKeys(32767), wants: rasterTypeGeoKey},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			for _, bigTIFF := range []bool{false, true} {
				spec := asArea(rasterTypeSpec(binary.LittleEndian), 0, 0)
				spec.geoKeys = testCase.keys
				spec.bigTIFF = bigTIFF

				assertParseError(t, buildGeoTIFF(t, spec), testCase.wants)
			}
		})
	}
}

// The directory is an array of SHORTs. Read as anything else its entries
// would not line up, so another type is refused even when the bytes fit.
func TestLoadFromBytesRefusesAGeoKeyDirectoryOfAnotherType(t *testing.T) {
	t.Parallel()

	data := buildGeoTIFF(t, asArea(rasterTypeSpec(binary.LittleEndian), 0, 0))

	for _, dtype := range []uint16{0, tiffTypeByte, 2, tiffTypeLong, 8} {
		spec := asArea(rasterTypeSpec(binary.LittleEndian), 0, 0)

		patched := patchTagType(t, data, tagGeoKeyDirectory, dtype, uint32(len(spec.geoKeys)/2))
		assertParseError(t, patched, "GeoKeyDirectory has type")
	}
}

// patchTagType rewrites the type and the element count of one IFD entry in a
// little-endian classic TIFF built by buildGeoTIFF.
func patchTagType(t *testing.T, data []byte, tag, dtype uint16, count uint32) []byte {
	t.Helper()

	out := patchTagCount(t, data, tag, count)
	order := binary.LittleEndian

	ifdOffset := int(order.Uint32(out[4:8]))

	for pos := ifdOffset + 2; ; pos += 12 {
		if order.Uint16(out[pos:]) == tag {
			order.PutUint16(out[pos+2:], dtype)

			return out
		}
	}
}
