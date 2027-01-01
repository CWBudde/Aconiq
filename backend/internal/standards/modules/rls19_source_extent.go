package modules

import (
	"strings"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

// rls19GridPoints collects what an rls19-road run lays its automatic grid
// around: each road's line where its lanes put it, which is not where it is
// drawn (RoadSource.EffectiveCenterline), and every vertex of each Parkplatz.
//
// The run, the scene a browser run asks for and the run dialog's preview all
// collect their points here, so none of them can lay its grid over another
// line.
func rls19GridPoints(sources []rls19road.RoadSource, parkingExtent []geo.Point2D) []geo.Point2D {
	points := make([]geo.Point2D, 0, len(sources)*2+len(parkingExtent))
	for _, source := range sources {
		points = append(points, source.EffectiveCenterline()...)
	}

	return append(points, parkingExtent...)
}

// SourceExtent is the extent the run's automatic grid is padded from when the
// model has no calculation area. The second result is false when there is none.
func (s RLS19RoadScene) SourceExtent() (geo.BBox, bool) {
	return geo.BBoxFromPoints(rls19GridPoints(s.Sources, s.parkingExtent))
}

// RLS19DraftSourceExtent is RLS19RoadScene.SourceExtent of a model that may
// not be ready to run. For one ExtractRLS19RoadScene accepts it is the same
// extent, to the bit.
//
// The run dialog previews the grid while a road still lacks a surface or a
// Parkplatz its number of spaces, so nothing is refused here: a position that
// cannot be read is skipped, and a lane count the run refuses offsets nothing.
// It covers every source it is handed, rail included, so the caller leaves out
// what the run leaves out, as it does for the scene.
func RLS19DraftSourceExtent(model modelgeojson.Model) (geo.BBox, bool) {
	var (
		sources []rls19road.RoadSource
		parking []geo.Point2D
	)

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindSource {
			continue
		}

		if strings.ToLower(strings.TrimSpace(feature.SourceType)) == modelgeojson.SourceTypeArea {
			for _, ring := range readableLines(feature.Coordinates) {
				parking = append(parking, ring...)
			}

			continue
		}

		sources = append(sources, rls19DraftLines(feature)...)
	}

	return geo.BBoxFromPoints(rls19GridPoints(sources, parking))
}

// rls19DraftLines reads the lines of a road, and of each its lane count: its
// directional sources where it lists any, and otherwise its geometry.
func rls19DraftLines(feature modelgeojson.Feature) []rls19road.RoadSource {
	entries, ok := feature.Properties[propRLS19DirectionalSources].([]any)
	if !ok {
		return draftRoadSources(feature.Coordinates, feature.Properties)
	}

	var sources []rls19road.RoadSource

	for _, entry := range entries {
		properties, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		line, _ := rls19DirectionalLine(properties)
		sources = append(sources, draftRoadSources(line, mergedProperties(feature.Properties, properties))...)
	}

	return sources
}

// draftRoadSources is one source per line of a coordinate tree, with what its
// extent depends on and nothing else.
func draftRoadSources(tree any, properties map[string]any) []rls19road.RoadSource {
	// A lane count that cannot be read is 0, which offsets nothing.
	laneCount, _ := resolveRLS19LaneCount(properties)

	lines := readableLines(tree)
	sources := make([]rls19road.RoadSource, 0, len(lines))

	for _, line := range lines {
		sources = append(sources, rls19road.RoadSource{Centerline: line, LaneCount: laneCount})
	}

	return sources
}

// readableLines returns the lines of a GeoJSON coordinate tree of any depth,
// without the positions ParsePointCoordinate refuses. A lone position is a line
// of one point.
func readableLines(tree any) [][]geo.Point2D {
	point, err := ParsePointCoordinate(tree)
	if err == nil {
		return [][]geo.Point2D{{point}}
	}

	values, ok := tree.([]any)
	if !ok {
		return nil
	}

	var (
		lines [][]geo.Point2D
		line  []geo.Point2D
	)

	for _, value := range values {
		point, err := ParsePointCoordinate(value)
		if err != nil {
			lines = append(lines, readableLines(value)...)

			continue
		}

		line = append(line, point)
	}

	if len(line) > 0 {
		lines = append(lines, line)
	}

	return lines
}
