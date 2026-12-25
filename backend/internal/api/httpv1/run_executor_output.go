package httpv1

import (
	"bytes"
	"encoding/json"
	"sync"
)

// maxChildOutputBytes bounds how much of a child's stderr is kept to find in
// it why a child died without an answer. That is the last thing it writes, and
// a run that logs for an hour must not grow the
// server's memory with it.
const maxChildOutputBytes = 64 << 10

// tailBuffer keeps the last maxChildOutputBytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.buf = append(t.buf, p...)
	if over := len(t.buf) - maxChildOutputBytes; over > 0 {
		t.buf = t.buf[over:]
	}

	return len(p), nil
}

func (t *tailBuffer) Bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()

	return bytes.Clone(t.buf)
}

// headBuffer keeps the first limit bytes written to it and remembers whether
// more came. It is for output read as one document, where a tail would be a
// document cut at the front and a silent cut anywhere a wrong answer: a caller
// that sees overflowed refuses the output instead.
//
// Writes past the limit are accepted and dropped rather than failed, so a
// child writing too much is not killed by a broken pipe before it exits.
type headBuffer struct {
	mu         sync.Mutex
	limit      int
	buf        []byte
	overflowed bool
}

func (h *headBuffer) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room := max(h.limit-len(h.buf), 0)
	if len(p) > room {
		h.overflowed = true
		h.buf = append(h.buf, p[:room]...)

		return len(p), nil
	}

	h.buf = append(h.buf, p...)

	return len(p), nil
}

// Bytes returns what was kept, and whether anything past it was dropped.
func (h *headBuffer) Bytes() ([]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return bytes.Clone(h.buf), h.overflowed
}

// childLastWords is what a child that gave no answer wrote to stderr beside its
// log: the panic line the Go runtime prints above its trace, or the bare error
// of a command that failed before it had a logger. It is "" when there is
// nothing but log records, as after a kill.
//
// The child runs under --json, so every record is a JSON object on a line of
// its own.
func childLastWords(stderr []byte) string {
	for line := range bytes.Lines(stderr) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '{' && json.Valid(line) {
			continue
		}

		return string(line)
	}

	return ""
}
