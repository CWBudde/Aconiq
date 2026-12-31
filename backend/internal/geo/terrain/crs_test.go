package terrain

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

// crsKeys is a GeoKeyDirectory of keys whose value the entry holds itself.
func crsKeys(idsAndValues ...uint16) []uint16 {
	keys := []uint16{1, 1, 0, uint16(len(idsAndValues) / 2)}
	for i := 0; i < len(idsAndValues); i += 2 {
		keys = append(keys, idsAndValues[i], 0, 1, idsAndValues[i+1])
	}

	return keys
}

// crsSpec is a small raster that carries the given GeoKeyDirectory.
func crsSpec(geoKeys []uint16) tiffSpec {
	return tiffSpec{
		width: 2, height: 2,
		bitsPerSample: 32, sampleFormat: sampleFormatFloat,
		pixels:     make([]byte, 16),
		pixelSizeX: 10, pixelSizeY: 10,
		geoKeys: geoKeys, omitGeoKeys: geoKeys == nil,
	}
}

func assertNamedEPSG(t *testing.T, data []byte, want int) {
	t.Helper()

	code, named := NamedEPSG(data)
	if code != want || named != (want != 0) {
		t.Errorf("NamedEPSG() = %d, %v, want %d, %v", code, named, want, want != 0)
	}
}

// Which key counts. A name that is given is the whole CRS of the raster: a base
// CRS, a placeholder and a code that is no EPSG code are not names of it.
func TestNamedEPSG(t *testing.T) {
	t.Parallel()

	const (
		model      = 1024
		geographic = 2048
		projected  = 3072
	)

	cases := []struct {
		name string
		keys []uint16
		want int
	}{
		{"projected", crsKeys(model, 1, projected, 25832), 25832},
		{"projected with its base CRS", crsKeys(model, 1, geographic, 4258, projected, 25832), 25832},
		{"projected without its key", crsKeys(model, 1, geographic, 4258), 0},
		{"projected and user-defined", crsKeys(model, 1, geographic, 4258, projected, 32767), 0},
		{"projected and undefined", crsKeys(model, 1, geographic, 4258, projected, 0), 0},
		{"geographic", crsKeys(model, 2, geographic, 4326), 4326},
		{"geographic with a projected key", crsKeys(model, 2, geographic, 4326, projected, 25832), 4326},
		{"geographic without its key", crsKeys(model, 2, projected, 25832), 0},
		{"geographic and user-defined", crsKeys(model, 2, geographic, 32767), 0},
		{"no model type, projected", crsKeys(geographic, 4258, projected, 25832), 25832},
		{"no model type, geographic", crsKeys(geographic, 4326), 4326},
		{"no model type, projected but user-defined", crsKeys(geographic, 4258, projected, 32767), 0},
		{"no model type, projected by its parameters", crsKeys(geographic, 4258, 3075, 1), 0},
		{"no model type, projected by its unit", crsKeys(geographic, 4258, 3076, 9001), 0},
		{"no model type, geographic with a vertical CRS", crsKeys(geographic, 4326, 4096, 7837), 4326},
		{"geocentric", crsKeys(model, 3, geographic, 4978), 0},
		{"undefined model type", crsKeys(model, 0, projected, 25832), 0},
		{"user-defined model type", crsKeys(model, 32767, projected, 25832), 0},
		{"unknown to this build", crsKeys(model, 1, projected, 2056), 2056},
		{"the last EPSG code", crsKeys(model, 1, projected, 32766), 32766},
		{"a private code", crsKeys(model, 1, projected, 32768), 0},
		{"a reserved code", crsKeys(model, 1, projected, 1023), 0},
		{"no keys", crsKeys(), 0},
		{"no directory", nil, 0},
		{"projected key with its value elsewhere", []uint16{1, 1, 0, 2, model, 0, 1, 1, projected, 34736, 1, 25832}, 0},
		{"projected key of two values", []uint16{1, 1, 0, 2, model, 0, 1, 1, projected, 0, 2, 25832}, 0},
		{"model type with its value elsewhere", []uint16{1, 1, 0, 2, model, 34736, 1, 1, projected, 0, 1, 25832}, 0},
		{"unknown version", []uint16{2, 1, 0, 2, model, 0, 1, 1, projected, 0, 1, 25832}, 0},
		{"more keys declared than there are", []uint16{1, 1, 0, 3, model, 0, 1, 1, projected, 0, 1, 25832}, 0},
		{"a header cut short", []uint16{1, 1, 0}, 0},
		{"a key cut short", []uint16{1, 1, 0, 1, projected, 0, 1, 25832, projected}, 0},
	}

	for _, testCase := range cases {
		for _, layout := range []struct{ bigEndian, bigTIFF bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
			t.Run(fmt.Sprintf("%s/bigEndian=%v,bigTIFF=%v", testCase.name, layout.bigEndian, layout.bigTIFF), func(t *testing.T) {
				t.Parallel()

				spec := crsSpec(testCase.keys)
				spec.bigEndian, spec.bigTIFF = layout.bigEndian, layout.bigTIFF
				assertNamedEPSG(t, buildGeoTIFF(t, spec), testCase.want)
			})
		}
	}
}

// Only the tags are read: a file whose raster Load refuses still names its CRS,
// and one that is no TIFF names none.
func TestNamedEPSGReadsNoRaster(t *testing.T) {
	t.Parallel()

	spec := crsSpec(crsKeys(1024, 1, 3072, 31467))
	spec.omitTiepoint = true
	data := buildGeoTIFF(t, spec)

	_, err := LoadFromBytes(data)
	if err == nil {
		t.Fatal("the raster was loaded without its place")
	}

	assertNamedEPSG(t, data, 31467)

	for _, noTIFF := range [][]byte{nil, []byte("nope"), []byte("II*\x00\xff\xff\xff\xff"), data[:len(data)/2]} {
		assertNamedEPSG(t, noTIFF, 0)
	}
}

// countingReader counts the bytes read of a file.
type countingReader struct {
	*bytes.Reader

	read int
}

func (r *countingReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.Reader.ReadAt(p, off)
	r.read += n

	return n, err
}

// The raster of a survey can be gigabytes. None of it is read, nor the value of
// any tag but the GeoKeyDirectory.
func TestNamedEPSGInReadsOnlyTheTags(t *testing.T) {
	t.Parallel()

	spec := crsSpec(crsKeys(1024, 1, 3072, 25832))
	spec.width, spec.height = 512, 512
	spec.pixels = make([]byte, 512*512*4)
	data := buildGeoTIFF(t, spec)

	file := &countingReader{Reader: bytes.NewReader(data)}
	if code, _ := NamedEPSGIn(file, int64(len(data))); code != 25832 {
		t.Fatalf("NamedEPSGIn() = %d, want 25832", code)
	}

	if file.read > 1000 {
		t.Errorf("read %d bytes of %d", file.read, len(data))
	}
}

// A file that ends before the size it was said to have names no CRS.
func TestNamedEPSGInSurvivesAFailedRead(t *testing.T) {
	t.Parallel()

	data := buildGeoTIFF(t, crsSpec(crsKeys(1024, 1, 3072, 25832)))
	for cut := range data {
		_, _ = NamedEPSGIn(bytes.NewReader(data[:cut]), int64(len(data)))
	}

	if code, named := NamedEPSGIn(bytes.NewReader(nil), int64(len(data))); named {
		t.Errorf("NamedEPSGIn() = %d of an empty file", code)
	}
}

// A file with two directories is read by the last, as its raster is.
func TestNamedEPSGReadsTheLastDirectory(t *testing.T) {
	t.Parallel()

	writer := &tiffWriter{order: binary.LittleEndian}
	writer.addGeoKeys(crsKeys(1024, 1, 3072, 25832))
	writer.addGeoKeys(crsKeys(1024, 1, 3072, 31467))
	assertNamedEPSG(t, writer.bytes(), 31467)
}

// A directory whose tag has another type than SHORT is no directory.
func TestNamedEPSGNeedsShorts(t *testing.T) {
	t.Parallel()

	keys := crsKeys(1024, 1, 3072, 25832)
	raw := make([]byte, 2*len(keys))

	for i, key := range keys {
		binary.LittleEndian.PutUint16(raw[2*i:], key)
	}

	directory := ifdEntry{tag: tagGeoKeyDirectory, dataType: tiffTypeShort, data: raw}
	if code, _ := namedEPSG(directory, binary.LittleEndian); code != 25832 {
		t.Fatalf("namedEPSG() = %d, want 25832", code)
	}

	directory.dataType = tiffTypeByte
	if code, named := namedEPSG(directory, binary.LittleEndian); named {
		t.Errorf("namedEPSG() = %d for a directory of bytes, want none", code)
	}
}

// Whatever a CRS key says, the raster loads as it did before the keys were
// read, and to the same cells.
func TestACRSKeyNeverDecidesWhetherARasterLoads(t *testing.T) {
	t.Parallel()

	plain, err := LoadFromBytes(buildGeoTIFF(t, crsSpec(nil)))
	if err != nil {
		t.Fatal(err)
	}

	for name, keys := range map[string][]uint16{
		"user-defined":           crsKeys(1024, 1, 3072, 32767),
		"value elsewhere":        {1, 1, 0, 2, 1024, 34736, 1, 1, 3072, 34736, 3, 25832},
		"unknown model type":     crsKeys(1024, 99, 3072, 1),
		"unknown to this build":  crsKeys(1024, 1, 3072, 2056),
		"geographic coordinates": crsKeys(1024, 2, 2048, 4326),
	} {
		model, err := LoadFromBytes(buildGeoTIFF(t, crsSpec(keys)))
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		if model.Info() != plain.Info() {
			t.Errorf("%s: Info() = %+v, want %+v", name, model.Info(), plain.Info())
		}
	}
}
