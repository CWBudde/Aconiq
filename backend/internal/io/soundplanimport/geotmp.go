package soundplanimport

import (
	"fmt"
	"math"
	"os"
)

// Object type codes for terrain data in GeoTmp.geo.
const (
	objTypeElevPoint = 0x040b // single elevation point (Höhenpunkt)
	objTypeContour   = 0x040a // elevation contour line (Höhenlinie)
	objTypeTerrain   = 0x046e // additional terrain break line (Böschung etc.)
)

// ElevationPoint holds a single terrain elevation sample.
type ElevationPoint struct {
	X float64
	Y float64
	Z float64
}

// ContourLine holds an elevation contour polyline.
type ContourLine struct {
	Points []Point3D
}

// TerrainSource is the kind of file a project's elevations were read from.
type TerrainSource string

// The terrain sources, best first. The values are the names the import report
// uses.
const (
	TerrainSourceNone      TerrainSource = ""
	TerrainSourceGeoTmp    TerrainSource = "GeoTmp.geo"
	TerrainSourceHoehenTxt TerrainSource = "Höhen.txt"
	TerrainSourceDGM       TerrainSource = ".dgm"
)

// TerrainData holds the elevations of a SoundPLAN project. Exactly one source
// gives its terrain, the one Source names; SourceGeometry answers what it holds.
type TerrainData struct {
	// Source and SourceFile name the source and its file. LoadTerrainData sets
	// them; both are empty when the project holds no usable terrain.
	Source     TerrainSource
	SourceFile string

	// ElevationPoints and ContourLines come from GeoTmp.geo or Höhen.txt.
	ElevationPoints []ElevationPoint
	ContourLines    []ContourLine

	// DGMFiles are the ground models that could be read. They are the terrain
	// only if Source is TerrainSourceDGM, and then there is one. Beside a
	// better source they are kept for information.
	DGMFiles []DGMData

	// UnresolvedDGMFiles names the ground models, sorted, when there are
	// several and no better source. Nothing in them says whether they are tiles
	// of one terrain or versions of it, so none is read and Source is empty.
	UnresolvedDGMFiles []string

	// Unusable are the better sources that are there but could not be used.
	Unusable []UnusableTerrainSource

	// LeftOutHeights counts the elevations of the source that were left out
	// because no ground lies there, see MinGroundHeightM. LoadTerrainData
	// leaves them out; what ParseGeoTmpFile answers still has them.
	LeftOutHeights int

	Warnings []string
}

// SourceGeometry returns the points and lines of the source Source names, and
// nothing if it names none.
func (terrain *TerrainData) SourceGeometry() ([]ElevationPoint, []ContourLine) {
	switch terrain.Source {
	case TerrainSourceGeoTmp, TerrainSourceHoehenTxt:
		return terrain.ElevationPoints, terrain.ContourLines
	case TerrainSourceDGM:
		return terrain.DGMFiles[0].Points, nil
	case TerrainSourceNone:
	}

	return nil, nil
}

// ParseGeoTmpFile reads a SoundPlan GeoTmp.geo binary file and extracts
// terrain elevation points and contour lines. It refuses a file in which one of
// them has a coordinate that is not finite, and leaves Source to the caller.
func ParseGeoTmpFile(path string) (*TerrainData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("soundplan: read geotmp: %w", err)
	}

	terrain := parseGeoTmpData(data)

	err = terrain.checkFinite()
	if err != nil {
		return nil, fmt.Errorf("soundplan: geotmp: %w", err)
	}

	return terrain, nil
}

// checkFinite refuses elevations with a coordinate that is NaN or infinite. It
// says which one by its position and not by its value: the message reaches the
// log, and a project's coordinates must not.
func (terrain *TerrainData) checkFinite() error {
	for i, point := range terrain.ElevationPoints {
		if !isFinitePoint(point.X, point.Y, point.Z) {
			return fmt.Errorf("elevation point %d has a coordinate that is not finite", i+1)
		}
	}

	for i, line := range terrain.ContourLines {
		for j, point := range line.Points {
			if !isFinitePoint(point.X, point.Y, point.Z) {
				return fmt.Errorf("point %d of line %d has a coordinate that is not finite", j+1, i+1)
			}
		}
	}

	return nil
}

func isFinitePoint(x, y, z float64) bool {
	for _, v := range [...]float64{x, y, z} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}

	return true
}

// tmpParser holds state during terrain file parsing.
type tmpParser struct {
	data      []byte
	result    TerrainData
	groupType uint32
	points    []Point3D
}

func parseGeoTmpData(data []byte) *TerrainData {
	p := &tmpParser{
		data:   data,
		result: TerrainData{ElevationPoints: make([]ElevationPoint, 0, 1024)},
	}
	i := 0

	for i < len(data)-6 {
		if data[i] != ':' {
			i++

			continue
		}

		switch {
		case data[i+1] == 'O' && data[i+2] == '&':
			i = p.handleObjectGroup(i)
		case data[i+1] == 'G' && data[i+2] == ' ':
			i = p.handlePoint(i)
		default:
			i++
		}
	}

	p.flushGroup()

	return &p.result
}

func (p *tmpParser) handleObjectGroup(i int) int {
	p.flushGroup()

	hdrEnd := i + 3 + 3 + 4 + 28
	if hdrEnd > len(p.data) {
		return i + 3
	}

	p.groupType = readU32(p.data, i+6)
	p.points = p.points[:0]

	return hdrEnd
}

func (p *tmpParser) handlePoint(i int) int {
	recEnd := i + 6 + 32
	if recEnd > len(p.data) {
		return i + 3
	}

	off := i + 6

	p.points = append(p.points, Point3D{
		X: readF64(p.data, off),
		Y: readF64(p.data, off+8),
		Z: readF64(p.data, off+16),
	})

	return recEnd
}

func (p *tmpParser) flushGroup() {
	if len(p.points) == 0 {
		return
	}

	switch p.groupType {
	case objTypeElevPoint:
		// Single-point groups: each group has exactly 1 elevation point.
		p.result.ElevationPoints = append(p.result.ElevationPoints, ElevationPoint(p.points[0]))

	case objTypeContour, objTypeTerrain:
		pts := make([]Point3D, len(p.points))
		copy(pts, p.points)

		p.result.ContourLines = append(p.result.ContourLines, ContourLine{Points: pts})
	}

	p.points = p.points[:0]
}
