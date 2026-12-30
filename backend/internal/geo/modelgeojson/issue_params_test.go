package modelgeojson

import (
	"encoding/json"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/qa/golden"
)

// issueParamsFixture lists every code Validate reports with the shapes its
// params take: name to JSON type. frontend/src/model/backend-finding.test.ts
// reads it, so a code or a value the catalogue has no sentence for fails there.
var issueParamsFixture = filepath.Join("testdata", "validation-issue-params.golden.json")

// issueCase is a model and the codes it is here for. Validate may report
// others about it; they are recorded as well.
type issueCase struct {
	name  string
	model Model
	codes []string
}

func issueModel(crs string, features ...Feature) Model {
	return Model{SchemaVersion: 1, ProjectCRS: crs, Features: features}
}

func issueSource(properties map[string]any) Feature {
	return Feature{
		ID: "s", Kind: FeatureKindSource, SourceType: SourceTypePoint, Properties: properties,
		GeometryType: GeometryTypePoint, Coordinates: []any{facadeX0, facadeY0},
	}
}

func issueWindow(facade, frame, extra map[string]any) Feature {
	properties := map[string]any{PropertyFacade: facade, PropertyWindow: frame}
	maps.Copy(properties, extra)

	return Feature{
		ID: "w", Kind: FeatureKindWindow, Properties: properties,
		GeometryType: GeometryTypePoint, Coordinates: []any{facadeX0, facadeY0},
	}
}

func issueReceiver(properties map[string]any) Feature {
	height := 4.0

	return Feature{
		ID: "r", Kind: FeatureKindReceiver, HeightM: &height, Properties: properties,
		GeometryType: GeometryTypePoint, Coordinates: []any{facadeX0, facadeY0},
	}
}

func issueFrame(sill, width, height float64) map[string]any {
	return map[string]any{"u_m": 1.0, "sill_z_m": sill, "width_m": width, "height_m": height}
}

// issueKey is the key of the first canonical edge of a building, as a model
// read from disk holds it, with its ends moved by offset.
func issueKey(building Feature, offset float64) map[string]any {
	polygons, err := FeaturePolygons(building)
	if err != nil {
		panic(err)
	}

	from, to, ok := geo.FacadeEdge(polygons, 0, 0, 0)
	if !ok {
		panic("the building has no edge 0")
	}

	return map[string]any{
		"building_ref": building.ID, "part": 0.0, "ring": 0.0, "edge": 0.0,
		facadeFromMember: []any{from.X + offset, from.Y}, facadeToMember: []any{to.X + offset, to.Y},
	}
}

func withMember(object map[string]any, name string, value any) map[string]any {
	out := maps.Clone(object)
	out[name] = value

	return out
}

func issueGeometry(geometryType string, coordinates any) Feature {
	feature := Feature{ID: "g", Kind: FeatureKindSource, GeometryType: geometryType, Coordinates: coordinates}

	switch geometryType {
	case GeometryTypePoint, GeometryTypeMultiPoint:
		feature.SourceType = SourceTypePoint
	case GeometryTypeLineString, GeometryTypeMultiLineString:
		feature.SourceType = SourceTypeLine
	default:
		feature.SourceType = SourceTypeArea
	}

	return feature
}

// issueCases triggers every code Validate reports, in every shape its params
// take.
func issueCases() []issueCase {
	const crs = "EPSG:25832"

	bowtie := []any{[]any{0.0, 0.0}, []any{1000.0, 1000.0}, []any{1000.0, 0.0}, []any{0.0, 1000.0}, []any{0.0, 0.0}}
	long := make([]any, maxSelfIntersectionPoints+1)

	for i := range long {
		long[i] = []any{float64(i), 0.0}
	}

	long[len(long)-1] = long[0]

	house := buildingFeature("house", [][][]geo.Point2D{{facadeRect(facadeX0, facadeY0, facadeX0+10, facadeY0+8)}})
	enclosing := buildingFeature("neighbour", [][][]geo.Point2D{{facadeRect(facadeX0-50, facadeY0-50, facadeX0+50, facadeY0+50)}})
	degrees := buildingFeature("house", [][][]geo.Point2D{{facadeRect(9.7, 52.3, 9.7002, 52.3001)}})
	key := issueKey(house, 0)
	frame := issueFrame(1, 1, 1)

	// inDegrees moves a window's Point to where the building in degrees is, so
	// the model has an extent to choose a metric CRS from.
	inDegrees := func(window Feature) Feature {
		window.Coordinates = []any{9.7, 52.3}

		return window
	}

	brokenDegrees := degrees
	brokenDegrees.Coordinates = []any{}

	broken := house
	broken.Coordinates = []any{}

	levels := func(count, height float64) Feature {
		building := house
		building.HeightM = &height
		building.Properties = map[string]any{PropertyBuildingLevels: count}

		return building
	}

	noHeight := func(kind, geometryType string) Feature {
		return Feature{ID: "f", Kind: kind, GeometryType: geometryType, Coordinates: []any{facadeX0, facadeY0}}
	}

	zeroHeight := func(kind string) Feature {
		zero := 0.0
		feature := noHeight(kind, GeometryTypeMultiPoint)
		feature.HeightM = &zero

		return feature
	}

	upper := issueWindow(key, issueFrame(5, 1, 1), nil)
	upper.ID = "w2"

	noID := issueSource(nil)
	noID.ID = ""

	area := noHeight(FeatureKindCalcArea, GeometryTypePolygon)
	area.Coordinates = polygonCoordinates([][]geo.Point2D{facadeRect(facadeX0, facadeY0, facadeX0+10, facadeY0+8)})
	area2 := area
	area2.ID = "f2"

	unknownType := issueSource(nil)
	unknownType.SourceType = "volume"

	noType := issueSource(nil)
	noType.SourceType = ""

	mismatch := issueSource(nil)
	mismatch.SourceType = SourceTypeLine

	return []issueCase{
		{"empty", issueModel(crs), []string{"model.empty"}},
		{"ids", issueModel(crs, noID, issueSource(nil), issueSource(nil)), []string{"feature.id.required", "feature.id.duplicate"}},
		{"calc areas", issueModel(crs, area, area2), []string{"model.calc_area.duplicate"}},
		{"kind", issueModel(crs, noHeight("tree", GeometryTypePoint)), []string{"feature.kind.invalid"}},
		{"source type missing", issueModel(crs, noType), []string{"source.type.required"}},
		{"source type unknown", issueModel(crs, unknownType), []string{"source.type.invalid"}},
		{"source type mismatch", issueModel(crs, mismatch), []string{"source.geometry.mismatch"}},
		{"source review", issueModel(crs, issueSource(map[string]any{PropertyReviewStatus: "maybe"})), []string{CodeSourceReviewInvalid}},
		{"source lanes", issueModel(crs, issueSource(map[string]any{PropertyLanes: 2.0})), []string{CodeSourceLanesIgnored}},
		{"ground factor missing", issueModel(crs, noHeight(FeatureKindGroundZone, GeometryTypePoint)), []string{"groundzone.factor.required", "groundzone.geometry.invalid"}},
		{"ground factor invalid", issueModel(crs, Feature{
			ID: "z", Kind: FeatureKindGroundZone, Properties: map[string]any{PropertyGroundFactor: 2.0},
			GeometryType: GeometryTypePoint, Coordinates: []any{facadeX0, facadeY0},
		}), []string{"groundzone.factor.invalid"}},

		{"building height missing", issueModel(crs, noHeight(FeatureKindBuilding, GeometryTypePoint)), []string{"building.height.required", "building.geometry.invalid"}},
		{"building height zero", issueModel(crs, zeroHeight(FeatureKindBuilding)), []string{"building.height.invalid"}},
		{"barrier height missing", issueModel(crs, noHeight(FeatureKindBarrier, GeometryTypePoint)), []string{"barrier.height.required", "barrier.geometry.invalid"}},
		{"barrier height zero", issueModel(crs, zeroHeight(FeatureKindBarrier)), []string{"barrier.height.invalid"}},
		{"receiver height missing", issueModel(crs, noHeight(FeatureKindReceiver, GeometryTypeMultiPoint)), []string{"receiver.height.required", "receiver.geometry.invalid"}},
		{"receiver height zero", issueModel(crs, zeroHeight(FeatureKindReceiver)), []string{"receiver.height.invalid"}},
		{"calc area geometry", issueModel(crs, noHeight(FeatureKindCalcArea, GeometryTypePoint)), []string{"calcarea.geometry.invalid"}},
		{"window geometry", issueModel(crs, noHeight(FeatureKindWindow, GeometryTypeMultiPoint)), []string{"window.geometry.invalid", CodeWindowInvalid}},

		{"geometry type", issueModel(crs, issueGeometry("Circle", nil)), []string{"geometry.type.unsupported", "crs.no_coordinates"}},
		{"point", issueModel(crs, issueGeometry(GeometryTypePoint, []any{"x", 1.0})), []string{"geometry.point.invalid"}},
		{"multipoint", issueModel(crs, issueGeometry(GeometryTypeMultiPoint, []any{})), []string{"geometry.multipoint.invalid"}},
		{"multipoint member", issueModel(crs, issueGeometry(GeometryTypeMultiPoint, []any{1.0})), []string{"geometry.multipoint.invalid"}},
		{"linestring", issueModel(crs, issueGeometry(GeometryTypeLineString, []any{})), []string{"geometry.linestring.invalid"}},
		{"multilinestring", issueModel(crs, issueGeometry(GeometryTypeMultiLineString, []any{})), []string{"geometry.multilinestring.invalid"}},
		{"multilinestring member", issueModel(crs, issueGeometry(GeometryTypeMultiLineString, []any{1.0})), []string{"geometry.multilinestring.invalid"}},
		{"polygon", issueModel(crs, issueGeometry(GeometryTypePolygon, []any{})), []string{"geometry.polygon.invalid"}},
		{"multipolygon", issueModel(crs, issueGeometry(GeometryTypeMultiPolygon, []any{})), []string{"geometry.multipolygon.invalid"}},
		{"multipolygon member", issueModel(crs, issueGeometry(GeometryTypeMultiPolygon, []any{1.0})), []string{"geometry.multipolygon.invalid"}},

		{"crossing linestring", issueModel(crs, issueGeometry(GeometryTypeLineString, bowtie)), []string{"geometry.linestring.self_intersection"}},
		{"crossing multilinestring", issueModel(crs, issueGeometry(GeometryTypeMultiLineString, []any{bowtie})), []string{"geometry.multilinestring.self_intersection"}},
		{"crossing polygon", issueModel(crs, issueGeometry(GeometryTypePolygon, []any{bowtie})), []string{"geometry.polygon.self_intersection"}},
		{"crossing multipolygon", issueModel(crs, issueGeometry(GeometryTypeMultiPolygon, []any{[]any{bowtie}})), []string{"geometry.multipolygon.self_intersection"}},
		{"long linestring", issueModel(crs, issueGeometry(GeometryTypeLineString, long)), []string{"geometry.linestring.self_intersection.skipped"}},
		{"long multilinestring", issueModel(crs, issueGeometry(GeometryTypeMultiLineString, []any{long})), []string{"geometry.multilinestring.self_intersection.skipped"}},
		{"long polygon", issueModel(crs, issueGeometry(GeometryTypePolygon, []any{long})), []string{"geometry.polygon.self_intersection.skipped"}},
		{"long multipolygon", issueModel(crs, issueGeometry(GeometryTypeMultiPolygon, []any{[]any{long}})), []string{"geometry.multipolygon.self_intersection.skipped"}},

		{"no crs", issueModel("", issueSource(nil)), []string{"crs.missing"}},
		{"metres as degrees", issueModel("EPSG:4326", issueSource(nil)), []string{"crs.range.mismatch"}},
		{"degrees as metres", issueModel(crs, issueGeometry(GeometryTypePoint, []any{9.7, 52.3})), []string{"crs.possible_mismatch"}},

		{"receiver property", issueModel(crs, issueReceiver(map[string]any{PropertyStorey: -1.0})), []string{CodeReceiverFacadeInvalid}},
		{"receiver key", issueModel(crs, issueReceiver(map[string]any{PropertyFacade: "north"})), []string{CodeReceiverFacadeInvalid}},
		{"receiver of no building", issueModel(crs, issueReceiver(map[string]any{PropertyFacade: key})), []string{CodeReceiverFacadeUnresolved}},
		{"receiver shifted", issueModel(crs, house, issueReceiver(map[string]any{PropertyFacade: issueKey(house, 1)})), []string{CodeReceiverFacadeMoved}},
		{"receiver of no edge", issueModel(crs, house, issueReceiver(map[string]any{PropertyFacade: withMember(key, "edge", 99.0)})), []string{CodeReceiverFacadeMoved}},
		{"receiver unchecked", issueModel(crs, broken, issueReceiver(map[string]any{PropertyFacade: key})), []string{CodeReceiverFacadeMoved}},

		{"window of no building", issueModel(crs, issueWindow(key, frame, nil)), []string{CodeWindowFacadeUnresolved}},
		{"window shifted", issueModel(crs, house, issueWindow(issueKey(house, 1), frame, nil)), []string{CodeWindowFacadeMoved}},
		{"window shifted in degrees", issueModel("EPSG:4326", degrees, inDegrees(issueWindow(issueKey(degrees, 0.0001), frame, nil))), []string{CodeWindowFacadeMoved}},
		{"window of no edge", issueModel(crs, house, issueWindow(withMember(key, "edge", 99.0), frame, nil)), []string{CodeWindowFacadeMoved}},
		{"window of no edge in degrees", issueModel("EPSG:4326", degrees, inDegrees(issueWindow(withMember(issueKey(degrees, 0), "edge", 99.0), frame, nil))), []string{CodeWindowFacadeMoved}},
		{"window unchecked", issueModel(crs, broken, issueWindow(key, frame, nil)), []string{CodeWindowFacadeMoved}},
		{"window unchecked in degrees", issueModel("EPSG:4326", brokenDegrees, inDegrees(issueWindow(issueKey(degrees, 0), frame, nil))), []string{CodeWindowFacadeMoved}},
		{"window without a metric frame", issueModel("EPSG:4326", house, issueWindow(key, frame, nil)), []string{CodeWindowFacadeMoved}},
		{"window past its edge", issueModel(crs, house, issueWindow(key, issueFrame(1, 50, 1), nil)), []string{CodeWindowOutsideFacade}},
		{"window above the roof", issueModel(crs, house, issueWindow(key, issueFrame(20, 1, 1), nil)), []string{CodeWindowAboveBuilding}},

		{"levels against height", issueModel(crs, levels(1, 9)), []string{CodeBuildingLevelsDisagree}},
		{"levels against windows", issueModel(crs, levels(1, 4), issueWindow(key, frame, nil), upper), []string{CodeBuildingLevelsDisagree}},
		{"party wall", issueModel(crs, house, enclosing, issueWindow(key, frame, nil)), []string{CodeFacadeWindowsNoCandidate}},
	}
}

func issuesOf(report ValidationReport) []ValidationIssue {
	return slices.Concat(report.Errors, report.Warnings)
}

// paramShape is a finding's params as a client receives them: each name with
// its JSON type.
func paramShape(t *testing.T, issue ValidationIssue) map[string]string {
	t.Helper()

	encoded, err := json.Marshal(issue)
	if err != nil {
		t.Fatalf("%s does not encode: %v", issue.Code, err)
	}

	var decoded struct {
		Params map[string]any `json:"params"`
	}

	err = json.Unmarshal(encoded, &decoded)
	if err != nil {
		t.Fatalf("%s does not decode: %v", issue.Code, err)
	}

	shape := make(map[string]string, len(decoded.Params))

	for name, value := range decoded.Params {
		switch value.(type) {
		case string:
			shape[name] = "string"
		case float64:
			shape[name] = "number"
		case bool:
			shape[name] = "boolean"
		default:
			t.Fatalf("%s: param %s is a %T; a param is a string, a number or a boolean", issue.Code, name, value)
		}
	}

	return shape
}

// Every code in the package's source is triggered through Validate, and the
// params it carries are the ones the fixture lists. The codes come from the
// source (issue_codes_test.go), so a new one fails here until a case triggers
// it, and its params then move the fixture.
func TestEveryIssueCodeCarriesTheParamsOfTheFixture(t *testing.T) {
	t.Parallel()

	shapes := make(map[string][]map[string]string)

	for _, c := range issueCases() {
		var reported []string

		for _, issue := range issuesOf(Validate(c.model)) {
			reported = append(reported, issue.Code)
			shape := paramShape(t, issue)

			if !slices.ContainsFunc(shapes[issue.Code], func(known map[string]string) bool { return maps.Equal(known, shape) }) {
				shapes[issue.Code] = append(shapes[issue.Code], shape)
			}
		}

		for _, code := range c.codes {
			if !slices.Contains(reported, code) {
				t.Errorf("%s: Validate reported %v, not %s", c.name, reported, code)
			}
		}
	}

	declared := issueCodesInSource(t)
	triggered := slices.Sorted(maps.Keys(shapes))

	for _, code := range declared {
		if !slices.Contains(triggered, code) {
			t.Errorf("%s is in the package's source, but no case triggers it", code)
		}
	}

	for _, code := range triggered {
		if !slices.Contains(declared, code) {
			t.Errorf("Validate reports %s, which the source scan did not find", code)
		}
	}

	if t.Failed() {
		return
	}

	golden.AssertJSONSnapshot(t, issueParamsFixture, shapes)
}

// The reason a finding wraps is word for word the end of its message, and the
// field beside it is the property the reason is about.
func TestWrappedReasonsAreTheMessagesOwnWords(t *testing.T) {
	t.Parallel()

	key := issueKey(buildingFeature("house", [][][]geo.Point2D{{facadeRect(facadeX0, facadeY0, facadeX0+10, facadeY0+8)}}), 0)
	slash := issueWindow(key, issueFrame(1, 1, 1), nil)
	slash.ID = "a/b"

	for name, tc := range map[string]struct {
		feature Feature
		code    string
		field   string
		message string
		reason  string
	}{
		"window id": {
			slash, CodeWindowInvalid, "id",
			`window "a/b": id must not contain '/', which separates the parts of the receiver ids placed at it`,
			"id must not contain '/', which separates the parts of the receiver ids placed at it",
		},
		"window sensitive": {
			issueWindow(key, issueFrame(1, 1, 1), map[string]any{PropertySensitive: "yes"}), CodeWindowInvalid, PropertySensitive,
			`window "w": sensitive "yes" must be true or false`,
			`sensitive "yes" must be true or false`,
		},
		"window evidence": {
			issueWindow(key, issueFrame(1, 1, 1), map[string]any{PropertyEvidence: []any{1.0}}), CodeWindowInvalid, PropertyEvidence,
			`window "w": evidence [0] must be an object, got float64`,
			"evidence [0] must be an object, got float64",
		},
		"window frame": {
			issueWindow(key, nil, map[string]any{PropertyWindow: 1.0}), CodeWindowInvalid, PropertyWindow,
			`window "w": window must be an object {u_m, sill_z_m, width_m, height_m}, got float64`,
			"window must be an object {u_m, sill_z_m, width_m, height_m}, got float64",
		},
		"window facade": {
			issueWindow(withMember(key, "part", -1.0), issueFrame(1, 1, 1), nil), CodeWindowInvalid, PropertyFacade,
			`window "w": facade part -1 must be an integer >= 0`,
			"facade part -1 must be an integer >= 0",
		},
		"source review": {
			issueSource(map[string]any{PropertyReviewStatus: "maybe"}), CodeSourceReviewInvalid, PropertyReviewStatus,
			`source "s": review_status "maybe" must be one of proposed|confirmed|rejected`,
			`review_status "maybe" must be one of proposed|confirmed|rejected`,
		},
		"receiver storey": {
			issueReceiver(map[string]any{PropertyStorey: -1.0}), CodeReceiverFacadeInvalid, PropertyStorey,
			`receiver "r": storey -1 must be an integer >= 0`,
			"storey -1 must be an integer >= 0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			issues := issuesOf(Validate(issueModel("EPSG:25832", tc.feature)))
			i := slices.IndexFunc(issues, func(issue ValidationIssue) bool { return issue.Code == tc.code })

			if i < 0 {
				t.Fatalf("no %s in %v", tc.code, issues)
			}

			if issues[i].Message != tc.message {
				t.Errorf("message = %q\nwant      %q", issues[i].Message, tc.message)
			}

			if want := (IssueParams{"field": tc.field, "reason": tc.reason}); !maps.Equal(issues[i].Params, want) {
				t.Errorf("params = %v, want %v", issues[i].Params, want)
			}
		})
	}
}

// JSON has no NaN and no infinity, and a report that does not encode loses
// every finding in it. Finite inputs can still sum to one.
func TestIssueParamsHoldNoNonFiniteNumber(t *testing.T) {
	t.Parallel()

	house := buildingFeature("house", [][][]geo.Point2D{{facadeRect(facadeX0, facadeY0, facadeX0+10, facadeY0+8)}})
	window := issueWindow(issueKey(house, 0), issueFrame(math.MaxFloat64, 1, math.MaxFloat64), nil)
	report := Validate(issueModel("EPSG:25832", house, window))

	i := slices.IndexFunc(report.Warnings, func(issue ValidationIssue) bool { return issue.Code == CodeWindowAboveBuilding })
	if i < 0 {
		t.Fatalf("no %s in %v", CodeWindowAboveBuilding, report.Warnings)
	}

	if head, present := report.Warnings[i].Params["head_m"]; present {
		t.Errorf("head_m = %v, want it left out", head)
	}

	_, err := json.Marshal(report)
	if err != nil {
		t.Errorf("the report does not encode: %v", err)
	}
}

// A finding with nothing to interpolate reads on the wire as it always did.
func TestIssueWithoutParamsOmitsThem(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(Validate(issueModel("EPSG:25832")).Errors)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	if want := `[{"level":"error","code":"model.empty","message":"feature collection contains no features"}]`; string(encoded) != want {
		t.Errorf("got  %s\nwant %s", encoded, want)
	}
}
