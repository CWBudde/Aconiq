package modules

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// Property names of the Rangier- und Umschlagbahnhof vocabulary (Tabelle 10).
// The GeoJSON keys say "yard"; the Go names avoid the word, which means a
// building's courtyard in this codebase.  See docs/geojson-schema-v1.md.
const (
	// propSchall03RangierKind makes a source feature a Rangier source: a
	// Beiblatt 3 source or Abdrücken (schall03.RangierSource).
	propSchall03RangierKind          = "schall03_yard_kind"
	propSchall03RangierEventsDay     = "schall03_yard_events_per_hour_day"
	propSchall03RangierEventsNight   = "schall03_yard_events_per_hour_night"
	propSchall03RangierBrake         = "schall03_yard_brake"
	propSchall03RangierBrakeElements = "schall03_yard_brake_elements"
	propSchall03RangierRetardersPerM = "schall03_yard_retarders_per_m"
	propSchall03RangierTechnik       = "schall03_yard_technik"
	propSchall03RangierFriction      = "schall03_yard_friction_modifier"
	propSchall03RangierFz            = "schall03_yard_fz"
	propSchall03RangierSpeedKPH      = "schall03_yard_speed_kph"

	// propSchall03RangierMovements marks a track (a source carrying
	// schall03_operations) as a yard movement track, Tabelle 10 rows 2 and 3
	// (schall03.TrackSegment.Rangier).
	propSchall03RangierMovements = "schall03_yard_movements"

	propPrefixSchall03        = "schall03_"
	propPrefixSchall03Rangier = "schall03_yard_"
)

// schall03RangierSourceKeys are the schall03_* keys a Rangier source reads.
// elevation_m is read too; it is not a schall03_* key.
var schall03RangierSourceKeys = []string{
	propSchall03RangierKind, propSchall03RangierEventsDay, propSchall03RangierEventsNight,
	propSchall03RangierBrake, propSchall03RangierBrakeElements, propSchall03RangierRetardersPerM,
	propSchall03RangierTechnik, propSchall03RangierFriction, propSchall03RangierFz, propSchall03RangierSpeedKPH,
	propSchall03WaterFraction,
}

// schall03RangierFixedKeys are keys a user might reach for to set what the
// norm fixes, each with the reason it is refused.
var schall03RangierFixedKeys = map[string]string{
	"schall03_yard_kl":       "K_L is fixed by Tabelle 11 for the source's kind",
	"schall03_yard_k_l":      "K_L is fixed by Tabelle 11 for the source's kind",
	"schall03_yard_kla":      "K_LA is fixed by Tabelle 11; set schall03_yard_friction_modifier where it applies",
	"schall03_yard_height_m": "the source height h_s is fixed by Beiblatt 3 (Abdrücken: Höhenbereich 2 of Tabelle 10)",
	"schall03_yard_lwa":      "the sound power is fixed by Beiblatt 3",
}

// hasSchall03Property reports whether the feature carries key with a value.
func hasSchall03Property(feature modelgeojson.Feature, key string) bool {
	raw, ok := feature.Properties[key]

	return ok && raw != nil
}

// isSchall03RangierSource reports whether a source feature is a Rangier
// source: one carrying schall03_yard_kind.
func isSchall03RangierSource(feature modelgeojson.Feature) bool {
	return hasSchall03Property(feature, propSchall03RangierKind)
}

// appendSchall03Source sorts one source feature into what the normative
// chain computes: a track (a Strecke or a yard movement track) or a Rangier
// source. Another standard's source is left out and recorded for the run log,
// since a rail run over a model that also holds the roads, plants and flight
// tracks other runs compute is no mistake. Any other source is refused by name
// rather than dropped: the rejected sources are already gone (sourcereview),
// so whatever else reaches here was meant to be computed.
func appendSchall03Source(
	scene *schall03NormativeScene,
	feature modelgeojson.Feature,
	featureIndex int,
	allowedSourceType map[string]struct{},
) error {
	classified := roadrail.ClassifySchall03(feature.Properties)

	switch classified.Class {
	case roadrail.Schall03TrackAndRangier:
		return validationErrorf(
			"feature %q carries both %q and %q: a track's movements are its %s (with %s: true on a yard track); "+
				"a Rangier source is a separate feature",
			feature.ID, propSchall03RangierKind, propSchall03Operations,
			propSchall03Operations, propSchall03RangierMovements,
		)
	case roadrail.Schall03Rangier:
		err := checkSchall03SourceType(feature, allowedSourceType)
		if err != nil {
			return err
		}

		return appendSchall03RangierSources(scene, feature, featureIndex)
	case roadrail.Schall03Track:
		return appendSchall03Segments(scene, feature, featureIndex, allowedSourceType)
	case roadrail.Schall03Other:
		scene.LeftOutSources = append(scene.LeftOutSources, feature.ID)

		return nil
	case roadrail.Schall03OtherAndRail:
		return validationErrorf(
			"source feature %q carries another standard's data (%q) and rail data (%q), so it is neither left out "+
				"as another standard's source nor computed as a track. If it is a track, give it %q (see "+
				"docs/geojson-schema-v1.md); otherwise remove the property that does not belong",
			feature.ID, classified.OtherKey, classified.RailKey, propSchall03Operations,
		)
	case roadrail.Schall03Rail:
		return validationErrorf(
			"source feature %q is a rail line (it carries %q) without %q, so the normative Schall 03 chain has "+
				"nothing to compute it from. Give it %q, or %q for a source of a Rangier- oder Umschlagbahnhof "+
				"(see docs/geojson-schema-v1.md)",
			feature.ID, classified.RailKey, propSchall03Operations, propSchall03Operations, propSchall03RangierKind,
		)
	default:
		return validationErrorf(
			"source feature %q carries neither %q (a track) nor %q (a Rangier source), nor any other standard's "+
				"data, so the normative Schall 03 chain has nothing to compute it from. Add one "+
				"(see docs/geojson-schema-v1.md), or remove the feature",
			feature.ID, propSchall03Operations, propSchall03RangierKind,
		)
	}
}

func checkSchall03SourceType(feature modelgeojson.Feature, allowedSourceType map[string]struct{}) error {
	normalizedSourceType := strings.ToLower(strings.TrimSpace(feature.SourceType))
	if normalizedSourceType == "" {
		return nil
	}

	if _, supported := allowedSourceType[normalizedSourceType]; !supported {
		return validationErrorf("feature %q source_type %q is not supported by selected standard/profile", feature.ID, feature.SourceType)
	}

	return nil
}

// checkSchall03TrackRangierKeys refuses on a track the Rangier source keys,
// which a track would otherwise carry unread.
func checkSchall03TrackRangierKeys(feature modelgeojson.Feature) error {
	for _, key := range sortedPropertyKeys(feature) {
		if !strings.HasPrefix(key, propPrefixSchall03Rangier) || key == propSchall03RangierMovements {
			continue
		}

		return validationErrorf(
			"feature %q property %q applies to a Rangier source (a feature with %q), not to a track",
			feature.ID, key, propSchall03RangierKind,
		)
	}

	return nil
}

// checkSchall03RangierKeys refuses on a Rangier source every schall03_* key it
// does not read, and a height_m: what the norm fixes the user cannot set, and
// a track's or barrier's property would otherwise be carried unread.
func checkSchall03RangierKeys(feature modelgeojson.Feature) error {
	if feature.HeightM != nil {
		return validationErrorf(
			"Rangier source %q carries height_m: the source height h_s is fixed by Beiblatt 3 (Abdrücken: Höhenbereich 2 "+
				"of Tabelle 10) and cannot be set; give the absolute Z of SO/FO under the source as elevation_m",
			feature.ID,
		)
	}

	for _, key := range sortedPropertyKeys(feature) {
		if !strings.HasPrefix(key, propPrefixSchall03) || slices.Contains(schall03RangierSourceKeys, key) {
			continue
		}

		if reason, fixed := schall03RangierFixedKeys[key]; fixed {
			return validationErrorf("Rangier source %q property %q cannot be set: %s", feature.ID, key, reason)
		}

		if strings.HasPrefix(key, propPrefixSchall03Rangier) {
			return validationErrorf(
				"Rangier source %q property %q is not part of the Rangier vocabulary; expected %s",
				feature.ID, key, strings.Join(schall03RangierSourceKeys, ", "),
			)
		}

		return validationErrorf("Rangier source %q property %q does not apply to a Rangier source", feature.ID, key)
	}

	return nil
}

func sortedPropertyKeys(feature modelgeojson.Feature) []string {
	keys := make([]string, 0, len(feature.Properties))
	for key := range feature.Properties {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// appendSchall03RangierSources converts one Rangier source feature into a
// schall03.RangierSource per geometry part. The library's Validate decides
// what a kind needs and refuses, the geometry included: a Punktschallquelle
// takes one point, a Linienschallquelle a line.
func appendSchall03RangierSources(scene *schall03NormativeScene, feature modelgeojson.Feature, featureIndex int) error {
	err := checkSchall03RangierKeys(feature)
	if err != nil {
		return err
	}

	template, err := parseSchall03RangierTemplate(feature)
	if err != nil {
		return err
	}

	parts, err := schall03RangierGeometry(feature)
	if err != nil {
		return domainerrors.New(domainerrors.KindValidation, extractNormativeScope, fmt.Sprintf("Rangier source %q", feature.ID), err)
	}

	baseID := strings.TrimSpace(feature.ID)
	if baseID == "" {
		baseID = fmt.Sprintf("schall03-rangier-%03d", featureIndex)
	}

	for partIndex, part := range parts {
		source := template
		source.ID = baseID

		if len(parts) > 1 {
			source.ID = fmt.Sprintf("%s-%02d", baseID, partIndex+1)
		}

		source.Geometry = part

		validateErr := source.Validate()
		if validateErr != nil {
			return domainerrors.New(
				domainerrors.KindValidation, extractNormativeScope,
				fmt.Sprintf("Rangier source %q (%s geometry)", feature.ID, feature.GeometryType), validateErr,
			)
		}

		scene.RangierSources = append(scene.RangierSources, source)
	}

	return nil
}

// schall03RangierGeometry reads the feature's parts: a Point or each point of
// a MultiPoint, a LineString or each line of a MultiLineString.
func schall03RangierGeometry(feature modelgeojson.Feature) ([][]geo.Point2D, error) {
	switch feature.GeometryType {
	case modelgeojson.GeometryTypePoint, "MultiPoint":
		points, err := sourcePointsFromFeature(feature, schall03.StandardID)
		if err != nil {
			return nil, err
		}

		parts := make([][]geo.Point2D, len(points))
		for i, point := range points {
			parts[i] = []geo.Point2D{point}
		}

		return parts, nil
	default:
		return lineStringsFromFeature(feature, schall03.StandardID)
	}
}

// parseSchall03RangierTemplate reads every property of a Rangier source but
// its geometry.
func parseSchall03RangierTemplate(feature modelgeojson.Feature) (schall03.RangierSource, error) {
	var source schall03.RangierSource

	kind, _, err := featurePropertyString(feature, propSchall03RangierKind)
	if err != nil {
		return source, propertyError(feature.ID, propSchall03RangierKind, err)
	}

	source.Kind = schall03.RangierSourceKind(kind)

	for _, key := range []string{propSchall03RangierEventsDay, propSchall03RangierEventsNight} {
		if !hasSchall03Property(feature, key) {
			return source, validationErrorf(
				"Rangier source %q requires property %q (events per hour, averaged over the period; 0 for a silent period)",
				feature.ID, key,
			)
		}
	}

	err = parseSchall03RangierStrings(feature, &source)
	if err != nil {
		return source, err
	}

	err = parseSchall03RangierNumbers(feature, &source)
	if err != nil {
		return source, err
	}

	err = parseSchall03RangierWholeNumbers(feature, &source)
	if err != nil {
		return source, err
	}

	friction, _, err := featurePropertyBool(feature, propSchall03RangierFriction)
	if err != nil {
		return source, propertyError(feature.ID, propSchall03RangierFriction, err)
	}

	source.FrictionModifier = friction

	return source, nil
}

func parseSchall03RangierStrings(feature modelgeojson.Feature, source *schall03.RangierSource) error {
	brake, _, err := featurePropertyString(feature, propSchall03RangierBrake)
	if err != nil {
		return propertyError(feature.ID, propSchall03RangierBrake, err)
	}

	technik, _, err := featurePropertyString(feature, propSchall03RangierTechnik)
	if err != nil {
		return propertyError(feature.ID, propSchall03RangierTechnik, err)
	}

	source.Brake = schall03.RangierBrake(brake)
	source.Technik = schall03.RangierTechnik(technik)

	return nil
}

func parseSchall03RangierNumbers(feature modelgeojson.Feature, source *schall03.RangierSource) error {
	for _, field := range []struct {
		key    string
		target *float64
	}{
		{propSchall03RangierEventsDay, &source.EventsPerHourDay},
		{propSchall03RangierEventsNight, &source.EventsPerHourNight},
		{propSchall03RangierRetardersPerM, &source.RetardersPerM},
		{propSchall03RangierSpeedKPH, &source.SpeedKPH},
		{propElevationM, &source.ElevationM},
		{propSchall03WaterFraction, &source.WaterBodyFractionW},
	} {
		value, ok, err := FeaturePropertyFloat(feature, field.key)
		if err != nil {
			return propertyError(feature.ID, field.key, err)
		}

		if ok {
			*field.target = value
		}
	}

	return nil
}

func parseSchall03RangierWholeNumbers(feature modelgeojson.Feature, source *schall03.RangierSource) error {
	for _, field := range []struct {
		key    string
		target *int
	}{
		{propSchall03RangierBrakeElements, &source.BrakeElements},
		{propSchall03RangierFz, &source.Fz},
	} {
		value, ok, err := FeaturePropertyFloat(feature, field.key)
		if err != nil {
			return propertyError(feature.ID, field.key, err)
		}

		if !ok {
			continue
		}

		if value != math.Trunc(value) || math.Abs(value) > math.MaxInt32 {
			return validationErrorf("Rangier source %q property %q must be a whole number, got %v", feature.ID, field.key, value)
		}

		*field.target = int(value)
	}

	return nil
}

// schall03RangierMovements reads schall03_yard_movements off a track.
func schall03RangierMovements(feature modelgeojson.Feature) (bool, error) {
	rangier, _, err := featurePropertyBool(feature, propSchall03RangierMovements)
	if err != nil {
		return false, propertyError(feature.ID, propSchall03RangierMovements, err)
	}

	return rangier, nil
}

// schall03PreviewRefusesRangierSources refuses a model with a Rangier source
// on the preview chain, which would otherwise compute a yard line as a train
// and has no Beiblatt 3 source to compute a point from.
func schall03PreviewRefusesRangierSources(model modelgeojson.Model) error {
	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindSource || !isSchall03RangierSource(feature) {
			continue
		}

		return domainerrors.New(
			domainerrors.KindValidation,
			"cli.extractSchall03Sources",
			fmt.Sprintf(
				"feature %q is a Rangier source (%s), which only the normative chain computes; "+
					"schall03_engine=preview has no Beiblatt 3 data to compute it from",
				feature.ID, propSchall03RangierKind,
			),
			nil,
		)
	}

	return nil
}
