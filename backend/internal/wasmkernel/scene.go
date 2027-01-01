package wasmkernel

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/geo"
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
// ComputeRequest carries it in, so the browser passes it on without reading it,
// and what the browser needs beside it.
type RLS19RoadSceneResponse struct {
	Sources  []road.RoadSource      `json:"sources"`
	Barriers []road.Barrier         `json:"barriers"`
	Config   road.PropagationConfig `json:"config"`

	// SourceExtent is what an automatic grid is padded from where the model has
	// no calculation area (modules.RLS19RoadScene.SourceExtent): the roads where
	// their lanes put them, and the Parkplätze. Null when there is none.
	SourceExtent *geo.BBox `json:"source_extent"`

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
		Sources: scene.Sources, Barriers: scene.Barriers, Config: scene.Config,
		SourceExtent: extentOrNil(scene.SourceExtent()), Warnings: warnings,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal response: %w", err)
	}

	return out, nil
}

// RLS19SourceExtentRequest is the JSON `aconiq.rls19SourceExtent` takes: a model
// as RLS19RoadSceneRequest carries it, of which only the sources are read.
type RLS19SourceExtentRequest struct {
	CRS   string          `json:"crs"`
	Model json.RawMessage `json:"model"`
}

// RLS19SourceExtentResponse holds the extent, null for a model without a
// readable source, or why the model is no document a run could read.
type RLS19SourceExtentResponse struct {
	Extent     *geo.BBox `json:"extent"`
	Unreadable string    `json:"unreadable,omitempty"`
}

// RLS19SourceExtent answers the SourceExtent RLS19RoadScene would, for the run
// dialog's preview of the grid: it refuses no model for being half filled
// (modules.RLS19DraftSourceExtent), and for one the run accepts, without the
// sources it leaves out, it is the same extent, to the bit.
//
// A model no run could read is an answer, as it is ValidateModel's: an error
// makes the frontend give up the Worker both are asked in, with whatever else
// it is being asked.
func RLS19SourceExtent(input []byte) ([]byte, error) {
	var req RLS19SourceExtentRequest

	err := json.Unmarshal(input, &req)
	if err != nil {
		return nil, fmt.Errorf("invalid input JSON: %w", err)
	}

	if req.CRS == "" {
		return nil, errors.New("crs is required: the compute CRS the model's coordinates are in")
	}

	var resp RLS19SourceExtentResponse

	model, err := modelgeojson.Normalize(req.Model, req.CRS, "rls19SourceExtent")
	if err != nil {
		resp.Unreadable = err.Error()
	} else {
		resp.Extent = extentOrNil(modules.RLS19DraftSourceExtent(model))
	}

	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("marshal response: %w", err)
	}

	return out, nil
}

func extentOrNil(extent geo.BBox, ok bool) *geo.BBox {
	if !ok {
		return nil
	}

	return &extent
}

// noLog discards the lines an extraction writes to a run's log: a browser run
// has none yet when it asks for its scene, and a failure reaches it as the
// rejection.
type noLog struct{}

func (noLog) Addf(string, ...any) {}

func (noLog) AddAtf(time.Time, string, ...any) {}
