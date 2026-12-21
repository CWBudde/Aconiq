package sourcereview_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards/framework"
)

func source(id string, status any) modelgeojson.Feature {
	feature := modelgeojson.Feature{
		ID: id, Kind: modelgeojson.FeatureKindSource, SourceType: modelgeojson.SourceTypePoint,
		GeometryType: modelgeojson.GeometryTypePoint, Coordinates: []any{500000.0, 5800000.0},
	}
	if status != nil {
		feature.Properties = map[string]any{modelgeojson.PropertyReviewStatus: status}
	}

	return feature
}

func building(id string) modelgeojson.Feature {
	return modelgeojson.Feature{ID: id, Kind: modelgeojson.FeatureKindBuilding, GeometryType: modelgeojson.GeometryTypePolygon}
}

func model(features ...modelgeojson.Feature) modelgeojson.Model {
	return modelgeojson.Model{ProjectCRS: "EPSG:25832", Features: features}
}

var (
	normative = framework.ResolvedProfile{StandardID: "rls19-road", EvidenceTier: framework.EvidenceTierNormative}
	scaffold  = framework.ResolvedProfile{StandardID: "cnossos-road", EvidenceTier: framework.EvidenceTierScaffold}
)

func ids(m modelgeojson.Model) []string {
	out := make([]string, 0, len(m.Features))
	for _, f := range m.Features {
		out = append(out, f.ID)
	}

	return out
}

// A model nobody mapped from imagery runs as it always did.
func TestReviewLeavesAnUnreviewedModelAlone(t *testing.T) {
	t.Parallel()

	in := model(source("s1", nil), building("b1"), source("s2", "confirmed"))

	got, err := sourcereview.Review(in, normative, false, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(ids(got.Model), []string{"s1", "b1", "s2"}) || len(got.Excluded) != 0 || got.Proposed != 0 {
		t.Errorf("Review = %+v, want the model unchanged and nothing counted", got)
	}
}

// A rejected source is not there: every standard runs without it, and the
// rest of the model keeps its order.
func TestReviewLeavesRejectedSourcesOut(t *testing.T) {
	t.Parallel()

	in := model(source("s1", "rejected"), building("b1"), source("s2", nil), source("s3", "rejected"))

	for _, profile := range []framework.ResolvedProfile{normative, scaffold} {
		got, err := sourcereview.Review(in, profile, false, nil)
		if err != nil {
			t.Fatalf("%s: %v", profile.StandardID, err)
		}

		if !slices.Equal(ids(got.Model), []string{"b1", "s2"}) || !slices.Equal(got.Excluded, []string{"s1", "s3"}) {
			t.Errorf("%s: Review = %+v, want s1 and s3 left out", profile.StandardID, got)
		}
	}

	if len(in.Features) != 4 {
		t.Errorf("Review changed its input: %v", ids(in))
	}
}

// A normative run over a source nobody confirmed is refused, as one over an
// unconfirmed facade point is, and the same opt-in lifts it.
func TestReviewRefusesANormativeRunOverProposedSources(t *testing.T) {
	t.Parallel()

	in := model(source("s1", "proposed"), source("s2", "proposed"), source("s3", "rejected"))

	_, err := sourcereview.Review(in, normative, false, nil)
	if err == nil {
		t.Fatal("want a refusal of a normative run over two proposed sources")
	}

	for _, want := range []string{`"rls19-road" is normative`, "2 proposed source(s)", "review_status: confirmed", "--allow-unconfirmed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}

	got, err := sourcereview.Review(in, normative, true, nil)
	if err != nil {
		t.Fatalf("with the opt-in: %v", err)
	}

	if got.Proposed != 2 || !slices.Equal(ids(got.Model), []string{"s1", "s2"}) {
		t.Errorf("with the opt-in: Review = %+v, want both proposed sources computed and counted", got)
	}
}

// A standard that assesses nothing runs over proposed sources, and still
// counts them.
func TestReviewCountsProposedSourcesOfANonNormativeRun(t *testing.T) {
	t.Parallel()

	got, err := sourcereview.Review(model(source("s1", "proposed")), scaffold, false, nil)
	if err != nil || got.Proposed != 1 {
		t.Errorf("Review = %+v, %v, want one proposed source counted and no refusal", got, err)
	}
}

// The browser reaches Review through the kernel with a model nothing has
// validated yet, so a status it does not know is refused, not computed.
func TestReviewRefusesAnUnknownStatus(t *testing.T) {
	t.Parallel()

	for _, status := range []any{"maybe", true} {
		_, err := sourcereview.Review(model(source("s1", status)), scaffold, true, nil)
		if err == nil || !strings.Contains(err.Error(), `source "s1"`) {
			t.Errorf("status %#v: err = %v, want a refusal naming s1", status, err)
		}
	}
}

// leaveOut is a standard's leave-out rule for these tests: it leaves out
// every source whose id starts with "other-", and refuses one named
// "both-...".
func leaveOut(seen *[]string) sourcereview.LeaveOut {
	return func(m modelgeojson.Model) ([]string, error) {
		*seen = ids(m)
		out := []string{}

		for _, f := range m.Features {
			switch {
			case strings.HasPrefix(f.ID, "both-"):
				return nil, errors.New("refused " + f.ID)
			case strings.HasPrefix(f.ID, "other-"):
				out = append(out, f.ID)
			}
		}

		return out, nil
	}
}

// A proposed source the run's standard leaves out is never computed, so it is
// neither gated nor counted as proposed; it is named as left out and stays in
// the model, for the extraction to drop. The rule is asked about the model
// without its rejected sources, so a rejected source is only rejected.
func TestReviewDoesNotGateTheSourcesTheStandardLeavesOut(t *testing.T) {
	t.Parallel()

	var seen []string

	in := model(source("s1", "confirmed"), source("other-1", "proposed"), source("other-2", "rejected"), source("other-3", nil))

	got, err := sourcereview.Review(in, normative, false, leaveOut(&seen))
	if err != nil {
		t.Fatalf("a proposed source the standard leaves out was gated: %v", err)
	}

	if !slices.Equal(seen, []string{"s1", "other-1", "other-3"}) {
		t.Errorf("the rule was asked about %v, want the model without its rejected source", seen)
	}

	if got.Proposed != 0 || !slices.Equal(got.LeftOut, []string{"other-1", "other-3"}) ||
		!slices.Equal(got.Excluded, []string{"other-2"}) || !slices.Equal(ids(got.Model), seen) {
		t.Errorf("Review = %+v, want other-1 and other-3 left out, other-2 rejected, nothing proposed", got)
	}

	// The model still holds the proposed one the run leaves out, and Review
	// counts it apart: only other-1 is proposed, other-3 carries no status and
	// the rejected other-2 is only rejected.
	if got.LeftOutProposed != 1 {
		t.Errorf("LeftOutProposed = %d, want 1: other-1", got.LeftOutProposed)
	}

	// A proposed source the run computes is still refused, and counted alone.
	_, err = sourcereview.Review(model(source("s1", "proposed"), source("other-1", "proposed")), normative, false, leaveOut(&seen))
	if err == nil || !strings.Contains(err.Error(), "1 proposed source(s)") {
		t.Errorf("err = %v, want the refusal of the one proposed source the run computes", err)
	}

	// Opted in, the run computes the one and leaves the other out, and each
	// is counted on its own side.
	got, err = sourcereview.Review(model(source("s1", "proposed"), source("other-1", "proposed")), normative, true, leaveOut(&seen))
	if err != nil || got.Proposed != 1 || got.LeftOutProposed != 1 {
		t.Errorf("Review = %+v, %v; want one proposed source computed and one left out", got, err)
	}
}

// The rule's refusal is the run's, and comes before the gate; a rejected
// source is not handed to the rule, so it cannot be refused by it.
func TestReviewReturnsTheLeaveOutRefusal(t *testing.T) {
	t.Parallel()

	var seen []string

	_, err := sourcereview.Review(model(source("s1", "proposed"), source("both-1", nil)), normative, false, leaveOut(&seen))
	if err == nil || err.Error() != "refused both-1" {
		t.Errorf("err = %v, want the rule's refusal unchanged", err)
	}

	_, err = sourcereview.Review(model(source("s1", nil), source("both-1", "rejected")), normative, false, leaveOut(&seen))
	if err != nil {
		t.Errorf("a rejected source was refused by the rule: %v", err)
	}
}
