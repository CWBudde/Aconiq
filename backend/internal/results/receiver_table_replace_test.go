package results

import (
	"os"
	"path/filepath"
	"testing"
)

// The CSV replaces the file at its path rather than writing into it, so a
// reader that has the old one open keeps reading the old one. A second link to
// the old file shows which of the two happened.
func TestSaveReceiverTableCSVReplacesTheFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "receivers.csv")
	link := filepath.Join(dir, "open-reader")

	err := os.WriteFile(path, []byte("previous table"), 0o600)
	if err != nil {
		t.Fatalf("seed the previous table: %v", err)
	}

	err = os.Link(path, link)
	if err != nil {
		t.Skipf("no hard links here: %v", err)
	}

	err = SaveReceiverTableCSV(path, csvParityTable())
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	old, err := os.ReadFile(link)
	if err != nil {
		t.Fatalf("read the old file: %v", err)
	}

	if string(old) != "previous table" {
		t.Errorf("the save wrote into the old file: %q", old)
	}
}
