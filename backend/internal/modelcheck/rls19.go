package modelcheck

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/roadsplit"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

// The properties of a road source, as the RLS-19 extraction reads them
// (internal/standards/modules, buildRLS19RoadSource).
const (
	keySurfaceType     = "surface_type"
	keyGradientPercent = "gradient_percent"
	keyRoadSpeed       = "road_speed_kph"
	keyElevation       = "elevation_m"
	keyElevations      = "centerline_elevations"
	keyLaneCount       = "lane_count"

	keyReviewRequired = "source_acoustics_review_required"
	keyReviewed       = "source_acoustics_reviewed"
)

// keyUnreadSurcharge is a surcharge in dB the model editor used to offer. No
// run has read it since the Mehrfachreflexionszuschlag is computed from
// building_height_m and street_width_m (road.MultipleReflectionSurcharge).
// Models keep the value; checkRoad says that it does nothing.
const keyUnreadSurcharge = "reflection_surcharge_db"

var (
	speedKeys = []string{"speed_pkw_kph", "speed_lkw1_kph", "speed_lkw2_kph", "speed_krad_kph"}

	trafficKeys = []string{
		"traffic_day_pkw", "traffic_day_lkw1", "traffic_day_lkw2", "traffic_day_krad",
		"traffic_night_pkw", "traffic_night_lkw1", "traffic_night_lkw2", "traffic_night_krad",
	}
)

// The §3.4 Parkplatz properties, as extract_rls19_parking.go spells them.
const (
	propParkingNumSpaces      = "rls19_parking_num_spaces"
	propParkingType           = "rls19_parking_type"
	propParkingFacilityType   = "rls19_parking_facility_type"
	propParkingMovementsDay   = "rls19_parking_movements_per_space_day"
	propParkingMovementsNight = "rls19_parking_movements_per_space_night"
)

// The numbers a run reads of a road and of a Parkplatz, each with its older
// spellings. A road's elevation_m is not among them: a run reads it only where
// the line states no other height (checkRoadHeights).
var (
	roadNumberKeys = append([][]string{
		{keyRoadSpeed},
		{keyGradientPercent, "road_gradient_percent"},
		{"junction_distance_m", "road_junction_distance_m"},
		{keyLaneCount},
		{roadsplit.PropertyInheritedTrafficShare},
		{"building_height_m"},
		{"street_width_m"},
	}, singleKeys(slices.Concat(speedKeys, trafficKeys))...)

	parkingNumberKeys = singleKeys([]string{
		propParkingNumSpaces, propParkingMovementsDay, propParkingMovementsNight, keyElevation,
	})
)

// roadBounds are the numbers of a road a run refuses outside a range that no
// finding of their own names.
var roadBounds = []struct {
	key      string
	expected string
	allows   func(value float64) bool
}{
	{keyLaneCount, "1, 2, 3, …", func(v float64) bool { return v >= 1 && math.Trunc(v) == v }},
	{roadsplit.PropertyInheritedTrafficShare, "> 0, ≤ 1", func(v float64) bool { return v > 0 && v <= 1 }},
	{"building_height_m", "≥ 0", func(v float64) bool { return v >= 0 }},
	{"street_width_m", "≥ 0", func(v float64) bool { return v >= 0 }},
}

func singleKeys(keys []string) [][]string {
	groups := make([][]string, 0, len(keys))
	for _, key := range keys {
		groups = append(groups, []string{key})
	}

	return groups
}

// parkingProperties mark an area source as a Parkplatz. An area source is also
// an input of the industry standards, which this check, knowing no standard,
// must not measure by §3.4; one that carries none of them is refused by the
// RLS-19 run that reads it.
var parkingProperties = []string{
	propParkingNumSpaces, propParkingType, propParkingFacilityType, propParkingMovementsDay, propParkingMovementsNight,
}

// The names of params more than one finding carries.
const (
	paramField    = "field"
	paramValue    = "value"
	paramExpected = "expected"
)

// rls19Checker adds the RLS-19 findings to a report, by the value lists and
// bounds the rls19-road module publishes.
type rls19Checker struct {
	report *modelgeojson.ValidationReport

	surfaces      []string
	junctions     []string
	lotTypes      []string
	facilityTypes []string
}

func newRLS19Checker(report *modelgeojson.ValidationReport) rls19Checker {
	return rls19Checker{
		report:        report,
		surfaces:      road.SurfaceTypeNames(),
		junctions:     road.JunctionTypeNames(),
		lotTypes:      road.ParkingLotTypeNames(),
		facilityTypes: road.ParkingFacilityTypeNames(),
	}
}

// check looks at one feature. A rejected source is not computed
// (sourcereview.Review leaves it out), so its inputs are not checked either.
func (c rls19Checker) check(feature modelgeojson.Feature) {
	if feature.Kind != modelgeojson.FeatureKindSource ||
		feature.Properties[modelgeojson.PropertyReviewStatus] == geo.ReviewStatusRejected {
		return
	}

	switch feature.SourceType {
	case modelgeojson.SourceTypeLine:
		c.checkRoad(feature)
	case modelgeojson.SourceTypeArea:
		c.checkParking(feature)
	}
}

// checkRoad looks at a line source, unless it is a rail source, which an RLS-19
// run leaves out. One with rls19_directional_sources is checked as the sources
// the run makes of it, and a finding they share is reported once.
func (c rls19Checker) checkRoad(feature modelgeojson.Feature) {
	class := roadrail.Classify(feature.Properties).Class
	if class == roadrail.Rail {
		return
	}

	found := modelgeojson.ValidationReport{}
	each := c
	each.report = &found

	for _, view := range roadViews(feature) {
		each.checkRoadVocabularies(feature.ID, view.properties)
		found.Warnings = append(found.Warnings, refusedNumbers(levelWarning, feature.ID, view.properties, roadNumberKeys)...)
		each.checkRoadNumbers(feature.ID, view.properties)
		each.checkRoadHeights(feature.ID, view)
	}

	c.report.Errors = append(c.report.Errors, distinct(found.Errors)...)
	c.report.Warnings = append(c.report.Warnings, distinct(found.Warnings)...)

	// A source the reader has signed off is done: the import's flag stays, as
	// the record that its acoustics were guessed.
	if feature.Properties[keyReviewRequired] == true && feature.Properties[keyReviewed] != true {
		c.addWarning("source.rls19.review_required", feature.ID, "review the imported source acoustics before running RLS-19", nil)
	}

	// Not on a source marked as road and rail: the run refuses it, and the
	// editor offers a rail line no field to enter the two lengths in.
	value := feature.Properties[keyUnreadSurcharge]
	if class == roadrail.Road && value != nil && value != "" {
		c.addWarning("source.rls19.reflection_surcharge.unread", feature.ID,
			"reflection_surcharge_db has no effect: no run reads it; enter building_height_m and street_width_m instead", nil)
	}
}

// distinct drops each finding that says what an earlier one said.
func distinct(issues []modelgeojson.ValidationIssue) []modelgeojson.ValidationIssue {
	kept := make([]modelgeojson.ValidationIssue, 0, len(issues))

	for _, issue := range issues {
		if !slices.ContainsFunc(kept, func(k modelgeojson.ValidationIssue) bool {
			return k.Code == issue.Code && k.Message == issue.Message
		}) {
			kept = append(kept, issue)
		}
	}

	return kept
}

func (c rls19Checker) checkRoadVocabularies(id string, properties map[string]any) {
	surface := textProperty(properties, keySurfaceType, "road_surface_type")
	if surface != "" && !slices.Contains(c.surfaces, surface) {
		c.addError("source.rls19.surface_type.invalid", id,
			fmt.Sprintf("RLS-19 surface_type %q is not supported", surface), modelgeojson.IssueParams{paramValue: surface})
	}

	junction := textProperty(properties, "junction_type", "road_junction_type")
	if junction != "" && !slices.Contains(c.junctions, strings.ToLower(junction)) {
		c.addError("source.rls19.junction_type.invalid", id,
			fmt.Sprintf("RLS-19 junction_type %q is not supported", junction), modelgeojson.IssueParams{paramValue: junction})
	}
}

// The levels of a finding.
const (
	levelError   = "error"
	levelWarning = "warning"
)

// refusedNumbers names each value the run refuses to read as a number. Every
// group is one number: a key and its older spellings.
//
// A road's are warnings and hold no run back: the line may be another
// standard's source, which reads other keys, and an RLS-19 run refuses the
// value itself. A Parkplatz is RLS-19's alone, so its are errors.
func refusedNumbers(level, id string, properties map[string]any, groups [][]string) []modelgeojson.ValidationIssue {
	var issues []modelgeojson.ValidationIssue

	for _, keys := range groups {
		key, refused := refusedNumber(properties, keys...)
		if refused {
			issues = append(issues, refusedNumberIssue(level, id, key, properties[key]))
		}
	}

	return issues
}

func refusedNumberIssue(level, id, field string, value any) modelgeojson.ValidationIssue {
	text := spelled(value)

	return modelgeojson.ValidationIssue{
		Level: level, Code: "source.rls19.number.invalid", FeatureID: id,
		Params:  modelgeojson.IssueParams{paramField: field, paramValue: text},
		Message: fmt.Sprintf("RLS-19 %s must be a number, got %q", field, text),
	}
}

func (c rls19Checker) addRefusedValue(id, field string, value any, expected string) {
	text := spelled(value)
	c.addWarning("source.rls19.value.invalid", id, fmt.Sprintf("RLS-19 %s must be %s, got %q", field, expected, text),
		modelgeojson.IssueParams{paramField: field, paramValue: text, paramExpected: expected})
}

// checkRoadHeights warns of heights along a line that an RLS-19 run refuses. They
// are warnings, because the other road standards read no heights.
//
// The run reads the z values first, then centerline_elevations, which wins over
// them, and elevation_m only where there is neither.
func (c rls19Checker) checkRoadHeights(id string, view roadView) {
	listed := view.geometry[keyElevations]
	list, isList := listed.([]any)

	for _, line := range view.lines {
		withHeight := verticesWithHeight(line)

		if withHeight > 0 && withHeight < len(line) {
			c.addWarning("source.rls19.heights.partial", id,
				"the line has a height at some of its vertices only, which an RLS-19 run refuses", nil)

			return
		}

		if isList && len(list) != len(line) {
			c.addWarning("source.rls19.heights.count", id, fmt.Sprintf(
				"centerline_elevations has %d heights for a line of %d vertices, which an RLS-19 run refuses", len(list), len(line),
			), modelgeojson.IssueParams{"heights": len(list), "vertices": len(line)})

			return
		}

		if withHeight == 0 && listed == nil {
			c.report.Warnings = append(c.report.Warnings, refusedNumbers(levelWarning, id, view.geometry, [][]string{{keyElevation}})...)
		}
	}

	if listed != nil && !isList {
		c.addRefusedValue(id, keyElevations, listed, "[z1, z2, …]")
	}

	for i, height := range list {
		if _, ok := readNumber(height); !ok {
			c.report.Warnings = append(c.report.Warnings, refusedNumberIssue(levelWarning, id, fmt.Sprintf("%s[%d]", keyElevations, i), height))
		}
	}
}

func verticesWithHeight(line []any) int {
	count := 0

	for _, position := range line {
		if values, ok := position.([]any); ok && len(values) > 2 {
			count++
		}
	}

	return count
}

func (c rls19Checker) checkRoadNumbers(id string, properties map[string]any) {
	gradient, ok := numberProperty(properties, keyGradientPercent, "road_gradient_percent")
	if ok && (gradient < road.MinGradientPercent || gradient > road.MaxGradientPercent) {
		c.addError("source.rls19.gradient.invalid", id,
			fmt.Sprintf("RLS-19 gradient_percent must be between %g and %g", road.MinGradientPercent, road.MaxGradientPercent),
			modelgeojson.IssueParams{"min": road.MinGradientPercent, "max": road.MaxGradientPercent})
	}

	distance, ok := numberProperty(properties, "junction_distance_m", "road_junction_distance_m")
	if ok && distance < 0 {
		c.addError("source.rls19.junction_distance.invalid", id, "RLS-19 junction_distance_m must be >= 0", nil)
	}

	speed, ok := numberProperty(properties, keyRoadSpeed)
	if ok && speed <= 0 {
		c.addError("source.rls19.road_speed.invalid", id, "RLS-19 road_speed_kph must be > 0", nil)
	}

	for _, key := range speedKeys {
		value, ok := numberProperty(properties, key)
		if ok && value <= 0 {
			c.addError("source.rls19.speed.invalid", id, fmt.Sprintf("RLS-19 %s must be > 0", key), modelgeojson.IssueParams{paramField: key})
		}
	}

	for _, key := range trafficKeys {
		value, ok := numberProperty(properties, key)
		if ok && value < 0 {
			c.addError("source.rls19.traffic.invalid", id, fmt.Sprintf("RLS-19 %s must be >= 0", key), modelgeojson.IssueParams{paramField: key})
		}
	}

	c.checkRoadBounds(id, properties)
}

func (c rls19Checker) checkRoadBounds(id string, properties map[string]any) {
	for _, bound := range roadBounds {
		value, ok := numberProperty(properties, bound.key)
		if ok && !bound.allows(value) {
			c.addRefusedValue(id, bound.key, value, bound.expected)
		}
	}
}

// checkParking reports what §3.4 refuses in a Parkplatz. An omitted Parkplatztyp
// is not Pkw and an omitted movement rate is not zero, which would report an
// occupied lot as inaudible; a stated 0 is legal.
func (c rls19Checker) checkParking(feature modelgeojson.Feature) {
	id, properties := feature.ID, feature.Properties

	if !slices.ContainsFunc(parkingProperties, func(key string) bool {
		_, present := properties[key]

		return present
	}) {
		return
	}

	parts, ok := polygonParts(feature.GeometryType, feature.Coordinates)
	if ok && parts != 1 {
		c.addError("source.rls19.parking.geometry.multipart", id, fmt.Sprintf(
			"an RLS-19 parking source must be a single Polygon, got %d parts; model each Teilfläche (§3.4, Bild 10) as its own feature with its own %s",
			parts, propParkingNumSpaces,
		), modelgeojson.IssueParams{"parts": parts, paramField: propParkingNumSpaces})
	}

	c.report.Errors = append(c.report.Errors, refusedNumbers(levelError, id, properties, parkingNumberKeys)...)

	spaces, stated := numberProperty(properties, propParkingNumSpaces)

	_, refused := refusedNumber(properties, propParkingNumSpaces)

	switch {
	case refused:
	case !stated:
		c.addError("source.rls19.parking.num_spaces.missing", id,
			fmt.Sprintf("RLS-19 %s is required: the number of Stellplätze n has no default", propParkingNumSpaces),
			modelgeojson.IssueParams{paramField: propParkingNumSpaces})
	case spaces < 1 || math.Trunc(spaces) != spaces:
		c.addError("source.rls19.parking.num_spaces.invalid", id,
			fmt.Sprintf("RLS-19 %s must be an integer >= 1", propParkingNumSpaces),
			modelgeojson.IssueParams{paramField: propParkingNumSpaces})
	}

	c.checkParkingLotType(id, textProperty(properties, propParkingType))
	c.checkParkingMovements(id, properties)
}

func (c rls19Checker) checkParkingLotType(id, lotType string) {
	if lotType == "" {
		expected := strings.Join(c.lotTypes, ", ")
		c.addError("source.rls19.parking.parking_type.missing", id, fmt.Sprintf(
			"RLS-19 %s is required, expected one of %s; it selects the Tabelle 6 row and has no default", propParkingType, expected,
		), modelgeojson.IssueParams{paramField: propParkingType, paramExpected: expected})

		return
	}

	if !slices.Contains(c.lotTypes, strings.ToLower(lotType)) {
		c.addError("source.rls19.parking.parking_type.invalid", id,
			fmt.Sprintf("RLS-19 parking_type %q is not supported", lotType), modelgeojson.IssueParams{paramValue: lotType})
	}
}

// checkParkingMovements asks for both movement rates unless a facility type
// states a row of Tabelle 7, which has a standard rate for each period.
func (c rls19Checker) checkParkingMovements(id string, properties map[string]any) {
	facility := textProperty(properties, propParkingFacilityType)
	seeded := slices.Contains(c.facilityTypes, strings.ToLower(facility))

	if facility != "" && !seeded {
		expected := strings.Join(c.facilityTypes, ", ")
		c.addError("source.rls19.parking.facility_type.invalid", id,
			fmt.Sprintf("RLS-19 %s %q is not supported, expected one of %s", propParkingFacilityType, facility, expected),
			modelgeojson.IssueParams{paramField: propParkingFacilityType, paramValue: facility, paramExpected: expected})
	}

	for _, key := range []string{propParkingMovementsDay, propParkingMovementsNight} {
		rate, stated := numberProperty(properties, key)
		_, refused := refusedNumber(properties, key)

		switch {
		case refused:
		case !stated && !seeded:
			c.addError("source.rls19.parking.movements.missing", id, fmt.Sprintf(
				"RLS-19 %s is required unless %s states a Tabelle 7 Parkplatztyp; state 0 explicitly for a period with no movements",
				key, propParkingFacilityType,
			), modelgeojson.IssueParams{paramField: key, "facility_field": propParkingFacilityType})
		case stated && rate < 0:
			c.addError("source.rls19.parking.movements.invalid", id,
				fmt.Sprintf("RLS-19 %s must be >= 0", key), modelgeojson.IssueParams{paramField: key})
		}
	}
}

func (c rls19Checker) addError(code, id, message string, params modelgeojson.IssueParams) {
	c.report.Errors = append(c.report.Errors, modelgeojson.ValidationIssue{
		Level: levelError, Code: code, FeatureID: id, Params: params, Message: message,
	})
}

func (c rls19Checker) addWarning(code, id, message string, params modelgeojson.IssueParams) {
	c.report.Warnings = append(c.report.Warnings, modelgeojson.ValidationIssue{
		Level: levelWarning, Code: code, FeatureID: id, Params: params, Message: message,
	})
}
