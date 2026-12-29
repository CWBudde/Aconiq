package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/aconiq/backend/internal/app/config"
	"github.com/aconiq/backend/internal/app/logging"
	"github.com/aconiq/backend/internal/buildinfo"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/spf13/cobra"
)

// app is what every command works with: the resolved configuration, the logger
// and the span of the command being run. One is made per command tree and
// handed to each command's constructor. The root's PersistentPreRunE fills it
// from the persistent flags, and cobra runs that before any command's RunE, so
// a RunE can read it without asking whether it is there.
type app struct {
	Config config.Config
	Logger *slog.Logger
	Run    logging.CommandRun

	// started is false until the fields above are filled. It stays false when
	// the arguments do not parse or the configuration does not resolve, and
	// then there is no logger to report the failure with.
	started bool
}

// Execute runs the aconiq CLI and maps known user errors to a dedicated exit code.
func Execute(args []string) int {
	ctx, stop := interruptContext(context.Background())
	defer stop()

	a := &app{}
	rootCmd := newRootCommand(a)
	rootCmd.SetArgs(args)

	err := rootCmd.ExecuteContext(ctx)

	if a.started {
		a.Run.End(err)
	}

	if err == nil {
		return 0
	}

	// Nothing before the start does more than read the arguments, and cobra
	// does not classify what it refuses about them.
	if !a.started {
		err = domainerrors.WithKind(domainerrors.KindUserInput, "cli.arguments", err)
	}

	if a.started {
		a.Logger.Error(
			"command failed",
			slog.Bool("user_error", domainerrors.IsUserError(err)),
			slog.Any("error", err),
		)
	} else {
		_, _ = fmt.Fprintln(rootCmd.ErrOrStderr(), err)
	}

	if domainerrors.IsUserError(err) {
		return 2
	}

	return 1
}

// interruptContext is cancelled by the first SIGINT or SIGTERM. That signal is
// a request to stop: a run checks the context between receivers (RLS-19 before
// every Teilstück) and records
// itself as failed rather than being killed mid-write. Once it has arrived the
// handler is dropped again, so a second Ctrl-C reaches the default handler and
// ends the process outright — the way out of anything that never checks.
//
// The cause names the signal, which is what the run log prints. It is set
// here rather than left to signal.NotifyContext, which only sets one from Go
// 1.26 on; ctx.Err() is context.Canceled either way.
func interruptContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	go func() {
		select {
		case received := <-signals:
			signal.Stop(signals)
			cancel(fmt.Errorf("%v signal received", received))
		case <-ctx.Done():
			signal.Stop(signals)
		}
	}()

	return ctx, func() { cancel(nil) }
}

func newRootCommand(a *app) *cobra.Command {
	var (
		projectPath string
		cacheDir    string
		verbose     bool
		jsonLogs    bool
	)

	rootCmd := &cobra.Command{
		Use:           "aconiq",
		Short:         "Environmental noise modeling CLI",
		Version:       buildinfo.Version(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.FromFlags(projectPath, cacheDir, verbose, jsonLogs)
			if err != nil {
				return domainerrors.New(domainerrors.KindUserInput, "config.FromFlags", "failed to resolve runtime configuration", err)
			}

			// Logs go to stderr, in text and JSON alike: stdout is the
			// command's result, and under --json exactly one JSON document.
			logger := logging.New(cmd.ErrOrStderr(), cfg.LogLevel, cfg.JSONLogs)

			*a = app{
				Config:  cfg,
				Logger:  logger,
				Run:     logging.Begin(logger, cmd.CommandPath(), args),
				started: true,
			}

			return nil
		},
	}

	// `--version` must report the same identity that lands in provenance.json,
	// so it prints commit and build date next to the version rather than the
	// bare version cobra defaults to.
	rootCmd.SetVersionTemplate(buildinfo.String() + "\n")

	rootCmd.PersistentFlags().StringVar(&projectPath, "project", "", "Path to project directory (defaults to current working directory)")
	rootCmd.PersistentFlags().StringVar(&cacheDir, "cache-dir", "", "Path to cache directory (defaults to <project>/.noise/cache)")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "Enable debug-level logs")
	rootCmd.PersistentFlags().BoolVar(&jsonLogs, "json", false, "Emit structured JSON output (stdout) and JSON logs (stderr)")

	rootCmd.AddCommand(
		newInitCommand(a),
		newImportCommand(a),
		newCompareCommand(a),
		newValidateCommand(a),
		newRunCommand(a),
		newStatusCommand(a),
		newDeleteRunCommand(a),
		newReattachFacadesCommand(a),
		newExportCommand(a),
		newServeCommand(a),
		newMCPCommand(a),
		newOpenAPICommand(a),
		newBenchCommand(a),
	)

	return rootCmd
}
