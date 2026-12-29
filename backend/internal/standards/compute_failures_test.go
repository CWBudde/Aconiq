package standards

import (
	"context"
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/beb/exposure"
	bubindustry "github.com/aconiq/backend/internal/standards/bub/industry"
	bubrail "github.com/aconiq/backend/internal/standards/bub/rail"
	bubroad "github.com/aconiq/backend/internal/standards/bub/road"
	bufaircraft "github.com/aconiq/backend/internal/standards/buf/aircraft"
	cnossosaircraft "github.com/aconiq/backend/internal/standards/cnossos/aircraft"
	cnossosindustry "github.com/aconiq/backend/internal/standards/cnossos/industry"
	cnossosrail "github.com/aconiq/backend/internal/standards/cnossos/rail"
	cnossosroad "github.com/aconiq/backend/internal/standards/cnossos/road"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// computeRefusal is one way into a kernel that takes receivers, and what it
// says to each input there is no level for. compute passes no source.
type computeRefusal struct {
	name    string
	compute func(receivers []geo.PointReceiver) error

	noReceivers  string
	noReceiverID string
	notFinite    string
	noSources    string
}

// The kernels' words reach the user behind the run's own, so they are pinned
// like every other message.
var computeRefusals = []computeRefusal{
	{
		name: "cnossos-road",
		compute: func(r []geo.PointReceiver) error {
			_, err := cnossosroad.ComputeReceiverOutputs(r, nil, cnossosroad.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "cnossos-rail",
		compute: func(r []geo.PointReceiver) error {
			_, err := cnossosrail.ComputeReceiverOutputs(r, nil, cnossosrail.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "cnossos-industry",
		compute: func(r []geo.PointReceiver) error {
			_, err := cnossosindustry.ComputeReceiverOutputs(r, nil, cnossosindustry.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "cnossos-aircraft",
		compute: func(r []geo.PointReceiver) error {
			_, err := cnossosaircraft.ComputeReceiverOutputs(r, nil, cnossosaircraft.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "bub-road",
		compute: func(r []geo.PointReceiver) error {
			_, err := bubroad.ComputeReceiverOutputs(r, nil, bubroad.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "bub-rail",
		compute: func(r []geo.PointReceiver) error {
			_, err := bubrail.ComputeReceiverOutputs(r, nil, bubrail.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: compute receiver outputs: at least one source is required`,
	},
	{
		name: "bub-industry",
		compute: func(r []geo.PointReceiver) error {
			_, err := bubindustry.ComputeReceiverOutputs(r, nil, bubindustry.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: compute receiver outputs: at least one source is required`,
	},
	{
		name: "buf-aircraft",
		compute: func(r []geo.PointReceiver) error {
			_, err := bufaircraft.ComputeReceiverOutputs(r, nil, bufaircraft.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `compute receiver outputs: at least one receiver is required`,
		noReceiverID: `compute receiver outputs: receiver id is required`,
		notFinite:    `compute receiver outputs: receiver "r1" coordinates are not finite`,
		noSources:    `compute receiver outputs: at least one source is required`,
	},
	{
		name: "iso9613",
		compute: func(r []geo.PointReceiver) error {
			_, err := iso9613.ComputeReceiverOutputs(r, nil, iso9613.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver "": receiver id is required`,
		notFinite:    `receiver "r1": receiver point is not finite`,
		noSources:    `receiver "r1": at least one source is required`,
	},
	{
		name: "iso9613 estimate",
		compute: func(r []geo.PointReceiver) error {
			_, err := iso9613.Estimate(context.Background(), r, nil, iso9613.DefaultPropagationConfig(), runestimate.Options{})

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver "": receiver id is required`,
		notFinite:    `receiver "r1": receiver point is not finite`,
		noSources:    `receiver "r1": at least one source is required`,
	},
	{
		name: "rls19-road",
		compute: func(r []geo.PointReceiver) error {
			_, err := rls19road.ComputeReceiverOutputs(r, nil, nil, rls19road.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver id is required`,
		notFinite:    `receiver "r1" coordinates are not finite`,
		noSources:    `at least one road source or parking source is required`,
	},
	{
		name: "rls19-road on two workers",
		compute: func(r []geo.PointReceiver) error {
			_, err := rls19road.ComputeReceiverOutputsParallel(context.Background(), r, nil, nil, rls19road.DefaultPropagationConfig(), 2)

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver id is required`,
		notFinite:    `receiver "r1" coordinates are not finite`,
		noSources:    `at least one road source or parking source is required`,
	},
	{
		name: "rls19-road estimate",
		compute: func(r []geo.PointReceiver) error {
			_, err := rls19road.Estimate(context.Background(), r, nil, nil, rls19road.DefaultPropagationConfig(), runestimate.Options{})

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver id is required`,
		notFinite:    `receiver "r1" coordinates are not finite`,
		noSources:    `at least one road source or parking source is required`,
	},
	{
		name: "schall03 preview",
		compute: func(r []geo.PointReceiver) error {
			_, err := schall03.ComputeReceiverOutputs(r, nil, schall03.DefaultPropagationConfig())

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver id is required`,
		notFinite:    `receiver "r1" coordinates are not finite`,
		noSources:    `at least one source is required`,
	},
	{
		name: "schall03 preview estimate",
		compute: func(r []geo.PointReceiver) error {
			_, err := schall03.EstimatePreview(context.Background(), r, nil, schall03.DefaultPropagationConfig(), schall03.BuiltinDataPack(), runestimate.Options{})

			return err
		},
		noReceivers:  `at least one receiver is required`,
		noReceiverID: `receiver id is required`,
		notFinite:    `receiver "r1" coordinates are not finite`,
		noSources:    `at least one source is required`,
	},
}

// normativeSchall03 is the normative Schall 03 walk, whose receivers are of
// its own type: it asks for a source before it looks at one.
func normativeSchall03(receivers []schall03.ReceiverInput, scene schall03.NormativeScene) error {
	_, err := schall03.ComputeNormativeReceiverOutputsForScene(receivers, scene)

	return err
}

// yardScene is a scene with one source, so the walk reaches its receivers.
var yardScene = schall03.NormativeScene{RangierSources: []schall03.RangierSource{{}}}

// bebHouse and bebConfig are the least a building exposure is computed from.
var (
	bebHouse = exposure.BuildingUnit{
		ID: "b1", UsageType: "residential", HeightM: 6,
		Footprint: [][]geo.Point2D{{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}, {X: 0, Y: 0}}},
	}
	bebConfig = exposure.ExposureConfig{
		FloorHeightM: 3, DwellingsPerFloor: 1, PersonsPerDwelling: 2, ThresholdLdenDB: 55, ThresholdLnightDB: 50,
		OccupancyMode:           exposure.OccupancyModePreferFeatureOverrides,
		FacadeEvaluationMode:    exposure.FacadeEvaluationCentroid,
		UpstreamMappingStandard: exposure.UpstreamStandardBUBRoad,
	}
)

// singleRefusal is a refusal of one receiver, or of one compute alone.
type singleRefusal struct {
	name    string
	compute func() error
	message string
}

var (
	nowhere  = geo.Point2D{X: math.NaN()}
	anywhere = geo.Point2D{}
)

var singleRefusals = []singleRefusal{
	{"schall03 normative: no receivers", func() error { return normativeSchall03(nil, yardScene) }, "at least one receiver is required"},
	{"schall03 normative: no sources", func() error {
		return normativeSchall03([]schall03.ReceiverInput{{ID: "r1"}}, schall03.NormativeScene{})
	}, "at least one TrackSegment or RangierSource is required"},
	{"schall03 normative: no receiver id", func() error {
		return normativeSchall03([]schall03.ReceiverInput{{ID: " "}}, yardScene)
	}, `receiver " ": receiver id is required`},
	{"schall03 normative: receiver not finite", func() error {
		return normativeSchall03([]schall03.ReceiverInput{{ID: "r1", Point: nowhere}}, yardScene)
	}, `receiver "r1": receiver "r1" point must be finite`},
	{"schall03 preview level: receiver not finite", func() error {
		_, err := schall03.ComputeReceiverPeriodLevels(nowhere, nil, schall03.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"rls19-road level: receiver not finite", func() error {
		_, err := rls19road.ComputeReceiverLevels(nowhere, nil, nil, rls19road.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"rls19-road level: no sources", func() error {
		_, err := rls19road.ComputeReceiverLevels(anywhere, nil, nil, rls19road.DefaultPropagationConfig())

		return err
	}, "at least one road source or parking source is required"},
	{"rls19-road scene: no receivers", func() error {
		_, err := rls19road.PrepareSceneFor(nil, nil, nil, rls19road.DefaultPropagationConfig())

		return err
	}, "at least one receiver is required"},
	{"rls19-road receivers: no id", func() error {
		return rls19road.ValidateReceivers([]geo.PointReceiver{{}}, rls19road.DefaultPropagationConfig())
	}, "receiver id is required"},
	{"rls19-road receivers: not finite", func() error {
		return rls19road.ValidateReceivers([]geo.PointReceiver{{ID: "r1", Point: nowhere}}, rls19road.DefaultPropagationConfig())
	}, `receiver "r1" coordinates are not finite`},
	{"cnossos-road level: receiver not finite", func() error {
		_, err := cnossosroad.ComputeReceiverPeriodLevels(nowhere, nil, cnossosroad.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"cnossos-rail level: receiver not finite", func() error {
		_, err := cnossosrail.ComputeReceiverPeriodLevels(nowhere, nil, cnossosrail.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"cnossos-industry level: receiver not finite", func() error {
		_, err := cnossosindustry.ComputeReceiverPeriodLevels(geo.PointReceiver{ID: "r1", Point: nowhere}, nil, cnossosindustry.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"cnossos-industry level: no receiver id", func() error {
		_, err := cnossosindustry.ComputeReceiverPeriodLevels(geo.PointReceiver{}, nil, cnossosindustry.DefaultPropagationConfig())

		return err
	}, "receiver id is required"},
	{"cnossos-aircraft level: receiver not finite", func() error {
		_, err := cnossosaircraft.ComputeReceiverPeriodLevels(geo.PointReceiver{ID: "r1", Point: nowhere}, nil, cnossosaircraft.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"cnossos-aircraft level: no receiver id", func() error {
		_, err := cnossosaircraft.ComputeReceiverPeriodLevels(geo.PointReceiver{}, nil, cnossosaircraft.DefaultPropagationConfig())

		return err
	}, "receiver id is required"},
	{"bub-road level: receiver not finite", func() error {
		_, err := bubroad.ComputeReceiverPeriodLevels(nowhere, nil, bubroad.DefaultPropagationConfig())

		return err
	}, "receiver is not finite"},
	{"iso9613 receiver: no id", func() error { return iso9613.Receiver{ID: " "}.Validate() }, "iso9613 receiver id is required"},
	{"iso9613 receiver: not finite", func() error { return iso9613.Receiver{ID: "r1", Point: nowhere}.Validate() }, `iso9613 receiver "r1" point is not finite`},
	{"estimate: no receivers", func() error {
		_, err := runestimate.Run(context.Background(), nil, nil, runestimate.Options{})

		return err
	}, "estimate: at least one receiver is required"},
	{"beb-exposure: no road sources", func() error {
		_, _, err := exposure.ComputeOutputs([]exposure.BuildingUnit{bebHouse}, nil, bebConfig, bubroad.DefaultPropagationConfig(), 4)

		return err
	}, "at least one road source is required"},
	{"beb-exposure: no aircraft sources", func() error {
		_, _, err := exposure.ComputeOutputsFromAircraft([]exposure.BuildingUnit{bebHouse}, nil, bebConfig, bufaircraft.DefaultPropagationConfig(), 4)

		return err
	}, "at least one aircraft source is required"},
}

func TestKernelRefusalsKeepTheirWords(t *testing.T) {
	t.Parallel()

	for _, tc := range computeRefusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, refusal := range []struct {
				receivers []geo.PointReceiver
				want      string
			}{
				{nil, tc.noReceivers},
				{[]geo.PointReceiver{{}}, tc.noReceiverID},
				{[]geo.PointReceiver{{ID: "r1", Point: nowhere}}, tc.notFinite},
				{[]geo.PointReceiver{{ID: "r1"}}, tc.noSources},
				{[]geo.PointReceiver{{ID: "r1"}, {ID: "r2"}}, tc.noSources},
			} {
				err := tc.compute(refusal.receivers)
				if err == nil || err.Error() != refusal.want {
					t.Errorf("%d receivers: got %v, want %s", len(refusal.receivers), err, refusal.want)
				}
			}
		})
	}

	for _, tc := range singleRefusals {
		err := tc.compute()
		if err == nil || err.Error() != tc.message {
			t.Errorf("%s: got\t%v\twant\t%s", tc.name, err, tc.message)
		}
	}
}
