package httpv1

// POST /api/v1/runs/estimate: what a run would cost in time, before it is
// started.
//
// # Why a child process, as a run is
//
// The estimate is computed in a child, spawned the way newCLIProcessRunExecutor
// spawns one for a run, rather than by a call from this process. Two
// reasons, in order of weight:
//
//   - Memory. A probe prepares the scene a run prepares, and on a city extract
//     that is the better part of a gigabyte held for a few seconds. In a child
//     it is returned when the child exits; in `aconiq serve` it would be heap
//     the server keeps.
//   - Consistency with run creation, for which the child process is already
//     the one way a request reaches the compute code.
//
// Unlike a run, an estimate is answered synchronously and writes nothing: the
// child creates no run row, so there is nothing for the run supervisor to
// track or settle. Its context is the request's, and the server takes one
// estimate at a time: a client that gives up — the run dialog cancels a stale
// estimate whenever a setting changes — or a newer estimate kills the child.

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/aconiq/backend/internal/app/run"
)

// estimateExecutor prices one run request and returns the estimate JSON.
type estimateExecutor func(ctx context.Context, req createRunRequest) (json.RawMessage, error)

// estimateKillGrace bounds how long a killed estimate's output is drained.
const estimateKillGrace = time.Second

// estimateSlot is the one estimate this server computes at a time.
//
// The run dialog asks again whenever a setting changes, and the probe it
// starts holds the machine's cores' worth of attention for seconds and a
// city scene's worth of memory. Two at once would each measure a machine the
// other is loading, so a new estimate cancels the one in flight — whose
// answer was about to be stale anyway — rather than queueing behind it.
type estimateSlot struct {
	mu         sync.Mutex
	generation uint64
	cancel     context.CancelFunc
}

// claim cancels the estimate in flight, if any, and returns the context the
// new one runs under and its release.
func (s *estimateSlot) claim(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cancel != nil {
		s.cancel()
	}

	s.generation++
	generation := s.generation
	s.cancel = cancel

	return ctx, func() {
		cancel()

		s.mu.Lock()
		defer s.mu.Unlock()

		if s.generation == generation {
			s.cancel = nil
		}
	}
}

// useChildProcessExecutors gives the handler the `aconiq` child-process
// executors it was not given one of: the production path, which tests replace.
func useChildProcessExecutors(h *Handler, projectRoot string) {
	if h.estimateExecutor == nil {
		h.estimateExecutor = newCLIProcessEstimateExecutor(projectRoot)
	}

	if h.runExecutor == nil {
		h.runExecutor = newCLIProcessRunExecutor(projectRoot)
	}
}

func newCLIProcessEstimateExecutor(projectRoot string) estimateExecutor {
	return func(ctx context.Context, req createRunRequest) (json.RawMessage, error) {
		executable, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("resolve executable: %w", err)
		}

		cmd := newRunProcess(ctx, executable, childCommandArgs(projectRoot))

		// Killed rather than interrupted, and not waited for: an estimate
		// writes nothing, so there is no record for a grace period to let it
		// finish. WaitDelay only bounds how long its output pipes are drained.
		cmd.Cancel = func() error {
			err := cmd.Process.Kill()
			if err != nil && !stderrors.Is(err, os.ErrProcessDone) {
				return fmt.Errorf("kill estimate process: %w", err)
			}

			return nil
		}
		cmd.WaitDelay = estimateKillGrace

		return awaitEstimateProcess(cmd, childRunRequest(req))
	}
}

// awaitEstimateProcess has a prepared child price a run and returns the
// estimate it answered with.
func awaitEstimateProcess(cmd *exec.Cmd, request run.Request) (json.RawMessage, error) {
	response, err := awaitChild(cmd, run.ChildRequest{Run: request, Estimate: true}, "httpv1.estimateExecutor", "estimate run")
	if err != nil {
		return nil, err
	}

	if len(response.Estimate) == 0 {
		return nil, stderrors.New("estimate run: the child answered without an estimate")
	}

	return response.Estimate, nil
}

func (h Handler) handleRunEstimate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, apiError{
			Code:    errorCodeMethodNotAllowed,
			Message: fmt.Sprintf("method %s is not allowed for %s", r.Method, r.URL.Path),
		})

		return
	}

	var req createRunRequest

	if !decodeJSONBody(w, r, maxRunCreateBodyBytes, &req) {
		return
	}

	err := req.validate()
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: err.Error(),
		})

		return
	}

	// The same gate a run passes: an estimate of a run that would be refused
	// is not an answer to anything.
	if gateErr, blocked := h.experimentalOptInGate(req); blocked {
		writeAPIError(w, http.StatusBadRequest, gateErr)

		return
	}

	_, err = h.store.Load()
	if err != nil {
		writeDomainError(w, err)

		return
	}

	ctx, release := h.estimates.claim(r.Context())
	defer release()

	estimate, err := h.estimateExecutor(ctx, req)
	if err != nil {
		// Cancelled while its own client was still there: a newer estimate
		// took the slot.
		if ctx.Err() != nil && r.Context().Err() == nil {
			writeAPIError(w, http.StatusConflict, apiError{
				Code:    errorCodeEstimateSuperseded,
				Message: "a newer estimate replaced this one before it finished",
			})

			return
		}

		writeRunCreateError(w, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(estimate)
}
