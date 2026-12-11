package wasmkernel_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/wasmkernel"
)

// The kernel refuses a building `aconiq run` refuses, in the same words: a
// courtyard ring the CLI rejects must not reach a browser run as a few stray
// walls.
func TestPrepareComputeRequestRefusesTheBuildingsTheCLIRefuses(t *testing.T) {
	t.Parallel()

	square := []geo.Point2D{{X: 0, Y: 0}, {X: 40, Y: 0}, {X: 40, Y: 40}, {X: 0, Y: 40}}
	yard := []geo.Point2D{{X: 10, Y: 10}, {X: 30, Y: 10}, {X: 30, Y: 30}, {X: 10, Y: 30}}

	var store wasmkernel.TerrainStore

	prepare := func(b road.Building) error {
		input, err := json.Marshal(map[string]any{
			"receivers": []any{map[string]any{"id": "R1", "point": geo.Point2D{X: 20, Y: 20}, "height_m": 4}},
			"config":    road.PropagationConfig{Buildings: []road.Building{b}},
		})
		if err != nil {
			t.Fatal(err)
		}

		_, err = store.PrepareComputeRequest(input)

		return err
	}

	good := road.Building{ID: "B1", Footprint: square, Holes: [][]geo.Point2D{yard}, HeightM: 12}
	if err := prepare(good); err != nil {
		t.Fatalf("a building with a courtyard: %v", err)
	}

	for name, hole := range map[string][]geo.Point2D{
		"an empty ring":    {},
		"a two-point ring": yard[:2],
		"a one-point ring": yard[:1],
	} {
		bad := good
		bad.Holes = [][]geo.Point2D{yard, hole}

		err := prepare(bad)
		if err == nil {
			t.Errorf("%s: accepted", name)

			continue
		}

		if want := bad.Validate().Error(); !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q, want the CLI's %q", name, err, want)
		}
	}
}
