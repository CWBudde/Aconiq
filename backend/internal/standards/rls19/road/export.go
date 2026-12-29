package road

import (
	"fmt"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// ExportOutputs describes written files for receiver table and raster output.
type ExportOutputs = acoustics.ExportOutputs

// ExportResultBundle exports LrDay/LrNight receiver table and raster outputs.
func ExportResultBundle(baseDir string, outputs []ReceiverOutput, grid results.GridLayout) (ExportOutputs, error) {
	exported, err := acoustics.ExportResultBundle(baseDir, acoustics.ResultBundle{
		StandardID: StandardID,
		Indicators: []string{IndicatorLrDay, IndicatorLrNight},
		Bands:      []string{IndicatorLrDay, IndicatorLrNight},
		Receivers:  len(outputs),
		Receiver: func(index int) (geo.PointReceiver, map[string]float64) {
			indicators := outputs[index].Indicators

			return outputs[index].Receiver, map[string]float64{
				IndicatorLrDay:   indicators.LrDay,
				IndicatorLrNight: indicators.LrNight,
			}
		},
	}, grid)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("%w", err)
	}

	return exported, nil
}
