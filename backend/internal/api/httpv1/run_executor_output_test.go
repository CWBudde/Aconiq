package httpv1

import (
	"strings"
	"testing"
)

func TestChildLastWords(t *testing.T) {
	t.Parallel()

	const record = `{"time":"t","level":"ERROR","msg":"command failed","error":"disk full"}` + "\n"

	for name, testCase := range map[string]struct{ stderr, want string }{
		"records only": {record + record, ""},
		"nothing":      {"", ""},
		"panic":        {record + "panic: index out of range\n\ngoroutine 1 [running]:\n", "panic: index out of range"},
		// A command that cannot resolve its configuration has no logger yet.
		"bare error": {"  config.FromFlags: no working directory \n", "config.FromFlags: no working directory"},
	} {
		if got := childLastWords([]byte(testCase.stderr)); got != testCase.want {
			t.Errorf("%s: %q, want %q", name, got, testCase.want)
		}
	}
}

func TestTailBufferKeepsOnlyTheTail(t *testing.T) {
	t.Parallel()

	var buf tailBuffer

	_, _ = buf.Write([]byte(strings.Repeat("a", maxChildOutputBytes)))
	_, _ = buf.Write([]byte("end"))

	got := buf.Bytes()
	if len(got) != maxChildOutputBytes || !strings.HasSuffix(string(got), "end") {
		t.Fatalf("tail of %d bytes ending %q", len(got), got[len(got)-3:])
	}
}

func TestHeadBufferKeepsTheHeadAndSaysItOverflowed(t *testing.T) {
	t.Parallel()

	buf := headBuffer{limit: 4}

	n, err := buf.Write([]byte("abc"))
	if n != 3 || err != nil {
		t.Fatalf("write = %d, %v", n, err)
	}

	got, overflowed := buf.Bytes()
	if string(got) != "abc" || overflowed {
		t.Fatalf("got %q, overflowed %t", got, overflowed)
	}

	// A write past the limit is accepted — the child is not to be killed by
	// a broken pipe — but only the head is kept.
	n, err = buf.Write([]byte("defg"))
	if n != 4 || err != nil {
		t.Fatalf("write = %d, %v", n, err)
	}

	got, overflowed = buf.Bytes()
	if string(got) != "abcd" || !overflowed {
		t.Fatalf("got %q, overflowed %t", got, overflowed)
	}
}
