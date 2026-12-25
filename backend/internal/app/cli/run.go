package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/spf13/cobra"
)

// runCommandName is the command's name, and the "command" its JSON output
// reports.
const runCommandName = "run"

func newRunCommand(a *app) *cobra.Command {
	var (
		rawParams      []string
		cpuProfile     string
		memProfile     string
		estimate       bool
		estimateBudget time.Duration
		child          bool
	)

	// The flags write into the request, and take their defaults from it.
	req := run.NewRequest()

	cmd := &cobra.Command{
		Use:   runCommandName,
		Short: "Execute a run and persist result artifacts",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if child {
				return runChildCommand(cmd, a)
			}

			profiles, err := startRunProfiles(cpuProfile, memProfile)
			if err != nil {
				return err
			}

			// A spacing of 0 is refused by the generator, but an absent one
			// is refused here, naming the flag: there is no default.
			req.Facade.SpacingSet = cmd.Flags().Changed("facade-spacing-m")

			if estimate {
				err = runEstimateCommand(cmd, a, req, rawParams, estimateBudget)
			} else {
				err = runRunCommand(cmd, a, req, rawParams)
			}

			return finishRunProfiles(a.Logger, profiles, err)
		},
	}

	cmd.Flags().StringVar(&req.ScenarioID, "scenario", req.ScenarioID, "Scenario ID")
	cmd.Flags().StringVar(&req.StandardID, "standard", req.StandardID, "Standard identifier")
	cmd.Flags().StringVar(&req.StandardID, "standard-id", req.StandardID, "Deprecated alias for --standard")
	cmd.Flags().StringVar(&req.StandardVersion, "standard-version", "", "Standard version (defaults to standard default)")
	cmd.Flags().StringVar(&req.StandardProfile, "standard-profile", "", "Standard profile (defaults to version profile default)")
	cmd.Flags().StringVar(&req.ModelPath, "model", req.ModelPath, "Path to normalized GeoJSON model")
	cmd.Flags().StringVar(&req.ReceiverMode, "receiver-mode", req.ReceiverMode, "Receiver mode: auto-grid, custom or facade")
	cmd.Flags().StringArrayVar(&req.Facade.Buildings, "facade-building", nil, "Building whose facades carry receivers in receiver mode facade: a feature id, or \"<street> <number>\" as its addr:street and addr:housenumber spell it (repeatable)")
	cmd.Flags().Float64Var(&req.Facade.SpacingM, "facade-spacing-m", 0, "Station spacing along each facade in metres, required in receiver mode facade")
	cmd.Flags().BoolVar(&req.Facade.IncludeCourtyard, "facade-courtyard", false, "Also place facade receivers on courtyard facades")
	cmd.Flags().BoolVar(&req.Facade.AllowUnconfirmed, "allow-unconfirmed", false, "Run a normative standard over facade receivers that are proposed or have an assumed slab height, and over proposed sources, and record their counts")
	cmd.Flags().StringArrayVar(&rawParams, "param", nil, "Run parameter key=value (repeatable)")
	cmd.Flags().StringArrayVar(&req.InputPaths, "input", nil, "Input path to hash into provenance (repeatable)")
	cmd.Flags().BoolVar(&req.Experimental, "experimental", false, "Acknowledge that a scaffold-tier standard emits invented levels and run it anyway")
	cmd.Flags().IntVar(&req.Workers, "workers", 0, "Compute worker count (0 = one per available CPU)")
	cmd.Flags().BoolVar(&estimate, "estimate", false, "Report what the run would cost in time, from a short probe of its own kernel, and exit without creating a run")
	cmd.Flags().DurationVar(&estimateBudget, "estimate-budget", runestimate.DefaultBudget, "Wall-clock budget of the --estimate probe")
	cmd.Flags().StringVar(&cpuProfile, "cpuprofile", "", "Write a pprof CPU profile of the command to this file (written on failure and cancellation too)")
	cmd.Flags().StringVar(&memProfile, "memprofile", "", "Write a pprof heap profile, taken after a GC at the end of the command, to this file")

	// Hidden: a person at a terminal has no reason to choose the id. `aconiq
	// serve` does, and names it in the request it sends its child.
	cmd.Flags().StringVar(&req.RunID, "run-id", "", "Record the run under this id instead of minting one")
	cmd.Flags().Lookup("run-id").Hidden = true

	// Hidden: it is how `aconiq serve` starts its child. The request on stdin
	// is the whole request, so the flags above say nothing beside it.
	cmd.Flags().BoolVar(&child, run.ChildFlag, false, "Read one run request as JSON from stdin and answer it as JSON on stdout")
	cmd.Flags().Lookup(run.ChildFlag).Hidden = true

	return cmd
}

// runRunCommand is `aconiq run`: it settles the request, runs it and reports
// what came of it.
func runRunCommand(cmd *cobra.Command, a *app, req run.Request, rawParams []string) error {
	store, resolved, err := openRun(cmd, a, req, rawParams)
	if err != nil {
		return err
	}

	result, err := run.Execute(cmd.Context(), store, resolved)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	logRunCompleted(a.Logger, result)

	return writeRunResult(cmd.OutOrStdout(), a.Config.JSONLogs, result)
}

// runEstimateCommand is `aconiq run --estimate`: the same request, priced
// instead of run.
func runEstimateCommand(cmd *cobra.Command, a *app, req run.Request, rawParams []string, budget time.Duration) error {
	store, resolved, err := openRun(cmd, a, req, rawParams)
	if err != nil {
		return err
	}

	estimate, err := run.Estimate(cmd.Context(), store, resolved, budget)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	return writeRunEstimate(cmd.OutOrStdout(), a.Config.JSONLogs, resolved.Standard, estimate)
}

// openRun resolves the request, states its evidence tier and opens the project
// it is for. How far the numbers about to be produced may be trusted is stated
// before the run starts, not buried in the artifacts it leaves behind.
func openRun(cmd *cobra.Command, a *app, req run.Request, rawParams []string) (projectfs.Store, run.Resolved, error) {
	resolved, err := resolveRunFlags(a, req, rawParams)
	if err != nil {
		return projectfs.Store{}, run.Resolved{}, err
	}

	writeEvidenceTier(cmd.OutOrStdout(), a.Config.JSONLogs, resolved.Standard)

	store, err := projectfs.New(a.Config.ProjectPath)
	if err != nil {
		return projectfs.Store{}, run.Resolved{}, fmt.Errorf("open project %s: %w", a.Config.ProjectPath, err)
	}

	return store, resolved, nil
}

// resolveRunFlags completes a request with what only the command line knows,
// the --param pairs and the cache directory, and resolves it.
func resolveRunFlags(a *app, req run.Request, rawParams []string) (run.Resolved, error) {
	params, err := parseKeyValueFlags(rawParams)
	if err != nil {
		return run.Resolved{}, err
	}

	req.Params = params
	req.CacheDir = a.Config.CacheDir

	resolved, err := run.Resolve(req)
	if err != nil {
		return run.Resolved{}, fmt.Errorf("%w", err)
	}

	return resolved, nil
}

func parseKeyValueFlags(values []string) (map[string]string, error) {
	params := make(map[string]string, len(values))
	for _, item := range values {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			return nil, domainerrors.New(domainerrors.KindUserInput, "cli.parseKeyValueFlags", fmt.Sprintf("invalid --param %q (expected key=value)", item), nil)
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if key == "" {
			return nil, domainerrors.New(domainerrors.KindUserInput, "cli.parseKeyValueFlags", fmt.Sprintf("invalid --param %q (empty key)", item), nil)
		}

		params[key] = value
	}

	return params, nil
}
