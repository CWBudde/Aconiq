package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aconiq/backend/internal/api/httpv1"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards"
	"github.com/spf13/cobra"
)

func newServeCommand() *cobra.Command {
	var (
		listenAddr      string
		shutdownTimeout time.Duration
		corsOrigins     []string
		allowedHosts    []string
		apiToken        string
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start local API server",
		Long: `Start a local HTTP API server for use with the Aconiq frontend or integrations.

CORS is enabled by default for localhost and 127.0.0.1 origins (any port),
covering the Vite dev server (typically :5173) and other local tooling.
Use --cors-origins to allow additional origins, or leave it empty for local-only use.

The server accepts a request only if its Host header names a loopback address,
the host part of --listen or a host listed with --allowed-hosts. That is what
closes DNS rebinding, which an origin check cannot see. A wildcard bind
(--listen 0.0.0.0:8080) names no host, so only loopback stays reachable; bind
the address you want to serve instead, or list each name and address clients
use:

  aconiq serve --listen 0.0.0.0:8080 --allowed-hosts noise.internal --allowed-hosts 192.168.1.10

A host listed there is not a CORS origin. A page served from it on another port
or scheme than the API's needs its origin in --cors-origins as well.

State-changing requests must also carry a non-empty X-Aconiq-Client header and
send their body as application/json (multipart/form-data for a terrain upload).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd, serveConfig{
				listenAddr:      listenAddr,
				shutdownTimeout: shutdownTimeout,
				corsOrigins:     corsOrigins,
				allowedHosts:    allowedHosts,
				apiToken:        resolveAPIToken(apiToken),
			})
		},
	}

	cmd.Flags().StringVar(&listenAddr, "listen", "127.0.0.1:8080", "Address for local API server")
	cmd.Flags().DurationVar(&shutdownTimeout, "shutdown-timeout", 5*time.Second, "Graceful shutdown timeout")
	cmd.Flags().StringArrayVar(&corsOrigins, "cors-origins", nil,
		"Additional allowed CORS origins (localhost/127.0.0.1 are always allowed). Example: https://myapp.example.com")
	cmd.Flags().StringArrayVar(&allowedHosts, "allowed-hosts", nil,
		"Additional host name or IP address accepted in the Host header, without a port; repeat the flag for more. "+
			"Wildcards are refused. Example: noise.internal")
	cmd.Flags().StringVar(&apiToken, "api-token", "",
		"Require this bearer token on every API request (env: "+apiAuthEnvVar+"). "+
			"Off by default: the Host allowlist, the media-type check and the required "+
			httpv1.ClientHeaderName+" header already close the browser-borne vectors. "+
			"Turn it on when other processes on this machine are not trusted.")

	return cmd
}

// apiAuthEnvVar names the environment variable that carries the same value as
// --api-token, so a token need not appear in the process list. It holds the
// variable's name, not a credential.
const apiAuthEnvVar = "ACONIQ_API_TOKEN"

func resolveAPIToken(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}

	return strings.TrimSpace(os.Getenv(apiAuthEnvVar))
}

// serveConfig is the flag set newServeCommand resolves, handed to runServe so
// the command builder stays a description of its flags.
type serveConfig struct {
	listenAddr      string
	shutdownTimeout time.Duration
	corsOrigins     []string
	allowedHosts    []string
	apiToken        string
}

func runServe(cmd *cobra.Command, cfg serveConfig) error {
	state, ok := stateFromCommand(cmd)
	if !ok {
		return domainerrors.New(domainerrors.KindInternal, "cli.serve", "command state unavailable", nil)
	}

	allowedHosts, err := httpv1.ParseAllowedHosts(cfg.allowedHosts)
	if err != nil {
		return domainerrors.New(domainerrors.KindUserInput, "cli.serve", "--allowed-hosts: "+err.Error(), nil)
	}

	store, err := projectfs.New(state.Config.ProjectPath)
	if err != nil {
		return fmt.Errorf("open project %s: %w", state.Config.ProjectPath, err)
	}

	registry, err := standards.NewRegistry()
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.serve", "build standards registry", err)
	}

	// A run's terminal status is written by the `aconiq run` subprocess that
	// computes it, or — when that process dies without writing it — by the
	// server that started it. A server that is starting has started nothing,
	// so any run the manifest still calls running belongs to a process that
	// is gone: killed, crashed, or orphaned by a server that did not live to
	// close it. Left alone it is a spinner in the UI that never stops.
	interrupted, err := store.FailInterruptedRuns(nowUTC, nil)
	if err != nil {
		return fmt.Errorf("reconcile interrupted runs: %w", err)
	}

	if interrupted > 0 {
		state.Logger.Warn("closed interrupted runs", "count", interrupted)
	}

	handler := httpv1.NewServeHandler(store, nowUTC, registry, httpv1.ServeOptions{
		CORSOrigins:  cfg.corsOrigins,
		ListenAddr:   cfg.listenAddr,
		AllowedHosts: allowedHosts,
		APIToken:     cfg.apiToken,
		Logger:       state.Logger,
	})

	server := &http.Server{
		Addr:        cfg.listenAddr,
		Handler:     handler,
		ReadTimeout: 15 * time.Second,

		// No write deadline, and it is still deliberate although no run lives
		// inside a request any more. GET /api/v1/events is a stream that stays
		// open for as long as the page does, and a deadline would cut it off.
		//
		// ReadTimeout still bounds how long a client may take to send its
		// request, and IdleTimeout still reaps kept-alive connections, so the
		// slow-client exposure this leaves is only on the response side of a
		// server that is loopback-only by default and refuses unlisted Hosts.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	runCtx, stopSignals := signal.NotifyContext(cmd.Context(), syscall.SIGTERM, syscall.SIGINT)
	defer stopSignals()

	errCh := make(chan error, 1)

	go func() {
		errCh <- server.ListenAndServe()
	}()

	state.Logger.Info(
		"serve started",
		"address", cfg.listenAddr,
		"project", store.Root(),
		"cors_origins", strings.Join(cfg.corsOrigins, ","),
		"allowed_hosts", strings.Join(allowedHosts, ","),
		"api_token_required", cfg.apiToken != "",
	)
	// A closed stdout does not stop a server that is already listening; the
	// log says the announcement was lost.
	err = announceServe(cmd.OutOrStdout(), state.Config.JSONLogs, cfg.listenAddr)
	if err != nil {
		state.Logger.Warn("serve announcement not written", "error", err)
	}

	select {
	case err := <-errCh:
		return stopAfterListenerError(server, handler, err, cfg.listenAddr, state)
	case <-runCtx.Done():
		return shutdownServer(server, handler, errCh, cfg.shutdownTimeout, state)
	}
}

// announceServe says where the server listens: two lines of text, or under
// --json one compact JSON document on one line. A server's stdout stays open
// for as long as it runs, so a caller waiting for it to come up reads a line,
// not a document that ends only when the process does.
func announceServe(out io.Writer, jsonOutput bool, listenAddr string) error {
	url := "http://" + listenAddr
	health := url + "/api/v1/health"

	if jsonOutput {
		err := json.NewEncoder(out).Encode(map[string]string{
			"command": "serve",
			"url":     url,
			"health":  health,
		})
		if err != nil {
			return fmt.Errorf("announce serve: %w", err)
		}

		return nil
	}

	_, err := fmt.Fprintf(out, "Serving local API on %s\nHealth: %s\n", url, health)
	if err != nil {
		return fmt.Errorf("announce serve: %w", err)
	}

	return nil
}

// serveRunStopTimeout is how long a stopping server waits for its runs. A run
// that is interrupted gets the API's interrupt grace (10 s) to record itself
// before it is killed, and the server then closes its row; this leaves a few
// seconds over that for the manifest write. A run still in flight past it is
// left to the next `aconiq serve`, whose startup sweep closes it.
const serveRunStopTimeout = 15 * time.Second

func shutdownServer(server *http.Server, handler *httpv1.ServeHandler, errCh <-chan error, timeout time.Duration, state commandState) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownCtx)

	// After Shutdown, so a request still waiting for its run to register has
	// had its chance to be answered. And whether or not Shutdown met its
	// deadline: the runs are not any request's, so nothing else stops them.
	stopServeRuns(handler, state)

	if shutdownErr != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.serve", "graceful shutdown", shutdownErr)
	}

	err := <-errCh
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return domainerrors.New(domainerrors.KindInternal, "cli.serve", "server stop", err)
	}

	state.Logger.Info("serve stopped")

	return nil
}

// runStopper is the part of the serve handler a stopping server needs: the
// runs it started outlive every request, so they are stopped by name.
type runStopper interface {
	StopRuns(ctx context.Context) error
}

// stopAfterListenerError ends a server whose listener failed under it.
//
// The listener going is not the process going: runs this server started are
// children computing under contexts no request owns, and returning straight
// away left them running with nobody to close their rows. So the remaining
// connections are closed and the runs stopped exactly as a signal stops them,
// and the listener's error is what the command still reports.
func stopAfterListenerError(server *http.Server, runs runStopper, listenErr error, listenAddr string, state commandState) error {
	// The listener is gone; Close ends the connections it leaves behind.
	_ = server.Close()

	stopServeRuns(runs, state)

	if errors.Is(listenErr, http.ErrServerClosed) {
		return nil
	}

	return domainerrors.New(domainerrors.KindInternal, "cli.serve", "listen on "+listenAddr, listenErr)
}

// stopServeRuns interrupts the server's runs and waits serveRunStopTimeout for
// them to settle. What is still in flight after that is left to the next
// `aconiq serve`, whose startup sweep closes it.
func stopServeRuns(runs runStopper, state commandState) {
	ctx, cancel := context.WithTimeout(context.Background(), serveRunStopTimeout)
	defer cancel()

	err := runs.StopRuns(ctx)
	if err != nil {
		state.Logger.Warn("runs still in flight at exit; the next serve closes them", "error", err)
	}
}
