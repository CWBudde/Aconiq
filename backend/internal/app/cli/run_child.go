package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/spf13/cobra"
)

// runChildCommand is `aconiq run --child`, the process `aconiq serve` computes
// a run or an estimate in: a run.ChildRequest on stdin, a run.ChildResponse on
// stdout.
//
// A failure is both answered and returned, so it is logged and sets the exit
// status as any command's does.
func runChildCommand(cmd *cobra.Command, a *app) error {
	response, err := answerChildRequest(cmd.Context(), a, cmd.InOrStdin())
	if err != nil {
		response = run.ChildResponse{Error: run.NewChildError(err)}
	}

	writeErr := writeCommandOutput(cmd.OutOrStdout(), true, response)
	if writeErr != nil && err == nil {
		return writeErr
	}

	return err
}

func answerChildRequest(ctx context.Context, a *app, stdin io.Reader) (run.ChildResponse, error) {
	request, err := run.DecodeChildRequest(stdin)
	if err != nil {
		return run.ChildResponse{}, fmt.Errorf("%w", err)
	}

	request.Run.CacheDir = a.Config.CacheDir

	resolved, err := run.Resolve(request.Run)
	if err != nil {
		return run.ChildResponse{}, fmt.Errorf("%w", err)
	}

	store, err := projectfs.New(a.Config.ProjectPath)
	if err != nil {
		return run.ChildResponse{}, fmt.Errorf("open project %s: %w", a.Config.ProjectPath, err)
	}

	if request.Estimate {
		estimate, err := run.Estimate(ctx, store, resolved, runestimate.DefaultBudget)
		if err != nil {
			return run.ChildResponse{}, fmt.Errorf("%w", err)
		}

		encoded, err := json.Marshal(estimate)
		if err != nil {
			return run.ChildResponse{}, fmt.Errorf("encode estimate: %w", err)
		}

		return run.ChildResponse{Estimate: encoded}, nil
	}

	result, err := run.Execute(ctx, store, resolved)
	if err != nil {
		return run.ChildResponse{}, fmt.Errorf("%w", err)
	}

	logRunCompleted(a.Logger, result)

	return run.ChildResponse{Result: &result}, nil
}
