package wasmkernel

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

// ComputeProjection is the CRS pair a browser-mode request computed in.
//
// It mirrors `modules.Projection` field for field, and its two CRS keys are
// spelled the way every other CRS on a wire in this project is spelled — the
// same `project_crs`/`compute_crs` a run's provenance carries, and the same
// snake_case `aconiq.transform` takes. The browser already resolved this before
// it built the scene, and it is the only thing that can tell the kernel which
// CRS the coordinates in a request are in.
//
// The kernel cannot resolve this for itself. `aconiq run` reads the project
// CRS off the manifest and projects the model; browser mode projects the model
// in TypeScript, through `aconiq.transform`, and hands the kernel coordinates
// that are already metric. By the time a request arrives there is nothing in it
// that names a CRS — so a terrain query has nothing to transform through unless
// the request says.
type ComputeProjection struct {
	ProjectCRS string `json:"project_crs"`
	ComputeCRS string `json:"compute_crs"`
	Applied    bool   `json:"applied"`
}

// TerrainStore holds the DTM the kernel computes over, together with the CRS it
// was declared in.
//
// The CRS is stored beside the model because the model does not know it, and it
// is the one the caller declares, once, at load. What the file itself names is
// TerrainCRS's answer: a file may name none, or be labelled wrongly, so the store
// neither reads it nor holds the caller to it.
type TerrainStore struct {
	model terrain.Model
	crs   string
}

// kernelTerrain is the one store `window.aconiq` operates on. The package-level
// functions below are what cmd/wasm/main.go calls; a TerrainStore value is what
// a test uses, so the tests do not have to share this one.
var kernelTerrain TerrainStore

// Load parses a GeoTIFF DTM and keeps it, replacing whatever was loaded before.
// It answers with the terrain.Info JSON the browser reads back.
//
// crs names the CRS the raster's own coordinates are in — `EPSG:25832`, say.
// It is required: without it every later elevation query is a query into an
// unknown CRS, which is exactly the failure this store exists to prevent, and
// guessing "the same as the run" would reintroduce it silently.
func (s *TerrainStore) Load(data []byte, crs string) ([]byte, error) {
	if crs == "" {
		return nil, errors.New(
			"the DTM's CRS must be given: a GeoTIFF may name none, or a wrong one, " +
				"so the caller has to declare what the raster is in (e.g. \"EPSG:25832\")",
		)
	}

	parsed, err := geo.ParseCRS(crs)
	if err != nil {
		return nil, fmt.Errorf("terrain CRS %q: %w", crs, err)
	}

	// A CRS that parses need not be one this build can transform. Refused here,
	// where the user has just named it, rather than by the first run.
	if !geo.IsSupportedEPSG(parsed.EPSGCode()) {
		return nil, fmt.Errorf("terrain CRS %q cannot be transformed; supported are EPSG codes %v", crs, geo.SupportedEPSGCodes())
	}

	model, err := terrain.LoadFromBytes(data)
	if err != nil {
		// Bare %w, as in Transform: terrain.LoadFromBytes already says
		// "terrain: parse: …" and cmd/wasm prefixes the entry point. A third
		// layer of context would name the same failure three times.
		return nil, fmt.Errorf("%w", err)
	}

	s.model, s.crs = model, parsed.ID

	info, err := json.Marshal(model.Info())
	if err != nil {
		return nil, fmt.Errorf("marshal terrain info: %w", err)
	}

	return info, nil
}

// Clear drops the loaded terrain. A run afterwards computes without one.
func (s *TerrainStore) Clear() {
	s.model, s.crs = nil, ""
}

// Loaded reports whether a terrain model is held.
func (s *TerrainStore) Loaded() bool { return s.model != nil }

// CRS returns the CRS the loaded terrain was declared in, or "" when none is
// loaded.
func (s *TerrainStore) CRS() string { return s.crs }

// InComputeCRS returns the loaded model ready to be queried with coordinates in
// computeCRS, and a nil model when nothing is loaded.
//
// It compares the two CRS rather than trusting a caller's "applied" flag: a
// browser-mode run whose workspace was already metric reports applied=false and
// may still hold a DTM in a different CRS, and a run that did project may have
// landed in the CRS the DTM is already in, or in one with the same coordinates
// to within 0.1 mm: a file in EPSG:32632 under a run in 25832. Both are queried
// directly (terrain.InComputeCRS).
func (s *TerrainStore) InComputeCRS(computeCRS string) (terrain.Model, error) {
	if s.model == nil {
		return nil, nil //nolint:nilnil // no terrain is not an error: the run computes without one.
	}

	model, err := terrain.InComputeCRS(s.model, s.crs, computeCRS)
	if err != nil {
		// Bare %w again: terrain.InComputeCRS's refusals already name the CRS
		// they could not parse or could not build a transform between.
		return nil, fmt.Errorf("%w", err)
	}

	return model, nil
}

// Apply resolves the loaded terrain into the CRS a request computes in and
// attaches it to the propagation config — both the model itself, which is the
// ground h_m is measured above, and the single elevation the receiver heights
// are stacked on.
//
// A request that carries no projection while a terrain is loaded is refused
// rather than computed. The alternative is what this whole change removes: the
// DTM queried with coordinates in a CRS it is not in, every lookup a miss, and
// every miss read as sea level without a word.
func (s *TerrainStore) Apply(
	cfg road.PropagationConfig,
	receivers []geo.PointReceiver,
	projection *ComputeProjection,
) (road.PropagationConfig, error) {
	if s.model == nil {
		return cfg, nil
	}

	if projection == nil || projection.ComputeCRS == "" {
		return cfg, errors.New(
			"a terrain model is loaded but the request declares no compute CRS: the browser " +
				"projects the model and the kernel cannot resolve the CRS from the coordinates it " +
				"is handed, so send \"projection\" with the request, or call clearTerrain()",
		)
	}

	model, err := s.InComputeCRS(projection.ComputeCRS)
	if err != nil {
		return cfg, err
	}

	cfg.TerrainModel = model

	if len(receivers) > 0 {
		groundZ, err := TerrainAtGridCenter(model, receivers)
		if err != nil {
			return cfg, err
		}

		cfg.ReceiverTerrainZ = groundZ
	}

	return cfg, nil
}

// LoadTerrain loads a GeoTIFF DTM into the kernel's own store, declared to be
// in crs. It and the three functions below are what cmd/wasm/main.go calls, and
// they are thin so that the file `go test` cannot reach stays thin.
func LoadTerrain(data []byte, crs string) ([]byte, error) { return kernelTerrain.Load(data, crs) }

// ClearTerrain drops the kernel's loaded terrain.
func ClearTerrain() { kernelTerrain.Clear() }

// TerrainLoaded reports whether the kernel holds a terrain model.
func TerrainLoaded() bool { return kernelTerrain.Loaded() }

// ApplyTerrain attaches the kernel's terrain to a request's config, resolved
// into the CRS that request computes in.
func ApplyTerrain(
	cfg road.PropagationConfig,
	receivers []geo.PointReceiver,
	projection *ComputeProjection,
) (road.PropagationConfig, error) {
	return kernelTerrain.Apply(cfg, receivers, projection)
}

// ReceiverGroundResponse is what `aconiq.receiverGround` answers: the height
// the run's receivers stand on, and the lines its log owes about it.
type ReceiverGroundResponse struct {
	ElevationM float64  `json:"elevation_m"`
	Log        []string `json:"log"`
}

// ReceiverGround answers the ground a request's receivers stand on, for the
// run's log. The compute answers levels only, so a ground that is a mean over
// some of the receivers would otherwise go unsaid; `aconiq run` logs it.
func ReceiverGround(input []byte) ([]byte, error) { return kernelTerrain.ReceiverGround(input) }

// ReceiverGround is the function of that name, over this store.
func (s *TerrainStore) ReceiverGround(input []byte) ([]byte, error) {
	req, err := s.PrepareComputeRequest(input)
	if err != nil {
		return nil, err
	}

	ground, err := receiverGround(req.Config.TerrainModel, req.Receivers)
	if err != nil {
		return nil, err
	}

	out, err := json.Marshal(ReceiverGroundResponse{
		ElevationM: ground.Z,
		Log:        append([]string{}, ground.LogLines(len(req.Receivers))...),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal response: %w", err)
	}

	return out, nil
}

// TerrainAtGridCenter returns the single ReceiverTerrainZ an RLS-19 request
// carries: the ground every receiver's height is stacked on, by the rule
// `aconiq run` applies (modules.RLS19ReceiverGround).
func TerrainAtGridCenter(model terrain.Model, receivers []geo.PointReceiver) (float64, error) {
	ground, err := receiverGround(model, receivers)

	return ground.Z, err
}

func receiverGround(model terrain.Model, receivers []geo.PointReceiver) (modules.RLS19Ground, error) {
	ground, err := modules.RLS19ReceiverGround(receivers, model)
	if err != nil {
		// Its one refusal, with this target's remedy.
		return modules.RLS19Ground{}, terrainCoversNoReceiverError(model, receivers)
	}

	return ground, nil
}

// terrainCoversNoReceiverError is modules' rls19TerrainCoversNoReceiverError up
// to the remedy: browser mode imports its DTM on the import page, not through
// `aconiq import --terrain`.
func terrainCoversNoReceiverError(model terrain.Model, receivers []geo.PointReceiver) error {
	bounds := model.Bounds()

	minX, minY := receivers[0].Point.X, receivers[0].Point.Y
	maxX, maxY := minX, minY

	for _, r := range receivers[1:] {
		minX = math.Min(minX, r.Point.X)
		minY = math.Min(minY, r.Point.Y)
		maxX = math.Max(maxX, r.Point.X)
		maxY = math.Max(maxY, r.Point.Y)
	}

	return fmt.Errorf(
		"the terrain DTM covers none of the %d receivers, nor the centre of their set, so RLS-19 has no ground elevation to stand them on. "+
			"Terrain bounds are [%.2f, %.2f, %.2f, %.2f]; the receivers span [%.2f, %.2f, %.2f, %.2f]. "+
			"Check that the CRS the DTM was imported with is the one it is in — a CRS mismatch is the usual cause of two extents this far apart — "+
			"and that its extent reaches the site; then import it again, or remove it to compute without a terrain",
		len(receivers),
		bounds[0], bounds[1], bounds[2], bounds[3],
		minX, minY, maxX, maxY,
	)
}
