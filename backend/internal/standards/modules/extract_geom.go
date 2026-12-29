package modules

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

func sourcePointsFromFeature(feature modelgeojson.Feature, standardID string) ([]geo.Point2D, error) {
	switch feature.GeometryType {
	case modelgeojson.GeometryTypePoint:
		point, err := ParsePointCoordinate(feature.Coordinates)
		if err != nil {
			return nil, err
		}

		return []geo.Point2D{point}, nil
	case "MultiPoint":
		rawPoints, ok := feature.Coordinates.([]any)
		if !ok {
			return nil, refuseGeometry(GeometryReasonShape, errors.New("geometry MultiPoint coordinates must be an array"))
		}

		points := make([]geo.Point2D, 0, len(rawPoints))
		for _, raw := range rawPoints {
			point, err := ParsePointCoordinate(raw)
			if err != nil {
				return nil, err
			}

			points = append(points, point)
		}

		return points, nil
	default:
		return nil, refuseGeometry(GeometryReasonType, fmt.Errorf("unsupported source geometry type %q (%s supports Point/MultiPoint only)", feature.GeometryType, standardID))
	}
}

func lineStringsFromFeature(feature modelgeojson.Feature, standardID string) ([][]geo.Point2D, error) {
	switch feature.GeometryType {
	case modelgeojson.GeometryTypeLineString:
		line, err := parseLineStringCoordinates(feature.Coordinates)
		if err != nil {
			return nil, err
		}

		return [][]geo.Point2D{line}, nil
	case modelgeojson.GeometryTypeMultiLineString:
		rawLines, ok := feature.Coordinates.([]any)
		if !ok {
			return nil, refuseGeometry(GeometryReasonShape, errors.New("geometry MultiLineString coordinates must be an array"))
		}

		lines := make([][]geo.Point2D, 0, len(rawLines))
		for _, rawLine := range rawLines {
			line, err := parseLineStringCoordinates(rawLine)
			if err != nil {
				return nil, err
			}

			lines = append(lines, line)
		}

		return lines, nil
	default:
		return nil, refuseGeometry(GeometryReasonType, fmt.Errorf("unsupported source geometry type %q (%s supports LineString/MultiLineString only)", feature.GeometryType, standardID))
	}
}

func polygonsFromFeature(feature modelgeojson.Feature, standardID string) ([][][]geo.Point2D, error) {
	switch feature.GeometryType {
	case modelgeojson.GeometryTypePolygon:
		polygon, err := ParsePolygonCoordinates(feature.Coordinates)
		if err != nil {
			return nil, err
		}

		return [][][]geo.Point2D{polygon}, nil
	case modelgeojson.GeometryTypeMultiPolygon:
		rawPolygons, ok := feature.Coordinates.([]any)
		if !ok {
			return nil, refuseGeometry(GeometryReasonShape, errors.New("geometry MultiPolygon coordinates must be an array"))
		}

		polygons := make([][][]geo.Point2D, 0, len(rawPolygons))
		for _, rawPolygon := range rawPolygons {
			polygon, err := ParsePolygonCoordinates(rawPolygon)
			if err != nil {
				return nil, err
			}

			polygons = append(polygons, polygon)
		}

		return polygons, nil
	default:
		return nil, refuseGeometry(GeometryReasonType, fmt.Errorf("unsupported source geometry type %q (%s supports Point/MultiPoint/Polygon/MultiPolygon only)", feature.GeometryType, standardID))
	}
}

// flightTracksFromFeature decodes a flight track geometry. Points without an
// explicit Z are interpolated linearly between startHeightM and endHeightM.
//
// standardID only names the standard in the unsupported-geometry message, which
// is user-visible and differs between cnossos-aircraft and buf-aircraft.
func flightTracksFromFeature(feature modelgeojson.Feature, standardID string, startHeightM, endHeightM float64) ([][]geo.Point3D, error) {
	switch feature.GeometryType {
	case modelgeojson.GeometryTypeLineString:
		line, err := parseFlightTrackCoordinates(feature.Coordinates, startHeightM, endHeightM)
		if err != nil {
			return nil, err
		}

		return [][]geo.Point3D{line}, nil
	case modelgeojson.GeometryTypeMultiLineString:
		rawLines, ok := feature.Coordinates.([]any)
		if !ok {
			return nil, refuseGeometry(GeometryReasonShape, errors.New("geometry MultiLineString coordinates must be an array"))
		}

		lines := make([][]geo.Point3D, 0, len(rawLines))
		for _, rawLine := range rawLines {
			line, err := parseFlightTrackCoordinates(rawLine, startHeightM, endHeightM)
			if err != nil {
				return nil, err
			}

			lines = append(lines, line)
		}

		return lines, nil
	default:
		return nil, refuseGeometry(GeometryReasonType, fmt.Errorf("unsupported source geometry type %q (%s supports LineString/MultiLineString only)", feature.GeometryType, standardID))
	}
}

func parseFlightTrackCoordinates(value any, startHeightM, endHeightM float64) ([]geo.Point3D, error) {
	rawPoints, ok := value.([]any)
	if !ok {
		return nil, refuseGeometry(GeometryReasonShape, errors.New("line coordinates must be an array"))
	}

	if len(rawPoints) < 2 {
		return nil, refuseGeometry(GeometryReasonTooFewPoints, errors.New("line coordinates must contain at least 2 points"))
	}

	points := make([]geo.Point3D, 0, len(rawPoints))

	lastIndex := len(rawPoints) - 1
	for i, rawPoint := range rawPoints {
		xy, z, hasZ, err := parsePointCoordinate3D(rawPoint)
		if err != nil {
			return nil, err
		}

		if !hasZ {
			fraction := 0.0
			if lastIndex > 0 {
				fraction = float64(i) / float64(lastIndex)
			}

			z = startHeightM + fraction*(endHeightM-startHeightM)
		}

		points = append(points, geo.Point3D{X: xy.X, Y: xy.Y, Z: z})
	}

	return points, nil
}

func parsePointCoordinate3D(value any) (geo.Point2D, float64, bool, error) {
	raw, ok := value.([]any)
	if !ok {
		return geo.Point2D{}, 0, false, refuseGeometry(GeometryReasonShape, errors.New("point coordinates must be [x,y] or [x,y,z]"))
	}

	if len(raw) < 2 {
		return geo.Point2D{}, 0, false, refuseGeometry(GeometryReasonShape, errors.New("point coordinates must have at least 2 values"))
	}

	x, err := parseCoordinateNumber(raw[0])
	if err != nil {
		return geo.Point2D{}, 0, false, err
	}

	y, err := parseCoordinateNumber(raw[1])
	if err != nil {
		return geo.Point2D{}, 0, false, err
	}

	point := geo.Point2D{X: x, Y: y}
	if !point.IsFinite() {
		return geo.Point2D{}, 0, false, refuseGeometry(GeometryReasonNotFinite, errors.New("point coordinates must be finite"))
	}

	if len(raw) < 3 {
		return point, 0, false, nil
	}

	z, err := parseCoordinateNumber(raw[2])
	if err != nil {
		return geo.Point2D{}, 0, false, err
	}

	if math.IsNaN(z) || math.IsInf(z, 0) {
		return geo.Point2D{}, 0, false, refuseGeometry(GeometryReasonNotFinite, errors.New("point z must be finite"))
	}

	return point, z, true, nil
}

// ParsePolygonCoordinates reads the rings of a GeoJSON Polygon.
func ParsePolygonCoordinates(value any) ([][]geo.Point2D, error) {
	rawRings, ok := value.([]any)
	if !ok || len(rawRings) == 0 {
		return nil, refuseGeometry(GeometryReasonShape, errors.New("polygon coordinates must contain at least one ring"))
	}

	rings := make([][]geo.Point2D, 0, len(rawRings))
	for _, rawRing := range rawRings {
		ring, err := parseRingCoordinates(rawRing)
		if err != nil {
			return nil, err
		}

		rings = append(rings, ring)
	}

	return rings, nil
}

// errRingTooShort is said of a ring that is no list of points at all, too.
var errRingTooShort = errors.New("polygon ring must contain at least 4 points")

func parseRingCoordinates(value any) ([]geo.Point2D, error) {
	rawPoints, ok := value.([]any)
	if !ok {
		return nil, refuseGeometry(GeometryReasonShape, errRingTooShort)
	}

	if len(rawPoints) < 4 {
		return nil, refuseGeometry(GeometryReasonTooFewPoints, errRingTooShort)
	}

	points := make([]geo.Point2D, 0, len(rawPoints))
	for _, rawPoint := range rawPoints {
		point, err := ParsePointCoordinate(rawPoint)
		if err != nil {
			return nil, err
		}

		points = append(points, point)
	}

	return points, nil
}

func parseLineStringCoordinates(value any) ([]geo.Point2D, error) {
	rawPoints, ok := value.([]any)
	if !ok {
		return nil, refuseGeometry(GeometryReasonShape, errors.New("line coordinates must be an array"))
	}

	if len(rawPoints) < 2 {
		return nil, refuseGeometry(GeometryReasonTooFewPoints, errors.New("line coordinates must contain at least 2 points"))
	}

	points := make([]geo.Point2D, 0, len(rawPoints))
	for _, rawPoint := range rawPoints {
		point, err := ParsePointCoordinate(rawPoint)
		if err != nil {
			return nil, err
		}

		points = append(points, point)
	}

	return points, nil
}

func parseLineStringCoordinates3D(value any) ([]geo.Point2D, []float64, bool, error) {
	rawPoints, ok := value.([]any)
	if !ok {
		return nil, nil, false, refuseGeometry(GeometryReasonShape, errors.New("line coordinates must be an array"))
	}

	if len(rawPoints) < 2 {
		return nil, nil, false, refuseGeometry(GeometryReasonTooFewPoints, errors.New("line coordinates must contain at least 2 points"))
	}

	points := make([]geo.Point2D, 0, len(rawPoints))
	elevations := make([]float64, 0, len(rawPoints))
	hasAnyZ := false
	hasMissingZ := false

	for _, rawPoint := range rawPoints {
		point, z, hasZ, err := parsePointCoordinate3D(rawPoint)
		if err != nil {
			return nil, nil, false, err
		}

		points = append(points, point)
		elevations = append(elevations, z)

		if hasZ {
			hasAnyZ = true
		} else {
			hasMissingZ = true
		}
	}

	if hasAnyZ && hasMissingZ {
		return nil, nil, false, refuseGeometry(GeometryReasonMixedDimensions, errors.New("line coordinates must use either 2D points only or 3D points for every vertex"))
	}

	if !hasAnyZ {
		return points, nil, false, nil
	}

	return points, elevations, true, nil
}

// ParsePointCoordinate reads the x and y of a GeoJSON position.
func ParsePointCoordinate(value any) (geo.Point2D, error) {
	raw, ok := value.([]any)
	if !ok {
		return geo.Point2D{}, refuseGeometry(GeometryReasonShape, errors.New("point coordinates must be [x,y]"))
	}

	if len(raw) < 2 {
		return geo.Point2D{}, refuseGeometry(GeometryReasonShape, errors.New("point coordinates must have at least 2 values"))
	}

	x, err := parseCoordinateNumber(raw[0])
	if err != nil {
		return geo.Point2D{}, err
	}

	y, err := parseCoordinateNumber(raw[1])
	if err != nil {
		return geo.Point2D{}, err
	}

	point := geo.Point2D{X: x, Y: y}
	if !point.IsFinite() {
		return geo.Point2D{}, refuseGeometry(GeometryReasonNotFinite, errors.New("point coordinates must be finite"))
	}

	return point, nil
}

func parseCoordinateNumber(value any) (float64, error) {
	switch typed := value.(type) {
	case float64:
		return typed, nil
	case int:
		return float64(typed), nil
	case int64:
		return float64(typed), nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, refuseGeometry(GeometryReasonNumber, fmt.Errorf("invalid numeric coordinate %q: %w", typed, err))
		}

		return parsed, nil
	default:
		return 0, refuseGeometry(GeometryReasonNumber, fmt.Errorf("unsupported coordinate type %T", value))
	}
}

// barrierFeature is one `kind: barrier` feature reduced to what a standards
// module needs from it: an id, one plan-view polyline and a top height.
//
// Every module that screens against barriers reads the same three things out
// of the same feature kind, and differs only in the struct it puts them in —
// so the reading is done once here and each module maps the result to its own
// type.
type barrierFeature struct {
	ID       string
	Geometry []geo.Point2D
	HeightM  float64
}

// extractBarrierFeatures reads every barrier feature in the model.
//
// A multi-linestring feature becomes one barrierFeature per line, with the
// index appended to the id, because a module screens against one polyline at
// a time. idPrefix names the synthetic id given to a feature that carries
// none; op names the calling extractor in the error taxonomy.
func extractBarrierFeatures(model modelgeojson.Model, standardID, idPrefix, op string) ([]barrierFeature, error) {
	barriers := make([]barrierFeature, 0)

	for featureIndex, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindBarrier {
			continue
		}

		lines, err := lineStringsFromFeature(feature, standardID)
		if err != nil {
			return nil, domainerrors.New(domainerrors.KindValidation, op, fmt.Sprintf("feature %q", feature.ID), err)
		}

		heightM, ok, err := FeaturePropertyFloat(feature, "height_m", "barrier_height_m")
		if err != nil {
			return nil, domainerrors.New(domainerrors.KindValidation, op, fmt.Sprintf("feature %q", feature.ID), err)
		}

		if !ok {
			return nil, domainerrors.New(domainerrors.KindValidation, op, fmt.Sprintf("feature %q missing barrier height_m", feature.ID), nil)
		}

		baseID := strings.TrimSpace(feature.ID)
		if baseID == "" {
			baseID = fmt.Sprintf("%s-%03d", idPrefix, featureIndex)
		}

		for lineIndex, line := range lines {
			barrierID := baseID
			if len(lines) > 1 {
				barrierID = fmt.Sprintf("%s-%02d", baseID, lineIndex+1)
			}

			barriers = append(barriers, barrierFeature{ID: barrierID, Geometry: line, HeightM: heightM})
		}
	}

	return barriers, nil
}
