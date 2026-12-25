package run

import (
	"testing"
)

// The defaults fill the request in once, up front. A field emptied afterwards
// is judged as empty: `--standard ""` is refused, not run as the default.
func TestAnEmptiedRequestFieldIsNotDefaulted(t *testing.T) {
	t.Parallel()

	req := NewRequest()

	_, err := Resolve(req)
	if err != nil {
		t.Fatalf("the default request does not resolve: %v", err)
	}

	req.StandardID = ""

	_, err = Resolve(req)
	if err == nil {
		t.Fatal("a request that names no standard resolved")
	}
}
