package modules

import (
	"github.com/aconiq/backend/internal/standards/iso9613"
)

type iso9613RunOptions struct {
	GridResolutionM         float64
	GridPaddingM            float64
	ReceiverHeightM         float64
	SourceHeightM           float64
	SoundPowerLevelDB       float64
	DirectivityCorrectionDB float64
	TonalityCorrectionDB    float64
	ImpulsivityCorrectionDB float64
	GroundFactor            float64
	AirTemperatureC         float64
	RelativeHumidityPercent float64
	MeteorologyAssumption   string
	C0Met                   float64
	MinDistanceM            float64
}

// iso9613ParamBindings binds the iso9613 parameter schema.
func iso9613ParamBindings(options *iso9613RunOptions) []boundParam {
	return []boundParam{
		ParamNames.MeteorologyAssumption.str(&options.MeteorologyAssumption),
		ParamNames.GridResolutionM.float(&options.GridResolutionM),
		ParamNames.GridPaddingM.float(&options.GridPaddingM),
		ParamNames.ReceiverHeightM.float(&options.ReceiverHeightM),
		ParamNames.ISO9613SourceHeightM.float(&options.SourceHeightM),
		ParamNames.ISO9613SoundPowerLevelDB.float(&options.SoundPowerLevelDB),
		ParamNames.ISO9613DirectivityCorrectionDB.float(&options.DirectivityCorrectionDB),
		ParamNames.ISO9613TonalityCorrectionDB.float(&options.TonalityCorrectionDB),
		ParamNames.ISO9613ImpulsivityCorrectionDB.float(&options.ImpulsivityCorrectionDB),
		ParamNames.GroundFactor.float(&options.GroundFactor),
		ParamNames.AirTemperatureC.float(&options.AirTemperatureC),
		ParamNames.RelativeHumidityPercent.float(&options.RelativeHumidityPercent),
		ParamNames.C0Met.float(&options.C0Met),
		ParamNames.MinDistanceM.float(&options.MinDistanceM),
	}
}

func parseISO9613RunOptions(params map[string]string) (iso9613RunOptions, error) {
	options := iso9613RunOptions{}

	err := applyBoundParams("cli.parseISO9613RunOptions", params, iso9613ParamBindings(&options))
	if err != nil {
		return iso9613RunOptions{}, err
	}

	return options, nil
}

func (o iso9613RunOptions) PropagationConfig() iso9613.PropagationConfig {
	return iso9613.PropagationConfig{
		GroundFactor:            o.GroundFactor,
		AirTemperatureC:         o.AirTemperatureC,
		RelativeHumidityPercent: o.RelativeHumidityPercent,
		MeteorologyAssumption:   o.MeteorologyAssumption,
		C0:                      o.C0Met,
		MinDistanceM:            o.MinDistanceM,
	}
}
