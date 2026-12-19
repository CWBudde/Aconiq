// Package roadrail tells a road source from a rail source by the data it
// carries, for the runs that must not compute one as the other.
//
// A model may hold the roads an RLS-19 run computes and the tracks a
// Schall 03 run computes side by side, and each run leaves the other's
// sources out. Rail is what roadsplit.RailProperty reads; road data is
// defined here, once, and so is what a normative Schall 03 run makes of a
// source (ClassifySchall03) and which engine it runs (ResolveSchall03Engine).
// `aconiq run` and the WASM kernel's `reviewSources` both decide through this
// package (RunLeaveOut), so the two targets leave out the same sources and
// refuse the same ones in the same words.
package roadrail

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadsplit"
)

// roadDataKeys are the keys a road extraction (rls19-road, cnossos-road,
// bub-road) reads off a source as emission input, and that only a road
// carries: the OSM highway tag the Overpass import keeps, lane_count,
// street_width_m and the RLS-19 speeds per vehicle class. Keys a source of any
// kind may carry (surface_type, gradient_percent, junction_type,
// junction_distance_m, building_height_m, elevation_m) are not among them:
// they do not say whose source it is.
var roadDataKeys = []string{
	"highway", "lane_count", "street_width_m",
	"speed_pkw_kph", "speed_lkw1_kph", "speed_lkw2_kph", "speed_krad_kph",
}

// roadDataPrefixes are the namespaces of road data: road_*, rls19_* (the
// RLS-19 directional sources and Parkplatz included) and the traffic_*
// vehicle counts (a train count is not one: InNamespace).
var roadDataPrefixes = []string{"road_", "rls19_", "traffic_"}

// RoadDataKeys returns the keys that are road data wherever they appear.
func RoadDataKeys() []string {
	return slices.Clone(roadDataKeys)
}

// RoadDataPrefixes returns the namespaces of road data.
func RoadDataPrefixes() []string {
	return slices.Clone(roadDataPrefixes)
}

// IsRoadDataKey reports whether a property key is road data.
func IsRoadDataKey(key string) bool {
	return slices.Contains(roadDataKeys, key) || InNamespace(key, roadDataPrefixes)
}

// InNamespace reports whether key lies in one of the namespaces. A train count
// (*_trains_per_hour) is rail data in any of them.
func InNamespace(key string, prefixes []string) bool {
	if strings.HasSuffix(key, "_trains_per_hour") {
		return false
	}

	for _, prefix := range prefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}

	return false
}

// RoadDataProperty names the first property, in key order, that marks a
// source as a road; an empty value marks nothing.
func RoadDataProperty(props map[string]any) (string, bool) {
	for _, key := range slices.Sorted(maps.Keys(props)) {
		value := props[key]
		if value == nil || value == "" {
			continue
		}

		if IsRoadDataKey(key) {
			return key, true
		}
	}

	return "", false
}

// Class is what a road run makes of one source.
type Class int

const (
	// Road carries road data, or neither road nor rail data: a plain line
	// takes the run-wide traffic defaults, as it always has. It is computed.
	Road Class = iota
	// Rail carries a rail marker and no road data: a rail line or a
	// Schall 03 source of a model that also holds roads. It is left out.
	Rail
	// RoadAndRail carries both; it is refused.
	RoadAndRail
)

// Classification is a source's class, with the keys that decided it, for a
// refusal to name.
type Classification struct {
	Class   Class
	RoadKey string
	RailKey string
}

// Classify says what a road run makes of a source with these properties —
// the mirror of what a normative Schall 03 run makes of it:
//
//   - a source with rail data and no road data is Rail, left out: a model may
//     hold the tracks a Schall 03 run computes;
//   - a source with both is RoadAndRail, refused: it is neither a road with
//     the rail key stray nor a track with the road key stray, and the run
//     cannot tell which;
//   - any other source is a Road, a plain line with neither included.
//
// Keys are read in sorted order, so the keys named are the same on every run,
// and an empty value marks nothing.
func Classify(props map[string]any) Classification {
	railKey, isRail := roadsplit.RailProperty(props)
	if !isRail {
		return Classification{Class: Road}
	}

	roadKey, isRoad := RoadDataProperty(props)
	if isRoad {
		return Classification{Class: RoadAndRail, RoadKey: roadKey, RailKey: railKey}
	}

	return Classification{Class: Rail, RailKey: railKey}
}

// op is the operation an RLS-19 refusal names, on both targets.
const op = "run.sources"

// RLS19LeavesOut reports whether an RLS-19 run leaves a source feature out as
// a rail source, and refuses one marked as both road and rail. It reads the
// properties only, so a rail source is left out whatever its geometry.
func RLS19LeavesOut(feature modelgeojson.Feature) (bool, error) {
	classified := Classify(feature.Properties)

	switch classified.Class {
	case Rail:
		return true, nil
	case RoadAndRail:
		return false, domainerrors.New(domainerrors.KindValidation, op, fmt.Sprintf(
			"source feature %q carries road data (%q) and rail data (%q), so it is neither computed as a road "+
				"nor left out as a rail source. Remove the property that does not belong (see docs/geojson-schema-v1.md)",
			feature.ID, classified.RoadKey, classified.RailKey,
		), nil)
	default:
		return false, nil
	}
}

// RLS19LeftOut names the rail sources an RLS-19 run over model leaves out, in
// model order, and refuses the model if a source is marked as both road and
// rail. The model is the one the run computes: its rejected sources are
// already gone (sourcereview), so a rejected rail source is not named here.
// It is the RLS-19 run's sourcereview.LeaveOut, so a proposed rail source it
// names is not held to the unconfirmed gate.
func RLS19LeftOut(model modelgeojson.Model) ([]string, error) {
	ids := []string{}

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindSource {
			continue
		}

		leftOut, err := RLS19LeavesOut(feature)
		if err != nil {
			return nil, err
		}

		if leftOut {
			ids = append(ids, feature.ID)
		}
	}

	return ids, nil
}
