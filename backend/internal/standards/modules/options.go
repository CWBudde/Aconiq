package modules

import (
	"github.com/aconiq/backend/internal/geo"
)

const (
	dummyResultUnit   = "dB"
	maxDummyReceivers = geo.MaxGridReceivers
)

type dummyRunOptions struct {
	GridResolutionM float64
	GridPaddingM    float64
	ReceiverHeightM float64
	SourceEmission  float64
	Workers         int
	ChunkSize       int
	DisableCache    bool
}

// dummyParamBindings binds the dummy-freefield parameter schema.
//
// It is the only table that carries the engine controls, and the only one whose
// grid terms are range-checked here rather than by the schema alone.
func dummyParamBindings(options *dummyRunOptions) []boundParam {
	return []boundParam{
		ParamNames.GridResolutionM.minFloat(&options.GridResolutionM, 0.001),
		ParamNames.GridPaddingM.minFloat(&options.GridPaddingM, 0),
		ParamNames.ReceiverHeightM.minFloat(&options.ReceiverHeightM, 0),
		ParamNames.SourceEmissionDB.minFloat(&options.SourceEmission, 0),
		ParamNames.Workers.minInt(&options.Workers, 0),
		ParamNames.ChunkSize.minInt(&options.ChunkSize, 1),
		ParamNames.DisableCache.boolean(&options.DisableCache),
	}
}

func parseDummyRunOptions(params map[string]string) (dummyRunOptions, error) {
	options := dummyRunOptions{}

	err := applyBoundParams("cli.parseDummyRunOptions", params, dummyParamBindings(&options))
	if err != nil {
		return dummyRunOptions{}, err
	}

	return options, nil
}
