package modules

import (
	"time"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/framework"
)

// endPersistSpec is what one END module contributes to the shared persist
// path. The receiver outputs are acoustics.ReceiverOutput for
// every module in the family, so everything else — the hash payload, the
// receiver table, the run summary — is identical by construction, and only
// these values differ.
type endPersistSpec struct {
	standardID string

	// modelVersion is the version the run summary names. An alias module names
	// the module whose numbers it publishes, not itself.
	modelVersion string

	// reportingPrecisionDB is stamped into the run summary when non-zero. All
	// eight END modules set it; three of them — cnossos-industry, bub-industry
	// and buf-aircraft — did not until the value was written everywhere, and
	// their digest goldens moved by that one key when it was. The zero check
	// stays for a future module that reports no precision of its own: such a
	// module must leave the key out rather than publish a 0 dB one.
	reportingPrecisionDB float64

	// export is the module's own bundle writer. The layout is shared, but the
	// raster files are named after the standard that produced them, so an alias
	// module still writes its own.
	export func(baseDir string, outputs []acoustics.ReceiverOutput, layout results.GridLayout) (acoustics.ExportOutputs, error)
}

// persist writes one run reporting the END indicator set: cnossos-road,
// -rail, -industry and -aircraft, their bub/buf counterparts, and anything else
// that reports Lden/Lnight/Lday/Levening.
//
// This replaces eight functions that were clones of one another — three of them
// close enough that dupl fired on them and carried a suppression. What made
// them clones was not the persist path but the indicator model: each module
// declared its own copy of the END types, so the same code had to be written
// once per type. They share acoustics.ReceiverOutput now, and one function
// serves them all.
func (spec endPersistSpec) persist(
	runDir string,
	outputs []acoustics.ReceiverOutput,
	layout results.GridLayout,
	sourceCount int,
	receivers ReceiverSet,
	tier framework.EvidenceTier,
	projection Projection,
) (Outputs, string, time.Time, error) {
	const scope = "cli.persistENDRunOutputs"

	// Before the plan literal: `export` closes over layout, so a stamp
	// applied later would reach the run summary and miss the raster sidecar.
	layout = withComputeCRS(layout, projection)

	plan := receiverPersistPlan[acoustics.ReceiverOutput]{
		scope:          scope,
		hashLabel:      spec.standardID + " receiver outputs",
		hashErrMessage: "hash " + spec.standardID + " outputs",
		modelVersion:   spec.modelVersion,
		indicatorOrder: acoustics.IndicatorOrder(),
		receiver:       func(output acoustics.ReceiverOutput) geo.PointReceiver { return output.Receiver },
		indicators:     func(output acoustics.ReceiverOutput) any { return output.Indicators },
		values:         func(output acoustics.ReceiverOutput) map[string]float64 { return output.Indicators.Values() },
		export:         exportBundle(scope, "export "+spec.standardID+" results", spec.export, outputs, layout),
	}

	if spec.reportingPrecisionDB != 0 {
		plan.decorateSummary = func(summary map[string]any) {
			summary["reporting_precision_db"] = spec.reportingPrecisionDB
		}
	}

	return persistReceiverRunOutputs(plan, runDir, outputs, layout, sourceCount, receivers, tier, projection)
}
