package run

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards"
	"github.com/aconiq/backend/internal/standards/dummy/freefield"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// DefaultModelPath is where a project keeps its model.
const DefaultModelPath = ".noise/model/model.normalized.geojson"

// The receiver modes a Request takes.
const (
	ReceiverModeAutoGrid = modules.ReceiverModeAutoGrid
	ReceiverModeCustom   = modules.ReceiverModeCustom
	ReceiverModeFacade   = modules.ReceiverModeFacade
)

// Request is everything that decides what a run computes and where it is
// recorded, as plain values: it names no command, flag set or stream, so
// whoever starts a run — `aconiq run`, `aconiq compare` — fills one in.
// NewRequest holds the defaults.
type Request struct {
	ScenarioID      string            `json:"scenario_id"`
	StandardID      string            `json:"standard_id"`
	StandardVersion string            `json:"standard_version"`
	StandardProfile string            `json:"standard_profile"`
	ModelPath       string            `json:"model_path"`
	ReceiverMode    string            `json:"receiver_mode"`
	Params          map[string]string `json:"params"`

	// InputPaths are further files to hash into provenance beside the model.
	InputPaths []string `json:"input_paths"`

	// Experimental acknowledges a standard whose tier needs an opt-in.
	Experimental bool `json:"experimental"`

	// Facade is the facade receiver set of receiver mode facade, and the
	// opt-in to unconfirmed points that applies to custom receivers too.
	Facade FacadeRequest `json:"facade"`

	// Workers is how many goroutines the compute walks receivers over, 0
	// meaning one per available CPU.
	//
	// It is not one of Params on purpose. A declared run parameter lands in
	// provenance.parameters, and recording a scheduling knob as an input to
	// the calculation would say the result depends on it -- when the whole
	// guarantee, and the 1-worker-vs-N hash test behind it, is that it does
	// not. It goes in the run log instead.
	Workers int `json:"workers"`

	// CacheDir is where the standards that cache their chunks keep them. It is
	// configuration of the process that runs, so no ChildRequest carries it.
	CacheDir string `json:"-"`

	// RunID is the id to record the run under, chosen by the caller. `aconiq
	// serve` is the caller: it mints the id
	// before it starts the process, so it can answer 202 with the id, find the
	// row, and close that one row should the process die without closing it.
	// Empty mints one here. projectfs.CreateRun validates it, so a malformed or
	// already-used id is refused before anything is written.
	RunID string `json:"run_id"`
}

// NewRequest is a request with every default filled in. A field set to
// empty afterwards stays empty and is judged as such: `--standard ""` names no
// standard, it does not ask for the default one.
func NewRequest() Request {
	return Request{
		ScenarioID:   "default",
		StandardID:   freefield.StandardID,
		ModelPath:    DefaultModelPath,
		ReceiverMode: ReceiverModeAutoGrid,
	}
}

// Resolved is a request whose standard and parameters are settled and which
// the evidence-tier gate let through. Nothing of the project has been read yet.
type Resolved struct {
	request  Request
	Standard framework.ResolvedProfile
	params   map[string]string
}

// Result is what a completed run left behind. A run that did not complete
// is an error, not a result.
type Result struct {
	RunID        string                 `json:"run_id"`
	Status       string                 `json:"status"`
	ScenarioID   string                 `json:"scenario_id"`
	Standard     project.StandardRef    `json:"standard"`
	EvidenceTier framework.EvidenceTier `json:"evidence_tier"`

	// ProvenancePath and ResultsPath are relative to the project.
	ProvenancePath string `json:"provenance_path"`
	ResultsPath    string `json:"results_path"`
	OutputHash     string `json:"output_hash"`
}

// requireExperimentalOptIn refuses a run against a standard whose tier demands
// an explicit acknowledgement unless the operator gave one. The message carries
// the whole disclosure — which standard, which tier, why the tier exists and
// which flag proceeds — because domainerrors.AppError has no separate hint
// field and this text is all the user gets.
func requireExperimentalOptIn(resolved framework.ResolvedProfile, experimental bool) error {
	if experimental || !resolved.EvidenceTier.RequiresExperimentalOptIn() {
		return nil
	}

	return domainerrors.New(domainerrors.KindUserInput, "cli.run", fmt.Sprintf(
		"standard %q is evidence tier %q: it carries no normative coefficients, its base levels are invented and it has no octave bands, "+
			"so the levels it would emit are not an implementation of the standard it names and must not be used for assessment; "+
			"pass --experimental to acknowledge that and run it anyway",
		resolved.StandardID, resolved.EvidenceTier,
	), nil)
}

// preparedRun is a run that exists in the project manifest and has not
// computed anything yet. Everything in it is settled before the first number is
// produced, which is what lets the steps after it be about the run rather than
// about validating the request.
type preparedRun struct {
	store        projectfs.Store
	project      project.Project
	run          project.Run
	provenance   project.ProvenanceManifest
	standard     framework.ResolvedProfile
	params       map[string]string
	modelPath    string
	relModelPath string
	runDir       string
	log          *runLog
	inputs       runInputs
	receivers    modules.ReceiverSet
}

// Execute computes a resolved request in the project and records the run.
// It writes to the project only: what a person or a caller is told about the
// run is made from the result it returns.
func Execute(ctx context.Context, store projectfs.Store, resolved Resolved) (Result, error) {
	prepared, err := prepareRun(store, resolved)
	if err != nil {
		return Result{}, err
	}

	computed, err := computeRun(ctx, prepared, resolved.request)
	if err != nil {
		return Result{}, err
	}

	err = completeRun(prepared, computed)
	if err != nil {
		return Result{}, err
	}

	return Result{
		RunID:          prepared.run.ID,
		Status:         project.RunStatusCompleted,
		ScenarioID:     prepared.run.ScenarioID,
		Standard:       prepared.run.Standard,
		EvidenceTier:   prepared.standard.EvidenceTier,
		ProvenancePath: prepared.provenance.ManifestPath,
		ResultsPath:    projectio.RelativePath(store.Root(), filepath.Join(prepared.runDir, "results")),
		OutputHash:     computed.OutputHash,
	}, nil
}

// prepareRun turns a resolved request into a run the project knows about: it
// loads the inputs, refuses what must be refused, and creates the manifest
// entry.
//
// Every refusal here happens before store.CreateRun, so a rejected run leaves
// the project exactly as it found it — no manifest entry, no run directory, no
// log.
func prepareRun(store projectfs.Store, resolved Resolved) (preparedRun, error) {
	req, resolvedStandard, resolvedParams := resolved.request, resolved.Standard, resolved.params

	proj, err := store.Load()
	if err != nil {
		return preparedRun{}, fmt.Errorf("load project manifest: %w", err)
	}

	resolvedModelPath := projectio.ResolvePath(store.Root(), req.ModelPath)
	relModelPath := projectio.RelativePath(store.Root(), resolvedModelPath)

	standardData, err := buildRunStandardData(resolvedStandard)
	if err != nil {
		return preparedRun{}, err
	}

	// Everything that can refuse the run on its inputs is decided here, before
	// the row exists: the model, the CRS it is computed in, the terrain in that
	// CRS, and whether the standard is wired at all. A refusal then leaves no
	// row, and `aconiq serve` — which answers once the row exists — still
	// answers it synchronously, with the child's exit code, rather than with a
	// 202 for a run that is already failed.
	inputs, err := loadRunInputs(store, proj, resolvedStandard.StandardID, resolvedModelPath, relModelPath)
	if err != nil {
		return preparedRun{}, err
	}

	// The sources a person rejected are left out, and a normative run over
	// sources nobody confirmed is refused, before the row exists.
	inputs, sources, err := reviewRunSources(inputs, resolvedStandard, resolvedParams, req.Facade.AllowUnconfirmed)
	if err != nil {
		return preparedRun{}, err
	}

	// The receivers too: a facade set the standard has no rule for, and a
	// normative run over facade points nobody confirmed, are refused before
	// the row exists.
	receivers, err := resolveRunReceivers(req.ReceiverMode, req.Facade, resolvedStandard, inputs.model)
	if err != nil {
		return preparedRun{}, err
	}

	receivers = withSources(receivers, sources, req.Facade.AllowUnconfirmed)

	run, provenance, err := store.CreateRun(projectfs.CreateRunSpec{
		RunID:      req.RunID,
		ScenarioID: req.ScenarioID,
		Standard: project.StandardRef{
			Context: resolvedStandard.Context,
			ID:      resolvedStandard.StandardID,
			Version: resolvedStandard.Version,
			Profile: resolvedStandard.Profile,
		},
		ReceiverMode:  req.ReceiverMode,
		ReceiverSetID: receivers.SetID(),
		Parameters:    resolvedParams,
		Metadata:      mergeMetadata(buildRunProvenanceMetadata(resolvedStandard, resolvedParams, req.ReceiverMode), receivers.Metadata),
		StandardData:  standardData,
		InputPaths:    mergeInputPaths(append([]string{relModelPath}, req.InputPaths...)),
		InputHashes:   inputs.terrainHash,
		Status:        project.RunStatusRunning,
		LogLines: []string{
			nowUTC().Format(time.RFC3339) + " run started",
		},
	})
	if err != nil {
		return preparedRun{}, fmt.Errorf("create run for scenario %s: %w", req.ScenarioID, err)
	}

	log := newRunLog(
		run.StartedAt.Format(time.RFC3339)+" run started",
		fmt.Sprintf("%s standard=%s version=%s profile=%s", run.StartedAt.Format(time.RFC3339), resolvedStandard.StandardID, resolvedStandard.Version, resolvedStandard.Profile),
		fmt.Sprintf("%s evidence_tier=%s", run.StartedAt.Format(time.RFC3339), resolvedStandard.EvidenceTier),
		fmt.Sprintf("%s model=%s", run.StartedAt.Format(time.RFC3339), relModelPath),
		fmt.Sprintf("%s receiver_mode=%s", run.StartedAt.Format(time.RFC3339), req.ReceiverMode),
	)

	// What loading the inputs had to say, in the order it said it.
	log.addLines(inputs.logLines)

	// From here on run.log is written as it grows, so a run that is still
	// computing can be read — by `GET /runs/{id}/log` above all.
	log.streamTo(filepath.Join(store.Root(), filepath.FromSlash(run.LogPath)))

	return preparedRun{
		store:        store,
		project:      proj,
		run:          run,
		provenance:   provenance,
		standard:     resolvedStandard,
		params:       resolvedParams,
		modelPath:    resolvedModelPath,
		relModelPath: relModelPath,
		runDir:       filepath.Join(store.Root(), ".noise", "runs", run.ID),
		log:          log,
		inputs:       inputs,
		receivers:    receivers,
	}, nil
}

func validateReceiverMode(mode string) error {
	switch mode {
	case ReceiverModeAutoGrid, ReceiverModeCustom, ReceiverModeFacade:
		return nil
	default:
		return domainerrors.New(domainerrors.KindUserInput, "cli.run", fmt.Sprintf("invalid receiver mode %q", mode), nil)
	}
}

// Resolve settles what the request asks for: its parameters, its receiver
// mode, the standard version and profile they resolve to, and the
// evidence-tier opt-in that standard needs. Every refusal is a user-input
// error, made before anything is read from the project.
func Resolve(req Request) (Resolved, error) {
	err := validateReceiverMode(req.ReceiverMode)
	if err != nil {
		return Resolved{}, err
	}

	registry, err := standards.NewRegistry()
	if err != nil {
		return Resolved{}, domainerrors.New(domainerrors.KindInternal, "cli.run", "initialize standards registry", err)
	}

	standard, err := registry.Resolve(req.StandardID, req.StandardVersion, req.StandardProfile)
	if err != nil {
		return Resolved{}, domainerrors.Mark(domainerrors.New(domainerrors.KindUserInput, "cli.run", err.Error(), nil), err)
	}

	params, err := standard.RunParameterSchema.NormalizeAndValidate(req.Params)
	if err != nil {
		return Resolved{}, domainerrors.Mark(domainerrors.New(domainerrors.KindUserInput, "cli.run", err.Error(), nil), err)
	}

	// A tier whose levels are invented may not be run by accident.
	err = requireExperimentalOptIn(standard, req.Experimental)
	if err != nil {
		return Resolved{}, err
	}

	return Resolved{request: req, Standard: standard, params: params}, nil
}

// runInputs is what a run computes from, loaded and checked before the run
// exists.
type runInputs struct {
	model      modelgeojson.Model
	projection modules.Projection
	terrain    terrain.Model
	// terrainHash is the terrain's entry in provenance.json's input_hashes: its
	// project-relative path to the SHA-256 of the bytes it was loaded from. Nil
	// when the project has no terrain.
	terrainHash map[string]string
	module      modules.Module
	// logLines is what loading them had to say, stamped when it was said, for
	// the run log once there is one.
	logLines []string
}

// loadRunInputs loads the model, moves it into the compute CRS, aligns the
// terrain with that CRS and looks up the standard's module. Each refusal is a
// user error where the cause is the project or the request — a model or a
// terrain that is missing or does not validate, a CRS that cannot be
// projected, a terrain that cannot be queried in it — so the run command
// exits 2.
func loadRunInputs(
	store projectfs.Store,
	proj project.Project,
	standardID string,
	modelPath string,
	relModelPath string,
) (runInputs, error) {
	var inputs runInputs

	logf := func(format string, args ...any) {
		inputs.logLines = append(inputs.logLines, nowUTC().Format(time.RFC3339)+" "+fmt.Sprintf(format, args...))
	}

	model, err := LoadValidatedModel(modelPath, proj.CRS, relModelPath)
	if err != nil {
		return runInputs{}, markModelFailure(store, modelPath, err)
	}

	model, projection, err := modules.ResolveComputeModel(model, proj.CRS)
	if err != nil {
		return runInputs{}, fmt.Errorf("%w", err)
	}

	if projection.Applied {
		logf("project_crs=%s is geographic; computing in compute_crs=%s", projection.ProjectCRS, projection.ComputeCRS)
	}

	// The terrain is stored in the project CRS and is not moved with the
	// model, so a projected run has to query it through a transform.
	storedTerrain, terrainHash, err := loadRunTerrain(store, proj, logf)
	if err != nil {
		return runInputs{}, err
	}

	runTerrain, err := newTerrainInComputeCRS(storedTerrain, projection)
	if err != nil {
		return runInputs{}, domainerrors.New(domainerrors.KindUserInput, "cli.run",
			"the project terrain cannot be queried in the compute CRS: "+err.Error(), err)
	}

	module, ok := modules.For(standardID)
	if !ok {
		return runInputs{}, domainerrors.New(domainerrors.KindUserInput, "cli.run",
			fmt.Sprintf("standard %q is registered but not wired in run pipeline yet", standardID), nil)
	}

	inputs.model = model
	inputs.projection = projection
	inputs.terrain = runTerrain
	inputs.terrainHash = terrainHash
	inputs.module = module

	return inputs, nil
}

// markModelFailure says what a model that could not be loaded means. The
// project's own model is the project's state; any other path is a file the
// request named.
func markModelFailure(store projectfs.Store, modelPath string, err error) error {
	own := filepath.Clean(modelPath) == filepath.Clean(store.ModelArtifactPaths().Normalized)

	switch {
	case errors.Is(err, fs.ErrNotExist) && own:
		return domainerrors.Mark(err, projectfs.ErrNoModel)
	case errors.Is(err, fs.ErrNotExist):
		return domainerrors.Mark(err, ErrModelFileMissing)
	case errors.Is(err, errNoModelFile) && own:
		return domainerrors.Mark(err, projectfs.ErrModelDamaged)
	default:
		return err
	}
}

// classifyRefusedInput makes a value of the model that only the kernel refuses
// the validation error it would have been, had an earlier step looked at it.
func classifyRefusedInput(err error) error {
	if errors.Is(err, acoustics.ErrRefusedInput) {
		return domainerrors.WithKind(domainerrors.KindValidation, "cli.run", err)
	}

	return err
}

// computeRun loads the inputs and hands them to the standard's module. From
// here on a failure is a failed run: it is recorded in the manifest and in the
// log, rather than returned as if nothing had happened.
func computeRun(ctx context.Context, prepared preparedRun, req Request) (modules.Result, error) {
	projection := prepared.inputs.projection

	err := prepared.store.MergeRunProvenanceMetadata(prepared.run.ID, map[string]string{
		modules.ProvenanceProjectCRSKey: projection.ProjectCRS,
		modules.ProvenanceComputeCRSKey: projection.ComputeCRS,
	})
	if err != nil {
		prepared.log.Addf("failed to record compute CRS: %v", err)

		return modules.Result{}, finalizeRunFailure(prepared.store, prepared.run, prepared.log.all(), err)
	}

	result, err := prepared.inputs.module.Run(ctx, modules.Input{
		Standard:   prepared.standard,
		Params:     prepared.params,
		Model:      prepared.inputs.model,
		Terrain:    prepared.inputs.terrain,
		Receivers:  prepared.receivers,
		Workers:    req.Workers,
		RunDir:     prepared.runDir,
		RunID:      prepared.run.ID,
		CacheDir:   req.CacheDir,
		Log:        prepared.log,
		Progress:   newRunProgress(ctx, prepared.store, prepared.run.ID, prepared.log),
		Projection: projection,
		MergeProvenance: func(metadata map[string]string) error {
			return prepared.store.MergeRunProvenanceMetadata(prepared.run.ID, metadata)
		},
	})
	if err != nil {
		// A refusal before the module touched anything — an option it cannot
		// parse, a receiver mode it does not support — used to leave the row
		// reading `running`, for `aconiq serve` to close later with no reason
		// given. It is a failed run like any other now, with the refusal as
		// the last thing its log says, so the run panel can show why.
		var refused modules.RefusedError
		if errors.As(err, &refused) {
			prepared.log.Addf("run refused: %v", refused.Err)

			return modules.Result{}, finalizeRunFailure(prepared.store, prepared.run, prepared.log.all(), refused.Err)
		}

		// A cancellation is recorded as a failed run, as any other stop in the
		// module is; the log says which it was, since the status cannot.
		if errors.Is(err, context.Canceled) {
			prepared.log.Addf("run cancelled: %v", context.Cause(ctx))
		}

		return modules.Result{}, finalizeRunFailure(prepared.store, prepared.run, prepared.log.all(), classifyRefusedInput(err))
	}

	return result, nil
}

// loadRunTerrain returns the project's imported DTM, or nil when the project
// has none. A DTM that is registered and cannot be read is refused: computed
// without it, the levels would be those of a project that has no terrain, and
// nothing in the results would say so. The kinds are those LoadValidatedModel
// gives the model in the same three cases.
//
// Beside the model comes the terrain's input_hashes entry. It is taken of the
// very bytes the model is parsed from, not of the file when the run row is
// created: the API can replace the DTM between the two, and the provenance
// would then name a terrain the levels were not computed over.
func loadRunTerrain(store projectfs.Store, proj project.Project, logf func(string, ...any)) (terrain.Model, map[string]string, error) {
	artifactPath := TerrainArtifactPath(proj)
	if artifactPath == "" {
		return nil, nil, nil
	}

	data, err := os.ReadFile(filepath.Join(store.Root(), filepath.FromSlash(artifactPath)))

	var model terrain.Model
	if err == nil {
		model, err = terrain.LoadFromBytes(data)
	}

	if err != nil {
		return nil, nil, UnreadableTerrain("cli.loadRunTerrain", artifactPath, err)
	}

	logf("terrain loaded from %s", artifactPath)

	sum := sha256.Sum256(data)

	return model, map[string]string{artifactPath: hex.EncodeToString(sum[:])}, nil
}

// UnreadableTerrain classifies err, the reason the terrain the project lists at
// artifactPath could not be read: the file is gone, it cannot be opened, or it
// is no terrain.
func UnreadableTerrain(op string, artifactPath string, err error) error {
	kind := domainerrors.KindValidation

	var pathErr *fs.PathError

	switch {
	case errors.Is(err, fs.ErrNotExist):
		kind = domainerrors.KindNotFound
		err = domainerrors.Mark(err, projectfs.ErrNoTerrain)
	case errors.As(err, &pathErr):
		kind = domainerrors.KindInternal
	default:
		err = domainerrors.Mark(err, projectfs.ErrTerrainDamaged)
	}

	return domainerrors.New(kind, op,
		"the project's terrain "+artifactPath+" cannot be read; import it again with `aconiq import --terrain`", err)
}

// completeRun records the finished run: its artifacts, its closing log lines
// and its status.
func completeRun(prepared preparedRun, result modules.Result) error {
	artifacts := buildRunArtifacts(prepared.store.Root(), prepared.run.ID, result.Outputs)

	prepared.log.Addf("output_hash=%s", result.OutputHash)
	prepared.log.Addf("persisted=%s", projectio.RelativePath(prepared.store.Root(), result.Outputs.SummaryPath))
	prepared.log.Addf("run completed")

	return finalizeRun(prepared.store, prepared.run, project.RunStatusCompleted, result.FinishedAt, prepared.log.all(), artifacts)
}

// TerrainArtifactPath returns the path of the terrain the project lists, or "" if
// it lists none.
func TerrainArtifactPath(proj project.Project) string {
	for _, a := range proj.Artifacts {
		if a.ID == project.ArtifactIDTerrain {
			return a.Path
		}
	}

	return ""
}

func nowUTC() time.Time {
	return time.Now().UTC()
}
