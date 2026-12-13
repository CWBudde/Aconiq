package soundplanimport

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const (
	dgmHeaderValueCount  = 8
	dgmVertexCountIndex  = 3
	dgmVertexBlockOffset = 100
	dgmVertexRecordSize  = 24
)

// DGMData holds one parsed SoundPLAN digital ground model file.
type DGMData struct {
	SourceFile   string
	HeaderValues [dgmHeaderValueCount]uint32
	Points       []ElevationPoint
}

// ParseDGMFile reads one SoundPLAN RDGM*.dgm binary and extracts the verified
// vertex table used for terrain samples.
func ParseDGMFile(path string) (*DGMData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("soundplan: read dgm: %w", err)
	}

	return parseDGMData(filepath.Base(path), data)
}

func parseDGMData(sourceFile string, data []byte) (*DGMData, error) {
	if len(data) < dgmVertexBlockOffset {
		return nil, errors.New("soundplan: dgm: file too short for header and vertex table")
	}

	dgm := &DGMData{SourceFile: sourceFile}
	for i := range dgm.HeaderValues {
		dgm.HeaderValues[i] = readU32(data, i*4)
	}

	declaredCount := dgm.HeaderValues[dgmVertexCountIndex]
	if declaredCount == 0 {
		return nil, errors.New("soundplan: dgm: missing vertex count in header")
	}

	// In uint64, because the count is whatever the file says: an int is 32 bits
	// wide on some targets, and there the size of the table could wrap to one
	// that fits.
	vertexBlockEnd := dgmVertexBlockOffset + uint64(declaredCount)*dgmVertexRecordSize
	if vertexBlockEnd > uint64(len(data)) {
		return nil, fmt.Errorf("soundplan: dgm: vertex table truncated: need %d bytes, got %d", vertexBlockEnd, len(data))
	}

	vertexCount := int(declaredCount)

	dgm.Points = make([]ElevationPoint, 0, vertexCount)
	for i := range vertexCount {
		off := dgmVertexBlockOffset + i*dgmVertexRecordSize

		point := ElevationPoint{
			X: readF64(data, off),
			Y: readF64(data, off+8),
			Z: float64(readF32(data, off+16)),
		}
		if !isFinitePoint(point.X, point.Y, point.Z) {
			return nil, fmt.Errorf("soundplan: dgm: vertex %d has a coordinate that is not finite", i+1)
		}

		dgm.Points = append(dgm.Points, point)
	}

	return dgm, nil
}

func readF32(data []byte, off int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(data[off:]))
}
