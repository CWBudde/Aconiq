package schall03runner

import (
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// TestCISafeBuildingsNameTheirBuilding: a panel's BuildingRef is what tells a
// building from a wall, and Nr. 6.5 lowers a low wall near the track and never
// a building. A scenario whose panels close a ring round a footprint is a
// building, and must say so, or a low one beside the track would be computed as
// a low noise wall.
func TestCISafeBuildingsNameTheirBuilding(t *testing.T) {
	t.Parallel()

	suiteDir := filepath.Join(packageDir(), "testdata")

	var suite suiteManifest

	err := decodeJSONFile(filepath.Join(suiteDir, "ci_safe_suite.json"), &suite)
	if err != nil {
		t.Fatal(err)
	}

	for _, task := range suite.Tasks {
		var scenario scenarioFile

		err = decodeJSONFile(filepath.Join(suiteDir, task.ScenarioPath), &scenario)
		if err != nil {
			t.Fatal(err)
		}

		// The ends of each obstacle's panels, counted: a ring has every end
		// twice.
		ends := make(map[string]map[geo.Point2D]int)

		for _, panel := range scenario.Barriers {
			if panel.ObstacleID == "" {
				continue
			}

			if ends[panel.ObstacleID] == nil {
				ends[panel.ObstacleID] = make(map[geo.Point2D]int)
			}

			ends[panel.ObstacleID][panel.A]++
			ends[panel.ObstacleID][panel.B]++
		}

		for i, panel := range scenario.Barriers {
			counts := ends[panel.ObstacleID]
			if len(counts) < 3 || !closed(counts) || panel.BuildingRef != "" {
				continue
			}

			t.Errorf("%s: barrier[%d] closes the ring of %q but names no building_ref", task.Name, i, panel.ObstacleID)
		}
	}
}

func closed(counts map[geo.Point2D]int) bool {
	for _, n := range counts {
		if n%2 != 0 {
			return false
		}
	}

	return true
}
