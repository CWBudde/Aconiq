package roadrail

import (
	"errors"
	"maps"
	"slices"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadsplit"
	"github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// The keys that make a source feature a normative Schall 03 source: a track
// (a Strecke or a yard movement track) carries its train operations, a source
// of a Rangier- oder Umschlagbahnhof its kind. See docs/geojson-schema-v1.md.
const (
	Schall03OperationsKey = "schall03_operations"
	Schall03YardKindKey   = "schall03_yard_kind"
)

// Schall03Class is what a normative Schall 03 run makes of one source.
type Schall03Class int

const (
	// Schall03Unknown carries no standard's data; it is refused.
	Schall03Unknown Schall03Class = iota
	// Schall03Track carries schall03_operations: a Strecke or a yard
	// movement track.
	Schall03Track
	// Schall03Rangier carries schall03_yard_kind.
	Schall03Rangier
	// Schall03TrackAndRangier carries both; it is refused.
	Schall03TrackAndRangier
	// Schall03Other carries another standard's emission data and no rail
	// marker: a road, an industrial or an aircraft source. It is left out.
	Schall03Other
	// Schall03Rail carries a rail marker but no Schall 03 track or Rangier
	// data: a rail line described for another module. It is refused.
	Schall03Rail
	// Schall03OtherAndRail carries another standard's data and a rail marker;
	// it is refused.
	Schall03OtherAndRail
)

// Schall03Classification is a source's class, with the keys that decided it,
// for a refusal to name.
type Schall03Classification struct {
	Class    Schall03Class
	OtherKey string
	RailKey  string
}

// schall03OtherStandardKeys are the keys another standard's extraction reads
// off a source as emission input, and that only its sources carry:
//
//   - roads: roadDataKeys, the one definition of road data, by which an
//     RLS-19 run tells its roads from the tracks a Schall 03 run computes;
//   - industry (cnossos-industry, bub-industry): the operating factors;
//   - aircraft (cnossos-aircraft, buf-aircraft): the airport, runway,
//     reference power, engine, bank angle, lateral offset, movement counts and
//     flight track heights.
//
// dummy-freefield reads no property, and beb-exposure reads buildings, not
// sources.
var schall03OtherStandardKeys = slices.Concat(roadDataKeys, []string{
	"operation_day_factor", "operation_evening_factor", "operation_night_factor",
	"airport_id", "runway_id", "reference_power_level_db", "engine_state_factor", "bank_angle_deg",
	"lateral_offset_m", "movement_day_per_hour", "movement_evening_per_hour", "movement_night_per_hour",
	"track_start_height_m", "track_end_height_m",
})

// schall03OtherStandardPrefixes are the namespaces of another standard's
// data: roadDataPrefixes, iso9613_*, industry_* and aircraft_*.
var schall03OtherStandardPrefixes = slices.Concat(roadDataPrefixes, []string{"iso9613_", "industry_", "aircraft_"})

// ClassifySchall03 says what a normative Schall 03 run makes of a source with
// these properties. A track or a Rangier source is computed. Otherwise:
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
// A track or Rangier key marks its source whatever its value, except null.
// The other keys are read in sorted order, so the keys named are the same on
// every run, and an empty value marks nothing.
func ClassifySchall03(props map[string]any) Schall03Classification {
	isTrack := hasValue(props, Schall03OperationsKey)
	isRangier := hasValue(props, Schall03YardKindKey)

	switch {
	case isTrack && isRangier:
		return Schall03Classification{Class: Schall03TrackAndRangier}
	case isTrack:
		return Schall03Classification{Class: Schall03Track}
	case isRangier:
		return Schall03Classification{Class: Schall03Rangier}
	}

	railKey, isRail := roadsplit.RailProperty(props)
	otherKey, isOther := schall03OtherStandardProperty(props)

	switch {
	case isOther && isRail:
		return Schall03Classification{Class: Schall03OtherAndRail, OtherKey: otherKey, RailKey: railKey}
	case isOther:
		return Schall03Classification{Class: Schall03Other, OtherKey: otherKey}
	case isRail:
		return Schall03Classification{Class: Schall03Rail, RailKey: railKey}
	default:
		return Schall03Classification{Class: Schall03Unknown}
	}
}

// hasValue reports whether props carries key with a value other than null.
func hasValue(props map[string]any, key string) bool {
	raw, ok := props[key]

	return ok && raw != nil
}

// schall03OtherStandardProperty names the first property, in key order, that
// marks a source as another standard's; an empty value marks nothing.
func schall03OtherStandardProperty(props map[string]any) (string, bool) {
	for _, key := range slices.Sorted(maps.Keys(props)) {
		value := props[key]
		if value == nil || value == "" {
			continue
		}

		if isSchall03OtherStandardKey(key) {
			return key, true
		}
	}

	return "", false
}

// isSchall03OtherStandardKey reports whether a key is another standard's
// data; a train count never is (InNamespace).
func isSchall03OtherStandardKey(key string) bool {
	return slices.Contains(schall03OtherStandardKeys, key) || InNamespace(key, schall03OtherStandardPrefixes)
}

// HasSchall03NormativeTracks reports whether any source feature declares
// normative train operations or is a Rangier source. This is the signal the
// `auto` engine setting resolves on: without either there is no Zugart, no Fz
// composition and no Beiblatt 3 source, and therefore nothing for Anlage 2 to
// compute from. A yard with no Strecke has something.
func HasSchall03NormativeTracks(model modelgeojson.Model) bool {
	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindSource {
			continue
		}

		if hasValue(feature.Properties, Schall03OperationsKey) || hasValue(feature.Properties, Schall03YardKindKey) {
			return true
		}
	}

	return false
}

// Why a configured schall03_engine does not resolve. `aconiq run` refuses
// each in its own words.
var (
	// ErrSchall03EngineInvalid: the setting names no engine.
	ErrSchall03EngineInvalid = errors.New("schall03_engine names no engine")
	// ErrSchall03TracksMissing: auto or normative over a model without a
	// track or a Rangier source.
	ErrSchall03TracksMissing = errors.New("schall03_engine requires normative track data")
)

// ResolveSchall03Engine turns the configured engine setting into the chain
// that will actually run over model.
//
// `auto` never falls back on its own: a model without normative track data has
// no Zugart and no Fz composition, so there is nothing for Beiblatt 1/2 to
// compute from, and the alternative — quietly running invented spectra under a
// normative standard ID — is the failure mode this resolution exists to
// prevent. Reaching the preview chain takes an explicit opt-in.
func ResolveSchall03Engine(configured string, model modelgeojson.Model) (string, error) {
	switch configured {
	case schall03.EngineNormative, schall03.EngineAuto:
		if !HasSchall03NormativeTracks(model) {
			return "", ErrSchall03TracksMissing
		}

		return schall03.EngineNormative, nil
	case schall03.EnginePreview:
		return schall03.EnginePreview, nil
	default:
		return "", ErrSchall03EngineInvalid
	}
}

// LeaveOut is a run's rule for the sources it leaves out as another
// standard's: handed the model without its rejected sources, it names them or
// refuses the model. It is the shape of sourcereview.LeaveOut, spelt out
// rather than imported, because sourcereview asks this package which rule a
// run applies (RunLeaveOut).
type LeaveOut = func(model modelgeojson.Model) ([]string, error)

// Schall03LeftOut is the rule by which a Schall 03 run with the configured
// engine leaves another standard's sources out, for sourcereview.Review to
// keep them out of the unconfirmed gate: the Schall03Other sources, the ones
// the normative extraction leaves out and names in its run log. Only the
// normative chain leaves anything out; an engine that does not resolve to it
// leaves nothing out here, and the run refuses or computes the sources as it
// always has.
func Schall03LeftOut(engine string) LeaveOut {
	return func(model modelgeojson.Model) ([]string, error) {
		ids := []string{}

		if !schall03ResolvesNormative(engine, model) {
			return ids, nil
		}

		for _, feature := range model.Features {
			if feature.Kind == modelgeojson.FeatureKindSource && ClassifySchall03(feature.Properties).Class == Schall03Other {
				ids = append(ids, feature.ID)
			}
		}

		return ids, nil
	}
}

// schall03ResolvesNormative reports whether the configured engine resolves to
// the normative chain over model. An engine that does not resolve at all is
// refused by the run itself, in its own words.
func schall03ResolvesNormative(engine string, model modelgeojson.Model) bool {
	resolved, err := ResolveSchall03Engine(engine, model)

	return err == nil && resolved == schall03.EngineNormative
}

// leaveOutParams are the run parameters RunLeaveOut reads: the only ones that
// change which sources a run leaves out as another standard's. The run dialog
// asks reviewSources again only when one of these changes, and sends no
// other; frontend/src/model/source-review.ts names the same list
// (LEAVE_OUT_PARAMS), and a test there reads it off this line.
var leaveOutParams = []string{"schall03_engine"}

// LeaveOutParams returns the run parameters RunLeaveOut reads.
func LeaveOutParams() []string {
	return slices.Clone(leaveOutParams)
}

// RunLeaveOut is the rule by which a run of standardID with params leaves
// another standard's sources out: an RLS-19 run its rail sources
// (RLS19LeftOut), a Schall 03 run the roads, plants and flight tracks when its
// schall03_engine resolves to the normative chain (Schall03LeftOut; unset
// reads as the descriptor's default, auto). nil for every other run, which
// leaves nothing out. `aconiq run` and the WASM kernel's `reviewSources` both
// ask it, so the two gate the same sources.
//
// It reads only the parameters LeaveOutParams names, and reads them as given:
// the caller normalises them through the standard's parameter schema first,
// as `aconiq run` and sourcereview.Answer do.
func RunLeaveOut(standardID string, params map[string]string) LeaveOut {
	switch standardID {
	case road.StandardID:
		return RLS19LeftOut
	case schall03.StandardID:
		engine, set := params[schall03.ParamEngine]
		if !set {
			engine = schall03.EngineAuto
		}

		return Schall03LeftOut(engine)
	default:
		return nil
	}
}
