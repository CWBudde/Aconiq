package modules

import (
	"context"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	bebexposure "github.com/aconiq/backend/internal/standards/beb/exposure"
	bubindustry "github.com/aconiq/backend/internal/standards/bub/industry"
	bubrail "github.com/aconiq/backend/internal/standards/bub/rail"
	bubroad "github.com/aconiq/backend/internal/standards/bub/road"
	bufaircraft "github.com/aconiq/backend/internal/standards/buf/aircraft"
	cnossosaircraft "github.com/aconiq/backend/internal/standards/cnossos/aircraft"
	cnossosindustry "github.com/aconiq/backend/internal/standards/cnossos/industry"
	cnossosrail "github.com/aconiq/backend/internal/standards/cnossos/rail"
	cnossosroad "github.com/aconiq/backend/internal/standards/cnossos/road"
	"github.com/aconiq/backend/internal/standards/dummy/freefield"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// All returns every standard `aconiq run` can compute, one registration each.
//
// This is the only list of them: standards.NewRegistry publishes the
// descriptors of exactly these modules, and the run pipeline takes everything
// else it needs of a standard from its Module. Adding a standard means writing
// one registration and naming it here.
//
// Eight of the thirteen are the same shape and say so by being built from
// receiverRunModule — the per-standard part is five functions and three log
// strings. The others differ in kind, not in detail: dummy-freefield runs
// through the compute engine, ISO 9613-2 and RLS-19 extract barriers and
// buildings alongside their sources, Schall 03 resolves which normative chain
// to run and records it in provenance, and BEB aggregates exposure per building
// from another standard's sources rather than computing receiver levels of its
// own.
func All() []Module {
	return []Module{
		dummyModule(),
		cnossosRoadModule(),
		cnossosRailModule(),
		cnossosIndustryModule(),
		cnossosAircraftModule(),
		bubRoadModule(),
		bubRailModule(),
		bubIndustryModule(),
		bufAircraftModule(),
		bebExposureModule(),
		iso9613Module(),
		rls19RoadModule(),
		schall03Module(),
	}
}

// For returns the module of one standard. The second result is false for an id
// nobody registered.
func For(standardID string) (Module, bool) {
	for _, module := range All() {
		if module.Descriptor.ID == standardID {
			return module, true
		}
	}

	return Module{}, false
}

func dummyModule() Module {
	return Module{
		Descriptor: freefield.Descriptor(),
		ParamKeys:  boundParamKeys(dummyParamBindings(&dummyRunOptions{})),
		// The test fixture stamps nothing of its own and computes from its
		// parameters alone, so it has no coefficient tables to digest either.
		Provenance:   func(map[string]string) map[string]string { return nil },
		StandardData: func() framework.StandardData { return framework.StandardData{} },
		Run:          runDummyModule,
		Estimate:     noEstimate(freefield.StandardID),
	}
}

func cnossosRoadModule() Module {
	return Module{
		Descriptor:   cnossosroad.Descriptor(),
		ParamKeys:    boundParamKeys(cnossosRoadParamBindings(&cnossosRoadRunOptions{})),
		Provenance:   cnossosroad.ProvenanceMetadata,
		StandardData: cnossosroad.StandardData,
		Run: receiverRunModule[cnossosRoadRunOptions, cnossosroad.RoadSource, acoustics.ReceiverOutput]{
			sourceCountKey: "road_sources",
			extractFailure: "failed to extract road sources",
			computeFailure: "cnossos compute failed",
			parseOptions:   parseCnossosRoadRunOptions,
			extract:        extractCnossosRoadSources,
			buildReceivers: buildCnossosRoadReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosroad.RoadSource, options cnossosRoadRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return cnossosroad.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: cnossosRoadResults.persist,
		}.run,
		Estimate: noEstimate(cnossosroad.StandardID),
	}
}

// cnossosRoadResults is how a cnossos-road run is written.
var cnossosRoadResults = endPersistSpec{
	standardID:           cnossosroad.StandardID,
	modelVersion:         cnossosroad.BuiltinModelVersion,
	reportingPrecisionDB: cnossosroad.ReportingPrecisionDB,
	export:               cnossosroad.ExportResultBundle,
}

func cnossosRailModule() Module {
	return Module{
		Descriptor:   cnossosrail.Descriptor(),
		ParamKeys:    boundParamKeys(cnossosRailParamBindings(&cnossosRailRunOptions{})),
		Provenance:   cnossosrail.ProvenanceMetadata,
		StandardData: cnossosrail.StandardData,
		Run: receiverRunModule[cnossosRailRunOptions, cnossosrail.RailSource, acoustics.ReceiverOutput]{
			sourceCountKey: "rail_sources",
			extractFailure: "failed to extract rail sources",
			computeFailure: "cnossos rail compute failed",
			parseOptions:   parseCnossosRailRunOptions,
			extract:        extractCnossosRailSources,
			buildReceivers: buildCnossosRailReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosrail.RailSource, options cnossosRailRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return cnossosrail.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: cnossosRailResults.persist,
		}.run,
		Estimate: noEstimate(cnossosrail.StandardID),
	}
}

// cnossosRailResults is how a cnossos-rail run is written.
var cnossosRailResults = endPersistSpec{
	standardID:           cnossosrail.StandardID,
	modelVersion:         cnossosrail.BuiltinModelVersion,
	reportingPrecisionDB: cnossosrail.ReportingPrecisionDB,
	export:               cnossosrail.ExportResultBundle,
}

func cnossosIndustryModule() Module {
	return Module{
		Descriptor:   cnossosindustry.Descriptor(),
		ParamKeys:    boundParamKeys(cnossosIndustryParamBindings(&cnossosIndustryRunOptions{})),
		Provenance:   cnossosindustry.ProvenanceMetadata,
		StandardData: cnossosindustry.StandardData,
		Run: receiverRunModule[cnossosIndustryRunOptions, cnossosindustry.IndustrySource, acoustics.ReceiverOutput]{
			sourceCountKey: "industry_sources",
			extractFailure: "failed to extract industry sources",
			computeFailure: "cnossos industry compute failed",
			parseOptions:   parseCnossosIndustryRunOptions,
			extract:        extractCnossosIndustrySources,
			buildReceivers: buildCnossosIndustryReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosindustry.IndustrySource, options cnossosIndustryRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return cnossosindustry.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: cnossosIndustryResults.persist,
		}.run,
		Estimate: noEstimate(cnossosindustry.StandardID),
	}
}

// cnossosIndustryResults is how a cnossos-industry run is written.
var cnossosIndustryResults = endPersistSpec{
	standardID:           cnossosindustry.StandardID,
	modelVersion:         cnossosindustry.BuiltinModelVersion,
	reportingPrecisionDB: cnossosindustry.ReportingPrecisionDB,
	export:               cnossosindustry.ExportResultBundle,
}

func cnossosAircraftModule() Module {
	return Module{
		Descriptor:   cnossosaircraft.Descriptor(),
		ParamKeys:    boundParamKeys(aircraftParamBindings(&aircraftRunOptions{})),
		Provenance:   cnossosaircraft.ProvenanceMetadata,
		StandardData: cnossosaircraft.StandardData,
		Run: receiverRunModule[cnossosAircraftRunOptions, cnossosaircraft.AircraftSource, acoustics.ReceiverOutput]{
			sourceCountKey: "aircraft_sources",
			extractFailure: "failed to extract aircraft sources",
			computeFailure: "cnossos aircraft compute failed",
			parseOptions:   parseCnossosAircraftRunOptions,
			extract:        extractCnossosAircraftSources,
			buildReceivers: buildCnossosAircraftReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosaircraft.AircraftSource, options cnossosAircraftRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return cnossosaircraft.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: cnossosAircraftResults.persist,
		}.run,
		Estimate: noEstimate(cnossosaircraft.StandardID),
	}
}

// cnossosAircraftResults is how a cnossos-aircraft run is written.
var cnossosAircraftResults = endPersistSpec{
	standardID:           cnossosaircraft.StandardID,
	modelVersion:         cnossosaircraft.BuiltinModelVersion,
	reportingPrecisionDB: cnossosaircraft.ReportingPrecisionDB,
	export:               cnossosaircraft.ExportResultBundle,
}

// bub-rail and bub-industry are alias modules over the cnossos ones: their
// source, receiver and output types are Go aliases, so extraction and receiver
// building are reused verbatim, and they share the cnossos coefficients and so
// their tables. Only the parameter schema, the compute entry point and the
// bundle they write are their own.
func bubRailModule() Module {
	return Module{
		Descriptor:   bubrail.Descriptor(),
		ParamKeys:    boundParamKeys(bubRailParamBindings(&bubRailRunOptions{})),
		Provenance:   stampDeclaredParameters(bubrail.Descriptor()),
		StandardData: cnossosrail.StandardData,
		Run: receiverRunModule[bubRailRunOptions, cnossosrail.RailSource, acoustics.ReceiverOutput]{
			sourceCountKey: "bub_rail_sources",
			extractFailure: "failed to extract BUB rail sources",
			computeFailure: "bub rail compute failed",
			parseOptions:   parseBUBRailRunOptions,
			extract:        extractCnossosRailSources,
			buildReceivers: buildCnossosRailReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosrail.RailSource, options bubRailRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return bubrail.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: bubRailResults.persist,
		}.run,
		Estimate: noEstimate(bubrail.StandardID),
	}
}

// bubRailResults is how a bub-rail run is written. The version and the
// precision are those of the module whose numbers it publishes.
var bubRailResults = endPersistSpec{
	standardID:           bubrail.StandardID,
	modelVersion:         cnossosrail.BuiltinModelVersion,
	reportingPrecisionDB: cnossosrail.ReportingPrecisionDB,
	export:               bubrail.ExportResultBundle,
}

func bubIndustryModule() Module {
	return Module{
		Descriptor:   bubindustry.Descriptor(),
		ParamKeys:    boundParamKeys(bubIndustryParamBindings(&bubIndustryRunOptions{})),
		Provenance:   stampDeclaredParameters(bubindustry.Descriptor()),
		StandardData: cnossosindustry.StandardData,
		Run: receiverRunModule[bubIndustryRunOptions, cnossosindustry.IndustrySource, acoustics.ReceiverOutput]{
			sourceCountKey: "bub_industry_sources",
			extractFailure: "failed to extract BUB industry sources",
			computeFailure: "bub industry compute failed",
			parseOptions:   parseBUBIndustryRunOptions,
			extract:        extractCnossosIndustrySources,
			buildReceivers: buildCnossosIndustryReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosindustry.IndustrySource, options bubIndustryRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return bubindustry.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: bubIndustryResults.persist,
		}.run,
		Estimate: noEstimate(bubindustry.StandardID),
	}
}

// bubIndustryResults is how a bub-industry run is written, on the same terms as
// bubRailResults.
var bubIndustryResults = endPersistSpec{
	standardID:           bubindustry.StandardID,
	modelVersion:         cnossosindustry.BuiltinModelVersion,
	reportingPrecisionDB: cnossosindustry.ReportingPrecisionDB,
	export:               bubindustry.ExportResultBundle,
}

// bub-road shares cnossos-road's source model but not its propagation, so it
// extracts through its own entry point.
func bubRoadModule() Module {
	return Module{
		Descriptor:   bubroad.Descriptor(),
		ParamKeys:    boundParamKeys(bubRoadParamBindings(&bubRoadRunOptions{})),
		Provenance:   bubroad.ProvenanceMetadata,
		StandardData: bubroad.StandardData,
		Run: receiverRunModule[bubRoadRunOptions, bubroad.RoadSource, acoustics.ReceiverOutput]{
			sourceCountKey: "bub_road_sources",
			extractFailure: "failed to extract BUB road sources",
			computeFailure: "bub road compute failed",
			parseOptions:   parseBUBRoadRunOptions,
			extract:        extractBUBRoadSources,
			buildReceivers: buildBUBRoadReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []bubroad.RoadSource, options bubRoadRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return bubroad.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: bubRoadResults.persist,
		}.run,
		Estimate: noEstimate(bubroad.StandardID),
	}
}

// bubRoadResults is how a bub-road run is written.
var bubRoadResults = endPersistSpec{
	standardID:           bubroad.StandardID,
	modelVersion:         bubroad.BuiltinModelVersion,
	reportingPrecisionDB: bubroad.ReportingPrecisionDB,
	export:               bubroad.ExportResultBundle,
}

// buf-aircraft is an alias module over cnossos/aircraft in the same sense as the
// bub pair, so the source type is that package's. Unlike them it keeps its own
// extraction: the source ids and the descriptor defaults it extracts with are
// its own.
func bufAircraftModule() Module {
	return Module{
		Descriptor:   bufaircraft.Descriptor(),
		ParamKeys:    boundParamKeys(aircraftParamBindings(&aircraftRunOptions{})),
		Provenance:   bufaircraft.ProvenanceMetadata,
		StandardData: bufaircraft.StandardData,
		Run: receiverRunModule[bufAircraftRunOptions, cnossosaircraft.AircraftSource, acoustics.ReceiverOutput]{
			sourceCountKey: "buf_aircraft_sources",
			extractFailure: "failed to extract BUF aircraft sources",
			computeFailure: "buf aircraft compute failed",
			parseOptions:   parseBUFAircraftRunOptions,
			extract:        extractBUFAircraftSources,
			buildReceivers: buildBUFAircraftReceivers,
			compute: func(ctx context.Context, receivers []geo.PointReceiver, sources []cnossosaircraft.AircraftSource, options bufAircraftRunOptions, workers int, progress func(done, total int)) ([]acoustics.ReceiverOutput, error) {
				return bufaircraft.ComputeReceiverOutputsProgress(ctx, receivers, sources, options.PropagationConfig(), workers, progress)
			},
			persist: bufAircraftResults.persist,
		}.run,
		Estimate: noEstimate(bufaircraft.StandardID),
	}
}

// bufAircraftResults is how a buf-aircraft run is written.
var bufAircraftResults = endPersistSpec{
	standardID:           bufaircraft.StandardID,
	modelVersion:         bufaircraft.BuiltinModelVersion,
	reportingPrecisionDB: bufaircraft.ReportingPrecisionDB,
	export:               bufaircraft.ExportResultBundle,
}

func bebExposureModule() Module {
	return Module{
		Descriptor:   bebexposure.Descriptor(),
		ParamKeys:    boundParamKeys(bebExposureParamBindings(&bebExposureRunOptions{})),
		Provenance:   bebexposure.ProvenanceMetadata,
		StandardData: bebexposure.StandardData,
		Run:          runBEBExposureModule,
		Estimate:     noEstimate(bebexposure.StandardID),
	}
}

func iso9613Module() Module {
	return Module{
		Descriptor:   iso9613.Descriptor(),
		ParamKeys:    boundParamKeys(iso9613ParamBindings(&iso9613RunOptions{})),
		Provenance:   iso9613.ProvenanceMetadata,
		StandardData: iso9613.StandardData,
		Run:          runISO9613Module,
		Estimate:     estimateISO9613Run,
	}
}

func rls19RoadModule() Module {
	return Module{
		Descriptor:   rls19road.Descriptor(),
		ParamKeys:    boundParamKeys(rls19RoadParamBindings(&rls19RoadRunOptions{})),
		Provenance:   rls19road.ProvenanceMetadata,
		StandardData: rls19road.StandardData,
		Run:          runRLS19RoadModule,
		Estimate:     estimateRLS19RoadRun,
	}
}

func schall03Module() Module {
	return Module{
		Descriptor:   schall03.Descriptor(),
		ParamKeys:    boundParamKeys(schall03ParamBindings(&schall03RunOptions{})),
		Provenance:   schall03.ProvenanceMetadata,
		StandardData: schall03.StandardData,
		Run:          runSchall03Module,
		Estimate:     estimateSchall03Run,
	}
}

// stampDeclaredParameters is the provenance of a module that contributes nothing
// but its parameters.
func stampDeclaredParameters(descriptor framework.StandardDescriptor) func(map[string]string) map[string]string {
	return func(params map[string]string) map[string]string {
		return framework.StampKeyParameters(map[string]string{}, params, framework.ParameterNames(descriptor))
	}
}
