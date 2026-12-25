package run

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards"
	"github.com/aconiq/backend/internal/standards/framework"
)

// registryRunModels names a model each registered standard completes a run
// over. A standard without one fails the test below rather than being skipped.
var registryRunModels = map[string][]string{
	"beb-exposure":     {"phase16", "beb_model.geojson"},
	"bub-industry":     {"phase12", "industry_model.geojson"},
	"bub-rail":         {"phase11", "rail_model.geojson"},
	"bub-road":         {"phase14", "bub_road_model.geojson"},
	"buf-aircraft":     {"phase15", "aircraft_model.geojson"},
	"cnossos-aircraft": {"phase13", "aircraft_model.geojson"},
	"cnossos-industry": {"phase12", "industry_model.geojson"},
	"cnossos-rail":     {"phase11", "rail_model.geojson"},
	"cnossos-road":     {"phase10", "road_model.geojson"},
	"dummy-freefield":  {"phase8", "model.geojson"},
	"iso9613":          {"phase19", "iso9613_industry_model.geojson"},
	"rls19-road":       {"phase17", "rls19_road_model.geojson"},
	"schall03":         {"phase18", "schall03_normative_model.geojson"},
}

// projectOverModel creates a project holding one of the command line's fixture
// models, without a command.
func projectOverModel(t *testing.T, fixture ...string) projectfs.Store {
	t.Helper()

	payload, err := os.ReadFile(cliTestdataPath(t, fixture...))
	if err != nil {
		t.Fatalf("read model: %v", err)
	}

	model, err := modelgeojson.Normalize(payload, "EPSG:25832", filepath.Base(fixture[len(fixture)-1]))
	if err != nil {
		t.Fatalf("normalize model: %v", err)
	}

	store, err := projectfs.New(t.TempDir())
	if err != nil {
		t.Fatalf("new project store: %v", err)
	}

	proj, err := store.Init("Registry", "EPSG:25832")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}

	err = store.SaveModel(&proj, model, modelgeojson.Validate(model))
	if err != nil {
		t.Fatalf("save model: %v", err)
	}

	return store
}

// Every registered standard is estimated and run through this package's own
// entry points, with no command line above them, and twice over the same model
// gives the same results.
func TestEveryRegisteredStandardRunsFromARequest(t *testing.T) {
	t.Parallel()

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("new standards registry: %v", err)
	}

	for _, descriptor := range registry.List() {
		t.Run(descriptor.ID, func(t *testing.T) {
			t.Parallel()

			fixture, ok := registryRunModels[descriptor.ID]
			if !ok {
				t.Fatalf("standard %q is registered but names no model to run over", descriptor.ID)
			}

			store := projectOverModel(t, fixture...)

			req := NewRequest()
			req.CacheDir = filepath.Join(store.Root(), ".noise", "cache")
			req.StandardID = descriptor.ID
			req.Experimental = descriptor.EvidenceTier == framework.EvidenceTierScaffold

			resolved, err := Resolve(req)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}

			estimate, err := Estimate(t.Context(), store, resolved, 20*time.Millisecond)
			if err != nil {
				t.Fatalf("estimate: %v", err)
			}

			if estimate.StandardID != descriptor.ID {
				t.Fatalf("the estimate is for %q", estimate.StandardID)
			}

			first := executeResolved(t, store, resolved)
			second := executeResolved(t, store, resolved)

			if first.OutputHash == "" || first.OutputHash != second.OutputHash {
				t.Fatalf("two runs of one request hash to %q and %q", first.OutputHash, second.OutputHash)
			}

			proj, err := store.Load()
			if err != nil {
				t.Fatalf("load project: %v", err)
			}

			ids := make([]string, 0, len(proj.Runs))
			for _, recorded := range proj.Runs {
				ids = append(ids, recorded.ID)
			}

			// Two, so the estimate recorded none.
			if len(ids) != 2 || !slices.Contains(ids, first.RunID) || !slices.Contains(ids, second.RunID) {
				t.Fatalf("the project records runs %v, want %q and %q", ids, first.RunID, second.RunID)
			}
		})
	}
}

func executeResolved(t *testing.T, store projectfs.Store, resolved Resolved) Result {
	t.Helper()

	result, err := Execute(t.Context(), store, resolved)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if result.Status != project.RunStatusCompleted || result.Standard.ID != resolved.request.StandardID {
		t.Fatalf("result = %+v, want a completed run of %q", result, resolved.request.StandardID)
	}

	return result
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
