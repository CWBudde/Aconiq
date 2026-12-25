package modules

import (
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Both extractions hand the yard's walls on, the building on their outer side.
func TestExtractionKeepsTheCourtyard(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[`+normativeTrackFeature+`, {
		"id": "block", "kind": "building", "height_m": 8, "geometry_type": "MultiPolygon",
		"properties": {"height_m": 8, "schall03_reflecting_wall": true},
		"coordinates": [
			[[[0,20],[30,20],[30,50],[0,50],[0,20]], [[10,30],[20,30],[20,40],[10,40],[10,30]]],
			[[[60,20],[70,20],[70,30],[60,30],[60,20]]]]
	}]`)

	buildings, err := extractRLS19Buildings(model)
	if err != nil {
		t.Fatal(err)
	}

	if len(buildings) != 2 || len(buildings[0].Holes) != 1 || len(buildings[0].Holes[0]) != 5 || len(buildings[1].Holes) != 0 {
		t.Errorf("RLS-19 buildings = %+v, want the first part with one hole", buildings)
	}

	scene, err := extractSchall03NormativeScene(model, []string{"line"})
	if err != nil {
		t.Fatal(err)
	}

	if len(scene.Barriers) != 12 || len(scene.Walls) != 12 {
		t.Fatalf("%d panels and %d walls, want 12 each", len(scene.Barriers), len(scene.Walls))
	}

	for i, wall := range scene.Walls {
		wantYard, wantSide := 0, geo.LineSideLeft
		if i >= 4 && i < 8 {
			wantYard, wantSide = 1, geo.LineSideRight
		}

		if wall.Yard != wantYard || wall.InteriorSide != wantSide || scene.Barriers[i].Yard != wantYard {
			t.Errorf("wall %d = %+v, panel %+v: want yard %d, interior %d", i, wall, scene.Barriers[i], wantYard, wantSide)
		}

		if sameObstacle := wall.ObstacleID == scene.Walls[0].ObstacleID; sameObstacle != (i < 8) {
			t.Errorf("wall %d is in obstacle %q", i, wall.ObstacleID)
		}
	}
}
