package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/aconiq/backend/internal/atomicfile"
	"github.com/aconiq/backend/internal/jsonio"
	"github.com/aconiq/backend/internal/standards/dummy/freefield"
)

// Runner executes chunked compute runs.
type Runner struct {
	progress ProgressSink

	// now, stateWriteInterval and writeState are seams for tests: a nil or
	// zero value selects time.Now, defaultRunStateWriteInterval and
	// writeRunState. They let a test freeze the clock that throttles the
	// run-state.json progress writes, and count or fail those writes, without
	// sleeping.
	now                func() time.Time
	stateWriteInterval time.Duration
	writeState         func(path string, state RunState) error
}

// defaultRunStateWriteInterval bounds how often run-state.json is rewritten
// while chunks complete. Every rewrite is an encode plus an atomic file
// replacement; on a 1 M-receiver raster at the default chunk size that was
// ~7 800 synchronous writes. A reader polling the file for progress loses
// nothing it could see at a quarter-second resolution.
const defaultRunStateWriteInterval = 250 * time.Millisecond

// Bumped to v3 when the resolved standard entered the key, and to v4 when the
// source-index cell size left it (the index it sized was built and thrown
// away). Changing the payload already changes every hash, so a bump buys no
// invalidation - it buys a greppable reason why every existing shared-chunks
// entry went cold. v5 is the other kind: the key names no code, so a fix that
// moves levels for the same inputs - the paths a facade receiver no longer
// hears through buildings (PLAN.md §1.9) - must bump it, or a run is served
// the old levels. v6 is the same kind: RLS-19 shields a mirrored path along
// its legs. So is v7: the own facade no longer shields an RLS-19 receiver that
// is linked to it and lies slightly behind it. And v8: Schall 03 finds every
// reflected path of two and three bounces and no other, and shields it along its
// legs. And v9: Schall 03 adds up the ways over and round the obstacles on a path,
// pulls the latter round all of them together, and counts an obstacle only where
// it is wider than the wavelength. And v10: Schall 03 lowers a low noise wall
// near the track by 30 percent of its height above the rail (Nr. 6.5). And v11:
// an RLS-19 run leaves a rail source out, and a NaN DTM cell is no height (and
// the terrain gap fixes of #165, which did not bump it). And v12: Schall 03
// moves a linked receiver just behind its facade onto the facade. And v13:
// Schall 03 finds the exact way round a pocket, per winding class. And v14:
// Schall 03 counts an obstacle below the sight line (Nr. 6.5, z < 0). And v15:
// Schall 03 keeps a corner the path goes on behind, and drops a last bounce at
// the receiver. And v16: RLS-19 moves a linked receiver just behind its facade
// onto the facade, as Schall 03 does since v12.
const chunkCacheFormatVersion = "engine-chunk-v16"

func NewRunner(progress ProgressSink) *Runner {
	return &Runner{progress: progress}
}

func (r *Runner) Run(ctx context.Context, cfg RunConfig) (RunOutput, error) {
	cfg = normalizeConfig(cfg)

	err := validateConfig(cfg)
	if err != nil {
		return RunOutput{}, err
	}

	return r.executeRun(ctx, cfg)
}

func (r *Runner) executeRun(ctx context.Context, cfg RunConfig) (RunOutput, error) {
	var err error

	execution, err := r.prepareRunExecution(ctx, cfg)
	if err != nil {
		return RunOutput{}, err
	}

	startedAt := execution.startedAt
	totalChunks := execution.totalChunks
	received := execution.received
	usedCached := execution.usedCached
	outputPath := execution.outputPath
	statePath := execution.statePath

	r.emit(cfg.RunID, "reduce", "start", -1, len(received), totalChunks)
	results := reduceDeterministic(received)

	hash, err := hashResults(results)
	if err != nil {
		return RunOutput{}, err
	}

	r.emit(cfg.RunID, "reduce", "done", -1, len(received), totalChunks)

	finishedAt := time.Now().UTC()
	output := RunOutput{
		RunID:            cfg.RunID,
		Status:           RunStateCompleted,
		StartedAt:        startedAt,
		FinishedAt:       finishedAt,
		Results:          results,
		OutputHash:       hash,
		TotalChunks:      totalChunks,
		UsedCachedChunks: usedCached,
		Metadata: map[string]any{
			"workers":      cfg.Workers,
			"chunk_size":   cfg.ChunkSize,
			"determinism":  cfg.DeterminismTag,
			"source_count": len(cfg.Sources),
		},
	}

	r.emit(cfg.RunID, "persist", "start", -1, len(received), totalChunks)

	err = writeJSONFile(outputPath, output)
	if err != nil {
		return RunOutput{}, err
	}

	err = r.persistRunState(statePath, RunState{
		RunID:           cfg.RunID,
		Status:          RunStateCompleted,
		UpdatedAt:       finishedAt,
		TotalChunks:     totalChunks,
		CompletedChunks: totalChunks,
		Message:         "persisted",
	})
	if err != nil {
		return RunOutput{}, err
	}

	r.emit(cfg.RunID, "persist", "done", -1, len(received), totalChunks)

	err = pruneRunCacheDirs(cfg.CacheDir, cfg.RunID, cfg.RunCacheKeepLast)
	if err != nil {
		return RunOutput{}, err
	}

	return output, nil
}

type runExecution struct {
	startedAt    time.Time
	runChunksDir string
	outputPath   string
	statePath    string
	received     map[int][]ReceiverResult
	usedCached   int
	totalChunks  int
}

func (r *Runner) prepareRunExecution(ctx context.Context, cfg RunConfig) (runExecution, error) {
	startedAt := time.Now().UTC()
	runDir := filepath.Join(cfg.CacheDir, cfg.RunID)
	runChunksDir := filepath.Join(runDir, "chunks")
	sharedChunksDir := filepath.Join(cfg.CacheDir, "shared-chunks")
	outputPath := filepath.Join(runDir, "run-output.json")
	statePath := filepath.Join(runDir, "run-state.json")

	err := os.MkdirAll(runChunksDir, 0o750)
	if err != nil {
		return runExecution{}, fmt.Errorf("create run cache directory: %w", err)
	}

	err = os.MkdirAll(sharedChunksDir, 0o750)
	if err != nil {
		return runExecution{}, fmt.Errorf("create shared chunk cache directory: %w", err)
	}

	r.emit(cfg.RunID, "load", "start", -1, 0, 0)

	err = r.persistRunState(statePath, RunState{
		RunID:           cfg.RunID,
		Status:          RunStateRunning,
		UpdatedAt:       r.clock(),
		TotalChunks:     0,
		CompletedChunks: 0,
		Message:         "load",
	})
	if err != nil {
		return runExecution{}, err
	}

	r.emit(cfg.RunID, "load", "done", -1, 0, 0)

	// prepare converts the sources into the kernel's own model, once for the
	// whole run. It used to build a source spatial index here and discard it:
	// the freefield kernel sums every source into every receiver with no
	// distance cutoff, so there is nothing an index could prune without
	// moving levels.
	r.emit(cfg.RunID, "prepare", "start", -1, 0, 0)
	ffSources := convertSourcesToFreefield(cfg.Sources)
	r.emit(cfg.RunID, "prepare", "done", -1, 0, 0)

	r.emit(cfg.RunID, "chunk", "start", -1, 0, 0)
	chunks := chunkReceivers(cfg.Receivers, cfg.ChunkSize)
	totalChunks := len(chunks)

	err = r.persistRunState(statePath, RunState{
		RunID:           cfg.RunID,
		Status:          RunStateRunning,
		UpdatedAt:       r.clock(),
		TotalChunks:     totalChunks,
		CompletedChunks: 0,
		Message:         "chunk",
	})
	if err != nil {
		return runExecution{}, err
	}

	r.emit(cfg.RunID, "chunk", "done", -1, 0, totalChunks)

	r.emit(cfg.RunID, "compute", "start", -1, 0, totalChunks)

	received, usedCached, err := r.computeChunks(ctx, cfg, chunks, ffSources, runChunksDir, sharedChunksDir, statePath)
	if err != nil {
		return runExecution{}, r.handleRunComputeError(cfg, runChunksDir, statePath, received, totalChunks, err)
	}

	r.emit(cfg.RunID, "compute", "done", -1, len(received), totalChunks)

	return runExecution{
		startedAt:    startedAt,
		runChunksDir: runChunksDir,
		outputPath:   outputPath,
		statePath:    statePath,
		received:     received,
		usedCached:   usedCached,
		totalChunks:  totalChunks,
	}, nil
}

func (r *Runner) handleRunComputeError(
	cfg RunConfig,
	runChunksDir string,
	statePath string,
	received map[int][]ReceiverResult,
	totalChunks int,
	err error,
) error {
	// The terminal state write is not best-effort: a run-state.json left at
	// "running" misreports the run to every reader. Its error is joined to
	// the one the run already returns, which stays first so errors.Is on
	// context.Canceled keeps working for callers.
	if errors.Is(err, context.Canceled) {
		_ = cleanupTmpFiles(runChunksDir)
		stateErr := r.persistRunState(statePath, RunState{
			RunID:           cfg.RunID,
			Status:          RunStateCanceled,
			UpdatedAt:       r.clock(),
			TotalChunks:     totalChunks,
			CompletedChunks: len(received),
			Message:         "canceled",
		})
		r.emit(cfg.RunID, "compute", "canceled", -1, len(received), totalChunks)

		return errors.Join(context.Canceled, stateErr)
	}

	_ = cleanupTmpFiles(runChunksDir)
	stateErr := r.persistRunState(statePath, RunState{
		RunID:           cfg.RunID,
		Status:          RunStateFailed,
		UpdatedAt:       r.clock(),
		TotalChunks:     totalChunks,
		CompletedChunks: len(received),
		Message:         err.Error(),
	})

	return errors.Join(err, stateErr)
}

func normalizeConfig(cfg RunConfig) RunConfig {
	if cfg.Workers <= 0 {
		cfg.Workers = max(runtime.NumCPU(), 1)
	}

	if cfg.ChunkSize <= 0 {
		cfg.ChunkSize = 128
	}

	if cfg.RunCacheKeepLast <= 0 {
		cfg.RunCacheKeepLast = 20
	}

	return cfg
}

func validateConfig(cfg RunConfig) error {
	if cfg.RunID == "" {
		return errors.New("engine run_id is required")
	}

	if cfg.CacheDir == "" {
		return errors.New("engine cache_dir is required")
	}

	if len(cfg.Receivers) == 0 {
		return errors.New("engine requires at least one receiver")
	}

	if len(cfg.Sources) == 0 {
		return errors.New("engine requires at least one source")
	}

	for _, receiver := range cfg.Receivers {
		if receiver.ID == "" || !receiver.Point.IsFinite() {
			return errors.New("invalid receiver in input")
		}
	}

	for _, source := range cfg.Sources {
		if source.ID == "" || !source.Point.IsFinite() || math.IsNaN(source.Emission) || math.IsInf(source.Emission, 0) {
			return errors.New("invalid source in input")
		}
	}

	return nil
}

type receiverChunk struct {
	Index     int
	Receivers []Receiver
}

func chunkReceivers(receivers []Receiver, chunkSize int) []receiverChunk {
	chunks := make([]receiverChunk, 0, (len(receivers)+chunkSize-1)/chunkSize)
	for start, index := 0, 0; start < len(receivers); start, index = start+chunkSize, index+1 {
		end := min(start+chunkSize, len(receivers))

		receiverCopy := append([]Receiver(nil), receivers[start:end]...)
		chunks = append(chunks, receiverChunk{Index: index, Receivers: receiverCopy})
	}

	return chunks
}

type chunkComputeResult struct {
	chunkIndex int
	results    []ReceiverResult
	fromCache  bool
	err        error
}

func (r *Runner) computeChunks(
	ctx context.Context,
	cfg RunConfig,
	chunks []receiverChunk,
	ffSources []freefield.Source,
	runChunksDir string,
	sharedChunksDir string,
	statePath string,
) (map[int][]ReceiverResult, int, error) {
	// computeCtx lets the result loop stop the workers on the first failure.
	// It is always cancelled before this function returns, and the result
	// channel is drained to completion, so no worker goroutine outlives the
	// call - a worker that kept running would still be writing chunk files
	// into the cache directory after Run has already reported the run as
	// canceled.
	computeCtx, cancelCompute := context.WithCancel(ctx)
	defer cancelCompute()

	jobs := make(chan receiverChunk)
	resultsCh := make(chan chunkComputeResult, len(chunks))

	workerCount := max(min(cfg.Workers, len(chunks)), 1)

	var wg sync.WaitGroup
	for range workerCount {
		wg.Go(func() {
			for chunk := range jobs {
				res, fromCache, err := computeOrLoadChunk(computeCtx, cfg, chunk, ffSources, runChunksDir, sharedChunksDir)
				resultsCh <- chunkComputeResult{chunkIndex: chunk.Index, results: res, fromCache: fromCache, err: err}

				if err != nil {
					return
				}
			}
		})
	}

	go func() {
		defer close(jobs)

		for _, chunk := range chunks {
			select {
			case <-computeCtx.Done():
				return
			case jobs <- chunk:
			}
		}
	}()

	go func() {
		wg.Wait()
		close(resultsCh)
	}()

	received, usedCached, firstErr := r.collectChunkResults(cfg, len(chunks), resultsCh, cancelCompute, statePath)
	if firstErr != nil {
		if errors.Is(firstErr, context.Canceled) {
			return received, usedCached, context.Canceled
		}

		return received, usedCached, firstErr
	}

	if ctx.Err() != nil {
		return received, usedCached, context.Canceled
	}

	return received, usedCached, nil
}

// collectChunkResults drains resultsCh to completion and returns the collected
// chunk results plus the first failure it saw.
//
// The channel is always drained fully, even after a failure: the workers must
// have finished before the caller returns, otherwise a cancelled run would
// still have goroutines writing chunk files into the cache directory. On the
// first failure the compute context is cancelled so that the remaining workers
// unwind promptly.
func (r *Runner) collectChunkResults(
	cfg RunConfig,
	totalChunks int,
	resultsCh <-chan chunkComputeResult,
	cancelCompute context.CancelFunc,
	statePath string,
) (map[int][]ReceiverResult, int, error) {
	received := make(map[int][]ReceiverResult, totalChunks)
	usedCached := 0
	completed := 0
	interval := r.runStateWriteInterval()
	lastStateWrite := r.clock()

	var firstErr error

	for result := range resultsCh {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err

				cancelCompute()
			}

			continue
		}

		if firstErr != nil {
			// Still unwinding: collect nothing more and do not advance the
			// persisted progress state.
			continue
		}

		received[result.chunkIndex] = result.results
		if result.fromCache {
			usedCached++
		}

		completed++
		r.emit(cfg.RunID, "compute", "chunk_done", result.chunkIndex, completed, totalChunks)

		// run-state.json is rewritten at most once per interval while chunks
		// complete, and always for the last one so a reader sees the compute
		// stage reach its total. These progress writes stay best-effort: a
		// failed one is superseded by the next, and the terminal write that
		// every path ends with is checked.
		now := r.clock()
		if completed == totalChunks || now.Sub(lastStateWrite) >= interval {
			lastStateWrite = now
			_ = r.persistRunState(statePath, RunState{
				RunID:           cfg.RunID,
				Status:          RunStateRunning,
				UpdatedAt:       now,
				TotalChunks:     totalChunks,
				CompletedChunks: completed,
				Message:         "compute",
			})
		}
	}

	return received, usedCached, firstErr
}

func computeOrLoadChunk(
	ctx context.Context,
	cfg RunConfig,
	chunk receiverChunk,
	ffSources []freefield.Source,
	runChunksDir string,
	sharedChunksDir string,
) ([]ReceiverResult, bool, error) {
	runCachePath := filepath.Join(runChunksDir, fmt.Sprintf("chunk-%06d.json", chunk.Index))

	sharedCachePath, err := sharedChunkCachePath(sharedChunksDir, cfg, chunk)
	if err != nil {
		return nil, false, err
	}

	if !cfg.DisableCache {
		cached, ok, err := readCachedChunk(runCachePath, sharedCachePath)
		if err != nil {
			return nil, false, err
		}

		if ok {
			return cached, true, nil
		}
	}

	results, err := computeChunkResults(ctx, cfg, chunk, ffSources)
	if err != nil {
		return nil, false, err
	}

	if !cfg.DisableCache {
		err = writeChunkCaches(runCachePath, sharedCachePath, results)
		if err != nil {
			return nil, false, err
		}
	}

	return results, false, nil
}

// readCachedChunk looks up the run-local cache first, then the shared cache. A shared
// cache hit is mirrored into the run-local cache, exactly as before.
func readCachedChunk(runCachePath string, sharedCachePath string) ([]ReceiverResult, bool, error) {
	cached, ok, err := readChunk(runCachePath)
	if err != nil {
		return nil, false, err
	}

	if ok {
		return cached, true, nil
	}

	cached, ok, err = readChunk(sharedCachePath)
	if err != nil {
		return nil, false, err
	}

	if ok {
		_ = writeChunk(runCachePath, cached)

		return cached, true, nil
	}

	return nil, false, nil
}

// computeChunkResults evaluates every receiver of a chunk in order.
func computeChunkResults(
	ctx context.Context,
	cfg RunConfig,
	chunk receiverChunk,
	ffSources []freefield.Source,
) ([]ReceiverResult, error) {
	results := make([]ReceiverResult, 0, len(chunk.Receivers))

	for _, receiver := range chunk.Receivers {
		select {
		case <-ctx.Done():
			return nil, context.Canceled
		default:
		}

		if cfg.ComputeDelay > 0 {
			select {
			case <-ctx.Done():
				return nil, context.Canceled
			case <-time.After(cfg.ComputeDelay):
			}
		}

		level := freefield.ComputeReceiverLevelDB(receiver.Point, ffSources)
		results = append(results, ReceiverResult{ReceiverID: receiver.ID, LevelDB: level})

		if cfg.OnReceiverComputed != nil {
			cfg.OnReceiverComputed(receiver.ID)
		}
	}

	return results, nil
}

// writeChunkCaches persists chunk results to the run-local and shared caches.
func writeChunkCaches(runCachePath string, sharedCachePath string, results []ReceiverResult) error {
	err := writeChunk(runCachePath, results)
	if err != nil {
		return err
	}

	return writeChunk(sharedCachePath, results)
}

func convertSourcesToFreefield(sources []Source) []freefield.Source {
	out := make([]freefield.Source, 0, len(sources))
	for _, source := range sources {
		out = append(out, freefield.Source{
			ID:         source.ID,
			Point:      source.Point,
			EmissionDB: source.Emission,
		})
	}

	return out
}

func reduceDeterministic(chunks map[int][]ReceiverResult) []ReceiverResult {
	indices := make([]int, 0, len(chunks))
	for idx := range chunks {
		indices = append(indices, idx)
	}

	sort.Ints(indices)

	total := 0
	for _, idx := range indices {
		total += len(chunks[idx])
	}

	merged := make([]ReceiverResult, 0, total)
	for _, idx := range indices {
		merged = append(merged, chunks[idx]...)
	}

	return merged
}

func hashResults(results []ReceiverResult) (string, error) {
	payload, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("marshal results for hash: %w", err)
	}

	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:]), nil
}

type chunkCacheKeyPayload struct {
	Version   string      `json:"version"`
	Standard  StandardKey `json:"standard"`
	Receivers []Receiver  `json:"receivers"`
	Sources   []Source    `json:"sources"`
}

func sharedChunkCachePath(sharedChunksDir string, cfg RunConfig, chunk receiverChunk) (string, error) {
	keyPayload := chunkCacheKeyPayload{
		Version:   chunkCacheFormatVersion,
		Standard:  cfg.StandardKey,
		Receivers: chunk.Receivers,
		Sources:   cfg.Sources,
	}

	encoded, err := json.Marshal(keyPayload)
	if err != nil {
		return "", fmt.Errorf("encode chunk cache key: %w", err)
	}

	sum := sha256.Sum256(encoded)
	key := hex.EncodeToString(sum[:])

	return filepath.Join(sharedChunksDir, key[:2], key+".json"), nil
}

func readChunk(path string) ([]ReceiverResult, bool, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}

		return nil, false, fmt.Errorf("read chunk cache %s: %w", path, err)
	}

	var results []ReceiverResult

	err = json.Unmarshal(payload, &results)
	if err != nil {
		return nil, false, fmt.Errorf("decode chunk cache %s: %w", path, err)
	}

	return results, true, nil
}

// writeChunk persists one chunk's results. A shared-chunks entry is keyed by
// content, so two runs computing the same chunk - in one process or in two -
// write the same path at the same time. Each writer gets its own temporary
// file from atomicfile, so both renames succeed and the survivor is one
// writer's whole file. The temporary name used to come from the clock, which
// two writers can read alike: they then shared one file, and the second rename
// failed because the first had already moved it.
func writeChunk(path string, results []ReceiverResult) error {
	return writeJSONFile(path, results)
}

func writeRunState(path string, state RunState) error {
	return writeJSONFile(path, state)
}

// writeJSONFile replaces path through atomicfile rather than rewriting it in
// place. run-state.json is rewritten after every chunk and is there to be read
// while the run is still going, and a chunk file may be read by a concurrent
// run the moment it appears; neither reader should find a truncated document.
func writeJSONFile(path string, value any) error {
	encoded, err := jsonio.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode json %s: %w", path, err)
	}

	err = os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}

	err = atomicfile.WriteFile(path, encoded)
	if err != nil {
		return fmt.Errorf("write json %s: %w", path, err)
	}

	return nil
}

// cleanupTmpFiles removes temporary files a writer left in root. atomicfile
// removes its own on every failure it returns, so what this finds is a write
// cut short by a crash. atomicfile names its files `<base>.<random>.tmp`, and
// the ".tmp" extension is all this matches on. It is only called on the run-local chunk directory,
// after every worker has returned - a temporary file removed under a writer
// still holding it would fail that writer's rename.
func cleanupTmpFiles(root string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("read tmp dir %s: %w", root, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if filepath.Ext(name) == ".tmp" {
			err := os.Remove(filepath.Join(root, name))
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove tmp file %s: %w", name, err)
			}
		}
	}

	return nil
}

func pruneRunCacheDirs(cacheRoot string, currentRunID string, keepLast int) error {
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("read cache root %s: %w", cacheRoot, err)
	}

	runIDs := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		if name == "bench" || name == "shared-chunks" {
			continue
		}

		runIDs = append(runIDs, name)
	}

	slices.Sort(runIDs)

	if len(runIDs) <= keepLast {
		return nil
	}

	for _, runID := range runIDs[:len(runIDs)-keepLast] {
		if runID == currentRunID {
			continue
		}

		path := filepath.Join(cacheRoot, runID)

		err := os.RemoveAll(path)
		if err != nil {
			return fmt.Errorf("remove stale run cache %s: %w", path, err)
		}
	}

	return nil
}

func (r *Runner) clock() time.Time {
	if r != nil && r.now != nil {
		return r.now().UTC()
	}

	return time.Now().UTC()
}

func (r *Runner) runStateWriteInterval() time.Duration {
	if r != nil && r.stateWriteInterval > 0 {
		return r.stateWriteInterval
	}

	return defaultRunStateWriteInterval
}

func (r *Runner) persistRunState(path string, state RunState) error {
	if r != nil && r.writeState != nil {
		return r.writeState(path, state)
	}

	return writeRunState(path, state)
}

func (r *Runner) emit(runID string, stage string, message string, chunkIndex int, completedChunks int, totalChunks int) {
	if r == nil || r.progress == nil {
		return
	}

	r.progress(ProgressEvent{
		Time:            time.Now().UTC(),
		RunID:           runID,
		Stage:           stage,
		Message:         message,
		ChunkIndex:      chunkIndex,
		CompletedChunks: completedChunks,
		TotalChunks:     totalChunks,
	})
}
