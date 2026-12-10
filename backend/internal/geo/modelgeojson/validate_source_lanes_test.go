package modelgeojson

import (
	"strings"
	"testing"
)

// roadSource is a line source with the properties a test gives it.
func roadSource(props map[string]any) Feature {
	return Feature{
		ID:           "rd",
		Kind:         FeatureKindSource,
		SourceType:   SourceTypeLine,
		GeometryType: GeometryTypeLineString,
		Coordinates: []any{
			[]any{500000.0, 5800000.0},
			[]any{500100.0, 5800000.0},
		},
		Properties: props,
	}
}

// A source carrying lanes without lane_count was imported from OSM before
// lanes stopped being read as a lane count, or was written by someone who
// expects it to be: either way the run now ignores it, so the model says so.
// It is a warning, not a refusal, because the model computes as it is.
func TestSourceLanesWithoutLaneCountWarns(t *testing.T) {
	t.Parallel()

	report := Validate(facadeModel(roadSource(map[string]any{"lanes": 2.0})))

	if !report.Valid || len(report.Errors) != 0 {
		t.Fatalf("want a valid report, got valid=%v errors=%#v", report.Valid, report.Errors)
	}

	found := issuesWithCode(report.Warnings, CodeSourceLanesIgnored)
	if len(found) != 1 || found[0].FeatureID != "rd" || found[0].Level != "warning" {
		t.Fatalf("want one %s warning on rd, got %#v", CodeSourceLanesIgnored, report.Warnings)
	}

	if !strings.Contains(found[0].Message, "lane_count") {
		t.Errorf("the message should point at lane_count, got %q", found[0].Message)
	}
}

func TestSourceLanesWarningIsQuietOtherwise(t *testing.T) {
	t.Parallel()

	for name, props := range map[string]map[string]any{
		"no lanes":                nil,
		"lane_count alone":        {"lane_count": 2.0},
		"lanes beside lane_count": {"lanes": 4.0, "lane_count": 2.0},
		"osm tags kept":           {"osm_lanes": 2.0, "osm_oneway": "no"},
	} {
		report := Validate(facadeModel(roadSource(props)))
		if found := issuesWithCode(report.Warnings, CodeSourceLanesIgnored); len(found) != 0 {
			t.Errorf("%s: want no %s warning, got %#v", name, CodeSourceLanesIgnored, found)
		}
	}
}
