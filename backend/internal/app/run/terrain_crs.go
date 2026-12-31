package run

import (
	"fmt"

	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/standards/modules"
)

// newTerrainInComputeCRS wraps a terrain model when the run computes in a CRS
// the terrain is not in. It returns the model unchanged when no transform is
// needed, so the ordinary projected project keeps querying the grid directly.
// terrain.InComputeCRS also skips the transform between two codes with the same
// coordinates to within 0.1 mm, but no run here has such a pair: a model is only
// projected out of a geographic CRS into ETRS89 / UTM.
//
// The wrapper itself is terrain.InComputeCRS, next to the model it adapts:
// browser mode needs the same adaptation, and `cmd/wasm/main.go` is
// `//go:build js && wasm` and therefore unreachable from `go test`. What this
// function owns is the CLI's own fact — that a project's terrain is stored in
// the project CRS, and that a run only moves it when modules.ResolveComputeModel
// projected the model.
func newTerrainInComputeCRS(model terrain.Model, projection modules.Projection) (terrain.Model, error) {
	if model == nil || !projection.Applied {
		return model, nil
	}

	wrapped, err := terrain.InComputeCRS(model, projection.ProjectCRS, projection.ComputeCRS)
	if err != nil {
		// Bare %w: the refusal already names the CRS it could not parse or
		// could not build a transform between, and both come straight from the
		// project manifest.
		return nil, fmt.Errorf("%w", err)
	}

	return wrapped, nil
}
