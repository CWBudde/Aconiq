package modelcheck

import (
	"encoding/json"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/qa/golden"
	"github.com/aconiq/backend/internal/qa/issuecodes"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

// finding is what the tests compare of an issue: everything but its prose.
type finding struct {
	level  string
	code   string
	params modelgeojson.IssueParams
}

func roadLine(properties map[string]any) modelgeojson.Feature {
	return modelgeojson.Feature{
		ID: "road", Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypeLine,
		Properties:   properties,
		GeometryType: modelgeojson.GeometryTypeLineString,
		Coordinates:  []any{[]any{550000.0, 5800000.0}, []any{550100.0, 5800000.0}},
	}
}

// heights is roadLine with a height at each vertex that has one, and a
// centerline_elevations list when there is one.
func heights(list []any, z ...any) modelgeojson.Feature {
	feature := roadLine(map[string]any{})
	if list != nil {
		feature.Properties["centerline_elevations"] = list
	}

	line := make([]any, 0, len(z))

	for i, height := range z {
		position := []any{550000.0 + 100*float64(i), 5800000.0}
		if height != nil {
			position = append(position, height)
		}

		line = append(line, position)
	}

	feature.Coordinates = line

	return feature
}

func square(x float64) []any {
	return []any{[]any{
		[]any{x, 5800000.0}, []any{x + 10, 5800000.0}, []any{x + 10, 5800010.0}, []any{x, 5800010.0}, []any{x, 5800000.0},
	}}
}

func parkingLot(properties map[string]any) modelgeojson.Feature {
	return modelgeojson.Feature{
		ID: "lot", Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypeArea,
		Properties:   properties,
		GeometryType: modelgeojson.GeometryTypePolygon,
		Coordinates:  square(550000),
	}
}

func multipartLot(properties map[string]any, parts ...any) modelgeojson.Feature {
	feature := parkingLot(properties)
	feature.GeometryType = modelgeojson.GeometryTypeMultiPolygon
	feature.Coordinates = parts

	return feature
}

func completeLot(more map[string]any) map[string]any {
	properties := map[string]any{
		propParkingNumSpaces:      200.0,
		propParkingType:           "pkw",
		propParkingMovementsDay:   0.3,
		propParkingMovementsNight: 0.0,
	}
	maps.Copy(properties, more)

	return properties
}

func modelOf(features ...modelgeojson.Feature) modelgeojson.Model {
	return modelgeojson.Model{SchemaVersion: 1, ProjectCRS: "EPSG:25832", Features: features}
}

func findingsOf(report modelgeojson.ValidationReport) []finding {
	issues := slices.Concat(report.Errors, report.Warnings)
	out := make([]finding, 0, len(issues))

	for _, issue := range issues {
		out = append(out, finding{issue.Level, issue.Code, issue.Params})
	}

	return out
}

func equalFindings(a, b []finding) bool {
	return slices.EqualFunc(a, b, func(x, y finding) bool {
		return x.level == y.level && x.code == y.code && maps.Equal(x.params, y.params)
	})
}

type checkCase struct {
	name    string
	feature modelgeojson.Feature
	want    []finding
}

func one(code string, params modelgeojson.IssueParams) []finding {
	return []finding{{"error", code, params}}
}

func roadCases() []checkCase {
	field := func(name string) modelgeojson.IssueParams { return modelgeojson.IssueParams{"field": name} }
	value := func(v string) modelgeojson.IssueParams { return modelgeojson.IssueParams{"value": v} }
	gradient := modelgeojson.IssueParams{"min": -12.0, "max": 12.0}
	unreadSurcharge := []finding{{"warning", "source.rls19.reflection_surcharge.unread", nil}}

	return []checkCase{
		{"a road with nothing stated", roadLine(nil), nil},
		{"every value at its bound", roadLine(map[string]any{
			"surface_type": "SMA-LA-8", "junction_type": "signalized", "gradient_percent": -12.0,
			"junction_distance_m": 0.0, "road_speed_kph": 30.0, "speed_pkw_kph": 50.0, "traffic_day_pkw": 0.0,
		}), nil},

		{"surface", roadLine(map[string]any{"surface_type": "asphalt"}), one("source.rls19.surface_type.invalid", value("asphalt"))},
		{"surface by its alias", roadLine(map[string]any{"road_surface_type": " asphalt "}), one("source.rls19.surface_type.invalid", value("asphalt"))},
		{"the first key wins over its alias", roadLine(map[string]any{"surface_type": "AB", "road_surface_type": "asphalt"}), nil},
		{"a blank key is unset, whatever its alias says", roadLine(map[string]any{"surface_type": " ", "road_surface_type": "asphalt"}), nil},
		{"a surface in another case is not one", roadLine(map[string]any{"surface_type": "sma"}), one("source.rls19.surface_type.invalid", value("sma"))},
		{"a surface that is no string is refused", roadLine(map[string]any{"surface_type": 3.0}), one("source.rls19.surface_type.invalid", value("3"))},

		{"junction", roadLine(map[string]any{"junction_type": "bridge"}), one("source.rls19.junction_type.invalid", value("bridge"))},
		{"junction by its alias", roadLine(map[string]any{"road_junction_type": "crossing"}), one("source.rls19.junction_type.invalid", value("crossing"))},
		{"a junction in another case is one", roadLine(map[string]any{"junction_type": "Signalized"}), nil},

		{"gradient above", roadLine(map[string]any{"gradient_percent": 12.5}), one("source.rls19.gradient.invalid", gradient)},
		{"gradient below, by its alias", roadLine(map[string]any{"road_gradient_percent": -13.0}), one("source.rls19.gradient.invalid", gradient)},
		{"junction distance", roadLine(map[string]any{"junction_distance_m": -1.0}), one("source.rls19.junction_distance.invalid", nil)},
		{"junction distance by its alias", roadLine(map[string]any{"road_junction_distance_m": -1.0}), one("source.rls19.junction_distance.invalid", nil)},
		{"road speed", roadLine(map[string]any{"road_speed_kph": 0.0}), one("source.rls19.road_speed.invalid", nil)},
		{"speed", roadLine(map[string]any{"speed_lkw2_kph": -5.0}), one("source.rls19.speed.invalid", field("speed_lkw2_kph"))},
		{"traffic", roadLine(map[string]any{"traffic_night_krad": -1.0}), one("source.rls19.traffic.invalid", field("traffic_night_krad"))},

		{"a number written as text is read", roadLine(map[string]any{"road_speed_kph": " -50 "}), one("source.rls19.road_speed.invalid", nil)},
		{"text that is no number is refused", roadLine(map[string]any{"road_speed_kph": "50 km/h", "road_gradient_percent": "NaN", "traffic_day_pkw": " "}), []finding{
			{"warning", "source.rls19.number.invalid", modelgeojson.IssueParams{"field": "road_speed_kph", "value": "50 km/h"}},
			{"warning", "source.rls19.number.invalid", modelgeojson.IssueParams{"field": "road_gradient_percent", "value": "NaN"}},
		}},

		{"a height at every vertex", heights(nil, 55.0, 56.0), nil},
		{"a height at some vertices", heights(nil, 55.0, nil), []finding{{"warning", "source.rls19.heights.partial", nil}}},
		{"a list of heights", heights([]any{1.0, 2.0}, nil, nil), nil},
		{"a list of heights for another line", heights([]any{1.0, 2.0, 3.0}, nil, nil), []finding{
			{"warning", "source.rls19.heights.count", modelgeojson.IssueParams{"heights": 3, "vertices": 2}},
		}},

		{"a value out of its range", roadLine(map[string]any{"lane_count": 2.5}), []finding{
			{"warning", "source.rls19.value.invalid", modelgeojson.IssueParams{"field": "lane_count", "value": "2.5", "expected": "1, 2, 3, …"}},
		}},
		{"a height that is no number", heights([]any{1.0, nil}, nil, nil), []finding{
			{"warning", "source.rls19.number.invalid", modelgeojson.IssueParams{"field": "centerline_elevations[1]", "value": "null"}},
		}},
		{"a finding two directional sources share is one", roadLine(map[string]any{"surface_type": "asphalt", "rls19_directional_sources": []any{
			map[string]any{"centerline": []any{}}, map[string]any{"coordinates": []any{}}, "none",
		}}), one("source.rls19.surface_type.invalid", value("asphalt"))},
		{"a rail line is no road", roadLine(map[string]any{"railway": "rail", "surface_type": "asphalt"}), nil},

		{"order", roadLine(map[string]any{
			"traffic_night_pkw": -1.0, "traffic_day_lkw1": -1.0, "speed_krad_kph": 0.0, "speed_pkw_kph": 0.0,
			"gradient_percent": 99.0, "junction_type": "x", "surface_type": "y",
		}), []finding{
			{"error", "source.rls19.surface_type.invalid", value("y")},
			{"error", "source.rls19.junction_type.invalid", value("x")},
			{"error", "source.rls19.gradient.invalid", gradient},
			{"error", "source.rls19.speed.invalid", field("speed_pkw_kph")},
			{"error", "source.rls19.speed.invalid", field("speed_krad_kph")},
			{"error", "source.rls19.traffic.invalid", field("traffic_day_lkw1")},
			{"error", "source.rls19.traffic.invalid", field("traffic_night_pkw")},
		}},

		{"review", roadLine(map[string]any{"source_acoustics_review_required": true}), []finding{{"warning", "source.rls19.review_required", nil}}},
		{"a signed-off source is done", roadLine(map[string]any{"source_acoustics_review_required": true, "source_acoustics_reviewed": true}), nil},
		{"a sign-off that is no boolean is none", roadLine(map[string]any{"source_acoustics_review_required": true, "source_acoustics_reviewed": "true"}), []finding{{"warning", "source.rls19.review_required", nil}}},

		{"a surcharge no run reads", roadLine(map[string]any{"reflection_surcharge_db": 1.5}), unreadSurcharge},
		{"a surcharge of 0 is set", roadLine(map[string]any{"reflection_surcharge_db": 0.0}), unreadSurcharge},
		{"a surcharge as text is set", roadLine(map[string]any{"reflection_surcharge_db": "1,5 dB"}), unreadSurcharge},
		{"a surcharge beside the values a run reads", roadLine(map[string]any{
			"reflection_surcharge_db": 1.5, "building_height_m": 12.0, "street_width_m": 20.0,
		}), unreadSurcharge},
		{"a null surcharge is unset", roadLine(map[string]any{"reflection_surcharge_db": nil}), nil},
		{"an empty surcharge is unset", roadLine(map[string]any{"reflection_surcharge_db": ""}), nil},
		{"a rail line's surcharge", roadLine(map[string]any{"railway": "rail", "reflection_surcharge_db": 1.5}), nil},
		{"a surcharge on a source marked as road and rail", roadLine(map[string]any{
			"railway": "tram", "street_width_m": 20.0, "reflection_surcharge_db": 1.5,
		}), nil},
		{"a rejected source's surcharge", roadLine(map[string]any{"review_status": "rejected", "reflection_surcharge_db": 1.5}), nil},
		{"a surcharge is reported once for all directional sources", roadLine(map[string]any{
			"reflection_surcharge_db": 1.5, "rls19_directional_sources": []any{
				map[string]any{"centerline": []any{}}, map[string]any{"centerline": []any{}},
			},
		}), unreadSurcharge},

		{"a rejected source is not computed", roadLine(map[string]any{
			"review_status": "rejected", "surface_type": "asphalt", "source_acoustics_review_required": true,
		}), nil},
		{"a proposed one is", roadLine(map[string]any{"review_status": "proposed", "surface_type": "asphalt"}), one("source.rls19.surface_type.invalid", value("asphalt"))},
		{"a point source is no road", modelgeojson.Feature{
			ID: "p", Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypePoint, Properties: map[string]any{"surface_type": "asphalt"},
			GeometryType: modelgeojson.GeometryTypePoint, Coordinates: []any{550000.0, 5800000.0},
		}, nil},
	}
}

func parkingCases() []checkCase {
	missing := func(name string) finding {
		return finding{"error", "source.rls19.parking.movements.missing", modelgeojson.IssueParams{"field": name, "facility_field": propParkingFacilityType}}
	}
	spaces := modelgeojson.IssueParams{"field": propParkingNumSpaces}
	lotTypeMissing := finding{"error", "source.rls19.parking.parking_type.missing", modelgeojson.IssueParams{
		"field": propParkingType, "expected": "pkw, motorrad, lkw-omnibus",
	}}

	without := func(names ...string) map[string]any {
		properties := completeLot(nil)
		for _, name := range names {
			delete(properties, name)
		}

		return properties
	}

	unreadable := []any{[]any{[]any{"x", 1.0}}}

	return []checkCase{
		{"an area with no parking property is none", parkingLot(map[string]any{"surface_type": "asphalt"}), nil},
		{"a complete lot", parkingLot(completeLot(nil)), nil},
		{"one property marks a lot", parkingLot(map[string]any{propParkingNumSpaces: 5.0}), []finding{
			lotTypeMissing, missing(propParkingMovementsDay), missing(propParkingMovementsNight),
		}},
		{"so does one set to null", parkingLot(map[string]any{propParkingType: nil}), []finding{
			{"error", "source.rls19.parking.num_spaces.missing", spaces},
			lotTypeMissing, missing(propParkingMovementsDay), missing(propParkingMovementsNight),
		}},
		{"part of a space", parkingLot(completeLot(map[string]any{propParkingNumSpaces: 2.5})), one("source.rls19.parking.num_spaces.invalid", spaces)},
		{"a number of spaces that is no number", parkingLot(completeLot(map[string]any{propParkingNumSpaces: "200 Stk", propParkingMovementsDay: "viel"})), []finding{
			{"error", "source.rls19.number.invalid", modelgeojson.IssueParams{"field": propParkingNumSpaces, "value": "200 Stk"}},
			{"error", "source.rls19.number.invalid", modelgeojson.IssueParams{"field": propParkingMovementsDay, "value": "viel"}},
		}},
		{"no space", parkingLot(completeLot(map[string]any{propParkingNumSpaces: 0.0})), one("source.rls19.parking.num_spaces.invalid", spaces)},
		{"lot type", parkingLot(completeLot(map[string]any{propParkingType: "bus"})), one("source.rls19.parking.parking_type.invalid", modelgeojson.IssueParams{"value": "bus"})},
		{"a lot type in another case is one", parkingLot(completeLot(map[string]any{propParkingType: " PKW "})), nil},
		{"facility type", parkingLot(completeLot(map[string]any{propParkingFacilityType: "mall"})), one("source.rls19.parking.facility_type.invalid", modelgeojson.IssueParams{
			"field": propParkingFacilityType, "value": "mall", "expected": "park-and-ride, tank-rastanlage",
		})},
		{"a facility type seeds the rates", parkingLot(map[string]any{
			propParkingNumSpaces: 5.0, propParkingType: "pkw", propParkingFacilityType: "Park-and-Ride",
		}), nil},
		{"one rate missing", parkingLot(without(propParkingMovementsNight)), []finding{missing(propParkingMovementsNight)}},
		{"negative rate", parkingLot(completeLot(map[string]any{propParkingMovementsDay: -1.0})), one("source.rls19.parking.movements.invalid", modelgeojson.IssueParams{"field": propParkingMovementsDay})},
		{"two parts", multipartLot(completeLot(nil), square(550000), square(550050)), one("source.rls19.parking.geometry.multipart", modelgeojson.IssueParams{
			"parts": 2, "field": propParkingNumSpaces,
		})},
		{"one part", multipartLot(completeLot(nil), square(550000)), nil},
		{"parts that cannot be read are the geometry check's", multipartLot(completeLot(nil), square(550000), unreadable), one("geometry.multipolygon.invalid", modelgeojson.IssueParams{
			"geometry": "MultiPolygon", "reason": "ring 0: LineString must contain at least two points",
		})},
		{"a rejected lot is not computed", parkingLot(map[string]any{propParkingNumSpaces: 0.0, "review_status": "rejected"}), nil},
	}
}

func TestReportChecksTheSourcesAnRLS19RunReads(t *testing.T) {
	t.Parallel()

	for _, tc := range slices.Concat(roadCases(), parkingCases()) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			report := Report(modelOf(tc.feature))

			got := findingsOf(report)
			// A feature whose coordinates do not parse leaves the model without
			// any, which is not what these cases are about.
			got = slices.DeleteFunc(got, func(f finding) bool { return f.code == "crs.no_coordinates" })

			if !equalFindings(got, tc.want) {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}

			for _, issue := range slices.Concat(report.Errors, report.Warnings) {
				if strings.TrimSpace(issue.Message) == "" {
					t.Errorf("%s has no message", issue.Code)
				}

				if strings.HasPrefix(issue.Code, "source.rls19.") && issue.FeatureID != tc.feature.ID {
					t.Errorf("%s names feature %q, want %q", issue.Code, issue.FeatureID, tc.feature.ID)
				}
			}
		})
	}
}

// The report starts with Validate's own, unchanged: a save refuses what the
// editor shows above the RLS-19 findings, and nothing else.
func TestReportStartsWithTheFindingsOfASave(t *testing.T) {
	t.Parallel()

	bad := roadLine(map[string]any{"surface_type": "asphalt", "source_acoustics_review_required": true, "lanes": 2.0, "review_status": "maybe"})
	model := modelOf(bad, bad)

	saved := modelgeojson.Validate(model)
	report := Report(model)

	if len(saved.Errors) == 0 || len(saved.Warnings) == 0 {
		t.Fatal("the model is meant to have findings of both levels")
	}

	encode := func(issues []modelgeojson.ValidationIssue) string {
		encoded, err := json.Marshal(issues)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}

		return string(encoded)
	}

	if got, want := encode(report.Errors[:len(saved.Errors)]), encode(saved.Errors); got != want {
		t.Errorf("errors start with %s\nwant %s", got, want)
	}

	if got, want := encode(report.Warnings[:len(saved.Warnings)]), encode(saved.Warnings); got != want {
		t.Errorf("warnings start with %s\nwant %s", got, want)
	}

	if len(report.Errors) != len(saved.Errors)+2 || len(report.Warnings) != len(saved.Warnings)+2 {
		t.Errorf("got %d errors and %d warnings after %d and %d", len(report.Errors), len(report.Warnings), len(saved.Errors), len(saved.Warnings))
	}
}

// The editor alone reports the unread surcharge: a save, the API and `aconiq
// validate` say what they say of the road without it.
func TestAnUnreadSurchargeIsNoFindingOfASave(t *testing.T) {
	t.Parallel()

	with := modelOf(roadLine(map[string]any{"reflection_surcharge_db": 1.5}))

	saved := modelgeojson.Validate(with)
	if got, want := findingsOf(saved), findingsOf(modelgeojson.Validate(modelOf(roadLine(nil)))); !equalFindings(got, want) {
		t.Errorf("Validate answers %v, want %v", got, want)
	}

	report := Report(with)
	if !report.Valid || len(report.Errors) != 0 || len(report.Warnings) != len(saved.Warnings)+1 {
		t.Errorf("valid = %v, errors %v, warnings %v, want one warning more than a save's %v",
			report.Valid, report.Errors, report.Warnings, saved.Warnings)
	}
}

func TestReportIsValidExactlyWithoutErrors(t *testing.T) {
	t.Parallel()

	// A save accepts all three; only the last has an error here.
	for name, tc := range map[string]struct {
		properties map[string]any
		valid      bool
	}{
		"clean":   {nil, true},
		"warning": {map[string]any{"source_acoustics_review_required": true}, true},
		"error":   {map[string]any{"surface_type": "asphalt"}, false},
	} {
		model := modelOf(roadLine(tc.properties))

		if !modelgeojson.Validate(model).Valid {
			t.Errorf("%s: Validate refuses it", name)
		}

		if got := Report(model).Valid; got != tc.valid {
			t.Errorf("%s: valid = %v, want %v", name, got, tc.valid)
		}
	}
}

// issueParamsFixture lists this package's codes with the shapes of their
// params, as modelgeojson's file of the same name lists that package's.
// frontend/src/model/backend-finding.test.ts reads both.
var issueParamsFixture = filepath.Join("testdata", "validation-issue-params.golden.json")

func TestEveryIssueCodeCarriesTheParamsOfTheFixture(t *testing.T) {
	t.Parallel()

	declared := issuecodes.InSource(t, ".")
	shapes := make(map[string][]map[string]string)

	for _, tc := range slices.Concat(roadCases(), parkingCases()) {
		for _, issue := range slices.Concat(Report(modelOf(tc.feature)).Errors, Report(modelOf(tc.feature)).Warnings) {
			if !strings.HasPrefix(issue.Code, "source.rls19.") {
				continue
			}

			shape := issuecodes.ParamShape(t, issue)
			if !slices.ContainsFunc(shapes[issue.Code], func(known map[string]string) bool { return maps.Equal(known, shape) }) {
				shapes[issue.Code] = append(shapes[issue.Code], shape)
			}
		}
	}

	issuecodes.AssertTriggered(t, declared, slices.Collect(maps.Keys(shapes)))
	golden.AssertJSONSnapshot(t, issueParamsFixture, shapes)
}

// The keys this package reads are the ones the RLS-19 run is parameterised
// by, so a renamed parameter cannot leave a check reading nothing.
func TestTheCheckedKeysAreTheRunsParameters(t *testing.T) {
	t.Parallel()

	known := make(map[string]bool)
	for _, parameter := range road.Descriptor().Versions[0].Profiles[0].ParameterSchema.Parameters {
		known[parameter.Name] = true
	}

	for _, key := range slices.Concat(speedKeys, trafficKeys, []string{keySurfaceType, keyGradientPercent}) {
		if !known[key] {
			t.Errorf("rls19-road has no parameter %s", key)
		}
	}
}

// The check and the extraction are two readers of one property; what one calls a
// number the other must.
func TestReadNumberReadsWhatTheRunReads(t *testing.T) {
	t.Parallel()

	for value, want := range map[any]float64{"50": 50, " 50 ": 50, "+1.5e1": 15, "-.5": -0.5, "0x1p3": 8, 7.5: 7.5} {
		if got, ok := readNumber(value); !ok || got != want {
			t.Errorf("readNumber(%#v) = %v, %v, want %v", value, got, ok, want)
		}
	}

	for _, value := range []any{nil, "", "50 km/h", "1,5", "fast", "NaN", "Infinity", "1e999", true, math.NaN(), math.Inf(-1)} {
		if got, ok := readNumber(value); ok {
			t.Errorf("readNumber(%#v) = %v, want none", value, got)
		}
	}
}

func TestReportOfAnEmptyModelIsValidates(t *testing.T) {
	t.Parallel()

	report := Report(modelgeojson.Model{ProjectCRS: "EPSG:25832"})
	if got := findingsOf(report); report.Valid || len(got) != 1 || got[0].code != "model.empty" {
		t.Errorf("got %v, valid %v", got, report.Valid)
	}

	if time.Since(report.CheckedAt) > time.Minute {
		t.Errorf("checked at %v", report.CheckedAt)
	}
}
