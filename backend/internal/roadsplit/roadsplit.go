// Package roadsplit splits one road source into its two direction groups
// (P18 E1): one feature per direction, each at the centre of its own
// carriageway, with lane_count set to that group's lanes and the traffic
// divided between them.
//
// RLS-19 computes per Fahrstreifen group, and places a source line by its
// lane_count (Bild 6, road.RoadSource.SourceLineOffsetM) from the reference
// line it is given. That reference line is the centre of the carriageway one
// direction's traffic uses, which is why a split puts each half there: the
// forward group to the right of the digitised direction, the backward group
// along the reversed line, to the right of its own travel. Both are offset by
// road.OffsetPolylineRight, the helper the run offsets a source line with,
// at road.AutomaticSourceLineLaneWidthM per lane.
//
// A split road is a traced source like any other: it comes back `proposed`,
// without the original's evidence, for the caller to attach fresh evidence
// and for a person to review.
//
// The WebAssembly kernel's `splitRoad` and `POST /api/v1/sources/split-road`
// both answer from Answer.
package roadsplit

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

// op names this package in the errors it returns.
const op = "roadsplit"

// DefaultForwardShare is the share of the traffic the forward group carries
// when a request names none: an even split.
const DefaultForwardShare = 0.5

// Feature id suffixes and the properties a split sets.
const (
	ForwardSuffix  = "-forward"
	BackwardSuffix = "-backward"

	PropertyLaneCount = "lane_count"
	PropertySplitFrom = "split_from"

	// PropertyInheritedTrafficShare is the share, in (0, 1], of every run-wide
	// traffic default a source takes. The split divides the counts a road
	// carries itself, but one it leaves to the run is not known until the run:
	// without the share each half would take the whole default, and the two
	// together twice the road's traffic. A run scales the default by it; a
	// count the feature names is its own and is not scaled.
	PropertyInheritedTrafficShare = "inherited_traffic_share"

	// ReviewStatusProposed is the review status a split comes back with.
	ReviewStatusProposed = "proposed"
)

// Properties a split never copies from the original: OSM's lanes counts both
// directions and lane_count is replaced; evidence is the caller's to attach.
var droppedProperties = []string{"lanes", PropertyLaneCount, modelgeojson.PropertyEvidence}

// propertyDirectionalSources is the explicit per-direction source list
// rls19-road reads instead of the geometry; a road carrying one is already
// split, in a form this package does not rewrite.
const propertyDirectionalSources = "rls19_directional_sources"

// propertyCenterlineElevations is the per-vertex elevation list rls19-road
// reads instead of the geometry's z; it reverses with the backward line.
const propertyCenterlineElevations = "centerline_elevations"

// gradientProperties are the Längsneigung keys rls19-road reads
// (gradient_percent, or its road_ alias). The gradient is signed along the
// direction of travel — Eq. 7 corrects a climb and a descent differently —
// so the backward half, which runs the line the other way, takes its
// negation.
var gradientProperties = []string{"gradient_percent", "road_gradient_percent"}

// trafficPrefix marks a traffic property. Every one of them is an hourly
// count (traffic_day_pkw, traffic_night_lkw2, traffic_day_light_vph,
// traffic_evening_ptw_vph, …) and divides
// between the directions; a share or percentage under the prefix would not,
// so those suffixes are left as they are.
const trafficPrefix = "traffic_"

var trafficNonCountSuffixes = []string{"_share", "_percent"}

// Options is how a road is split.
type Options struct {
	// ForwardLanes and BackwardLanes are the lanes of each direction group,
	// each at least 1.
	ForwardLanes  int
	BackwardLanes int
	// ForwardShare is the share of every traffic count the forward group
	// carries, in (0, 1); the backward group carries the rest.
	ForwardShare float64
}

// Request is the JSON the kernel's `splitRoad` and the HTTP endpoint take.
//
// Feature is one GeoJSON Feature in the v1 model schema — a `kind: source`,
// `source_type: line` LineString — with its coordinates in CRS, a projected
// metric CRS (the compute CRS). ForwardShare is optional and defaults to
// DefaultForwardShare.
type Request struct {
	CRS           string          `json:"crs"`
	Feature       json.RawMessage `json:"feature"`
	ForwardLanes  int             `json:"forward_lanes"`
	BackwardLanes int             `json:"backward_lanes"`
	ForwardShare  *float64        `json:"forward_share,omitempty"`
}

// Response is the two features, forward first, in the request's CRS.
type Response struct {
	Features [2]modelgeojson.GeoJSONFeature `json:"features"`
}

// Answer splits the road a Request names.
func Answer(req Request) (Response, error) {
	share := DefaultForwardShare
	if req.ForwardShare != nil {
		share = *req.ForwardShare
	}

	features, err := SplitGeoJSON(req.CRS, req.Feature, Options{
		ForwardLanes: req.ForwardLanes, BackwardLanes: req.BackwardLanes, ForwardShare: share,
	})
	if err != nil {
		return Response{}, err
	}

	return Response{Features: features}, nil
}

// SplitGeoJSON decodes one GeoJSON Feature in crs, splits it, and encodes the
// two halves as the model stores a feature.
func SplitGeoJSON(crs string, raw json.RawMessage, opts Options) ([2]modelgeojson.GeoJSONFeature, error) {
	crs = strings.TrimSpace(crs)
	if crs == "" {
		return [2]modelgeojson.GeoJSONFeature{}, refuse("crs is required: the projected CRS the feature's coordinates are in")
	}

	parsed, err := geo.ParseCRS(crs)
	if err != nil {
		return [2]modelgeojson.GeoJSONFeature{}, domainerrors.New(domainerrors.KindUserInput, op, "crs", err)
	}

	if parsed.Kind == geo.CRSKindGeographic {
		return [2]modelgeojson.GeoJSONFeature{}, refuse(fmt.Sprintf(
			"crs %s is geographic: send the feature in the projected compute CRS, where a lane is metres wide", parsed.ID,
		))
	}

	var single modelgeojson.GeoJSONFeature

	err = json.Unmarshal(raw, &single)
	if err != nil {
		return [2]modelgeojson.GeoJSONFeature{}, domainerrors.New(domainerrors.KindUserInput, op, "feature is not a GeoJSON Feature", err)
	}

	collection, err := json.Marshal(modelgeojson.FeatureCollection{
		Type: modelgeojson.TypeFeatureCollection, Features: []modelgeojson.GeoJSONFeature{single},
	})
	if err != nil {
		return [2]modelgeojson.GeoJSONFeature{}, domainerrors.New(domainerrors.KindInternal, op, "encode feature", err)
	}

	model, err := modelgeojson.Normalize(collection, crs, "splitRoad")
	if err != nil {
		return [2]modelgeojson.GeoJSONFeature{}, domainerrors.New(domainerrors.KindUserInput, op, "feature", err)
	}

	halves, err := Split(model.Features[0], opts)
	if err != nil {
		return [2]modelgeojson.GeoJSONFeature{}, err
	}

	encoded := modelgeojson.Model{Features: halves[:]}.ToFeatureCollection().Features

	var out [2]modelgeojson.GeoJSONFeature

	for i := range out {
		out[i] = encoded[i]
		out[i].ID = halves[i].ID
	}

	return out, nil
}

// Split splits one normalized road source feature into its forward and
// backward direction groups.
func Split(feature modelgeojson.Feature, opts Options) ([2]modelgeojson.Feature, error) {
	err := validate(feature, opts)
	if err != nil {
		return [2]modelgeojson.Feature{}, err
	}

	line, err := parseLine(feature)
	if err != nil {
		return [2]modelgeojson.Feature{}, err
	}

	elevations, err := centerlineElevations(feature, len(line))
	if err != nil {
		return [2]modelgeojson.Feature{}, err
	}

	forwardProps, backwardProps, err := splitProperties(feature, opts)
	if err != nil {
		return [2]modelgeojson.Feature{}, err
	}

	if elevations != nil {
		backwardProps[propertyCenterlineElevations] = reversed(elevations)
	}

	reverse := reversed(line)

	return [2]modelgeojson.Feature{
		half(feature, feature.ID+ForwardSuffix, forwardProps, offset(line, opts.ForwardLanes)),
		half(feature, feature.ID+BackwardSuffix, backwardProps, offset(reverse, opts.BackwardLanes)),
	}, nil
}

func validate(feature modelgeojson.Feature, opts Options) error {
	if strings.TrimSpace(feature.ID) == "" {
		return refuse("the road has no id: a split names its halves after it")
	}

	if feature.Kind != modelgeojson.FeatureKindSource {
		return refuse(fmt.Sprintf("feature %q is not a road source (kind %q)", feature.ID, feature.Kind))
	}

	if feature.SourceType != modelgeojson.SourceTypeLine {
		return refuse(fmt.Sprintf("feature %q is not a line source (source_type %q)", feature.ID, feature.SourceType))
	}

	if key, ok := RailProperty(feature.Properties); ok {
		return refuse(fmt.Sprintf("feature %q is a rail line (it carries %s), not a road: it has no lanes to split", feature.ID, key))
	}

	if feature.GeometryType != modelgeojson.GeometryTypeLineString {
		return refuse(fmt.Sprintf("feature %q is a %s: split each LineString on its own", feature.ID, feature.GeometryType))
	}

	if v, ok := feature.Properties[propertyDirectionalSources]; ok && v != nil {
		return refuse(fmt.Sprintf("feature %q already carries %s: it is split per direction there", feature.ID, propertyDirectionalSources))
	}

	if opts.ForwardLanes < 1 {
		return refuse(fmt.Sprintf("forward_lanes must be an integer >= 1, got %d", opts.ForwardLanes))
	}

	if opts.BackwardLanes < 1 {
		return refuse(fmt.Sprintf("backward_lanes must be an integer >= 1, got %d", opts.BackwardLanes))
	}

	if !(opts.ForwardShare > 0 && opts.ForwardShare < 1) {
		return refuse(fmt.Sprintf("forward_share must be in (0, 1), got %g", opts.ForwardShare))
	}

	return nil
}

// RailProperty names the property that makes a line source a rail line, if
// one does. The model gives road and rail the same kind and source_type, so
// it is told by what the imports and the Schall 03 and CNOSSOS rail modules
// write: OSM's railway, the rail_ and schall03_ attributes, a train count.
// The map's isRailSource asks the same question before it offers the split,
// and a normative Schall 03 run asks it before it leaves a road out.
func RailProperty(props map[string]any) (string, bool) {
	for _, key := range sortedKeys(props) {
		value := props[key]
		if value == nil || value == "" {
			continue
		}

		if key == "railway" || strings.HasPrefix(key, "rail_") || strings.HasPrefix(key, "schall03_") ||
			strings.HasSuffix(key, "_trains_per_hour") {
			return key, true
		}
	}

	return "", false
}

// vertex is one centreline vertex, with its z when the geometry carries one.
type vertex struct {
	p    geo.Point2D
	z    float64
	hasZ bool
}

func parseLine(feature modelgeojson.Feature) ([]vertex, error) {
	raw, ok := feature.Coordinates.([]any)
	if !ok {
		return nil, refuse(fmt.Sprintf("feature %q: LineString coordinates must be an array", feature.ID))
	}

	line := make([]vertex, 0, len(raw))

	for i, rawPoint := range raw {
		values, ok := rawPoint.([]any)
		if !ok || len(values) < 2 || len(values) > 3 {
			return nil, refuse(fmt.Sprintf("feature %q: vertex %d must be [x, y] or [x, y, z]", feature.ID, i))
		}

		var xyz [3]float64

		for j, value := range values {
			n, ok := value.(float64)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, refuse(fmt.Sprintf("feature %q: vertex %d has a coordinate that is not a finite number", feature.ID, i))
			}

			xyz[j] = n
		}

		line = append(line, vertex{p: geo.Point2D{X: xyz[0], Y: xyz[1]}, z: xyz[2], hasZ: len(values) == 3})
	}

	if !hasTwoDistinct(line) {
		return nil, refuse(fmt.Sprintf("feature %q needs at least two distinct vertices: a road of zero length has no direction to split", feature.ID))
	}

	return line, nil
}

func hasTwoDistinct(line []vertex) bool {
	for _, v := range line[min(1, len(line)):] {
		if v.p != line[0].p {
			return true
		}
	}

	return false
}

func centerlineElevations(feature modelgeojson.Feature, vertices int) ([]any, error) {
	raw, ok := feature.Properties[propertyCenterlineElevations]
	if !ok || raw == nil {
		return nil, nil
	}

	list, ok := raw.([]any)
	if !ok || len(list) != vertices {
		return nil, refuse(fmt.Sprintf("feature %q: %s must list one elevation per vertex (%d)", feature.ID, propertyCenterlineElevations, vertices))
	}

	return list, nil
}

// splitProperties copies the original's properties into each half, sets the
// split's own, and divides every traffic count by the share.
func splitProperties(feature modelgeojson.Feature, opts Options) (map[string]any, map[string]any, error) {
	forward := copyProperties(feature.Properties)
	backward := copyProperties(feature.Properties)

	for _, key := range sortedKeys(feature.Properties) {
		if !isTrafficCount(key) {
			continue
		}

		value, ok, err := countValue(feature.Properties[key])
		if err != nil {
			return nil, nil, refuse(fmt.Sprintf("feature %q: property %q must be a number to divide between the directions: %v", feature.ID, key, err))
		}

		if !ok {
			continue
		}

		forward[key], backward[key] = divide(value, opts.ForwardShare)
	}

	for _, key := range gradientProperties {
		value, ok, err := countValue(feature.Properties[key])
		if err != nil {
			return nil, nil, refuse(fmt.Sprintf("feature %q: property %q must be a number to turn round for the backward direction: %v", feature.ID, key, err))
		}

		if !ok {
			continue
		}

		// 0 - value rather than -value, so a level road stays +0.
		forward[key], backward[key] = value, 0-value
	}

	// A half that is split again divides the share it already has.
	inherited, ok, err := countValue(feature.Properties[PropertyInheritedTrafficShare])
	if err != nil || (ok && !(inherited > 0 && inherited <= 1)) {
		return nil, nil, refuse(fmt.Sprintf("feature %q: property %q must be a number in (0, 1]", feature.ID, PropertyInheritedTrafficShare))
	}

	if !ok {
		inherited = 1
	}

	forward[PropertyInheritedTrafficShare], backward[PropertyInheritedTrafficShare] = divide(inherited, opts.ForwardShare)

	forward[PropertyLaneCount] = float64(opts.ForwardLanes)
	backward[PropertyLaneCount] = float64(opts.BackwardLanes)

	for _, props := range []map[string]any{forward, backward} {
		props[PropertySplitFrom] = feature.ID
		props[modelgeojson.PropertyReviewStatus] = ReviewStatusProposed
	}

	return forward, backward, nil
}

func copyProperties(props map[string]any) map[string]any {
	out := make(map[string]any, len(props)+3)

	for key, value := range props {
		if slices.Contains(droppedProperties, key) {
			continue
		}

		out[key] = value
	}

	return out
}

func sortedKeys(props map[string]any) []string {
	keys := make([]string, 0, len(props))
	for key := range props {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}

func isTrafficCount(key string) bool {
	if !strings.HasPrefix(key, trafficPrefix) {
		return false
	}

	for _, suffix := range trafficNonCountSuffixes {
		if strings.HasSuffix(key, suffix) {
			return false
		}
	}

	return true
}

// countValue reads a traffic count as the run does: a number, or a numeric
// string. Absent (nil, an empty string) is not an error.
func countValue(raw any) (float64, bool, error) {
	switch v := raw.(type) {
	case nil:
		return 0, false, nil
	case float64:
		return v, true, nil
	case int:
		return float64(v), true, nil
	case int64:
		return float64(v), true, nil
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false, fmt.Errorf("parse %q: %w", v.String(), err)
		}

		return f, true, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false, nil
		}

		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			return 0, false, fmt.Errorf("parse %q: %w", trimmed, err)
		}

		// ParseFloat reads "NaN" and "Inf"; JSON cannot carry either back.
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false, fmt.Errorf("%q is not a finite number", trimmed)
		}

		return f, true, nil
	default:
		return 0, false, fmt.Errorf("unsupported type %T", raw)
	}
}

// divide splits value by share so that the two halves sum back to value
// exactly: the larger half is the product, and the smaller the difference,
// which is exact (Sterbenz) because the larger half is at least value/2.
func divide(value, share float64) (float64, float64) {
	if share >= 0.5 {
		forward := value * share

		return forward, value - forward
	}

	backward := value * (1 - share)

	return value - backward, backward
}

func offset(line []vertex, lanes int) []vertex {
	points := make([]geo.Point2D, len(line))
	for i, v := range line {
		points[i] = v.p
	}

	moved := road.OffsetPolylineRight(points, float64(lanes)*road.AutomaticSourceLineLaneWidthM/2)

	out := make([]vertex, len(line))
	for i, v := range line {
		out[i] = vertex{p: moved[i], z: v.z, hasZ: v.hasZ}
	}

	return out
}

func half(original modelgeojson.Feature, id string, props map[string]any, line []vertex) modelgeojson.Feature {
	coords := make([]any, len(line))

	for i, v := range line {
		if v.hasZ {
			coords[i] = []any{v.p.X, v.p.Y, v.z}
		} else {
			coords[i] = []any{v.p.X, v.p.Y}
		}
	}

	return modelgeojson.Feature{
		ID:           id,
		Kind:         original.Kind,
		SourceType:   original.SourceType,
		HeightM:      original.HeightM,
		Properties:   props,
		GeometryType: modelgeojson.GeometryTypeLineString,
		Coordinates:  coords,
	}
}

func reversed[T any](in []T) []T {
	out := slices.Clone(in)
	slices.Reverse(out)

	return out
}

func refuse(msg string) error {
	return domainerrors.New(domainerrors.KindUserInput, op, msg, nil)
}
