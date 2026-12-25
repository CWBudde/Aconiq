package httpv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/io/projectfs"
)

func estimateTestStore(t *testing.T) projectfs.Store {
	t.Helper()

	store, err := projectfs.New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	_, err = store.Init("Estimate Test", "EPSG:25832")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}

	return store
}

func TestRunEstimateEndpointAnswersWithTheEstimate(t *testing.T) {
	t.Parallel()

	store := estimateTestStore(t)

	var got createRunRequest

	handler := newHandlerWithOptions(store, handlerOptions{
		clock: time.Now,
		estimate: func(_ context.Context, req createRunRequest) (json.RawMessage, error) {
			got = req

			return json.RawMessage(`{"available":true,"standard_id":"rls19-road","wall_s":{"low":1,"estimate":2,"high":3}}`), nil
		},
	})

	req := newAPIRequest(http.MethodPost, "/api/v1/runs/estimate", strings.NewReader(`{
		"standard_id": "rls19-road",
		"params": {"grid_resolution_m": "20"}
	}`))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Available bool `json:"available"`
		Wall      struct {
			Estimate float64 `json:"estimate"`
		} `json:"wall_s"`
	}
	decodeResponse(t, rec.Body.Bytes(), &body)

	if !body.Available || body.Wall.Estimate != 2 {
		t.Fatalf("body %s", rec.Body.String())
	}

	if got.StandardID != "rls19-road" || got.Params["grid_resolution_m"] != "20" {
		t.Fatalf("executor got %+v", got)
	}

	// No run was started.
	proj, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}

	if len(proj.Runs) != 0 {
		t.Fatalf("an estimate created %d runs", len(proj.Runs))
	}
}

func TestRunEstimateEndpointRefusesLikeARun(t *testing.T) {
	t.Parallel()

	store := estimateTestStore(t)

	handler := newHandlerWithOptions(store, handlerOptions{
		clock: time.Now,
		estimate: func(context.Context, createRunRequest) (json.RawMessage, error) {
			return nil, domainerrors.New(domainerrors.KindUserInput, "cli.run", "segment_length_mode must be one of fixed, distance_scaled", nil)
		},
	})

	for _, tc := range []struct {
		name   string
		method string
		body   string
		status int
	}{
		{"wrong method", http.MethodGet, "", http.StatusMethodNotAllowed},
		{"invalid identifier", http.MethodPost, `{"standard_id": "-rf"}`, http.StatusBadRequest},
		{"the run command's refusal", http.MethodPost, `{"standard_id": "rls19-road"}`, http.StatusBadRequest},
	} {
		req := newAPIRequest(tc.method, "/api/v1/runs/estimate", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != tc.status {
			t.Fatalf("%s: status %d, want %d: %s", tc.name, rec.Code, tc.status, rec.Body.String())
		}
	}
}

// A second estimate cancels the first: the first answers 409, the second its
// estimate, and only one probe ever runs at a time.
func TestRunEstimateEndpointTakesOneEstimateAtATime(t *testing.T) {
	t.Parallel()

	store := estimateTestStore(t)
	firstStarted := make(chan struct{})

	var calls atomic.Int32

	handler := newHandlerWithOptions(store, handlerOptions{
		clock: time.Now,
		estimate: func(ctx context.Context, _ createRunRequest) (json.RawMessage, error) {
			if calls.Add(1) == 1 {
				close(firstStarted)
				<-ctx.Done()

				return nil, fmt.Errorf("estimate run: %w", ctx.Err())
			}

			return json.RawMessage(`{"available":true}`), nil
		},
	})

	post := func() *httptest.ResponseRecorder {
		req := newAPIRequest(http.MethodPost, "/api/v1/runs/estimate", strings.NewReader(`{"standard_id": "rls19-road"}`))
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec
	}

	firstDone := make(chan *httptest.ResponseRecorder)

	go func() { firstDone <- post() }()

	<-firstStarted

	second := post()
	first := <-firstDone

	if second.Code != http.StatusOK {
		t.Fatalf("second: status %d: %s", second.Code, second.Body.String())
	}

	if first.Code != http.StatusConflict || !strings.Contains(first.Body.String(), errorCodeEstimateSuperseded) {
		t.Fatalf("first: status %d: %s", first.Code, first.Body.String())
	}
}

// Every field of an API request reaches the run request, and one the client
// left out keeps the run's default. No field reaches argv.
func TestChildRunRequestCarriesEveryField(t *testing.T) {
	t.Parallel()

	if got := childRunRequest(createRunRequest{}); !reflect.DeepEqual(got, run.NewRequest()) {
		t.Fatalf("an empty request became %+v, want the defaults", got)
	}

	spacing := 2.5
	got := childRunRequest(createRunRequest{
		ScenarioID:             "night",
		StandardID:             "rls19-road",
		StandardVersion:        "2019",
		StandardProfile:        "city",
		ModelPath:              "model.geojson",
		ReceiverMode:           "facade",
		Params:                 map[string]string{"a": "1"},
		InputPaths:             []string{"traffic.csv"},
		Experimental:           true,
		FacadeBuildings:        []string{"osm-way-2", "-b1"},
		FacadeSpacingM:         &spacing,
		FacadeIncludeCourtyard: true,
		AllowUnconfirmed:       true,
	})

	want := run.Request{
		ScenarioID:      "night",
		StandardID:      "rls19-road",
		StandardVersion: "2019",
		StandardProfile: "city",
		ModelPath:       "model.geojson",
		ReceiverMode:    "facade",
		Params:          map[string]string{"a": "1"},
		InputPaths:      []string{"traffic.csv"},
		Experimental:    true,
		Facade: run.FacadeRequest{
			Buildings: []string{"osm-way-2", "-b1"}, SpacingM: spacing, SpacingSet: true,
			IncludeCourtyard: true, AllowUnconfirmed: true,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("run request %+v, want %+v", got, want)
	}
}
