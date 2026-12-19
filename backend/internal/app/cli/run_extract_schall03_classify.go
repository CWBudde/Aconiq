package cli

import (
	"slices"
	"strings"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadsplit"
)

// schall03SourceClass is what a normative Schall 03 run makes of one source
// feature.
type schall03SourceClass int

const (
	// schall03SourceUnknown carries no standard's data; it is refused.
	schall03SourceUnknown schall03SourceClass = iota
	// schall03SourceTrack carries schall03_operations: a Strecke or a yard
	// movement track.
	schall03SourceTrack
	// schall03SourceRangier carries schall03_yard_kind.
	schall03SourceRangier
	// schall03SourceTrackAndRangier carries both; it is refused.
	schall03SourceTrackAndRangier
	// schall03SourceOther carries another standard's emission data and no
	// rail marker: a road, an industrial or an aircraft source. It is left
	// out.
	schall03SourceOther
	// schall03SourceRail carries a rail marker but no Schall 03 track or
	// Rangier data: a rail line described for another module. It is refused.
	schall03SourceRail
	// schall03SourceOtherAndRail carries another standard's data and a rail
	// marker; it is refused.
	schall03SourceOtherAndRail
)

// schall03SourceClassification is a source's class, with the keys that
// decided it, for the refusal to name.
type schall03SourceClassification struct {
	class    schall03SourceClass
	otherKey string
	railKey  string
}

// schall03OtherStandardKeys are the keys another standard's extraction reads
// off a source as emission input, and that only its sources carry:
//
//   - roads (rls19-road, cnossos-road, bub-road): the OSM highway tag the
//     Overpass import keeps, lane_count, street_width_m and the RLS-19 speeds
//     per vehicle class;
//   - industry (cnossos-industry, bub-industry): the operating factors;
//   - aircraft (cnossos-aircraft, buf-aircraft): the airport, runway,
//     reference power, engine, bank angle, lateral offset, movement counts and
//     flight track heights.
//
// Keys a source of any kind may carry (surface_type, gradient_percent,
// junction_type, junction_distance_m, building_height_m, elevation_m) are not
// among them: they do not say whose source it is. dummy-freefield reads no
// property, and beb-exposure reads buildings, not sources.
var schall03OtherStandardKeys = []string{
	"highway", "lane_count", "street_width_m",
	"speed_pkw_kph", "speed_lkw1_kph", "speed_lkw2_kph", "speed_krad_kph",
	"operation_day_factor", "operation_evening_factor", "operation_night_factor",
	"airport_id", "runway_id", "reference_power_level_db", "engine_state_factor", "bank_angle_deg",
	"lateral_offset_m", "movement_day_per_hour", "movement_evening_per_hour", "movement_night_per_hour",
	"track_start_height_m", "track_end_height_m",
}

// schall03OtherStandardPrefixes are the namespaces of another standard's
// data: road_*, rls19_* (the RLS-19 directional sources and Parkplatz
// included), the traffic_* vehicle counts (a train count is not one),
// iso9613_*, industry_* and aircraft_*.
var schall03OtherStandardPrefixes = []string{"road_", "rls19_", "traffic_", "iso9613_", "industry_", "aircraft_"}

// classifySchall03Source says what a normative Schall 03 run makes of a
// source feature. A track or a Rangier source is computed. Otherwise:
//
//   - a source carrying another standard's emission data
//     (schall03OtherStandardKeys, schall03OtherStandardPrefixes) and no rail
//     marker is left out — a model may hold the roads, plants and flight
//     tracks other runs compute;
//   - a source carrying a rail marker — the railway tag, a rail_* or
//     schall03_* key or a train count, as roadsplit.RailProperty reads them
//     for the map — is refused, with or without other data: it is a rail line,
//     the run's own subject, without the data to compute it;
//   - a source carrying neither is refused.
//
// Keys are read in sorted order, so the keys named are the same on every run,
// and an empty value marks nothing.
func classifySchall03Source(feature modelgeojson.Feature) schall03SourceClassification {
	isTrack := hasSchall03Property(feature, propSchall03Operations)
	isRangier := isSchall03RangierSource(feature)

	switch {
	case isTrack && isRangier:
		return schall03SourceClassification{class: schall03SourceTrackAndRangier}
	case isTrack:
		return schall03SourceClassification{class: schall03SourceTrack}
	case isRangier:
		return schall03SourceClassification{class: schall03SourceRangier}
	}

	railKey, isRail := roadsplit.RailProperty(feature.Properties)
	otherKey, isOther := schall03OtherStandardProperty(feature)

	switch {
	case isOther && isRail:
		return schall03SourceClassification{class: schall03SourceOtherAndRail, otherKey: otherKey, railKey: railKey}
	case isOther:
		return schall03SourceClassification{class: schall03SourceOther, otherKey: otherKey}
	case isRail:
		return schall03SourceClassification{class: schall03SourceRail, railKey: railKey}
	default:
		return schall03SourceClassification{class: schall03SourceUnknown}
	}
}

// schall03OtherStandardProperty names the first property, in key order, that
// marks a source as another standard's; an empty value marks nothing.
func schall03OtherStandardProperty(feature modelgeojson.Feature) (string, bool) {
	for _, key := range sortedPropertyKeys(feature) {
		value := feature.Properties[key]
		if value == nil || value == "" {
			continue
		}

		if isSchall03OtherStandardKey(key) {
			return key, true
		}
	}

	return "", false
}

func isSchall03OtherStandardKey(key string) bool {
	if slices.Contains(schall03OtherStandardKeys, key) {
		return true
	}

	for _, prefix := range schall03OtherStandardPrefixes {
		if strings.HasPrefix(key, prefix) && !strings.HasSuffix(key, "_trains_per_hour") {
			return true
		}
	}

	return false
}

// schall03LeftOutSourcesListed is how many left-out source ids the run log
// names.
const schall03LeftOutSourcesListed = 20

// logSchall03LeftOutSources records the other standards' sources a rail run
// left out, naming the first schall03LeftOutSourcesListed of them; nothing
// when there are none.
func logSchall03LeftOutSources(log *runLog, ids []string) {
	if len(ids) == 0 {
		return
	}

	listed := ids
	suffix := ""

	if len(listed) > schall03LeftOutSourcesListed {
		listed = listed[:schall03LeftOutSourcesListed]
		suffix = ",…"
	}

	log.addf("schall03_left_out_sources=%d ids=%s%s", len(ids), strings.Join(listed, ","), suffix)
}
