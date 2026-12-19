package schall03

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/aconiq/backend/internal/results"
)

// ExportOutputs describes written files for receiver table and raster output.
type ExportOutputs struct {
	ReceiverJSONPath string
	ReceiverCSVPath  string
	RasterMetaPath   string
	RasterDataPath   string
}

// ExportResultBundle exports receiver table and raster outputs.
func ExportResultBundle(baseDir string, outputs []ReceiverOutput, grid results.GridLayout) (ExportOutputs, error) {
	if baseDir == "" {
		return ExportOutputs{}, errors.New("base dir is required")
	}

	if len(outputs) == 0 {
		return ExportOutputs{}, errors.New("at least one receiver output is required")
	}

	if grid.Width <= 0 || grid.Height <= 0 {
		return ExportOutputs{}, errors.New("grid dimensions must be > 0")
	}

	if grid.Width*grid.Height != len(outputs) {
		return ExportOutputs{}, fmt.Errorf("grid dimensions (%dx%d) do not match receiver output count (%d)", grid.Width, grid.Height, len(outputs))
	}

	rangier, err := outputsCarryShares(outputs)
	if err != nil {
		return ExportOutputs{}, err
	}

	err = os.MkdirAll(baseDir, 0o750)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("create output directory: %w", err)
	}

	indicators := IndicatorOrder(rangier)

	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records:        make([]results.ReceiverRecord, 0, len(outputs)),
	}
	for _, output := range outputs {
		table.Records = append(table.Records, results.ReceiverRecord{
			ID:      output.Receiver.ID,
			X:       output.Receiver.Point.X,
			Y:       output.Receiver.Point.Y,
			HeightM: output.Receiver.HeightM,
			Values:  output.Indicators.Values(),
		})
	}

	receiverJSONPath := filepath.Join(baseDir, "receivers.json")
	receiverCSVPath := filepath.Join(baseDir, "receivers.csv")

	err = results.SaveReceiverTableJSON(receiverJSONPath, table)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("save receiver table json %s: %w", receiverJSONPath, err)
	}

	err = results.SaveReceiverTableCSV(receiverCSVPath, table)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("save receiver table csv %s: %w", receiverCSVPath, err)
	}

	// The raster keeps the totals: the shares are in the receiver table.
	rasterBands := []string{IndicatorLrDay, IndicatorLrNight}

	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     grid.Width,
		Height:    grid.Height,
		Bands:     2,
		NoData:    -9999,
		Units:     results.UniformUnits(rasterBands, results.UnitDecibel),
		BandNames: rasterBands,
		CRS:       grid.CRS,
		Geo:       grid.Geo,
	})
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("create raster: %w", err)
	}

	for index, output := range outputs {
		err := raster.SetReceiver(grid, index, output.Indicators.LrDay, output.Indicators.LrNight)
		if err != nil {
			return ExportOutputs{}, fmt.Errorf("set raster: %w", err)
		}
	}

	persistence, err := results.SaveRaster(filepath.Join(baseDir, StandardID), raster)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("save raster %s: %w", StandardID, err)
	}

	return ExportOutputs{
		ReceiverJSONPath: receiverJSONPath,
		ReceiverCSVPath:  receiverCSVPath,
		RasterMetaPath:   persistence.MetadataPath,
		RasterDataPath:   persistence.DataPath,
	}, nil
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
