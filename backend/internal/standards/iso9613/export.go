package iso9613

import (
	"fmt"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// ExportOutputs describes written files for receiver table and raster output.
type ExportOutputs = acoustics.ExportOutputs

// ExportResultBundle exports receiver-table and raster outputs for ISO 9613
// preview runs. The table carries both indicators, the raster L_pAeq(DW) only.
func ExportResultBundle(baseDir string, outputs []ReceiverOutput, grid results.GridLayout) (ExportOutputs, error) {
	exported, err := acoustics.ExportResultBundle(baseDir, acoustics.ResultBundle{
		StandardID: StandardID,
		Indicators: []string{IndicatorLpAeqDW, IndicatorLpAeqLT},
		Bands:      []string{IndicatorLpAeqDW},
		Receivers:  len(outputs),
		Receiver: func(index int) (geo.PointReceiver, map[string]float64) {
			indicators := outputs[index].Indicators

			return outputs[index].Receiver, map[string]float64{
				IndicatorLpAeqDW: indicators.LpAeqDW,
				IndicatorLpAeqLT: indicators.LpAeqLT,
			}
		},
	}, grid)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("%w", err)
	}

	return exported, nil
}
