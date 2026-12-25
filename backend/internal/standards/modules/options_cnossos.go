package modules

import (
	cnossosaircraft "github.com/aconiq/backend/internal/standards/cnossos/aircraft"
	cnossosindustry "github.com/aconiq/backend/internal/standards/cnossos/industry"
	cnossosrail "github.com/aconiq/backend/internal/standards/cnossos/rail"
	cnossosroad "github.com/aconiq/backend/internal/standards/cnossos/road"
)

type cnossosRoadRunOptions struct {
	GridResolutionM         float64
	GridPaddingM            float64
	ReceiverHeightM         float64
	RoadCategory            string
	SurfaceType             string
	SpeedKPH                float64
	GradientPercent         float64
	JunctionType            string
	JunctionDistanceM       float64
	TemperatureC            float64
	StuddedTyreShare        float64
	TrafficDayLightVPH      float64
	TrafficDayMediumVPH     float64
	TrafficDayHeavyVPH      float64
	TrafficEveningLightVPH  float64
	TrafficEveningMediumVPH float64
	TrafficEveningHeavyVPH  float64
	TrafficNightLightVPH    float64
	TrafficNightMediumVPH   float64
	TrafficNightHeavyVPH    float64
	TrafficDayPTWVPH        float64
	TrafficEveningPTWVPH    float64
	TrafficNightPTWVPH      float64
	AirAbsorptionDBPerKM    float64
	GroundAttenuationDB     float64
	BarrierAttenuationDB    float64
	MinDistanceM            float64
}

type cnossosRailRunOptions struct {
	GridResolutionM             float64
	GridPaddingM                float64
	ReceiverHeightM             float64
	TractionType                string
	TrackType                   string
	TrackRoughnessClass         string
	AverageTrainSpeedKPH        float64
	BrakingShare                float64
	CurveRadiusM                float64
	OnBridge                    bool
	TrafficDayTrainsPerHour     float64
	TrafficEveningTrainsPerHour float64
	TrafficNightTrainsPerHour   float64
	AirAbsorptionDBPerKM        float64
	GroundAttenuationDB         float64
	BridgeCorrectionDB          float64
	CurveSquealDB               float64
	MinDistanceM                float64
}

type aircraftRunOptions struct {
	GridResolutionM        float64
	GridPaddingM           float64
	ReceiverHeightM        float64
	AirportID              string
	RunwayID               string
	OperationType          string
	AircraftClass          string
	ProcedureType          string
	ThrustMode             string
	ReferencePowerLevelDB  float64
	EngineStateFactor      float64
	BankAngleDeg           float64
	LateralOffsetM         float64
	TrackStartHeightM      float64
	TrackEndHeightM        float64
	MovementDayPerHour     float64
	MovementEveningPerHour float64
	MovementNightPerHour   float64
	AirAbsorptionDBPerKM   float64
	GroundAttenuationDB    float64
	LateralDirectivityDB   float64
	ApproachCorrectionDB   float64
	ClimbCorrectionDB      float64
	MinSlantDistanceM      float64
}

type cnossosAircraftRunOptions struct {
	GridResolutionM        float64
	GridPaddingM           float64
	ReceiverHeightM        float64
	AirportID              string
	RunwayID               string
	OperationType          string
	AircraftClass          string
	ProcedureType          string
	ThrustMode             string
	ReferencePowerLevelDB  float64
	EngineStateFactor      float64
	BankAngleDeg           float64
	LateralOffsetM         float64
	TrackStartHeightM      float64
	TrackEndHeightM        float64
	MovementDayPerHour     float64
	MovementEveningPerHour float64
	MovementNightPerHour   float64
	AirAbsorptionDBPerKM   float64
	GroundAttenuationDB    float64
	LateralDirectivityDB   float64
	ApproachCorrectionDB   float64
	ClimbCorrectionDB      float64
	MinSlantDistanceM      float64
}

type cnossosIndustryRunOptions struct {
	GridResolutionM         float64
	GridPaddingM            float64
	ReceiverHeightM         float64
	SourceCategory          string
	EnclosureState          string
	SoundPowerLevelDB       float64
	SourceHeightM           float64
	TonalityCorrectionDB    float64
	ImpulsivityCorrectionDB float64
	OperationDayFactor      float64
	OperationEveningFactor  float64
	OperationNightFactor    float64
	AirAbsorptionDBPerKM    float64
	GroundAttenuationDB     float64
	ScreeningAttenuationDB  float64
	FacadeReflectionDB      float64
	MinDistanceM            float64
}

// cnossosRoadParamBindings binds the cnossos-road parameter schema.
func cnossosRoadParamBindings(options *cnossosRoadRunOptions) []boundParam {
	return []boundParam{
		ParamNames.GridResolutionM.float(&options.GridResolutionM),
		ParamNames.GridPaddingM.float(&options.GridPaddingM),
		ParamNames.ReceiverHeightM.float(&options.ReceiverHeightM),
		ParamNames.RoadSurfaceType.str(&options.SurfaceType),
		ParamNames.RoadCategory.str(&options.RoadCategory),
		ParamNames.RoadSpeedKPH.float(&options.SpeedKPH),
		ParamNames.RoadGradientPercent.float(&options.GradientPercent),
		ParamNames.RoadJunctionType.str(&options.JunctionType),
		ParamNames.RoadJunctionDistanceM.float(&options.JunctionDistanceM),
		ParamNames.RoadTemperatureC.float(&options.TemperatureC),
		ParamNames.RoadStuddedTyreShare.float(&options.StuddedTyreShare),
		ParamNames.TrafficDayLightVPH.float(&options.TrafficDayLightVPH),
		ParamNames.TrafficDayMediumVPH.float(&options.TrafficDayMediumVPH),
		ParamNames.TrafficDayHeavyVPH.float(&options.TrafficDayHeavyVPH),
		ParamNames.TrafficEveningLightVPH.float(&options.TrafficEveningLightVPH),
		ParamNames.TrafficEveningMediumVPH.float(&options.TrafficEveningMediumVPH),
		ParamNames.TrafficEveningHeavyVPH.float(&options.TrafficEveningHeavyVPH),
		ParamNames.TrafficNightLightVPH.float(&options.TrafficNightLightVPH),
		ParamNames.TrafficNightMediumVPH.float(&options.TrafficNightMediumVPH),
		ParamNames.TrafficNightHeavyVPH.float(&options.TrafficNightHeavyVPH),
		ParamNames.TrafficDayPTWVPH.float(&options.TrafficDayPTWVPH),
		ParamNames.TrafficEveningPTWVPH.float(&options.TrafficEveningPTWVPH),
		ParamNames.TrafficNightPTWVPH.float(&options.TrafficNightPTWVPH),
		ParamNames.AirAbsorptionDBPerKM.float(&options.AirAbsorptionDBPerKM),
		ParamNames.GroundAttenuationDB.float(&options.GroundAttenuationDB),
		ParamNames.BarrierAttenuationDB.float(&options.BarrierAttenuationDB),
		ParamNames.MinDistanceM.float(&options.MinDistanceM),
	}
}

func parseCnossosRoadRunOptions(params map[string]string) (cnossosRoadRunOptions, error) {
	options := cnossosRoadRunOptions{}

	err := applyBoundParams("cli.parseCnossosRoadRunOptions", params, cnossosRoadParamBindings(&options))
	if err != nil {
		return cnossosRoadRunOptions{}, err
	}

	return options, nil
}

// sharedRailParamBindings binds every rail parameter that cnossos-rail and
// bub-rail declare alike. The two parameter schemas differ only in
// rail_track_type, which each caller adds for itself.
func sharedRailParamBindings(options *cnossosRailRunOptions) []boundParam {
	return []boundParam{
		ParamNames.GridResolutionM.float(&options.GridResolutionM),
		ParamNames.GridPaddingM.float(&options.GridPaddingM),
		ParamNames.ReceiverHeightM.float(&options.ReceiverHeightM),
		ParamNames.RailAverageTrainSpeedKPH.float(&options.AverageTrainSpeedKPH),
		ParamNames.RailBrakingShare.float(&options.BrakingShare),
		ParamNames.RailCurveRadiusM.float(&options.CurveRadiusM),
		ParamNames.TrafficDayTrainsPerHour.float(&options.TrafficDayTrainsPerHour),
		ParamNames.TrafficEveningTrainsPerHour.float(&options.TrafficEveningTrainsPerHour),
		ParamNames.TrafficNightTrainsPerHour.float(&options.TrafficNightTrainsPerHour),
		ParamNames.AirAbsorptionDBPerKM.float(&options.AirAbsorptionDBPerKM),
		ParamNames.GroundAttenuationDB.float(&options.GroundAttenuationDB),
		ParamNames.BridgeCorrectionDB.float(&options.BridgeCorrectionDB),
		ParamNames.CurveSquealDB.float(&options.CurveSquealDB),
		ParamNames.MinDistanceM.float(&options.MinDistanceM),
		ParamNames.RailTractionType.str(&options.TractionType),
		ParamNames.RailTrackRoughnessClass.str(&options.TrackRoughnessClass),
		ParamNames.RailOnBridge.boolean(&options.OnBridge),
	}
}

// cnossosRailParamBindings binds the cnossos-rail parameter schema.
func cnossosRailParamBindings(options *cnossosRailRunOptions) []boundParam {
	return append(sharedRailParamBindings(options), ParamNames.RailTrackType.str(&options.TrackType))
}

func parseCnossosRailRunOptions(params map[string]string) (cnossosRailRunOptions, error) {
	options := cnossosRailRunOptions{}

	err := applyBoundParams("cli.parseCnossosRailRunOptions", params, cnossosRailParamBindings(&options))
	if err != nil {
		return cnossosRailRunOptions{}, err
	}

	return options, nil
}

func (o cnossosRailRunOptions) PropagationConfig() cnossosrail.PropagationConfig {
	return cnossosrail.PropagationConfig{
		AirAbsorptionDBPerKM: o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:  o.GroundAttenuationDB,
		BridgeCorrectionDB:   o.BridgeCorrectionDB,
		CurveSquealDB:        o.CurveSquealDB,
		MinDistanceM:         o.MinDistanceM,
	}
}

// aircraftParamBindings binds the aircraft parameter schema that cnossos-aircraft
// and buf-aircraft share.
func aircraftParamBindings(options *aircraftRunOptions) []boundParam {
	return []boundParam{
		ParamNames.GridResolutionM.float(&options.GridResolutionM),
		ParamNames.GridPaddingM.float(&options.GridPaddingM),
		ParamNames.ReceiverHeightM.float(&options.ReceiverHeightM),
		ParamNames.ReferencePowerLevelDB.float(&options.ReferencePowerLevelDB),
		ParamNames.EngineStateFactor.float(&options.EngineStateFactor),
		ParamNames.BankAngleDeg.float(&options.BankAngleDeg),
		ParamNames.LateralOffsetM.float(&options.LateralOffsetM),
		ParamNames.TrackStartHeightM.float(&options.TrackStartHeightM),
		ParamNames.TrackEndHeightM.float(&options.TrackEndHeightM),
		ParamNames.MovementDayPerHour.float(&options.MovementDayPerHour),
		ParamNames.MovementEveningPerHour.float(&options.MovementEveningPerHour),
		ParamNames.MovementNightPerHour.float(&options.MovementNightPerHour),
		ParamNames.AirAbsorptionDBPerKM.float(&options.AirAbsorptionDBPerKM),
		ParamNames.GroundAttenuationDB.float(&options.GroundAttenuationDB),
		ParamNames.LateralDirectivityDB.float(&options.LateralDirectivityDB),
		ParamNames.ApproachCorrectionDB.float(&options.ApproachCorrectionDB),
		ParamNames.ClimbCorrectionDB.float(&options.ClimbCorrectionDB),
		ParamNames.MinSlantDistanceM.float(&options.MinSlantDistanceM),
		ParamNames.AirportID.str(&options.AirportID),
		ParamNames.RunwayID.str(&options.RunwayID),
		ParamNames.AircraftOperationType.str(&options.OperationType),
		ParamNames.AircraftClass.str(&options.AircraftClass),
		ParamNames.AircraftProcedureType.str(&options.ProcedureType),
		ParamNames.AircraftThrustMode.str(&options.ThrustMode),
	}
}

func parseAircraftRunOptions(params map[string]string, contextName string) (aircraftRunOptions, error) {
	options := aircraftRunOptions{}

	err := applyBoundParams(contextName, params, aircraftParamBindings(&options))
	if err != nil {
		return aircraftRunOptions{}, err
	}

	return options, nil
}

func parseCnossosAircraftRunOptions(params map[string]string) (cnossosAircraftRunOptions, error) {
	options, err := parseAircraftRunOptions(params, "cli.parseCnossosAircraftRunOptions")
	if err != nil {
		return cnossosAircraftRunOptions{}, err
	}

	return toCnossosAircraftRunOptions(options), nil
}

func toCnossosAircraftRunOptions(options aircraftRunOptions) cnossosAircraftRunOptions {
	return cnossosAircraftRunOptions(options)
}

func (o cnossosRoadRunOptions) PropagationConfig() cnossosroad.PropagationConfig {
	return cnossosroad.PropagationConfig{
		AirAbsorptionDBPerKM: o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:  o.GroundAttenuationDB,
		BarrierAttenuationDB: o.BarrierAttenuationDB,
		MinDistanceM:         o.MinDistanceM,
	}
}

func (o cnossosAircraftRunOptions) PropagationConfig() cnossosaircraft.PropagationConfig {
	return cnossosaircraft.PropagationConfig{
		AirAbsorptionDBPerKM: o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:  o.GroundAttenuationDB,
		LateralDirectivityDB: o.LateralDirectivityDB,
		ApproachCorrectionDB: o.ApproachCorrectionDB,
		ClimbCorrectionDB:    o.ClimbCorrectionDB,
		MinSlantDistanceM:    o.MinSlantDistanceM,
	}
}

// sharedIndustryParamBindings binds every industry parameter that
// cnossos-industry and bub-industry declare alike. The two parameter schemas
// differ only in industry_source_category and industry_enclosure_state, which
// cnossos-industry adds for itself.
func sharedIndustryParamBindings(options *cnossosIndustryRunOptions) []boundParam {
	return []boundParam{
		ParamNames.GridResolutionM.float(&options.GridResolutionM),
		ParamNames.GridPaddingM.float(&options.GridPaddingM),
		ParamNames.ReceiverHeightM.float(&options.ReceiverHeightM),
		ParamNames.IndustrySoundPowerLevelDB.float(&options.SoundPowerLevelDB),
		ParamNames.IndustrySourceHeightM.float(&options.SourceHeightM),
		ParamNames.IndustryTonalityCorrectionDB.float(&options.TonalityCorrectionDB),
		ParamNames.IndustryImpulsivityCorrectionDB.float(&options.ImpulsivityCorrectionDB),
		ParamNames.OperationDayFactor.float(&options.OperationDayFactor),
		ParamNames.OperationEveningFactor.float(&options.OperationEveningFactor),
		ParamNames.OperationNightFactor.float(&options.OperationNightFactor),
		ParamNames.AirAbsorptionDBPerKM.float(&options.AirAbsorptionDBPerKM),
		ParamNames.GroundAttenuationDB.float(&options.GroundAttenuationDB),
		ParamNames.ScreeningAttenuationDB.float(&options.ScreeningAttenuationDB),
		ParamNames.FacadeReflectionDB.float(&options.FacadeReflectionDB),
		ParamNames.MinDistanceM.float(&options.MinDistanceM),
	}
}

// cnossosIndustryParamBindings binds the cnossos-industry parameter schema.
func cnossosIndustryParamBindings(options *cnossosIndustryRunOptions) []boundParam {
	return append([]boundParam{
		ParamNames.IndustrySourceCategory.str(&options.SourceCategory),
		ParamNames.IndustryEnclosureState.str(&options.EnclosureState),
	}, sharedIndustryParamBindings(options)...)
}

func parseCnossosIndustryRunOptions(params map[string]string) (cnossosIndustryRunOptions, error) {
	options := cnossosIndustryRunOptions{}

	err := applyBoundParams("cli.parseCnossosIndustryRunOptions", params, cnossosIndustryParamBindings(&options))
	if err != nil {
		return cnossosIndustryRunOptions{}, err
	}

	return options, nil
}

func (o cnossosIndustryRunOptions) PropagationConfig() cnossosindustry.PropagationConfig {
	return cnossosindustry.PropagationConfig{
		AirAbsorptionDBPerKM:   o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:    o.GroundAttenuationDB,
		ScreeningAttenuationDB: o.ScreeningAttenuationDB,
		FacadeReflectionDB:     o.FacadeReflectionDB,
		MinDistanceM:           o.MinDistanceM,
	}
}
