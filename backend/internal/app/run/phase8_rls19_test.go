package run

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

func TestExtractRLS19RoadSourcesDirectionalGeometry(t *testing.T) {
	t.Parallel()

	payload := []byte(`{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {
        "id": "rd-main",
        "kind": "source",
        "source_type": "line",
        "rls19_directional_sources": [
          {
            "id": "northbound",
            "centerline": [[0, -2, 101], [120, -2, 103]],
            "traffic_day_pkw": 650,
            "traffic_night_pkw": 180,
            "speed_pkw_kph": 90
          },
          {
            "id": "southbound",
            "centerline": [[0, 2], [120, 2]],
            "centerline_elevations": [100, 102],
            "traffic_day_pkw": 350,
            "traffic_night_pkw": 70,
            "speed_pkw_kph": 70
          }
        ]
      },
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    }
  ]
}`)

	model, err := modelgeojson.Normalize(payload, "EPSG:25832", "directional.geojson")
	if err != nil {
		t.Fatalf("normalize model: %v", err)
	}

	sources, overrideCount, err := extractRLS19RoadSources(model, rls19RoadRunOptions{
		SurfaceType:      string(rls19road.SurfaceSMA),
		SpeedPkwKPH:      100,
		SpeedLkw1KPH:     80,
		SpeedLkw2KPH:     70,
		SpeedKradKPH:     100,
		TrafficDayPkw:    900,
		TrafficDayLkw1:   40,
		TrafficDayLkw2:   60,
		TrafficDayKrad:   10,
		TrafficNightPkw:  200,
		TrafficNightLkw1: 10,
		TrafficNightLkw2: 20,
		TrafficNightKrad: 2,
	}, []string{"line"})
	if err != nil {
		t.Fatalf("extract sources: %v", err)
	}

	if overrideCount != 1 {
		t.Fatalf("expected one override-bearing source feature, got %d", overrideCount)
	}

	if len(sources) != 2 {
		t.Fatalf("expected 2 directional sources, got %d", len(sources))
	}

	if sources[0].ID != "rd-main-northbound" || sources[1].ID != "rd-main-southbound" {
		t.Fatalf("unexpected source ids: %#v", []string{sources[0].ID, sources[1].ID})
	}

	if len(sources[0].CenterlineElevations) != 2 || len(sources[1].CenterlineElevations) != 2 {
		t.Fatalf("expected per-vertex elevations for both directional sources: %#v", sources)
	}

	if sources[0].CenterlineElevations[0] != 101 || sources[0].CenterlineElevations[1] != 103 {
		t.Fatalf("expected 3D geometry elevations on first direction, got %#v", sources[0].CenterlineElevations)
	}

	if sources[1].CenterlineElevations[0] != 100 || sources[1].CenterlineElevations[1] != 102 {
		t.Fatalf("expected centerline_elevations override on second direction, got %#v", sources[1].CenterlineElevations)
	}

	if sources[0].TrafficDay.PkwPerHour != 650 || sources[1].TrafficDay.PkwPerHour != 350 {
		t.Fatalf("expected direction-specific traffic split, got %#v", []float64{sources[0].TrafficDay.PkwPerHour, sources[1].TrafficDay.PkwPerHour})
	}

	if sources[0].Speeds.PkwKPH != 90 || sources[1].Speeds.PkwKPH != 70 {
		t.Fatalf("expected direction-specific speeds, got %#v", []float64{sources[0].Speeds.PkwKPH, sources[1].Speeds.PkwKPH})
	}
}

func TestExtractRLS19RoadSourcesRejectsMixedDirectionalSurfaceTypes(t *testing.T) {
	t.Parallel()

	payload := []byte(`{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {
        "id": "rd-mixed-surface",
        "kind": "source",
        "source_type": "line",
        "surface_type": "SMA",
        "rls19_directional_sources": [
          {
            "id": "northbound",
            "centerline": [[0, -2], [120, -2]],
            "surface_type": "OPA"
          },
          {
            "id": "southbound",
            "centerline": [[0, 2], [120, 2]],
            "surface_type": "Beton"
          }
        ]
      },
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    }
  ]
}`)

	model, err := modelgeojson.Normalize(payload, "EPSG:25832", "directional-mixed-surface.geojson")
	if err != nil {
		t.Fatalf("normalize model: %v", err)
	}

	_, _, err = extractRLS19RoadSources(model, rls19RoadRunOptions{
		SurfaceType:      string(rls19road.SurfaceSMA),
		SpeedPkwKPH:      100,
		SpeedLkw1KPH:     80,
		SpeedLkw2KPH:     70,
		SpeedKradKPH:     100,
		TrafficDayPkw:    900,
		TrafficDayLkw1:   40,
		TrafficDayLkw2:   60,
		TrafficDayKrad:   10,
		TrafficNightPkw:  200,
		TrafficNightLkw1: 10,
		TrafficNightLkw2: 20,
		TrafficNightKrad: 2,
	}, []string{"line"})
	if err == nil {
		t.Fatal("expected error for mixed directional surface types")
	}

	if !strings.Contains(err.Error(), "shared surface_type") {
		t.Fatalf("expected mixed-surface guidance in error, got %v", err)
	}
}

// cliTestdataPath names a file of the command line's testdata: the models and
// digest goldens of the end-to-end tests, which this package reads too.
func cliTestdataPath(t *testing.T, parts ...string) string {
	t.Helper()

	_, filePath, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test file path")
	}

	base := filepath.Join(filepath.Dir(filePath), "..", "cli", "testdata")
	all := append([]string{base}, parts...)

	return filepath.Join(all...)
}
