package modules

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/framework"
)

// Module is one standard as the run pipeline knows it: what it is called, what
// it accepts, what it records about itself, and how it computes a run.
//
// Every field is required, and Validate refuses a module that leaves one out.
// A standard that has nothing to say in one of them says that, as noEstimate
// and dummyModule do, so that a forgotten entry cannot pass for an empty one.
type Module struct {
	Descriptor framework.StandardDescriptor

	// ParamKeys are the normalized parameter names the module binds, in binding
	// order. They are read off the tables the parsers run, so that
	// TestRunOptionsCoverParameterSchema compares the descriptor's schema with
	// what a run really reads.
	ParamKeys []string

	// Provenance is the metadata the module contributes to a run's provenance,
	// from the run's normalized parameters alone.
	Provenance func(params map[string]string) map[string]string

	// StandardData is the coefficient data behind the module's numbers. An
	// empty one says the module carries none.
	StandardData func() framework.StandardData

	// Run computes a run and writes its results. It logs what it did through
	// input.Log — including the line describing its own failure — and returns
	// the error; the pipeline owns what happens to the run afterwards.
	Run func(ctx context.Context, input Input) (Result, error)

	// Estimate prices the run Run would compute: it prepares what the run would
	// prepare and probes it, computing no result.
	Estimate func(ctx context.Context, input Input, opts runestimate.Options) (runestimate.Estimate, error)
}

// Validate reports a registration that leaves something out.
func (m Module) Validate() error {
	err := m.Descriptor.Validate()
	if err != nil {
		return fmt.Errorf("module descriptor: %w", err)
	}

	var missing []error

	for _, field := range []struct {
		name string
		set  bool
	}{
		{"ParamKeys", len(m.ParamKeys) > 0},
		{"Provenance", m.Provenance != nil},
		{"StandardData", m.StandardData != nil},
		{"Run", m.Run != nil},
		{"Estimate", m.Estimate != nil},
	} {
		if !field.set {
			missing = append(missing, fmt.Errorf("standard %q registers no %s", m.Descriptor.ID, field.name))
		}
	}

	return errors.Join(missing...)
}

// Log is the run's log as a module writes to it.
type Log interface {
	// Addf appends one line, stamped with the current time.
	Addf(format string, args ...any)

	// AddAtf appends one line stamped with a time the caller owns, for events
	// that carry their own.
	AddAtf(at time.Time, format string, args ...any)
}

// Progress is the run's progress feed.
type Progress interface {
	// Start records that a walk over total receivers has begun.
	Start(total int)

	// Report records that done of total receivers are computed. The first
	// report starts the feed if Start did not.
	Report(done, total int)
}

// Input is everything a standard's run needs from the pipeline. It is
// deliberately the same for all of them: a module that needs something not in
// here is a module the pipeline does not yet support, which is a decision to
// take rather than a field to add to one case.
//
// An estimate gets one too, without RunDir, RunID, Progress and
// MergeProvenance: it has no run to write them to.
type Input struct {
	Standard framework.ResolvedProfile
	Params   map[string]string
	Model    modelgeojson.Model
	Terrain  terrain.Model
	Workers  int
	RunDir   string
	RunID    string
	CacheDir string
	Log      Log

	// Receivers is the run's receiver set: its mode, and for custom and
	// facade receivers the points themselves, settled before the module runs.
	Receivers ReceiverSet

	// Progress is the run's progress feed. A module whose compute can count
	// receivers as it goes hands Progress.Report to it, and may call
	// Progress.Start first; one that cannot leaves it alone, and its run writes
	// no progress.json.
	Progress Progress

	// Projection is the CRS the model was moved into before anything read a
	// coordinate off it, and the CRS every result is therefore expressed in.
	// It reaches the run summary, which is the only artifact a consumer of the
	// receiver table can read the CRS back from.
	Projection Projection

	// MergeProvenance completes the run manifest with metadata that is only
	// knowable once the module has run — which chain Schall 03 resolved, so
	// far. It is a callback rather than a return value because the point at
	// which it is called is observable: a failure there must leave no results
	// behind.
	MergeProvenance func(metadata map[string]string) error
}

// Result is what the pipeline needs back in order to finish the run.
type Result struct {
	Outputs    Outputs
	OutputHash string
	FinishedAt time.Time
}

// Outputs are the files a run wrote. A path is empty for a file the run does
// not have, as a receiver list has no raster.
type Outputs struct {
	ReceiverJSONPath   string
	ReceiverCSVPath    string
	RasterMetadataPath string
	RasterDataPath     string
	SummaryPath        string
}

// RefusedError marks a failure that happened before the module touched
// anything: option parsing, and the receiver mode a standard refuses. The
// pipeline records the run failed with a "run refused: …" line and returns Err
// unwrapped, so its kind still decides the exit code.
type RefusedError struct {
	Err error
}

func (e RefusedError) Error() string {
	return e.Err.Error()
}

func (e RefusedError) Unwrap() error {
	return e.Err
}
