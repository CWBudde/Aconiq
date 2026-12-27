package schall03

import (
	"fmt"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// ExportOutputs describes written files for receiver table and raster output.
type ExportOutputs = acoustics.ExportOutputs

// ExportResultBundle exports receiver table and raster outputs. The raster
// keeps the totals: the shares of a yard run are in the receiver table.
func ExportResultBundle(baseDir string, outputs []ReceiverOutput, grid results.GridLayout) (ExportOutputs, error) {
	// Checked before the shares, which are read off the outputs.
	err := acoustics.CheckResultBundle(baseDir, StandardID, len(outputs), grid)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("%w", err)
	}

	rangier, err := outputsCarryShares(outputs)
	if err != nil {
		return ExportOutputs{}, err
	}

	exported, err := acoustics.ExportResultBundle(baseDir, acoustics.ResultBundle{
		StandardID: StandardID,
		Indicators: IndicatorOrder(rangier),
		Bands:      []string{IndicatorLrDay, IndicatorLrNight},
		Receivers:  len(outputs),
		Receiver: func(index int) (geo.PointReceiver, map[string]float64) {
			return outputs[index].Receiver, outputs[index].Indicators.Values()
		},
	}, grid)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("%w", err)
	}

	return exported, nil
}

// outputsCarryShares reports whether the outputs carry the Strecke and
// Rangier shares: a run over a yard carries them on every output, a
// Strecke-only run on none (ComputeNormativeReceiverOutputsForScene). One
// table has one indicator order, so a mix is refused.
func outputsCarryShares(outputs []ReceiverOutput) (bool, error) {
	rangier := outputs[0].Indicators.Shares != nil

	for _, output := range outputs {
		if (output.Indicators.Shares != nil) != rangier {
			return false, fmt.Errorf("receiver %q: the outputs carry the Strecke and Rangier shares on some receivers only", output.Receiver.ID)
		}
	}

	return rangier, nil
}
