package modules

import (
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/qa/golden"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

// gridCellsCase is one extent and the grid `aconiq run` lays over it. The
// frontend's `gridShape` has to count the same columns and rows: it reads this
// golden in `src/model/grid-estimate.test.ts`.
type gridCellsCase struct {
	Name        string  `json:"name"`
	MinX        float64 `json:"min_x"`
	MinY        float64 `json:"min_y"`
	MaxX        float64 `json:"max_x"`
	MaxY        float64 `json:"max_y"`
	ResolutionM float64 `json:"resolution_m"`
	PaddingM    float64 `json:"padding_m"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
}

type gridCellsGolden struct {
	MaxReceivers int             `json:"max_receivers"`
	Cases        []gridCellsCase `json:"cases"`
}

// TestGridCellCountsMatchTheirGolden pins how many cells geo.GridReceiverSet
// counts: it adds the spacing up again and again, and keeps a position up to
// 1e-9 m past the maximum. That takes sums alone, which no machine fuses, and the
// lanes of the first case move it by 1.75 m, which a double holds exactly: the
// golden holds on amd64 and arm64 alike.
func TestGridCellCountsMatchTheirGolden(t *testing.T) {
	t.Parallel()

	// Two roads, each moved to its right by half a lane pair: out to the west
	// and to the east, to 100 m apart but for a tenth of a nanometre.
	lanes, ok := geo.BBoxFromPoints(rls19GridPoints([]rls19road.RoadSource{
		{LaneCount: 2, Centerline: []geo.Point2D{{X: 550000, Y: 5800100}, {X: 550000, Y: 5800000}}},
		{LaneCount: 2, Centerline: []geo.Point2D{{X: 550096.4999999999, Y: 5800000}, {X: 550096.4999999999, Y: 5800100}}},
	}, nil))
	if !ok {
		t.Fatal("two roads have no extent")
	}

	cases := []gridCellsCase{
		{Name: "two_lane_roads_a_hair_short", MinX: lanes.MinX, MinY: lanes.MinY, MaxX: lanes.MaxX, MaxY: lanes.MaxY, ResolutionM: 10, PaddingM: 20},
		{Name: "exact_multiple", MinX: 550000, MinY: 5800000, MaxX: 550200, MaxY: 5800100, ResolutionM: 10, PaddingM: 20},
		{Name: "between_multiples", MinX: 550000, MinY: 5800000, MaxX: 550203.7, MaxY: 5800101.2, ResolutionM: 10, PaddingM: 20},
		{Name: "a_point", MinX: 550000, MinY: 5800000, MaxX: 550000, MaxY: 5800000, ResolutionM: 10},
		{Name: "past_the_tolerance", MaxX: 99.999999998, MaxY: 99.9999999995, ResolutionM: 10},
		{Name: "spacing_0.1", MinX: 549980, MinY: 5799980, MaxX: 550010.1, MaxY: 5800000.1, ResolutionM: 0.1},
		// The sum runs ahead of the product, and the last one is lost.
		{Name: "rounding_loses_one", MinX: 549980, MinY: 5799980, MaxX: 552740, MaxY: 5800190, ResolutionM: 2.3},
		{Name: "rounding_loses_a_row", MinX: 549980, MinY: 5799980, MaxX: 550030, MaxY: 5800820, ResolutionM: 0.7},
		// The quotient falls short, and the sum does not.
		{Name: "rounding_keeps_one", MinX: 549980, MinY: 5799980, MaxX: 550035, MaxY: 5800035, ResolutionM: 1.1},
		// Doubles lie twice as far apart from 524288 on.
		{Name: "across_easting_524288", MinX: 524188, MinY: 5800000, MaxX: 524548, MaxY: 5800030, ResolutionM: 0.3},
		{Name: "many_steps", MaxX: 66000, ResolutionM: 3.3},
		{Name: "as_many_as_a_run_computes", MinX: 550000, MinY: 5800000, MaxX: 550499, MaxY: 5800499, ResolutionM: 1},
		{Name: "as_many_in_one_row", MinX: 0, MaxX: 249999, ResolutionM: 1},
	}

	for i, c := range cases {
		_, layout, err := buildReceiversFromPoints("test", []geo.Point2D{{X: c.MinX, Y: c.MinY}, {X: c.MaxX, Y: c.MaxY}}, nil, c.ResolutionM, c.PaddingM, 4)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}

		cases[i].Width = layout.Width
		cases[i].Height = layout.Height
	}

	golden.AssertJSONSnapshot(t, filepath.Join("testdata", "parity", "grid_cells.golden.json"), gridCellsGolden{
		MaxReceivers: geo.MaxGridReceivers,
		Cases:        cases,
	})
}
