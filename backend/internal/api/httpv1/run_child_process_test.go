package httpv1

import (
	"encoding/json"
	stderrors "errors"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/app/run"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// childModeEnv selects what TestHelperProcessCLIChild does when it is started
// as a child. Unset, it is skipped like any other test.
const childModeEnv = "ACONIQ_HTTPV1_CLI_CHILD"

// childRefusal is the error the refusing child answers with, quotes and all.
const childRefusal = `cli.loadValidatedModel: model file not found: open "model.geojson": no such file or directory`

// childRequest is the run every test below asks for.
func childRequest() run.Request {
	request := run.NewRequest()
	request.RunID = "run-asked-for"
	request.StandardID = "rls19-road"

	return request
}

// TestHelperProcessCLIChild is not a test: it is the child the tests below
// start, standing in for `aconiq run --child` — log records on stderr, the
// answer on stdout.
func TestHelperProcessCLIChild(t *testing.T) {
	mode := os.Getenv(childModeEnv)
	if mode == "" {
		t.Skip("helper process for the run and estimate child-process tests")
	}

	const (
		started  = `{"time":"t","level":"INFO","msg":"command started","command":"aconiq run"}` + "\n"
		finished = `{"time":"t","level":"INFO","msg":"command finished","status":"ok"}` + "\n"
		failed   = `{"time":"t","level":"ERROR","msg":"command failed","user_error":true,"error":"only for the log"}` + "\n"
	)

	writeChild(os.Stderr, started)

	switch mode {
	case "estimate", "result":
		// It answers only the request it was meant to get, so a passing test
		// has seen the request arrive too.
		request, err := run.DecodeChildRequest(os.Stdin)
		if err != nil || request.Estimate != (mode == "estimate") || !reflect.DeepEqual(request.Run, childRequest()) {
			writeChild(os.Stdout, `{"error":{"message":"not the request that was sent"}}`)
			os.Exit(1)
		}

		if mode == "estimate" {
			writeChild(os.Stdout, "{\n  \"estimate\": {\n    \"available\": true,\n    \"standard_id\": \"rls19-road\"\n  }\n}\n")
		} else {
			writeChild(os.Stdout, `{"result":{"run_id":"run-asked-for","status":"completed"}}`+"\n")
		}

		writeChild(os.Stderr, finished)
		os.Exit(0)
	case "refused", "not-found", "failed", "unclassified":
		kind := map[string]string{"refused": "user_input", "not-found": "not_found", "failed": "internal", "unclassified": ""}[mode]

		writeChild(os.Stdout, `{"error":{"kind":"`+kind+`","message":`+quoteJSON(childRefusal)+"}}\n")
		writeChild(os.Stderr, failed)
		os.Exit(2)
	case "killed":
		// Killed mid-computation — out of memory, or past the interrupt
		// grace — after a warning that carries an error attribute.
		writeChild(os.Stderr, `{"time":"t","level":"WARN","msg":"went on","error":"open dump.json: permission denied"}`+"\n")
		killSelf()
	case "panicked":
		// What the Go runtime writes for an unrecovered panic: the panic
		// line, then the trace, and exit status 2.
		writeChild(os.Stderr, childPanic+"\n\ngoroutine 1 [running]:\nmain.main()\n\t/src/main.go:12 +0x1d\nexit status 2\n")
		os.Exit(2)
	case "silent":
		os.Exit(0)
	case "chatty":
		writeChild(os.Stdout, "Evidence tier: normative\n"+`{"result":{"run_id":"run-asked-for"}}`+"\n")
		os.Exit(0)
	case "endless":
		writeChild(os.Stdout, `{"result":{"run_id":"`+strings.Repeat("x", maxChildResponseBytes)+`"}}`)
		os.Exit(0)
	}

	os.Exit(1)
}

// childPanic is the panic line the panicking child writes.
const childPanic = "panic: runtime error: index out of range [3] with length 3"

// killSelf ends this process the way the kernel's OOM killer or a SIGKILL
// would: without a word on any stream.
func killSelf() {
	self, err := os.FindProcess(os.Getpid())
	if err == nil {
		_ = self.Kill()
	}

	time.Sleep(time.Minute)
	os.Exit(1)
}

func writeChild(stream *os.File, text string) {
	_, _ = stream.WriteString(text)
}

// quoteJSON is a string as JSON.
func quoteJSON(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}

	return string(encoded)
}

// newCLIChild prepares this test binary as a run child in the given mode, the
// way the executors prepare `aconiq run`.
func newCLIChild(t *testing.T, mode string) *exec.Cmd {
	t.Helper()

	cmd := newRunProcess(t.Context(), os.Args[0], []string{"-test.run=^TestHelperProcessCLIChild$"})

	cmd.Env = append(os.Environ(), childModeEnv+"="+mode)

	return cmd
}

// assertRefusalInTheCommandsWords checks err is a user error whose message is
// the child's own, unquoted — what the API answers a refused run with.
func assertRefusalInTheCommandsWords(t *testing.T, err error) {
	t.Helper()

	var appErr *domainerrors.AppError
	if !stderrors.As(err, &appErr) {
		t.Fatalf("error %v is not an AppError", err)
	}

	if appErr.Kind != domainerrors.KindUserInput || appErr.Msg != childRefusal {
		t.Fatalf("kind %q, message %q; want a user error saying %q", appErr.Kind, appErr.Msg, childRefusal)
	}
}

// The request reaches the child whole, and its estimate comes back as it wrote
// it.
func TestEstimateProcessAnswersWithTheEstimate(t *testing.T) {
	t.Parallel()

	estimate, err := awaitEstimateProcess(newCLIChild(t, "estimate"), childRequest())
	if err != nil {
		t.Fatalf("estimate: %v", err)
	}

	var body struct {
		Available  bool   `json:"available"`
		StandardID string `json:"standard_id"`
	}

	err = json.Unmarshal(estimate, &body)
	if err != nil || !body.Available || body.StandardID != "rls19-road" {
		t.Fatalf("estimate %s (%v)", estimate, err)
	}
}

func TestRunProcessEndsWithoutAnErrorOnAResult(t *testing.T) {
	t.Parallel()

	err := awaitRunProcess(newCLIChild(t, "result"), childRequest())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
}

// A refusal is answered in the child's words, and as a user error whichever of
// the user's kinds it is: the API answers them all with 400 today.
func TestChildRefusalIsAUserErrorInItsOwnWords(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"refused", "not-found"} {
		assertRefusalInTheCommandsWords(t, awaitRunProcess(newCLIChild(t, mode), childRequest()))

		_, err := awaitEstimateProcess(newCLIChild(t, mode), childRequest())
		assertRefusalInTheCommandsWords(t, err)
	}
}

// What a child or its process ends with that is no refusal: never a user error,
// even at exit status 2, and with the best reason there is.
func TestChildFailureNamesItsReason(t *testing.T) {
	t.Parallel()

	for mode, want := range map[string]string{
		"failed":       "execute run command: " + childRefusal,
		"unclassified": "execute run command: " + childRefusal,
		// The panic line, not a log record and not the trace.
		"panicked": "execute run command: " + childPanic,
		// Not the warning it logged while it was well.
		"killed":  "execute run command: signal: killed",
		"silent":  "execute run command: read the child's response: decode JSON document: EOF",
		"chatty":  "execute run command: read the child's response: decode JSON document: invalid character 'E' looking for beginning of value",
		"endless": "execute run command: read the child's response: the response is longer than 1048576 bytes",
		// It answered, but not what it was asked.
		"estimate": "execute run command: not the request that was sent",
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			if mode == "killed" && runtime.GOOS == "windows" {
				t.Skip("a killed process exits with a status, not a signal, on Windows")
			}

			err := awaitRunProcess(newCLIChild(t, mode), childRequest())
			if err == nil || err.Error() != want {
				t.Fatalf("error %v, want %q", err, want)
			}

			if domainerrors.IsUserError(err) {
				t.Fatalf("%v is a user error", err)
			}
		})
	}
}
