package modules

import (
	"github.com/aconiq/backend/internal/facadeset"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// The receiver modes a run knows.
const (
	ReceiverModeAutoGrid = "auto-grid"
	ReceiverModeCustom   = "custom"
	ReceiverModeFacade   = "facade"

	explicitReceiverSetID = "explicit-manual"
)

// The counts a run over reviewed receivers and sources adds to provenance
// metadata and the run summary. Each is written only when it is non-zero, so a
// run without any records what it always did.
const (
	facadeProposedCountKey      = "facade_proposed_count"
	facadeAssumedHeightCountKey = "facade_assumed_height_count"
	facadeRejectedCountKey      = "facade_rejected_count"
	sourceProposedCountKey      = "source_proposed_count"
	sourceRejectedCountKey      = "source_rejected_count"
)

// ReceiverSet is the receiver set a run computes at, as far as it is settled
// before the standard's module runs. For an automatic grid that is only the
// mode — the grid depends on the module's sources. For custom and facade
// receivers it is the whole set, read or generated once by the pipeline, so
// every module, the estimate and the gate see the same points.
type ReceiverSet struct {
	Mode string

	// Listed is the set of a custom or facade run, in the order it is
	// computed in.
	Listed []geo.PointReceiver

	// Facade holds the facade attributes of the listed receivers that carry
	// any, by receiver id.
	Facade map[string]facadeset.Attributes

	Proposed      int
	AssumedHeight int
	Rejected      int

	// SourceProposed and SourceRejected are the model's sources a review
	// left in unconfirmed and left out. They ride here because these counts
	// are what provenance and the run summary are stamped from.
	SourceProposed int
	SourceRejected int

	// Metadata is what provenance.json records about the set beyond its mode.
	Metadata map[string]string
}

// IsListed reports whether the set is a list of points rather than a grid, so
// the run writes a receiver table and no raster.
func (s ReceiverSet) IsListed() bool {
	return s.Mode == ReceiverModeCustom || s.Mode == ReceiverModeFacade
}

// SetID is the id the run records its receiver set under, empty for a grid.
func (s ReceiverSet) SetID() string {
	switch s.Mode {
	case ReceiverModeCustom:
		return explicitReceiverSetID
	case ReceiverModeFacade:
		return facadeset.SetID
	default:
		return ""
	}
}

// Counts are the set's review counts by the key they are recorded under, the
// zero ones included.
func (s ReceiverSet) Counts() map[string]int {
	return map[string]int{
		facadeProposedCountKey:      s.Proposed,
		facadeAssumedHeightCountKey: s.AssumedHeight,
		facadeRejectedCountKey:      s.Rejected,
		sourceProposedCountKey:      s.SourceProposed,
		sourceRejectedCountKey:      s.SourceRejected,
	}
}

// decorateSummary stamps the review counts onto a run summary.
func (s ReceiverSet) decorateSummary(summary map[string]any) {
	for key, count := range s.Counts() {
		if count > 0 {
			summary[key] = count
		}
	}
}

// tableRecord adds a receiver's facade attributes to its table row. They go in
// only as a complete set — rule, facade and storey — because that is the one
// shape results.ReceiverTable accepts; a partial set stays in the model.
func (s ReceiverSet) tableRecord(record results.ReceiverRecord) results.ReceiverRecord {
	attrs, ok := s.Facade[record.ID]
	if !ok || !attrs.Complete() {
		return record
	}

	key := attrs.Facade
	storey := *attrs.Storey
	record.PlacementRule = attrs.PlacementRule
	record.Storey = &storey
	record.Facade = &results.ReceiverFacade{
		BuildingRef: key.BuildingRef,
		Part:        key.Part,
		Ring:        key.Ring,
		Edge:        key.Edge,
		From:        [2]float64{key.From.X, key.From.Y},
		To:          [2]float64{key.To.X, key.To.Y},
	}

	return record
}
