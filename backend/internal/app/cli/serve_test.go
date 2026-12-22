package cli

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// recordingStopper stands in for the serve handler's run supervisor.
type recordingStopper struct {
	stopped int
}

func (r *recordingStopper) StopRuns(context.Context) error {
	r.stopped++

	return nil
}

func discardState() commandState {
	return commandState{Logger: slog.New(slog.DiscardHandler)}
}

// A listener that dies under a running server must not leave its runs behind:
// they are children no request owns, and the process is about to return.
// The runs are stopped, and the listener's error is still what is reported.
func TestListenerErrorStopsTheRunsAndKeepsTheError(t *testing.T) {
	t.Parallel()

	listenErr := errors.New("accept tcp 127.0.0.1:8080: too many open files")
	runs := &recordingStopper{}

	err := stopAfterListenerError(&http.Server{}, runs, listenErr, "127.0.0.1:8080", discardState())

	if runs.stopped != 1 {
		t.Fatalf("runs stopped %d times, want once", runs.stopped)
	}

	if !errors.Is(err, listenErr) {
		t.Fatalf("expected the listener's error to be reported, got %v", err)
	}
}

// A server closed on purpose reports nothing, but its runs are still stopped.
func TestClosedServerStopsTheRunsAndReportsNothing(t *testing.T) {
	t.Parallel()

	runs := &recordingStopper{}

	err := stopAfterListenerError(&http.Server{}, runs, http.ErrServerClosed, "127.0.0.1:8080", discardState())
	if err != nil {
		t.Fatalf("expected no error for a closed server, got %v", err)
	}

	if runs.stopped != 1 {
		t.Fatalf("runs stopped %d times, want once", runs.stopped)
	}
}

// End to end through runServe: a port that is already taken fails the
// listener, and the command reports that failure rather than hanging or
// swallowing it.
func TestServeReportsAListenerThatCannotBind(t *testing.T) {
	t.Parallel()

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	defer func() { _ = taken.Close() }()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Serve", "--crs", "EPSG:25832")

	err = runCLI("--project", projectDir, "serve", "--listen", taken.Addr().String())
	if err == nil {
		t.Fatal("expected serve to fail on a port that is taken")
	}
}

// An --allowed-hosts entry that cannot be a host is refused before the server
// starts or touches the project, as the operator's mistake it is.
func TestServeRefusesAnInvalidAllowedHost(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Serve", "--crs", "EPSG:25832")

	// Taken, so that a server that got past the check fails rather than runs.
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	defer func() { _ = taken.Close() }()

	for _, entry := range []string{"", "*", "*.example.com", "0.0.0.0", "::", "http://noise.internal", "noise.internal:8080"} {
		err := runCLI("--project", projectDir, "serve", "--listen", taken.Addr().String(),
			"--allowed-hosts", "noise.internal", "--allowed-hosts", entry)

		var appErr *domainerrors.AppError
		if !errors.As(err, &appErr) || appErr.Kind != domainerrors.KindUserInput {
			t.Errorf("--allowed-hosts %q: got %v, want a user-input error", entry, err)

			continue
		}

		if !strings.Contains(err.Error(), "--allowed-hosts") || !strings.Contains(err.Error(), `"`+entry+`"`) {
			t.Errorf("--allowed-hosts %q: the error does not name the flag and the entry: %v", entry, err)
		}
	}
}

// The flag reaches the handler of a running server.
func TestServeAnswersUnderAnAllowedHost(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Serve", "--crs", "EPSG:25832")

	addr := freeLoopbackAddr(t)
	ctx, stop := context.WithCancel(t.Context())

	cmd := newRootCommand()
	cmd.SetArgs([]string{"--project", projectDir, "serve", "--listen", addr, "--allowed-hosts", "noise.internal"})

	done := make(chan error, 1)

	go func() { done <- cmd.ExecuteContext(ctx) }()

	for host, want := range map[string]int{
		"noise.internal:8080": http.StatusOK,
		"other.internal:8080": http.StatusForbidden,
	} {
		if got := healthStatusUnderHost(t, addr, host); got != want {
			t.Errorf("host %q: status %d, want %d", host, got, want)
		}
	}

	stop()

	err := <-done
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
}

// healthStatusUnderHost asks the server at addr for its health under the given
// Host header, waiting for it to come up.
func healthStatusUnderHost(t *testing.T, addr, host string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/v1/health", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	req.Host = host

	for range 200 {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()

			return resp.StatusCode
		}

		time.Sleep(25 * time.Millisecond)
	}

	t.Fatalf("the server at %s did not come up", addr)

	return 0
}
