package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// A copy that fails part-way must not cost the bundle the file it had. A
// directory opens like a file and then fails on the first read, which is a
// failure after the destination has been opened.
func TestCopyFileIfExistsKeepsTheOldFileWhenTheCopyFails(t *testing.T) {
	t.Parallel()

	bundle := t.TempDir()
	dst := filepath.Join(bundle, "receivers.csv")

	err := os.WriteFile(dst, []byte("previous copy"), 0o600)
	if err != nil {
		t.Fatalf("seed the previous copy: %v", err)
	}

	_, err = copyFileIfExists(t.TempDir(), dst)
	if err == nil {
		t.Fatal("copying a directory was expected to fail")
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read the previous copy: %v", err)
	}

	if string(got) != "previous copy" {
		t.Errorf("the failed copy left %q", got)
	}

	entries, err := os.ReadDir(bundle)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	if len(entries) != 1 {
		t.Errorf("the failed copy left %v behind", entries)
	}
}
