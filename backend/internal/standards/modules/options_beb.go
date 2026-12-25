package modules

import (
	bebexposure "github.com/aconiq/backend/internal/standards/beb/exposure"
)

type bebExposureRunOptions struct {
	UpstreamMappingStandard  string
	BuildingUsageType        string
	MinimumBuildingHeightM   float64
	FloorHeightM             float64
	DwellingsPerFloor        float64
	PersonsPerDwelling       float64
	ThresholdLdenDB          float64
	ThresholdLnightDB        float64
	OccupancyMode            string
	FacadeEvaluationMode     string
	FacadeReceiverHeightM    float64
	SurfaceType              string
	RoadFunctionClass        string
	SpeedKPH                 float64
	GradientPercent          float64
	JunctionType             string
	JunctionDistanceM        float64
	TemperatureC             float64
	StuddedTyreShare         float64
	TrafficDayLightVPH       float64
	TrafficDayMediumVPH      float64
	TrafficDayHeavyVPH       float64
	TrafficDayPTWVPH         float64
	TrafficEveningLightVPH   float64
	TrafficEveningMediumVPH  float64
	TrafficEveningHeavyVPH   float64
	TrafficEveningPTWVPH     float64
	TrafficNightLightVPH     float64
	TrafficNightMediumVPH    float64
	TrafficNightHeavyVPH     float64
	TrafficNightPTWVPH       float64
	AirAbsorptionDBPerKM     float64
	GroundAttenuationDB      float64
	UrbanCanyonDB            float64
	IntersectionDensityPerKM float64
	MinDistanceM             float64
	AirportID                string
	RunwayID                 string
	OperationType            string
	AircraftClass            string
	ProcedureType            string
	ThrustMode               string
	ReferencePowerLevelDB    float64
	EngineStateFactor        float64
	BankAngleDeg             float64
	LateralOffsetM           float64
	TrackStartHeightM        float64
	TrackEndHeightM          float64
	MovementDayPerHour       float64
	MovementEveningPerHour   float64
	MovementNightPerHour     float64
	LateralDirectivityDB     float64
	ApproachCorrectionDB     float64
	ClimbCorrectionDB        float64
	MinSlantDistanceM        float64
}

// bebExposureParamBindings binds the beb-exposure parameter schema. The module
// aggregates upstream road and aircraft levels, so its schema republishes both
// vocabularies alongside its own exposure terms.
func bebExposureParamBindings(options *bebExposureRunOptions) []boundParam {
	return []boundParam{
		ParamNames.MinimumBuildingHeightM.float(&options.MinimumBuildingHeightM),
		ParamNames.FloorHeightM.float(&options.FloorHeightM),
		ParamNames.DwellingsPerFloor.float(&options.DwellingsPerFloor),
		ParamNames.PersonsPerDwelling.float(&options.PersonsPerDwelling),
		ParamNames.ThresholdLdenDB.float(&options.ThresholdLdenDB),
		ParamNames.ThresholdLnightDB.float(&options.ThresholdLnightDB),
		ParamNames.FacadeReceiverHeightM.float(&options.FacadeReceiverHeightM),
		ParamNames.RoadSpeedKPH.float(&options.SpeedKPH),
		ParamNames.RoadGradientPercent.float(&options.GradientPercent),
		ParamNames.RoadJunctionDistanceM.float(&options.JunctionDistanceM),
		ParamNames.RoadTemperatureC.float(&options.TemperatureC),
		ParamNames.RoadStuddedTyreShare.float(&options.StuddedTyreShare),
		ParamNames.TrafficDayLightVPH.float(&options.TrafficDayLightVPH),
		ParamNames.TrafficDayMediumVPH.float(&options.TrafficDayMediumVPH),
		ParamNames.TrafficDayHeavyVPH.float(&options.TrafficDayHeavyVPH),
		ParamNames.TrafficDayPTWVPH.float(&options.TrafficDayPTWVPH),
		ParamNames.TrafficEveningLightVPH.float(&options.TrafficEveningLightVPH),
		ParamNames.TrafficEveningMediumVPH.float(&options.TrafficEveningMediumVPH),
		ParamNames.TrafficEveningHeavyVPH.float(&options.TrafficEveningHeavyVPH),
		ParamNames.TrafficEveningPTWVPH.float(&options.TrafficEveningPTWVPH),
		ParamNames.TrafficNightLightVPH.float(&options.TrafficNightLightVPH),
		ParamNames.TrafficNightMediumVPH.float(&options.TrafficNightMediumVPH),
		ParamNames.TrafficNightHeavyVPH.float(&options.TrafficNightHeavyVPH),
		ParamNames.TrafficNightPTWVPH.float(&options.TrafficNightPTWVPH),
		ParamNames.AirAbsorptionDBPerKM.float(&options.AirAbsorptionDBPerKM),
		ParamNames.GroundAttenuationDB.float(&options.GroundAttenuationDB),
		ParamNames.UrbanCanyonDB.float(&options.UrbanCanyonDB),
		ParamNames.IntersectionDensityPerKM.float(&options.IntersectionDensityPerKM),
		ParamNames.MinDistanceM.float(&options.MinDistanceM),
		ParamNames.ReferencePowerLevelDB.float(&options.ReferencePowerLevelDB),
		ParamNames.EngineStateFactor.float(&options.EngineStateFactor),
		ParamNames.BankAngleDeg.float(&options.BankAngleDeg),
		// lateral_offset_m was declared by the schema but bound nowhere until
		// the binding tables made the gap visible; the schema default is 0, so
		// binding it changes nothing for a default run and makes
		// `--param lateral_offset_m=...` take effect instead of being dropped.
		ParamNames.LateralOffsetM.float(&options.LateralOffsetM),
		ParamNames.TrackStartHeightM.float(&options.TrackStartHeightM),
		ParamNames.TrackEndHeightM.float(&options.TrackEndHeightM),
		ParamNames.MovementDayPerHour.float(&options.MovementDayPerHour),
		ParamNames.MovementEveningPerHour.float(&options.MovementEveningPerHour),
		ParamNames.MovementNightPerHour.float(&options.MovementNightPerHour),
		ParamNames.LateralDirectivityDB.float(&options.LateralDirectivityDB),
		ParamNames.ApproachCorrectionDB.float(&options.ApproachCorrectionDB),
		ParamNames.ClimbCorrectionDB.float(&options.ClimbCorrectionDB),
		ParamNames.MinSlantDistanceM.float(&options.MinSlantDistanceM),
		ParamNames.UpstreamMappingStandard.str(&options.UpstreamMappingStandard),
		ParamNames.BuildingUsageType.str(&options.BuildingUsageType),
		ParamNames.OccupancyMode.str(&options.OccupancyMode),
		ParamNames.FacadeEvaluationMode.str(&options.FacadeEvaluationMode),
		ParamNames.RoadSurfaceType.str(&options.SurfaceType),
		ParamNames.RoadFunctionClass.str(&options.RoadFunctionClass),
		ParamNames.RoadJunctionType.str(&options.JunctionType),
		ParamNames.AirportID.str(&options.AirportID),
		ParamNames.RunwayID.str(&options.RunwayID),
		ParamNames.AircraftOperationType.str(&options.OperationType),
		ParamNames.AircraftClass.str(&options.AircraftClass),
		ParamNames.AircraftProcedureType.str(&options.ProcedureType),
		ParamNames.AircraftThrustMode.str(&options.ThrustMode),
	}
}

func parseBEBExposureRunOptions(params map[string]string) (bebExposureRunOptions, error) {
	options := bebExposureRunOptions{}

	err := applyBoundParams("cli.parseBEBExposureRunOptions", params, bebExposureParamBindings(&options))
	if err != nil {
		return bebExposureRunOptions{}, err
	}

	return options, nil
}

func (o bebExposureRunOptions) BUBRoadOptions() bubRoadRunOptions {
	return bubRoadRunOptions{
		SurfaceType:              o.SurfaceType,
		RoadFunctionClass:        o.RoadFunctionClass,
		SpeedKPH:                 o.SpeedKPH,
		GradientPercent:          o.GradientPercent,
		JunctionType:             o.JunctionType,
		JunctionDistanceM:        o.JunctionDistanceM,
		TemperatureC:             o.TemperatureC,
		StuddedTyreShare:         o.StuddedTyreShare,
		TrafficDayLightVPH:       o.TrafficDayLightVPH,
		TrafficDayMediumVPH:      o.TrafficDayMediumVPH,
		TrafficDayHeavyVPH:       o.TrafficDayHeavyVPH,
		TrafficDayPTWVPH:         o.TrafficDayPTWVPH,
		TrafficEveningLightVPH:   o.TrafficEveningLightVPH,
		TrafficEveningMediumVPH:  o.TrafficEveningMediumVPH,
		TrafficEveningHeavyVPH:   o.TrafficEveningHeavyVPH,
		TrafficEveningPTWVPH:     o.TrafficEveningPTWVPH,
		TrafficNightLightVPH:     o.TrafficNightLightVPH,
		TrafficNightMediumVPH:    o.TrafficNightMediumVPH,
		TrafficNightHeavyVPH:     o.TrafficNightHeavyVPH,
		TrafficNightPTWVPH:       o.TrafficNightPTWVPH,
		AirAbsorptionDBPerKM:     o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:      o.GroundAttenuationDB,
		UrbanCanyonDB:            o.UrbanCanyonDB,
		IntersectionDensityPerKM: o.IntersectionDensityPerKM,
		MinDistanceM:             o.MinDistanceM,
	}
}

func (o bebExposureRunOptions) ExposureConfig() bebexposure.ExposureConfig {
	return bebexposure.ExposureConfig{
		FloorHeightM:            o.FloorHeightM,
		DwellingsPerFloor:       o.DwellingsPerFloor,
		PersonsPerDwelling:      o.PersonsPerDwelling,
		ThresholdLdenDB:         o.ThresholdLdenDB,
		ThresholdLnightDB:       o.ThresholdLnightDB,
		OccupancyMode:           o.OccupancyMode,
		FacadeEvaluationMode:    o.FacadeEvaluationMode,
		UpstreamMappingStandard: o.UpstreamMappingStandard,
	}
}

func (o bebExposureRunOptions) BUFAircraftOptions() bufAircraftRunOptions {
	return bufAircraftRunOptions{
		AirportID:              o.AirportID,
		RunwayID:               o.RunwayID,
		OperationType:          o.OperationType,
		AircraftClass:          o.AircraftClass,
		ProcedureType:          o.ProcedureType,
		ThrustMode:             o.ThrustMode,
		ReferencePowerLevelDB:  o.ReferencePowerLevelDB,
		EngineStateFactor:      o.EngineStateFactor,
		BankAngleDeg:           o.BankAngleDeg,
		LateralOffsetM:         o.LateralOffsetM,
		TrackStartHeightM:      o.TrackStartHeightM,
		TrackEndHeightM:        o.TrackEndHeightM,
		MovementDayPerHour:     o.MovementDayPerHour,
		MovementEveningPerHour: o.MovementEveningPerHour,
		MovementNightPerHour:   o.MovementNightPerHour,
		AirAbsorptionDBPerKM:   o.AirAbsorptionDBPerKM,
		GroundAttenuationDB:    o.GroundAttenuationDB,
		LateralDirectivityDB:   o.LateralDirectivityDB,
		ApproachCorrectionDB:   o.ApproachCorrectionDB,
		ClimbCorrectionDB:      o.ClimbCorrectionDB,
		MinSlantDistanceM:      o.MinSlantDistanceM,
	}
}
