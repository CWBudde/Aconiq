package schall03

import "testing"

// A run that computes a Rangier- oder Umschlagbahnhof is stamped as one; a
// Strecke-only run keeps exactly the stamp it always carried, so no Strecke
// result's provenance moves.
func TestStampsFollowTheScene(t *testing.T) {
	t.Parallel()

	strecke := NormativeScene{Segments: []TrackSegment{{ID: "strecke"}}}
	movement := NormativeScene{Segments: []TrackSegment{{ID: "strecke"}, {ID: "yard", Rangier: true}}}
	source := NormativeScene{RangierSources: []RangierSource{{ID: "brake"}}}

	for name, testCase := range map[string]struct {
		scene        NormativeScene
		wantRangier  bool
		wantModel    string
		wantBoundary string
	}{
		"Strecke only":          {strecke, false, "anlage2-2014-strecke-v1", "anlage2-2014-strecke-eisenbahn-strassenbahn"},
		"a yard movement track": {movement, true, "anlage2-2014-strecke-rangier-v1", "anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn"},
		"a Rangier source":      {source, true, "anlage2-2014-strecke-rangier-v1", "anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rangier := testCase.scene.HasRangier()
			if rangier != testCase.wantRangier {
				t.Fatalf("HasRangier = %v, want %v", rangier, testCase.wantRangier)
			}

			if got := ModelVersionForEngine(EngineNormative, rangier); got != testCase.wantModel {
				t.Errorf("model version = %q, want %q", got, testCase.wantModel)
			}

			if got := ComplianceBoundaryForEngine(EngineNormative, rangier); got != testCase.wantBoundary {
				t.Errorf("compliance boundary = %q, want %q", got, testCase.wantBoundary)
			}

			metadata := ResolvedProvenanceMetadata(EngineNormative, rangier)
			if metadata["model_version"] != testCase.wantModel || metadata["compliance_boundary"] != testCase.wantBoundary {
				t.Errorf("provenance metadata = %v", metadata)
			}
		})
	}

	// The preview chain computes no yard, and is stamped as the preview.
	if ModelVersionForEngine(EnginePreview, true) != PreviewModelVersion ||
		ComplianceBoundaryForEngine(EnginePreview, true) != ComplianceBoundaryPreview {
		t.Error("a preview run is stamped as something other than the preview")
	}
}
