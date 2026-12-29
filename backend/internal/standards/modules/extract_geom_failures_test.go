package modules

import (
	"errors"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

// geometryRefusal is one geometry the extraction cannot read, and its words
// for it.
type geometryRefusal struct {
	name    string
	read    func(feature modelgeojson.Feature) error
	kind    string
	coords  any
	message string
}

func readPoints(feature modelgeojson.Feature) error {
	_, err := sourcePointsFromFeature(feature, "std")

	return err
}

func readLines(feature modelgeojson.Feature) error {
	_, err := lineStringsFromFeature(feature, "std")

	return err
}

func readPolygons(feature modelgeojson.Feature) error {
	_, err := polygonsFromFeature(feature, "std")

	return err
}

func readTracks(feature modelgeojson.Feature) error {
	_, err := flightTracksFromFeature(feature, "std", 0, 100)

	return err
}

func readRLS19Line(feature modelgeojson.Feature) error {
	points, elevations, _, err := parseLineStringCoordinates3D(feature.Coordinates)
	if points != nil || elevations != nil {
		return errors.New("a refused line has coordinates")
	}

	return err
}

func readRLS19Lines(feature modelgeojson.Feature) error {
	_, err := rls19LineGeometriesFromFeature(feature)

	return err
}

var geometryRefusals = []geometryRefusal{
	{"point: no array", readPoints, modelgeojson.GeometryTypePoint, "x", "point coordinates must be [x,y]"},
	{"point: one value", readPoints, modelgeojson.GeometryTypePoint, []any{1.0}, "point coordinates must have at least 2 values"},
	{"point: x is no number", readPoints, modelgeojson.GeometryTypePoint, []any{true, 0.0}, "unsupported coordinate type bool"},
	{"point: y is no number", readPoints, modelgeojson.GeometryTypePoint, []any{0.0, nil}, "unsupported coordinate type <nil>"},
	{"point: text that is no number", readPoints, modelgeojson.GeometryTypePoint, []any{"x", 0.0}, `invalid numeric coordinate "x": strconv.ParseFloat: parsing "x": invalid syntax`},
	{"point: not finite", readPoints, modelgeojson.GeometryTypePoint, []any{"NaN", 0.0}, "point coordinates must be finite"},
	{"points: no array", readPoints, "MultiPoint", 1, "geometry MultiPoint coordinates must be an array"},
	{"points: member", readPoints, "MultiPoint", []any{[]any{1.0}}, "point coordinates must have at least 2 values"},
	{"points: other type", readPoints, modelgeojson.GeometryTypeLineString, nil, `unsupported source geometry type "LineString" (std supports Point/MultiPoint only)`},
	{"line: no array", readLines, modelgeojson.GeometryTypeLineString, 1, "line coordinates must be an array"},
	{"line: one point", readLines, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}}, "line coordinates must contain at least 2 points"},
	{"line: member", readLines, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}, "x"}, "point coordinates must be [x,y]"},
	{"lines: no array", readLines, modelgeojson.GeometryTypeMultiLineString, 1, "geometry MultiLineString coordinates must be an array"},
	{"lines: member", readLines, modelgeojson.GeometryTypeMultiLineString, []any{[]any{}}, "line coordinates must contain at least 2 points"},
	{"line: other type", readLines, modelgeojson.GeometryTypePoint, nil, `unsupported source geometry type "Point" (std supports LineString/MultiLineString only)`},
	{"track: no array", readTracks, modelgeojson.GeometryTypeLineString, 1, "line coordinates must be an array"},
	{"track: one point", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}}, "line coordinates must contain at least 2 points"},
	{"track: member", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}, "x"}, "point coordinates must be [x,y] or [x,y,z]"},
	{"tracks: no array", readTracks, modelgeojson.GeometryTypeMultiLineString, 1, "geometry MultiLineString coordinates must be an array"},
	{"tracks: member", readTracks, modelgeojson.GeometryTypeMultiLineString, []any{[]any{}}, "line coordinates must contain at least 2 points"},
	{"track: other type", readTracks, modelgeojson.GeometryTypePoint, nil, `unsupported source geometry type "Point" (std supports LineString/MultiLineString only)`},
	{"track point: one value", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{1.0}, []any{0.0, 0.0}}, "point coordinates must have at least 2 values"},
	{"track point: x is no number", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{true, 0.0}, []any{0.0, 0.0}}, "unsupported coordinate type bool"},
	{"track point: y is no number", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, true}, []any{0.0, 0.0}}, "unsupported coordinate type bool"},
	{"track point: not finite", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{"Inf", 0.0}, []any{0.0, 0.0}}, "point coordinates must be finite"},
	{"track point: z is no number", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0, "x"}, []any{0.0, 0.0}}, `invalid numeric coordinate "x": strconv.ParseFloat: parsing "x": invalid syntax`},
	{"track point: z not finite", readTracks, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0, "NaN"}, []any{0.0, 0.0}}, "point z must be finite"},
	{"polygon: no array", readPolygons, modelgeojson.GeometryTypePolygon, 1, "polygon coordinates must contain at least one ring"},
	{"polygon: no ring", readPolygons, modelgeojson.GeometryTypePolygon, []any{}, "polygon coordinates must contain at least one ring"},
	{"polygon: short ring", readPolygons, modelgeojson.GeometryTypePolygon, []any{[]any{[]any{0.0, 0.0}}}, "polygon ring must contain at least 4 points"},
	{"polygon ring: no array", readPolygons, modelgeojson.GeometryTypePolygon, []any{true}, "polygon ring must contain at least 4 points"},
	{"polygon: member", readPolygons, modelgeojson.GeometryTypePolygon, []any{[]any{[]any{0.0, 0.0}, []any{0.0, 0.0}, []any{0.0, 0.0}, "x"}}, "point coordinates must be [x,y]"},
	{"polygons: no array", readPolygons, modelgeojson.GeometryTypeMultiPolygon, 1, "geometry MultiPolygon coordinates must be an array"},
	{"polygons: member", readPolygons, modelgeojson.GeometryTypeMultiPolygon, []any{[]any{}}, "polygon coordinates must contain at least one ring"},
	{"polygon: other type", readPolygons, modelgeojson.GeometryTypePoint, nil, `unsupported source geometry type "Point" (std supports Point/MultiPoint/Polygon/MultiPolygon only)`},
	{"rls19 line: no array", readRLS19Line, modelgeojson.GeometryTypeLineString, 1, "line coordinates must be an array"},
	{"rls19 line: one point", readRLS19Line, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}}, "line coordinates must contain at least 2 points"},
	{"rls19 line: member", readRLS19Line, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0}, "x"}, "point coordinates must be [x,y] or [x,y,z]"},
	{"rls19 line: heights at some points", readRLS19Line, modelgeojson.GeometryTypeLineString, []any{[]any{0.0, 0.0, 1.0}, []any{0.0, 0.0}}, "line coordinates must use either 2D points only or 3D points for every vertex"},
	{"rls19 lines: no array", readRLS19Lines, modelgeojson.GeometryTypeMultiLineString, 1, "geometry MultiLineString coordinates must be an array"},
	{"rls19 lines: member", readRLS19Lines, modelgeojson.GeometryTypeMultiLineString, []any{[]any{}}, "line coordinates must contain at least 2 points"},
	{"rls19 line: other type", readRLS19Lines, modelgeojson.GeometryTypePoint, nil, `unsupported source geometry type "Point" (rls19-road supports LineString/MultiLineString only)`},
}

func TestGeometryRefusalsKeepTheirWords(t *testing.T) {
	t.Parallel()

	for _, tc := range geometryRefusals {
		err := tc.read(modelgeojson.Feature{ID: "f1", GeometryType: tc.kind, Coordinates: tc.coords})
		if err == nil || err.Error() != tc.message {
			t.Errorf("%s: got\t%v\twant\t%s", tc.name, err, tc.message)
		}
	}
}

// A geometry refusal reaches the user behind the feature it is about. Three of
// the readers put it into the message itself rather than behind it.
func TestFeatureRefusalsKeepTheirWords(t *testing.T) {
	t.Parallel()

	height := 4.0
	model := func(kind, geometryType string, coords any) modelgeojson.Model {
		return modelgeojson.Model{Features: []modelgeojson.Feature{{
			ID: "f1", Kind: kind, SourceType: modelgeojson.SourceTypeLine, GeometryType: geometryType, Coordinates: coords, HeightM: &height,
		}}}
	}

	for _, tc := range []struct {
		name    string
		read    func() error
		message string
	}{
		{"receiver", func() error {
			_, err := ExplicitReceivers(model(modelgeojson.FeatureKindReceiver, modelgeojson.GeometryTypePoint, []any{1.0}))

			return err
		}, `cli.extractExplicitReceivers: receiver "f1": point coordinates must have at least 2 values`},
		{"calculation area", func() error {
			_, err := calcAreaExtent(model(modelgeojson.FeatureKindCalcArea, modelgeojson.GeometryTypePolygon, []any{}))

			return err
		}, `cli.calcAreaExtent: calculation area "f1": polygon coordinates must contain at least one ring`},
		{"building mask", func() error {
			_, err := buildingNoDataCells(model(modelgeojson.FeatureKindBuilding, modelgeojson.GeometryTypePolygon, []any{}), []geo.PointReceiver{{}})

			return err
		}, `cli.buildingNoDataCells: feature "f1": polygon coordinates must contain at least one ring`},
		{"barrier", func() error {
			_, err := extractBarrierFeatures(model(modelgeojson.FeatureKindBarrier, modelgeojson.GeometryTypeLineString, []any{}), "std", "barrier", "cli.op")

			return err
		}, `cli.op: feature "f1": line coordinates must contain at least 2 points`},
		{"rls19 source", func() error {
			_, _, err := extractRLS19RoadSources(model(modelgeojson.FeatureKindSource, modelgeojson.GeometryTypeLineString, []any{}), rls19RoadRunOptions{}, []string{modelgeojson.SourceTypeLine})

			return err
		}, `cli.extractRLS19RoadSources: feature "f1": line coordinates must contain at least 2 points`},
		{"dummy source", func() error {
			_, err := extractDummySources(model(modelgeojson.FeatureKindSource, modelgeojson.GeometryTypePoint, "x"), 0, []string{modelgeojson.SourceTypeLine})

			return err
		}, `cli.extractDummySources: feature "f1": point coordinates must be [x,y]`},
	} {
		err := tc.read()
		if err == nil || err.Error() != tc.message {
			t.Errorf("%s: got\t%v\twant\t%s", tc.name, err, tc.message)
		}
	}
}
