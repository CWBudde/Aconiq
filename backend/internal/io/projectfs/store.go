package projectfs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aconiq/backend/internal/atomicfile"
	"github.com/aconiq/backend/internal/buildinfo"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/jsonio"
)

const (
	// Fallbacks written by Init and applied by CreateRun when the caller leaves
	// the scenario or standard profile unset.
	defaultScenarioID      = "default"
	defaultStandardProfile = "default"
	defaultCRS             = "EPSG:4326"
)

// Store persists project metadata and run provenance in the local project folder.
type Store struct {
	root string
}

// CreateRunSpec describes metadata for appending a run record and provenance file.
type CreateRunSpec struct {
	// RunID is the identifier to record the run under. Empty mints a fresh
	// one, which is what every caller but one wants; that one is `aconiq serve`,
	// which has to know the id of the run it starts before the child process
	// that creates it has said anything. A non-empty id must match the run-id
	// pattern and must not already be in the manifest.
	RunID         string
	ScenarioID    string
	Standard      project.StandardRef
	ReceiverMode  string
	ReceiverSetID string
	Parameters    map[string]string
	Metadata      map[string]string
	StandardData  project.StandardDataRef
	InputPaths    []string
	// InputHashes maps an input's project-relative path to the SHA-256 the
	// caller took of the bytes it computes over. They are recorded beside those
	// of InputPaths, which CreateRun reads itself; for a path in both, the
	// caller's stands, because the file may have been replaced since it was
	// loaded.
	InputHashes map[string]string
	Status      string
	LogLines    []string
}

// New returns a store rooted at projectPath.
func New(projectPath string) (Store, error) {
	if projectPath == "" {
		return Store{}, domainerrors.New(domainerrors.KindUserInput, "projectfs.New", "project path is required", nil)
	}

	abs, err := filepath.Abs(projectPath)
	if err != nil {
		return Store{}, domainerrors.New(domainerrors.KindUserInput, "projectfs.New", "resolve absolute project path", err)
	}

	return Store{root: abs}, nil
}

func (s Store) Root() string {
	return s.root
}

func (s Store) ManifestPath() string {
	return s.manifestPath()
}

// Exists reports whether the project manifest already exists.
func (s Store) Exists() (bool, error) {
	_, err := os.Stat(s.manifestPath())
	if err == nil {
		return true, nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	return false, domainerrors.New(domainerrors.KindInternal, "projectfs.Exists", "stat project manifest", err)
}

// Init creates a v1 project manifest and required local folders. An empty crs
// means the default; text that names no CRS is refused before anything is
// created.
func (s Store) Init(name string, crs string) (project.Project, error) {
	exists, err := s.Exists()
	if err != nil {
		return project.Project{}, err
	}

	if exists {
		return project.Project{}, domainerrors.New(domainerrors.KindUserInput, "projectfs.Init", "project already initialized: "+s.manifestPath(), nil)
	}

	if crs == "" {
		crs = defaultCRS
	}

	err = validateCRS(crs)
	if err != nil {
		return project.Project{}, err
	}

	// The root and .noise/ are flushed like the manifest in them: a manifest on
	// disk is lost all the same when the directory that names it is not.
	err = atomicfile.MkdirAllSynced(s.controlDir(), 0o750)
	if err != nil {
		return project.Project{}, domainerrors.New(domainerrors.KindInternal, "projectfs.Init", "create project directory", err)
	}

	err = os.MkdirAll(s.runsDir(), 0o750)
	if err != nil {
		return project.Project{}, domainerrors.New(domainerrors.KindInternal, "projectfs.Init", "create runs directory", err)
	}

	err = os.MkdirAll(s.artifactsDir(), 0o750)
	if err != nil {
		return project.Project{}, domainerrors.New(domainerrors.KindInternal, "projectfs.Init", "create artifacts directory", err)
	}

	err = os.MkdirAll(s.logsDir(), 0o750)
	if err != nil {
		return project.Project{}, domainerrors.New(domainerrors.KindInternal, "projectfs.Init", "create logs directory", err)
	}

	if name == "" {
		name = filepath.Base(s.root)
	}

	now := time.Now().UTC()

	proj := project.Project{
		ManifestVersion: project.CurrentManifestVersion,
		ProjectID:       buildID("proj"),
		Name:            name,
		CRS:             crs,
		Storage: project.StorageConfig{
			Kind:  project.StorageKindJSONV1,
			Notes: "Phase 3 choice: JSON-only metadata; SQLite may be introduced later.",
		},
		Scenarios: []project.Scenario{
			{
				ID:   defaultScenarioID,
				Name: "Default Scenario",
				Standard: project.StandardRef{
					ID:      "unassigned",
					Version: "v0",
					Profile: defaultStandardProfile,
				},
				CreatedAt: now,
			},
		},
		Runs:      make([]project.Run, 0),
		Artifacts: make([]project.ArtifactRef, 0),
		Migrations: project.MigrationState{
			CurrentVersion:         project.CurrentManifestVersion,
			LatestSupportedVersion: project.CurrentManifestVersion,
			History:                make([]project.MigrationRecord, 0),
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	err = s.Save(proj)
	if err != nil {
		return project.Project{}, err
	}

	return proj, nil
}

// validateCRS refuses text that names no CRS a new project could be in. An EPSG
// code this build has no transform for is accepted, and so is a WKT identifier:
// a project can compute in either as long as nothing has to be transformed.
func validateCRS(crs string) error {
	const hint = "expected EPSG:<code> or WKT:<definition>"

	parsed, err := geo.ParseCRS(crs)
	if err != nil {
		return domainerrors.New(domainerrors.KindUserInput, "projectfs.Init", fmt.Sprintf("invalid project CRS %q (%s)", crs, hint), err)
	}

	if strings.HasPrefix(parsed.ID, "EPSG:") && parsed.EPSGCode() <= 0 {
		return domainerrors.New(domainerrors.KindUserInput, "projectfs.Init", fmt.Sprintf("invalid project CRS %q (an EPSG code is a positive number)", crs), nil)
	}

	return nil
}

// Load reads and decodes the project manifest.
func (s Store) Load() (project.Project, error) {
	payload, err := os.ReadFile(s.manifestPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return project.Project{}, domainerrors.New(domainerrors.KindNotFound, "projectfs.Load", fmt.Sprintf("project is not initialized (%s missing)", s.manifestPath()), domainerrors.Mark(err, ErrNotInitialized))
		}

		return project.Project{}, domainerrors.New(domainerrors.KindInternal, "projectfs.Load", "read project manifest", err)
	}

	var proj project.Project

	err = json.Unmarshal(payload, &proj)
	if err != nil {
		return project.Project{}, domainerrors.New(domainerrors.KindValidation, "projectfs.Load", "decode project manifest", domainerrors.Mark(err, ErrManifestDamaged))
	}

	if proj.ManifestVersion <= 0 {
		return project.Project{}, domainerrors.Mark(domainerrors.New(domainerrors.KindValidation, "projectfs.Load", "manifest version must be set", nil), ErrManifestDamaged)
	}

	return proj, nil
}

// Save writes the project manifest atomically, and flushes it to disk: no run can
// recompute it.
func (s Store) Save(proj project.Project) error {
	proj.UpdatedAt = time.Now().UTC()

	serialized, err := jsonio.Marshal(proj)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.Save", "encode project manifest", err)
	}

	err = os.MkdirAll(filepath.Dir(s.manifestPath()), 0o750)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.Save", "create manifest directory", err)
	}

	err = atomicfile.WriteFileSynced(s.manifestPath(), serialized)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.Save", "replace project manifest", err)
	}

	return nil
}

// CreateRun appends a run entry, creates a log file, and writes a provenance manifest.
//
// The whole of it holds LockManifest: the load, the id check and the save are
// one read-modify-write, and a concurrent one in another process must not
// save in between.
func (s Store) CreateRun(spec CreateRunSpec) (project.Run, project.ProvenanceManifest, error) {
	unlock, err := s.LockManifest()
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}
	defer unlock()

	proj, err := s.Load()
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	scenarioID := spec.ScenarioID
	if scenarioID == "" {
		scenarioID = defaultScenarioID
	}

	scenario, ok := findScenarioByID(proj.Scenarios, scenarioID)
	if !ok {
		return project.Run{}, project.ProvenanceManifest{}, domainerrors.New(domainerrors.KindUserInput, "projectfs.CreateRun", fmt.Sprintf("scenario %q does not exist", scenarioID), nil)
	}

	std := spec.Standard
	if std.ID == "" {
		std = scenario.Standard
	}

	if std.ID == "" || std.ID == "unassigned" {
		return project.Run{}, project.ProvenanceManifest{}, domainerrors.New(domainerrors.KindUserInput, "projectfs.CreateRun", "standard ID is required", nil)
	}

	if std.Version == "" {
		std.Version = "v0"
	}

	if std.Profile == "" {
		std.Profile = defaultStandardProfile
	}

	err = claimRunID(proj, &spec)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	return s.persistRun(proj, spec, scenarioID, std)
}

// NewRunID mints a run identifier of the form CreateRun would mint itself, for
// a caller that has to name the run before it exists.
func NewRunID() string {
	return buildID("run")
}

// claimRunID settles the id a new run is recorded under: the caller's, once it
// is known to be a well-formed id that names no run already in the manifest,
// or a fresh one.
//
// The caller's id arrives on a command line, so it is validated before it is
// joined to a path, exactly as a delete request's is. A duplicate is refused
// rather than overwritten: two rows under one id would make every run-scoped
// endpoint answer about whichever it found first.
func claimRunID(proj project.Project, spec *CreateRunSpec) error {
	if spec.RunID == "" {
		spec.RunID = buildID("run")

		return nil
	}

	err := validateRunID("projectfs.CreateRun", spec.RunID)
	if err != nil {
		return err
	}

	if _, exists := RunIDs(proj)[spec.RunID]; exists {
		return domainerrors.New(domainerrors.KindUserInput, "projectfs.CreateRun",
			fmt.Sprintf("run %q already exists", spec.RunID), nil)
	}

	return nil
}

// MergeRunProvenanceMetadata merges extra metadata into an existing run's
// provenance manifest.
//
// Some provenance facts only become knowable after the run's model has been
// read — which engine a standard resolved to, for instance — and CreateRun runs
// before that. Rather than let the manifest assert a guess, the run pipeline
// leaves those keys out at creation and merges them here once resolved.
// Existing keys are overwritten; nothing else in the manifest is touched.
func (s Store) MergeRunProvenanceMetadata(runID string, extra map[string]string) error {
	if len(extra) == 0 {
		return nil
	}

	provRelPath := filepath.ToSlash(filepath.Join(".noise", "runs", runID, "provenance.json"))
	provPath := filepath.Join(s.root, filepath.FromSlash(provRelPath))

	payload, err := os.ReadFile(provPath)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.MergeRunProvenanceMetadata", "read run provenance", err)
	}

	var provenance project.ProvenanceManifest

	err = json.Unmarshal(payload, &provenance)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.MergeRunProvenanceMetadata", "decode run provenance", err)
	}

	if provenance.Metadata == nil {
		provenance.Metadata = make(map[string]string, len(extra))
	}

	maps.Copy(provenance.Metadata, extra)

	return writeJSONFile(provPath, provenance)
}

// MCPAuditLogPath is where `aconiq mcp` appends one line per state-changing
// tool call. The store only names the path, so the file sits with the
// project's other logs and moves with the project.
func (s Store) MCPAuditLogPath() string {
	return filepath.Join(s.logsDir(), "mcp-audit.jsonl")
}

func (s Store) persistRun(proj project.Project, spec CreateRunSpec, scenarioID string, std project.StandardRef) (project.Run, project.ProvenanceManifest, error) {
	now := time.Now().UTC()
	runID := spec.RunID
	runDir := filepath.Join(s.runsDir(), runID)

	err := os.MkdirAll(runDir, 0o750)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, domainerrors.New(domainerrors.KindInternal, "projectfs.CreateRun", "create run directory", err)
	}

	status := spec.Status
	if status == "" {
		status = project.RunStatusCompleted
	}

	logRelPath := filepath.ToSlash(filepath.Join(".noise", "runs", runID, "run.log"))
	provRelPath := filepath.ToSlash(filepath.Join(".noise", "runs", runID, "provenance.json"))

	err = writeRunLog(filepath.Join(s.root, filepath.FromSlash(logRelPath)), spec.LogLines)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	inputHashes, err := s.hashInputs(spec.InputPaths, spec.InputHashes)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	provenance := project.ProvenanceManifest{
		RunID:         runID,
		ScenarioID:    scenarioID,
		Standard:      std,
		ReceiverMode:  spec.ReceiverMode,
		ReceiverSetID: spec.ReceiverSetID,
		Parameters:    cloneStringMap(spec.Parameters),
		Metadata:      cloneStringMap(spec.Metadata),
		StandardData:  cloneStandardData(spec.StandardData),
		InputHashes:   inputHashes,
		GeneratedAt:   now,
		ToolName:      buildinfo.Name,
		ToolVersion:   buildinfo.Version(),
		ToolCommit:    buildinfo.Commit(),
		ToolBuildDate: buildinfo.Date(),
	}

	err = writeJSONFile(filepath.Join(s.root, filepath.FromSlash(provRelPath)), provenance)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	run := project.Run{
		ID:             runID,
		ScenarioID:     scenarioID,
		Standard:       std,
		ReceiverMode:   spec.ReceiverMode,
		ReceiverSetID:  spec.ReceiverSetID,
		Status:         status,
		LogPath:        logRelPath,
		ProvenancePath: provRelPath,
		StartedAt:      now,
		FinishedAt:     now,
	}

	proj.Runs = append(proj.Runs, run)

	err = s.Save(proj)
	if err != nil {
		return project.Run{}, project.ProvenanceManifest{}, err
	}

	provenance.ManifestPath = provRelPath

	return run, provenance, nil
}

func (s Store) controlDir() string {
	return filepath.Join(s.root, ".noise")
}

func (s Store) manifestPath() string {
	return filepath.Join(s.controlDir(), "project.json")
}

func (s Store) runsDir() string {
	return filepath.Join(s.controlDir(), "runs")
}

func (s Store) artifactsDir() string {
	return filepath.Join(s.controlDir(), "artifacts")
}

func (s Store) logsDir() string {
	return filepath.Join(s.controlDir(), "logs")
}

// hashInputs hashes the files at paths and adds the known hashes, which the
// caller already has: a file among those is not read again, however its path is
// spelled.
func (s Store) hashInputs(paths []string, known map[string]string) (map[string]string, error) {
	resolved := make([]string, 0, len(paths))
	for _, p := range paths {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}

		resolved = append(resolved, trimmed)
	}

	slices.Sort(resolved)

	// The same input may be listed more than once; hash it once.
	resolved = slices.Compact(resolved)

	hashes := make(map[string]string, len(resolved)+len(known))
	knownFiles := make(map[string]bool, len(known))

	for p, sum := range known {
		hashes[filepath.ToSlash(p)] = sum
		knownFiles[s.absInputPath(p)] = true
	}

	for _, p := range resolved {
		absPath := s.absInputPath(p)
		if knownFiles[absPath] {
			continue
		}

		sum, err := hashFile(absPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, domainerrors.New(domainerrors.KindUserInput, "projectfs.hashInputs", "input file does not exist: "+p, err)
			}

			return nil, domainerrors.New(domainerrors.KindInternal, "projectfs.hashInputs", "read input file: "+p, err)
		}

		hashes[filepath.ToSlash(p)] = sum
	}

	return hashes, nil
}

// absInputPath returns the cleaned absolute path of an input, which may be
// given relative to the project root.
func (s Store) absInputPath(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}

	return filepath.Join(s.root, path)
}

// hashFile streams a file through SHA-256.
//
// Inputs are untrusted third-party files of unbounded size, so the content is
// never materialised in memory: a terrain raster or point cloud that happens to
// be larger than the available RAM must hash, not OOM.
func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		// Wrapped with %w so the caller's errors.Is(err, os.ErrNotExist)
		// classification still sees through. The caller adds the path.
		return "", fmt.Errorf("open input file: %w", err)
	}

	defer func() { _ = f.Close() }()

	h := sha256.New()

	_, err = io.Copy(h, f)
	if err != nil {
		return "", fmt.Errorf("read input file: %w", err)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeRunLog(path string, lines []string) error {
	if len(lines) == 0 {
		lines = []string{"run executed"}
	}

	text := strings.Join(lines, "\n") + "\n"

	// Replaced like every other run artifact, so `GET /runs/{id}/log` never
	// serves a prefix. appendRunLogNote stays an O_APPEND write: it adds one
	// line to a run that is already dead, and has no whole buffer to swap in.
	err := atomicfile.WriteFile(path, []byte(text))
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.writeRunLog", "write run log", err)
	}

	return nil
}

// writeJSONFile writes v to path atomically — temp file, then rename — the
// same way Save replaces the manifest. A reader that opens path while it is
// being rewritten (a `POST /runs` in flight behind a long-running server,
// reading the normalized model) sees the old file or the new one, never a
// truncated one, and a write that fails part-way leaves the old file in place.
//
// The messages name the file, not its location: they travel into HTTP error
// envelopes, and the absolute path belongs in the wrapped cause only.
func writeJSONFile(path string, v any) error {
	data, err := jsonio.Marshal(v)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.writeJSONFile", "encode json", err)
	}

	err = atomicfile.WriteFile(path, data)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "projectfs.writeJSONFile", "replace "+filepath.Base(path), err)
	}

	return nil
}

func findScenarioByID(scenarios []project.Scenario, id string) (project.Scenario, bool) {
	for _, s := range scenarios {
		if s.ID == id {
			return s, true
		}
	}

	return project.Scenario{}, false
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}

	out := make(map[string]string, len(in))
	maps.Copy(out, in)

	return out
}

func buildID(prefix string) string {
	buf := make([]byte, 6)
	{
		_, err := rand.Read(buf)
		if err != nil {
			return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
		}
	}

	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(buf))
}

// cloneStandardData deep-copies the standard-data digest so a later mutation of
// the caller's spec cannot reach the persisted manifest. A module carrying no
// coefficient data yields no record at all rather than an empty one.
func cloneStandardData(ref project.StandardDataRef) *project.StandardDataRef {
	if ref.IsZero() {
		return nil
	}

	cloned := ref
	cloned.Tables = append([]project.StandardDataTableRef(nil), ref.Tables...)

	return &cloned
}
