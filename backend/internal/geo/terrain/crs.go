package terrain

import (
	"bytes"
	"encoding/binary"
	"io"
	"slices"
)

// The GeoKeys that name a raster's CRS. GTModelTypeGeoKey says which of the
// other two holds it: ProjectedCSTypeGeoKey for a projected CRS,
// GeographicTypeGeoKey for a geographic one. The latter may also stand in a
// projected file, for the CRS the projection starts from.
const (
	geoKeyGTModelType    = 1024
	geoKeyGeographicType = 2048
	geoKeyProjectedCS    = 3072
	// The keys from geoKeyProjectedCS up to here describe a projected CRS: its
	// citation, projection, unit and parameters.
	maxProjectedCSKey = 4095

	modelTypeProjected  = 1
	modelTypeGeographic = 2

	// The range GeoTIFF has for EPSG codes (OGC 19-008r4, requirements 12.4 and 13.4). 0 is undefined,
	// below it is reserved, 32767 is user-defined and above it is private.
	minGeoKeyEPSG = 1024
	maxGeoKeyEPSG = 32766

	// A directory can declare no more: a header and as many keys as a SHORT
	// counts, of eight bytes each.
	maxGeoKeyDirectorySize = (1 + 65535) * geoKeyEntryShorts * 2
)

// NamedEPSG returns the EPSG code of the CRS a GeoTIFF names, and false when it
// names none. It reads the tags only, not the raster.
//
// It has no error on purpose. A file that is no TIFF, a key that cannot be read
// and a CRS that is user-defined all name none, and none of that decides whether
// Load accepts the file: rasters were stored before anybody read these keys, and
// they have to load as they did.
func NamedEPSG(data []byte) (int, bool) {
	return NamedEPSGIn(bytes.NewReader(data), int64(len(data)))
}

// NamedEPSGIn is NamedEPSG for a file of size bytes that is not in memory: a
// survey's raster can be gigabytes. Of it, only the tags are read. A read that
// fails names none, too.
func NamedEPSGIn(r io.ReaderAt, size int64) (int, bool) {
	if size < 0 {
		return 0, false
	}

	order, entries, err := readTags(r, uint64(size))
	if err != nil {
		return 0, false
	}

	// The last entry of a tag counts, as it does for the raster.
	for _, entry := range slices.Backward(entries) {
		if entry.tag != tagGeoKeyDirectory {
			continue
		}

		if entry.data == nil {
			if entry.size > maxGeoKeyDirectorySize {
				return 0, false
			}

			entry.data, err = readRange(r, entry.offset, entry.size)
			if err != nil {
				return 0, false
			}
		}

		return namedEPSG(entry, order)
	}

	return 0, false
}

// namedEPSG is NamedEPSG over the GeoKeyDirectory.
func namedEPSG(directory ifdEntry, order binary.ByteOrder) (int, bool) {
	keys, err := readGeoKeys(directory, order)
	if err != nil {
		return 0, false
	}

	// Never the base CRS of a projected raster: in degrees, it would put the
	// file's metres anywhere.
	crsKey := geoKeyProjectedCS

	if modelType, ok := findGeoKey(keys, geoKeyGTModelType); ok {
		switch value, _ := modelType.short(); value {
		case modelTypeProjected:
		case modelTypeGeographic:
			crsKey = geoKeyGeographicType
		default:
			return 0, false
		}
	} else if !slices.ContainsFunc(keys, geoKey.describesProjection) {
		crsKey = geoKeyGeographicType
	}

	key, ok := findGeoKey(keys, uint16(crsKey))
	if !ok {
		return 0, false
	}

	code, ok := key.short()
	if !ok || code < minGeoKeyEPSG || code > maxGeoKeyEPSG {
		return 0, false
	}

	return int(code), true
}

// describesProjection says that a key belongs to a projected CRS, one defined by
// its parameters included. A file with such a key is in metres even when it names
// no more than its base CRS.
func (k geoKey) describesProjection() bool {
	return k.id >= geoKeyProjectedCS && k.id <= maxProjectedCSKey
}
