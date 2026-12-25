package run

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aconiq/backend/internal/atomicfile"
)

// runLog is the run's log as it is being written. Every line carries the time
// it was appended, which is why the pipeline never builds one by hand: the
// order of these lines is the record of what the run did, and a failure path
// has to leave the same trail as a success.
//
// # Written as it grows
//
// Once streamTo has named the file, every line also reaches run.log the moment
// it is added. Before that, a run's log held one line until the run ended,
// because finalizeRun was the only writer — so a long run read from the API
// was indistinguishable from a hung one. The in-memory copy stays the record:
// finalizeRun still replaces the file with it, atomically, so what a run
// leaves behind is the same lines in the same order whether or not any of
// them were streamed.
//
// Streaming is best effort. A line that cannot be appended stops the
// streaming and nothing else: the run's outcome must not depend on whether
// the progress feed could be written, and the final replace puts the whole
// log on disk regardless.
//
// The lock is there because progress lines arrive from the compute pool's
// goroutines while the pipeline's own goroutine is blocked in that compute.
type runLog struct {
	mu    sync.Mutex
	lines []string
	path  string
}

func newRunLog(lines ...string) *runLog {
	return &runLog{lines: lines}
}

// Addf appends one line, stamped with the current time.
func (l *runLog) Addf(format string, args ...any) {
	l.add(nowUTC().Format(time.RFC3339) + " " + fmt.Sprintf(format, args...))
}

// AddAtf appends a line stamped with a time the caller owns, for events that
// carry their own — the engine's progress stream, above all, whose ordering
// against the wall clock is the point of the timestamp.
func (l *runLog) AddAtf(at time.Time, format string, args ...any) {
	l.add(at.Format(time.RFC3339) + " " + fmt.Sprintf(format, args...))
}

// streamTo makes path the live copy of this log: it is replaced with every
// line held so far, and appended to with each line added from now on.
func (l *runLog) streamTo(path string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	err := atomicfile.WriteFile(path, []byte(strings.Join(l.lines, "\n")+"\n"))
	if err != nil {
		return
	}

	l.path = path
}

// addLines appends lines produced elsewhere with their own timestamps already
// applied, such as what loading the run's inputs had to say.
func (l *runLog) addLines(lines []string) {
	l.add(lines...)
}

func (l *runLog) add(lines ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.lines = append(l.lines, lines...)

	if l.path == "" || len(lines) == 0 {
		return
	}

	err := appendLines(l.path, lines)
	if err != nil {
		l.path = ""
	}
}

// appendLines writes lines to the end of path in one write. The file is
// opened per call rather than held: finalizeRun replaces run.log by rename,
// and a descriptor held across that would go on appending to the orphaned
// inode instead of the file a reader opens.
func appendLines(path string, lines []string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open run log: %w", err)
	}

	_, err = file.WriteString(strings.Join(lines, "\n") + "\n")

	return errors.Join(err, file.Close())
}

func (l *runLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.lines)
}
