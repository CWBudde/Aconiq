package acoustics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// ExportOutputs describes written files for receiver table and raster output.
type ExportOutputs struct {
	ReceiverJSONPath string
	ReceiverCSVPath  string
	RasterMetaPath   string
	RasterDataPath   string
}

// ResultBundle is what one standard publishes of a grid run: the levels it
// reports and what they are called. ExportResultBundle writes it, so the files
// of every standard have one layout and a consumer can compare two bundles.
type ResultBundle struct {
	// StandardID names the raster files.
	StandardID string

	// Indicators are the receiver table's columns, in order.
	Indicators []string

	// Bands are the raster's bands, in order. Each is one of Indicators, and
	// its cells hold the receivers' values for it.
	Bands []string

	// Receivers is how many receivers the run computed. Receiver returns the
	// one at index, in grid order — row-major from the origin — with a value
	// for each of Indicators.
	Receivers int
	Receiver  func(index int) (geo.PointReceiver, map[string]float64)
}

// ExportENDBundle writes the receiver table and the two-band raster an END run
// publishes: receivers.json, receivers.csv, and an Lden/Lnight raster named
// after the standard that produced it.
func ExportENDBundle(baseDir string, standardID string, outputs []ReceiverOutput, grid results.GridLayout) (ExportOutputs, error) {
	return ExportResultBundle(baseDir, ResultBundle{
		StandardID: standardID,
		Indicators: IndicatorOrder(),
		Bands:      []string{IndicatorLden, IndicatorLnight},
		Receivers:  len(outputs),
		Receiver: func(index int) (geo.PointReceiver, map[string]float64) {
			return outputs[index].Receiver, outputs[index].Indicators.Values()
		},
	}, grid)
}

// CheckResultBundle refuses a bundle ExportResultBundle cannot write. It is for
// a standard with a check of its own that comes after these and before the
// first file; ExportResultBundle makes them anyway.
func CheckResultBundle(baseDir string, standardID string, receivers int, grid results.GridLayout) error {
	if baseDir == "" {
		return errors.New("base dir is required")
	}

	if standardID == "" {
		return errors.New("standard id is required")
	}

	if receivers == 0 {
		return errors.New("at least one receiver output is required")
	}

	if grid.Width <= 0 || grid.Height <= 0 {
		return errors.New("grid dimensions must be > 0")
	}

	if grid.Width*grid.Height != receivers {
		return fmt.Errorf("grid dimensions (%dx%d) do not match receiver output count (%d)", grid.Width, grid.Height, receivers)
	}

	return nil
}

// ExportResultBundle writes a grid run's receiver table, as JSON and as CSV,
// and its raster into baseDir. It makes the directory once the bundle has
// passed CheckResultBundle.
func ExportResultBundle(baseDir string, bundle ResultBundle, grid results.GridLayout) (ExportOutputs, error) {
	err := CheckResultBundle(baseDir, bundle.StandardID, bundle.Receivers, grid)
	if err != nil {
		return ExportOutputs{}, err
	}

	// The raster is filled from the table's values by name, so an unknown band
	// would come out as a grid of 0 dB.
	for _, band := range bundle.Bands {
		if !slices.Contains(bundle.Indicators, band) {
			return ExportOutputs{}, fmt.Errorf("raster band %q is not one of the indicators %q", band, bundle.Indicators)
		}
	}

	err = os.MkdirAll(baseDir, 0o750)
	if err != nil {
		return ExportOutputs{}, fmt.Errorf("create output directory: %w", err)
	}

	table := bundle.receiverTable()

	receiverJSONPath, receiverCSVPath, err := saveReceiverTable(baseDir, table)
	if err != nil {
		return ExportOutputs{}, err
	}

	metaPath, dataPath, err := saveBandRaster(filepath.Join(baseDir, bundle.StandardID), bundle, table.Records, grid)
	if err != nil {
		return ExportOutputs{}, err
	}

	return ExportOutputs{
		ReceiverJSONPath: receiverJSONPath,
		ReceiverCSVPath:  receiverCSVPath,
		RasterMetaPath:   metaPath,
		RasterDataPath:   dataPath,
	}, nil
}

func (b ResultBundle) receiverTable() results.ReceiverTable {
	table := results.ReceiverTable{
		IndicatorOrder: b.Indicators,
		Units:          results.UniformUnits(b.Indicators, results.UnitDecibel),
		Records:        make([]results.ReceiverRecord, 0, b.Receivers),
	}

	for index := range b.Receivers {
		receiver, values := b.Receiver(index)
		table.Records = append(table.Records, results.ReceiverRecord{
			ID:      receiver.ID,
			X:       receiver.Point.X,
			Y:       receiver.Point.Y,
			HeightM: receiver.HeightM,
			Values:  values,
		})
	}

	return table
}

func saveReceiverTable(baseDir string, table results.ReceiverTable) (string, string, error) {
	receiverJSONPath := filepath.Join(baseDir, "receivers.json")
	receiverCSVPath := filepath.Join(baseDir, "receivers.csv")

	err := results.SaveReceiverTableJSON(receiverJSONPath, table)
	if err != nil {
		return "", "", fmt.Errorf("save receiver table json %s: %w", receiverJSONPath, err)
	}

	err = results.SaveReceiverTableCSV(receiverCSVPath, table)
	if err != nil {
		return "", "", fmt.Errorf("save receiver table csv %s: %w", receiverCSVPath, err)
	}

	return receiverJSONPath, receiverCSVPath, nil
}

// saveBandRaster writes the grid of the bundle's bands, out of the records the
// table was saved from: saving it has checked that each holds every indicator.
// Receiver order is the grid order, which is what lets the index arithmetic of
// Raster.SetReceiver stand in for coordinates.
func saveBandRaster(basePath string, bundle ResultBundle, records []results.ReceiverRecord, grid results.GridLayout) (string, string, error) {
	raster, err := results.NewRaster(results.RasterMetadata{
		Width:     grid.Width,
		Height:    grid.Height,
		Bands:     len(bundle.Bands),
		NoData:    -9999,
		Units:     results.UniformUnits(bundle.Bands, results.UnitDecibel),
		BandNames: bundle.Bands,
		CRS:       grid.CRS,
		Geo:       grid.Geo,
	})
	if err != nil {
		return "", "", fmt.Errorf("create raster: %w", err)
	}

	values := make([]float64, len(bundle.Bands))

	for index, record := range records {
		for band, indicator := range bundle.Bands {
			values[band] = record.Values[indicator]
		}

		err := raster.SetReceiver(grid, index, values...)
		if err != nil {
			return "", "", fmt.Errorf("set raster: %w", err)
		}
	}

	persistence, err := results.SaveRaster(basePath, raster)
	if err != nil {
		return "", "", fmt.Errorf("save raster %s: %w", bundle.StandardID, err)
	}

	return persistence.MetadataPath, persistence.DataPath, nil
}
