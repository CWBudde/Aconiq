package wasmkernel

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

// RLS19RoadSceneRequest is the JSON `aconiq.rls19RoadScene` takes.
//
// Model is a GeoJSON FeatureCollection in the v1 model schema, in CRS, the
// run's compute CRS, without the sources reviewSources told the caller to leave
// out. Version, Profile and Params are the run's; an empty version or profile
// is the standard's default, and so is a parameter that is unset or empty.
type RLS19RoadSceneRequest struct {
	CRS     string            `json:"crs"`
	Model   json.RawMessage   `json:"model"`
	Version string            `json:"version,omitempty"`
	Profile string            `json:"profile,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
}

// RLS19RoadSceneResponse is the scene in the field names and shape a
// ComputeRequest carries it in, so the browser passes it on without reading it.
type RLS19RoadSceneResponse struct {
	Sources  []road.RoadSource      `json:"sources"`
	Barriers []road.Barrier         `json:"barriers"`
	Config   road.PropagationConfig `json:"config"`

	// Warnings are for the run's log, in the words `aconiq run` writes there.
	Warnings []string `json:"warnings"`
}

// RLS19RoadScene reads a browser-mode run's model into the scene it computes
// through modules.ExtractRLS19RoadScene, the call `aconiq run` makes: the same
// defaults, the same overrides, and the same refusals in the run's words. The
// browser must not read an acoustic property of a run itself.
func RLS19RoadScene(input []byte) ([]byte, error) {
	var req RLS19RoadSceneRequest

	err := json.Unmarshal(input, &req)
	if err != nil {
		return nil, fmt.Errorf("invalid input JSON: %w", err)
	}

	if req.CRS == "" {
		return nil, errors.New("crs is required: the compute CRS the model's coordinates are in")
	}

	model, err := modelgeojson.Normalize(req.Model, req.CRS, "rls19RoadScene")
	if err != nil {
		return nil, fmt.Errorf("model: %w", err)
	}

	standard, err := road.Descriptor().ResolveVersionProfile(req.Version, req.Profile)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", road.StandardID, err)
	}

	params, err := standard.RunParameterSchema.NormalizeAndValidate(req.Params)
	if err != nil {
		return nil, fmt.Errorf("params: %w", err)
	}

	scene, err := modules.ExtractRLS19RoadScene(model, params, standard.SupportedSourceTypes, noLog{})
	if err != nil {
		// Unprefixed: the refusal is the run's, and the browser shows it in
		// the words `aconiq run` uses.
		return nil, fmt.Errorf("%w", err)
	}

	warnings := []string{}
	if !TerrainLoaded() && scene.HasHeights() {
		warnings = append(warnings, modules.RLS19HeightsWithoutTerrain)
	}

	out, err := json.Marshal(RLS19RoadSceneResponse{
		Sources: scene.Sources, Barriers: scene.Barriers, Config: scene.Config, Warnings: warnings,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal response: %w", err)
	}

	return out, nil
}

// noLog discards the lines an extraction writes to a run's log: a browser run
// has none yet when it asks for its scene, and a failure reaches it as the
// rejection.
type noLog struct{}

func (noLog) Addf(string, ...any) {}

func (noLog) AddAtf(time.Time, string, ...any) {}
