package httpv1

// The `aconiq run` subprocess: how a run request reaches it and its answer comes
// back (run.ChildRequest, run.ChildResponse), and how the process is launched,
// interrupted and waited on.
//
// It sits beside handler.go rather than in it because it is the one place the
// API leaves its own process, and because the handler file is at its length
// limit.

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

func newCLIProcessRunExecutor(projectRoot string) runExecutor {
	return func(ctx context.Context, runID string, req createRunRequest) error {
		executable, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable: %w", err)
		}

		request := childRunRequest(req)
		request.RunID = runID

		return awaitRunProcess(newRunProcess(ctx, executable, childCommandArgs(projectRoot)), request)
	}
}

// childCommandArgs is argv of the child process. It holds nothing of a client's
// request: that goes to the child's stdin.
func childCommandArgs(projectRoot string) []string {
	return []string{"--project", projectRoot, "--json", "run", "--" + run.ChildFlag}
}

// childRunRequest is the run a validated request asks for. A field the client
// left out keeps the run's own default.
func childRunRequest(req createRunRequest) run.Request {
	request := run.NewRequest()

	for _, field := range []struct {
		target *string
		value  string
	}{
		{&request.ScenarioID, req.ScenarioID},
		{&request.StandardID, req.StandardID},
		{&request.StandardVersion, req.StandardVersion},
		{&request.StandardProfile, req.StandardProfile},
		{&request.ModelPath, req.ModelPath},
		{&request.ReceiverMode, req.ReceiverMode},
	} {
		if field.value != "" {
			*field.target = field.value
		}
	}

	request.Params = req.Params
	request.InputPaths = req.InputPaths
	request.Experimental = req.Experimental
	request.Facade.Buildings = req.FacadeBuildings
	request.Facade.IncludeCourtyard = req.FacadeIncludeCourtyard
	request.Facade.AllowUnconfirmed = req.AllowUnconfirmed

	if req.FacadeSpacingM != nil {
		request.Facade.SpacingM = *req.FacadeSpacingM
		request.Facade.SpacingSet = true
	}

	return request
}

// awaitRunProcess has a prepared child compute a run, to its end. What the run
// left behind the server reads from the project, not from the answer.
func awaitRunProcess(cmd *exec.Cmd, request run.Request) error {
	response, err := awaitChild(cmd, run.ChildRequest{Run: request}, "httpv1.runExecutor", "execute run command")
	if err != nil {
		return err
	}

	if response.Result == nil {
		return stderrors.New("execute run command: the child answered without a result")
	}

	return nil
}

// maxChildResponseBytes bounds the child's stdout. A response is a few
// kilobytes; one that is not has stopped being one.
const maxChildResponseBytes = 1 << 20

// awaitChild sends a prepared child its request, runs it to its end and returns
// its answer. An answer that is an error comes back as one: a user error in the
// child's own words when it refused the request, otherwise an error behind
// prefix.
func awaitChild(cmd *exec.Cmd, request run.ChildRequest, op string, prefix string) (run.ChildResponse, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return run.ChildResponse{}, fmt.Errorf("%s: encode request: %w", prefix, err)
	}

	stdout := headBuffer{limit: maxChildResponseBytes}

	var stderr tailBuffer

	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	exitErr := cmd.Run()

	output, overflowed := stdout.Bytes()
	response, decodeErr := run.DecodeChildResponse(bytes.NewReader(output))

	if overflowed {
		decodeErr = fmt.Errorf("the response is longer than %d bytes", maxChildResponseBytes)
	}

	if decodeErr == nil && response.Error != nil {
		if response.Error.IsUserError() {
			if cause := response.Error.Cause(); cause != nil {
				return run.ChildResponse{}, domainerrors.Mark(domainerrors.New(response.Error.Kind, op, response.Error.Message, exitErr), cause)
			}

			// Any other refusal is about the request, whatever its own kind.
			return run.ChildResponse{}, domainerrors.New(domainerrors.KindUserInput, op, response.Error.Message, exitErr)
		}

		return run.ChildResponse{}, fmt.Errorf("%s: %s", prefix, response.Error.Message)
	}

	// The child ended without saying why: killed, panicked, or never got as far
	// as reading the request.
	if exitErr != nil {
		reason := childLastWords(stderr.Bytes())
		if reason == "" {
			reason = exitErr.Error()
		}

		return run.ChildResponse{}, fmt.Errorf("%s: %s", prefix, reason)
	}

	if decodeErr != nil {
		return run.ChildResponse{}, fmt.Errorf("%s: read the child's response: %w", prefix, decodeErr)
	}

	return response, nil
}

// runInterruptGrace is how long an interrupted `aconiq run` child has to record
// its own run as failed before it is killed. RLS-19 stops before its next
// Teilstück and the other standards before their next receiver, so this
// bounds that much work plus the manifest write; a child still busy after it
// is killed, and the server closes its row instead (settleRun).
const runInterruptGrace = 10 * time.Second

// newRunProcess prepares the `aconiq run` child for one run.
//
// When ctx ends — a client cancelled the run, or the server is shutting down —
// the child is interrupted rather than killed, which is what
// exec.CommandContext would do by default. On SIGINT `aconiq run` stops at its
// next context check and records its run as failed itself, with "run cancelled" in its
// log; a killed child leaves its row reading "running" for settleRun to close.
// Only a child still running runInterruptGrace later is killed.
func newRunProcess(ctx context.Context, executable string, args []string) *exec.Cmd {
	// No client's request reaches argv: executable is this program's own path,
	// and args are constants and the project the server was started on
	// (childCommandArgs). There is no shell either.
	//nolint:gosec // argv holds nothing of a request
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Cancel = func() error {
		return interruptProcess(cmd.Process)
	}
	cmd.WaitDelay = runInterruptGrace

	return cmd
}

// interruptProcess asks a process to stop. Where a process cannot be sent
// os.Interrupt — Windows — it is killed instead, which is the behaviour
// before interrupting existed.
func interruptProcess(process *os.Process) error {
	err := process.Signal(os.Interrupt)
	if err == nil || stderrors.Is(err, os.ErrProcessDone) {
		return nil
	}

	err = process.Kill()
	if err != nil {
		return fmt.Errorf("kill run process: %w", err)
	}

	return nil
}
