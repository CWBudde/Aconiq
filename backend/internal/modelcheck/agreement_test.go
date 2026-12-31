package modelcheck_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/modelcheck"
	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

type noLog struct{}

func (noLog) Addf(string, ...any)              {}
func (noLog) AddAtf(time.Time, string, ...any) {}

type properties = map[string]any

func line(z ...any) []any {
	out := make([]any, 0, len(z))

	for i, height := range z {
		position := []any{550000.0 + 100*float64(i), 5800000.0}
		if height != nil {
			position = append(position, height)
		}

		out = append(out, position)
	}

	return out
}

func lineSource(props properties, coordinates []any) modelgeojson.Feature {
	return modelgeojson.Feature{
		ID: "checked", Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypeLine,
		Properties: props, GeometryType: modelgeojson.GeometryTypeLineString, Coordinates: coordinates,
	}
}

// The editor and the RLS-19 run read one model: what the run refuses about a
// road's numbers and heights has a finding, and what it computes has none.
func TestTheCheckAgreesWithTheRun(t *testing.T) {
	t.Parallel()

	flat := line(nil, nil)
	directional := func(entry properties) []any {
		if entry["centerline"] == nil {
			entry["centerline"] = flat
		}

		return []any{entry}
	}

	for name, tc := range map[string]struct {
		feature modelgeojson.Feature
		refused bool
	}{
		"plain":                     {lineSource(properties{}, flat), false},
		"rail line, other numbers":  {lineSource(properties{"railway": "rail", "gradient_percent": "2,5"}, flat), false},
		"rail line, partial z":      {lineSource(properties{"railway": "rail"}, line(1.0, nil)), false},
		"unread elevation, z":       {lineSource(properties{"elevation_m": "ca. 5"}, line(1.0, 2.0)), false},
		"unread elevation, list":    {lineSource(properties{"elevation_m": "ca. 5", "centerline_elevations": []any{1.0, 2.0}}, flat), false},
		"read elevation":            {lineSource(properties{"elevation_m": "ca. 5"}, flat), true},
		"text heights":              {lineSource(properties{"centerline_elevations": []any{"1", " 2 "}}, flat), false},
		"list is text":              {lineSource(properties{"centerline_elevations": "1,2"}, flat), true},
		"list member is text":       {lineSource(properties{"centerline_elevations": []any{1.0, "x"}}, flat), true},
		"list member is blank":      {lineSource(properties{"centerline_elevations": []any{1.0, ""}}, flat), true},
		"list member is null":       {lineSource(properties{"centerline_elevations": []any{1.0, nil}}, flat), true},
		"empty list":                {lineSource(properties{"centerline_elevations": []any{}}, flat), true},
		"list is null":              {lineSource(properties{"centerline_elevations": nil}, flat), false},
		"partial z":                 {lineSource(properties{}, line(1.0, nil)), true},
		"part of a lane":            {lineSource(properties{"lane_count": 2.5}, flat), true},
		"no lane":                   {lineSource(properties{"lane_count": 0.0}, flat), true},
		"two lanes":                 {lineSource(properties{"lane_count": "2"}, flat), false},
		"no share":                  {lineSource(properties{"inherited_traffic_share": 0.0}, flat), true},
		"whole share":               {lineSource(properties{"inherited_traffic_share": 1.0}, flat), false},
		"negative building height":  {lineSource(properties{"building_height_m": -1.0}, flat), true},
		"negative street width":     {lineSource(properties{"street_width_m": -1.0}, flat), true},
		"text number":               {lineSource(properties{"speed_pkw_kph": "50 km/h"}, flat), true},
		"entry replaces the number": {lineSource(properties{"road_speed_kph": "50 km/h", "rls19_directional_sources": directional(properties{"road_speed_kph": 50.0})}, flat), false},
		"entry keeps the number":    {lineSource(properties{"road_speed_kph": "50 km/h", "rls19_directional_sources": directional(properties{})}, flat), true},
		"entry has the bad number":  {lineSource(properties{"rls19_directional_sources": directional(properties{"road_speed_kph": "50 km/h"})}, flat), true},
		"entry replaces the line":   {lineSource(properties{"rls19_directional_sources": directional(properties{})}, line(1.0, nil)), false},
		"feature's list not read":   {lineSource(properties{"centerline_elevations": []any{1.0}, "rls19_directional_sources": directional(properties{})}, flat), false},
		"entry's list":              {lineSource(properties{"rls19_directional_sources": directional(properties{"centerline_elevations": []any{1.0}})}, flat), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := modelgeojson.Model{SchemaVersion: 1, ProjectCRS: "EPSG:25832", Features: []modelgeojson.Feature{
				tc.feature,
				{
					ID: "other", Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypeLine,
					Properties: properties{}, GeometryType: modelgeojson.GeometryTypeLineString, Coordinates: flat,
				},
			}}

			params, err := road.Descriptor().Versions[0].Profiles[0].ParameterSchema.NormalizeAndValidate(nil)
			if err != nil {
				t.Fatalf("default parameters: %v", err)
			}

			_, err = modules.ExtractRLS19RoadScene(model, params, []string{"line", "area"}, noLog{})
			if (err != nil) != tc.refused {
				t.Fatalf("the run answers %v, want refused = %v", err, tc.refused)
			}

			report := modelcheck.Report(model)
			found := slices.ContainsFunc(slices.Concat(report.Errors, report.Warnings), func(issue modelgeojson.ValidationIssue) bool {
				return strings.HasPrefix(issue.Code, "source.rls19.")
			})

			if found != tc.refused {
				t.Errorf("finding = %v, want %v: %v %v", found, tc.refused, report.Errors, report.Warnings)
			}

			// The run says so itself, and the line may be another standard's.
			if len(report.Errors) > 0 {
				t.Errorf("errors, which hold every run back: %v", report.Errors)
			}
		})
	}
}
