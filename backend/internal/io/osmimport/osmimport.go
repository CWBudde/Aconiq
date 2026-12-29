// Package osmimport fetches OpenStreetMap data via the Overpass API and
// converts it into the project model's GeoJSON FeatureCollection format.
package osmimport

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/buildinfo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	overpass "github.com/cwbudde/go-overpass"
)

const (
	// publicOverpassURL is the default Overpass API server used when no custom server is configured.
	publicOverpassURL  = "https://overpass-api.de/api/interpreter" //nolint:gosec // not a credential
	defaultTimeoutSecs = 25
	// defaultBarrierHeightM is the assumed height for walls/fences when no height tag is present.
	defaultBarrierHeightM = 2.0
	// defaultBuildingHeightM is the height assumed for a building whose way carries
	// neither `height` nor `building:levels` — three storeys at metersPerLevel.
	//
	// It is an assumption, not a measurement, so every feature that receives it
	// also carries propertyHeightSource. See buildingHeight.
	defaultBuildingHeightM = 3 * metersPerLevel
	metersPerLevel         = 3.0
	minPolygonPoints       = 4

	// propertyHeightSource records that this feature's height_m was not read
	// from a `height` tag: either derived from the storey count or assumed.
	// It is written only in those two cases: its absence records no
	// provenance, not "read from OSM".
	propertyHeightSource = "height_source"
	// heightSourceLevels marks a height derived as building:levels ×
	// metersPerLevel — an estimate from the storey count, not a measurement.
	heightSourceLevels = "levels"
	// heightSourceAssumed marks a height that is a default and nothing else.
	heightSourceAssumed = "assumed"

	// contactURL is the project the Overpass usage policy asks a caller to be
	// reachable at. It is part of userAgent and nothing else.
	contactURL = "https://github.com/CWBudde/Aconiq"
)

// userAgent is what every Overpass request identifies itself as.
//
// The Overpass usage policy asks for a named agent with a way to make contact,
// and overpass-api.de enforces it: a request carrying Go's default
// `Go-http-client/1.1` is answered with 406, while the same query with a name
// returns 200. go-overpass sets no User-Agent of its own (it sets Content-Type
// and nothing else), so without this every import is one server-side policy
// change away from failing, and did fail from at least one network.
func userAgent() string {
	return buildinfo.Name + "/" + buildinfo.Version() + " (+" + contactURL + ")"
}

// userAgentClient names the caller on every request and delegates the rest.
//
// go-overpass exposes no header hook — its only seam is the HTTPClient
// interface it takes — so this wraps whatever client is in play rather than
// configuring one. Config.HTTPClient is set by tests alone; neither the HTTP
// handler nor the CLI passes one, so the wrapping has to happen inside Fetch
// and not at the call sites.
type userAgentClient struct {
	inner overpass.HTTPClient
}

func (c userAgentClient) Do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", userAgent())

	resp, err := c.inner.Do(req)
	if err != nil {
		return nil, fmt.Errorf("overpass request: %w", err)
	}

	return resp, nil
}

// BBox is a geographic bounding box in WGS84 degrees.
type BBox struct {
	South, West, North, East float64
}

// Validate refuses a box no server can answer for: turned round, empty, outside
// WGS84 or not a number.
func (b BBox) Validate() error {
	switch {
	case !(b.South < b.North):
		return errors.New("south must be less than north")
	case !(b.West < b.East):
		return errors.New("west must be less than east")
	case b.South < -90 || b.North > 90 || b.West < -180 || b.East > 180:
		return errors.New("bounding box coordinates out of WGS84 range (lat: -90..90, lon: -180..180)")
	default:
		return nil
	}
}

// Config configures an OSM import operation.
type Config struct {
	BBox             BBox
	OverpassEndpoint string              // optional; default: https://overpass-api.de/api/interpreter
	QueryTimeoutSecs int                 // default: 25
	HTTPClient       overpass.HTTPClient // optional; nil = use default http.DefaultClient
}

// Fetch queries the Overpass API for the configured bounding box and returns
// a GeoJSON FeatureCollection ready for modelgeojson.Normalize.
func Fetch(ctx context.Context, cfg Config) (modelgeojson.FeatureCollection, error) {
	endpoint := cfg.OverpassEndpoint
	if endpoint == "" {
		endpoint = publicOverpassURL
	}

	timeoutSecs := cfg.QueryTimeoutSecs
	if timeoutSecs <= 0 {
		timeoutSecs = defaultTimeoutSecs
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	client := overpass.NewWithSettings(endpoint, 1, userAgentClient{inner: httpClient})
	query := buildQuery(cfg.BBox, timeoutSecs)

	result, err := client.QueryContext(ctx, query)
	if err != nil {
		return modelgeojson.FeatureCollection{}, fmt.Errorf("overpass query: %w", err)
	}

	features := make([]modelgeojson.GeoJSONFeature, 0, len(result.Ways))

	for _, way := range result.Ways {
		feat, ok := wayToFeature(way)
		if !ok {
			continue
		}

		features = append(features, feat)
	}

	return modelgeojson.FeatureCollection{
		Type:     modelgeojson.TypeFeatureCollection,
		Features: features,
	}, nil
}

// buildQuery builds the raw Overpass QL compound query for the given bbox and timeout.
func buildQuery(bbox BBox, timeoutSecs int) string {
	b := fmt.Sprintf("%g,%g,%g,%g", bbox.South, bbox.West, bbox.North, bbox.East)

	return fmt.Sprintf(
		"[out:json][timeout:%d];\n(\n  way[\"highway\"](%s);\n  way[\"railway\"~\"^(rail|tram)$\"](%s);\n  way[\"building\"](%s);\n  way[\"barrier\"~\"^(wall|fence)$\"](%s);\n);\nout geom;\n",
		timeoutSecs, b, b, b, b,
	)
}

// wayToFeature converts a Way to a GeoJSON feature.
// Returns false to skip the way if it has fewer than 2 geometry points
// or if no recognised OSM tag is found.
func wayToFeature(way *overpass.Way) (modelgeojson.GeoJSONFeature, bool) {
	if len(way.Geometry) < 2 {
		return modelgeojson.GeoJSONFeature{}, false
	}

	tags := way.Tags
	if tags == nil {
		tags = map[string]string{}
	}

	props := map[string]any{
		"osm_id": strconv.FormatInt(way.ID, 10),
	}

	geomType, coords, ok := classifyWay(way, tags, props)
	if !ok {
		return modelgeojson.GeoJSONFeature{}, false
	}

	return modelgeojson.GeoJSONFeature{
		Type:       "Feature",
		ID:         "osm-way-" + strconv.FormatInt(way.ID, 10),
		Properties: props,
		Geometry: modelgeojson.Geometry{
			Type:        geomType,
			Coordinates: coords,
		},
	}, true
}

// classifyWay fills props based on OSM tags and returns the geometry type and coordinates.
// Returns ok=false if the way should be skipped.
func classifyWay(way *overpass.Way, tags map[string]string, props map[string]any) (geomType string, coords any, ok bool) {
	switch {
	case tags["highway"] != "":
		applyHighwayProps(tags, props)

		line := lineCoords(way.Geometry)
		if osmOnewayReversed(tags) {
			slices.Reverse(line)
		}

		return modelgeojson.GeometryTypeLineString, line, true

	case tags["railway"] != "":
		applyRailwayProps(tags, props)

		return modelgeojson.GeometryTypeLineString, lineCoords(way.Geometry), true

	case tags["building"] != "":
		ring := polygonCoords(way.Geometry)
		if ring == nil {
			return "", nil, false
		}

		applyBuildingProps(tags, props)

		return modelgeojson.GeometryTypePolygon, ring, true

	case tags["barrier"] != "":
		applyBarrierProps(tags, props)

		return modelgeojson.GeometryTypeLineString, lineCoords(way.Geometry), true

	default:
		return "", nil, false
	}
}

// applyHighwayProps sets props for a highway (road source) way.
func applyHighwayProps(tags map[string]string, props map[string]any) {
	props["kind"] = "source"
	props["source_type"] = "line"
	props["highway"] = tags["highway"]

	if v, ok := parseTagFloat(tags["maxspeed"]); ok {
		props["maxspeed_kmh"] = v
	}

	applyHighwayLanes(tags, props)

	if s := tags["surface"]; s != "" {
		props["surface"] = s
	}
}

// applyHighwayLanes keeps the lane tags as tagged and derives lane_count where
// the tags say what it is.
//
// OSM's lanes= counts the lanes of both directions together; lane_count is per
// direction group, and RLS-19 places the source line by it. Reading one as the
// other moved a two-way lanes=2 road 1.75 m off its axis. So only a one-way way
// — whose lanes all run one way — gets lanes as its lane_count; a two-way or
// untagged way gets none, and the run falls back to the axis. The raw tags stay
// under osm_* for a person to read and, if they know better, to turn into a
// lane_count of their own. A oneway=-1 way runs against its node order, and
// classifyWay reverses its line so the source runs the way the traffic does.
//
// The browser import's overpassWayToFeature applies the same rule and writes the same
// keys.
func applyHighwayLanes(tags map[string]string, props map[string]any) {
	lanes, lanesOK := parseLaneTag(tags["lanes"])
	if lanesOK {
		props["osm_lanes"] = lanes
	}

	if v, ok := parseLaneTag(tags["lanes:forward"]); ok {
		props["osm_lanes_forward"] = v
	}

	if v, ok := parseLaneTag(tags["lanes:backward"]); ok {
		props["osm_lanes_backward"] = v
	}

	oneway := tags["oneway"]
	if oneway != "" {
		props["osm_oneway"] = oneway
	}

	if !osmOneway(tags) || !lanesOK || lanes < 1 || lanes != math.Trunc(lanes) {
		return
	}

	props["lane_count"] = lanes
}

// parseLaneTag parses a lane tag as a finite number. parseTagFloat alone
// would let "NaN" or "Inf" through, which no lane count is and which the
// feature could not be encoded with.
func parseLaneTag(s string) (float64, bool) {
	v, ok := parseTagFloat(s)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}

	return v, true
}

// osmOneway reports whether a way's traffic runs in one direction only, along
// its node order or against it.
func osmOneway(tags map[string]string) bool {
	switch tags["oneway"] {
	case "yes", "true", "1", "-1":
		return true
	default:
		return false
	}
}

// osmOnewayReversed reports whether a one-way way runs against its node
// order (oneway=-1).
func osmOnewayReversed(tags map[string]string) bool {
	return tags["oneway"] == "-1"
}

// applyRailwayProps sets props for a railway (rail source) way.
func applyRailwayProps(tags map[string]string, props map[string]any) {
	props["kind"] = "source"
	props["source_type"] = "line"
	props["railway"] = tags["railway"]

	if v, ok := parseTagFloat(tags["maxspeed"]); ok {
		props["maxspeed_kmh"] = v
	}
}

// applyBuildingProps sets props for a building way.
func applyBuildingProps(tags map[string]string, props map[string]any) {
	props["kind"] = "building"
	props["building"] = tags["building"]

	if v := tags["building:levels"]; v != "" {
		props["building:levels"] = v
	}

	// The street and the house number select a building for facade
	// receivers (aconiq run --facade-building "<street> <number>"), so they
	// are kept as OSM spells them, a ";" list of numbers included.
	for _, key := range []string{"addr:street", "addr:housenumber"} {
		if v := tags[key]; v != "" {
			props[key] = v
		}
	}

	setHeight(props, buildingHeight(tags))
}

// applyBarrierProps sets props for a barrier way.
func applyBarrierProps(tags map[string]string, props map[string]any) {
	props["kind"] = "barrier"
	props["barrier"] = tags["barrier"]

	setHeight(props, barrierHeight(tags))
}

// height is a height_m together with where it came from.
//
// source is a propertyHeightSource value, or "" for a height read from a tag.
type height struct {
	meters float64
	source string
}

// setHeight writes the height and, when it was not read from a tag, says how
// it was arrived at.
func setHeight(props map[string]any, h height) {
	props["height_m"] = h.meters

	if h.source != "" {
		props[propertyHeightSource] = h.source
	}
}

// buildingHeight tries the height tag (stripping "m" suffix), then
// building:levels × 3.0, then defaultBuildingHeightM.
//
// The last step is the one worth defending. It used to return nothing, which
// looks like the careful answer and is not: `height_m` is required on a
// building feature, so every untagged building made the whole import
// unsaveable — 172 of 580 in a Berlin extract, which is an ordinary proportion
// for a German one. Meanwhile the map was drawing those buildings anyway,
// because the frontend normalizer quietly assumed 9 m of its own. So the
// choice was never "assume or do not"; it was "assume once, here, on the
// record" against "assume twice, in two places, silently". A caller that must
// not compute over an assumed height reads propertyHeightSource.
//
// The middle step is recorded too, as heightSourceLevels: the storey count is
// a tag, but the 3 m a storey is not, so a levels-derived height is an
// estimate. A reader that divides it again — a facade receiver placing one
// point per storey — has to be able to tell it from a tagged height.
//
// A tag that parses but is zero, negative or not finite is no height at all:
// taking it gave a building model validation refuses (height_m must be > 0),
// so it falls through to the next step, as the browser import's
// osmBuildingHeight does.
func buildingHeight(tags map[string]string) height {
	if h, ok := positive(parseHeightTag(tags["height"])); ok {
		return height{meters: h}
	}

	if levels, ok := positive(parseTagFloat(tags["building:levels"])); ok {
		return height{meters: levels * metersPerLevel, source: heightSourceLevels}
	}

	return height{meters: defaultBuildingHeightM, source: heightSourceAssumed}
}

// barrierHeight tries the height tag; if not found returns 2.0 m, which is a
// reasonable default for walls and fences — marked assumed for the same reason
// a building's default is. A non-positive tag is ignored, as for a building.
func barrierHeight(tags map[string]string) height {
	if h, ok := positive(parseHeightTag(tags["height"])); ok {
		return height{meters: h}
	}

	return height{meters: defaultBarrierHeightM, source: heightSourceAssumed}
}

// positive passes on a parsed value only when it is a usable height or storey
// count: finite and greater than zero.
func positive(v float64, ok bool) (float64, bool) {
	if !ok || !(v > 0) || math.IsInf(v, 1) {
		return 0, false
	}

	return v, true
}

// parseHeightTag strips " m" and "m" suffix, then parses as float64.
func parseHeightTag(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	s = strings.TrimSuffix(s, " m")
	s = strings.TrimSuffix(s, "m")
	s = strings.TrimSpace(s)

	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}

	return v, true
}

// parseTagFloat parses a tag value as float64, returning false if empty or unparseable.
func parseTagFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}

	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}

	return v, true
}

// lineCoords converts []Point{Lat, Lon} to []any{[]any{lon, lat}, ...}.
// GeoJSON coordinates are [longitude, latitude].
func lineCoords(geom []overpass.Point) []any {
	coords := make([]any, len(geom))
	for i, p := range geom {
		coords[i] = []any{p.Lon, p.Lat}
	}

	return coords
}

// polygonCoords converts geometry points to a GeoJSON polygon coordinate ring
// ([]any{ring}) where ring is []any{[]any{lon, lat}, ...}.
// Ensures the ring is closed (first point == last point).
// Returns nil if fewer than 4 points after closing.
func polygonCoords(geom []overpass.Point) []any {
	if len(geom) < 2 {
		return nil
	}

	// Build the ring with capacity for a possible closure point.
	ring := make([]any, 0, len(geom)+1)
	for _, p := range geom {
		ring = append(ring, []any{p.Lon, p.Lat})
	}

	// Ensure ring is closed: append first point if not equal to last.
	firstPt, firstOK := ring[0].([]any)
	lastPt, lastOK := ring[len(ring)-1].([]any)

	if firstOK && lastOK && (firstPt[0] != lastPt[0] || firstPt[1] != lastPt[1]) {
		ring = append(ring, []any{firstPt[0], firstPt[1]})
	}

	if len(ring) < minPolygonPoints {
		return nil
	}

	return []any{ring}
}
