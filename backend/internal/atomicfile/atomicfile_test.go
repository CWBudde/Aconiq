package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// TestWriteFileNeverLeavesAReaderAPartialFile is the property the in-place
// os.WriteFile it replaces cannot hold.
//
// A reader running alongside a writer sees the destination at some arbitrary
// moment. With os.WriteFile that moment can fall between the truncate and the
// last byte, so the reader gets a prefix of the new contents - valid bytes,
// invalid JSON. With a rename it can only fall before or after, so the reader
// gets one whole version or the other.
func TestWriteFileNeverLeavesAReaderAPartialFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "artifact.json")

	short := []byte(strings.Repeat("a", 64))
	long := []byte(strings.Repeat("b", 512*1024))

	err := WriteFile(path, short)
	if err != nil {
		t.Fatalf("seed the file: %v", err)
	}

	var wg sync.WaitGroup

	stop := make(chan struct{})

	wg.Go(func() {
		for range 50 {
			writeErr := WriteFile(path, long)
			if writeErr != nil {
				t.Errorf("write long: %v", writeErr)

				break
			}

			writeErr = WriteFile(path, short)
			if writeErr != nil {
				t.Errorf("write short: %v", writeErr)

				break
			}
		}

		close(stop)
	})

	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}

			payload, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Errorf("read: %v", readErr)

				return
			}

			if len(payload) != len(short) && len(payload) != len(long) {
				t.Errorf("read a partial file of %d bytes, want %d or %d", len(payload), len(short), len(long))

				return
			}
		}
	})

	wg.Wait()
}

// TestWriteFileLeavesNoTemporaryFileBehind pins the other half: whatever
// temporary names a burst of writes picks, none of them survives it.
func TestWriteFileLeavesNoTemporaryFileBehind(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "artifact.json")

	var wg sync.WaitGroup

	for range 8 {
		wg.Go(func() {
			for range 25 {
				_ = WriteFile(path, []byte("{}"))
			}
		})
	}

	wg.Wait()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	for _, entry := range entries {
		if entry.Name() == filepath.Base(path) {
			continue
		}

		t.Fatalf("temporary file %q survived the writes", entry.Name())
	}
}

// TestWriteFileReplacesInPlaceWithoutChangingTheMode pins that swapping the
// mechanism did not swap the permissions the previous writers wrote.
func TestWriteFileReplacesInPlaceWithoutChangingTheMode(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "artifact.json")

	err := WriteFile(path, []byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if string(payload) != `{"a":1}` {
		t.Fatalf("contents = %q", payload)
	}
}

// TestWriteFileFailsWhenTheDirectoryDoesNotExist pins the documented contract
// that this does not create the parent - the caller owns the mode it gets.
func TestWriteFileFailsWhenTheDirectoryDoesNotExist(t *testing.T) {
	t.Parallel()

	err := WriteFile(filepath.Join(t.TempDir(), "missing", "artifact.json"), []byte("{}"))
	if err == nil {
		t.Fatal("expected an error writing into a directory that does not exist")
	}
}

// A staged file is the compare-and-write half of WriteFile: the bytes are on
// disk beside the destination, but the destination is untouched until Commit.
// Discard must then leave no trace, because a refused write is the common case
// for a caller that stages before it checks a precondition.
func TestStageLeavesTheDestinationUntilCommit(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "model.json")

	err := WriteFile(path, []byte("old"))
	if err != nil {
		t.Fatalf("seed the file: %v", err)
	}

	staged, err := Stage(path, []byte("new"))
	if err != nil {
		t.Fatalf("stage: %v", err)
	}

	assertContents(t, path, "old")

	err = staged.Commit()
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	// A deferred Discard after the Commit must be a no-op.
	staged.Discard()

	assertContents(t, path, "new")
	assertOnlyEntries(t, dir, "model.json")
}

func TestDiscardRemovesTheStagedFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "model.json")

	err := WriteFile(path, []byte("old"))
	if err != nil {
		t.Fatalf("seed the file: %v", err)
	}

	staged, err := Stage(path, []byte("new"))
	if err != nil {
		t.Fatalf("stage: %v", err)
	}

	staged.Discard()

	assertContents(t, path, "old")
	assertOnlyEntries(t, dir, "model.json")
}

func assertContents(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}

	if string(got) != want {
		t.Fatalf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}

func assertOnlyEntries(t *testing.T, dir string, want ...string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("directory holds %v, want %v", got, want)
	}
}

// streamWriters are the two ways to replace a file without a finished buffer.
// write gets a function that puts bytes into the temporary file, so one test
// body covers both.
var streamWriters = []struct {
	name    string
	replace func(path string, perm os.FileMode, write func(put func(string) error) error) error
}{
	{"WriteStream", func(path string, perm os.FileMode, write func(put func(string) error) error) error {
		return WriteStream(path, perm, func(w io.Writer) error {
			return write(func(s string) error {
				_, err := io.WriteString(w, s)

				return err
			})
		})
	}},
	{"WriteVia", func(path string, perm os.FileMode, write func(put func(string) error) error) error {
		return WriteVia(path, perm, func(tmpPath string) error {
			return write(func(s string) error { return os.WriteFile(tmpPath, []byte(s), 0o600) })
		})
	}},
}

// A streaming writer shows nothing at the destination until it has finished.
func TestStreamingWritersReplaceOnlyWhenFinished(t *testing.T) {
	t.Parallel()

	for _, tc := range streamWriters {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "report.pdf")

			err := WriteFile(path, []byte("old"))
			if err != nil {
				t.Fatalf("seed the file: %v", err)
			}

			err = tc.replace(path, 0o600, func(put func(string) error) error {
				putErr := put("new")

				assertContents(t, path, "old")

				return putErr
			})
			if err != nil {
				t.Fatalf("replace: %v", err)
			}

			assertContents(t, path, "new")
			assertOnlyEntries(t, dir, "report.pdf")
		})
	}
}

// A writer that fails part-way costs neither the old file nor a leftover, and
// its error reaches the caller as it was.
func TestAFailedStreamingWriteLeavesTheOldFile(t *testing.T) {
	t.Parallel()

	errHalfWay := errors.New("half-way")

	for _, tc := range streamWriters {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "report.pdf")

			err := WriteFile(path, []byte("old"))
			if err != nil {
				t.Fatalf("seed the file: %v", err)
			}

			err = tc.replace(path, 0o600, func(put func(string) error) error {
				putErr := put("half of the n")
				if putErr != nil {
					return putErr
				}

				return errHalfWay
			})
			if !errors.Is(err, errHalfWay) {
				t.Fatalf("error = %v, want the writer's own", err)
			}

			assertContents(t, path, "old")
			assertOnlyEntries(t, dir, "report.pdf")
		})
	}
}

// The mode is the one os.OpenFile would have given the file, umask included:
// exports were created 0o666 before they went through a temporary file, and a
// fixed 0o600 would lock out a group that could read them.
func TestStreamingWritersCreateWithTheRequestedMode(t *testing.T) {
	t.Parallel()

	for _, tc := range streamWriters {
		for _, perm := range []os.FileMode{0o600, 0o666} {
			dir := t.TempDir()

			reference, err := os.OpenFile(filepath.Join(dir, "reference"), os.O_CREATE|os.O_WRONLY, perm)
			if err != nil {
				t.Fatalf("create the reference: %v", err)
			}

			_ = reference.Close()

			path := filepath.Join(dir, "export")

			err = tc.replace(path, perm, func(put func(string) error) error { return put("x") })
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}

			if got, want := fileMode(t, path), fileMode(t, filepath.Join(dir, "reference")); got != want {
				t.Errorf("%s with %v created %v, want %v", tc.name, perm, got, want)
			}
		}
	}
}

// The synced variants replace like the plain ones. That the bytes reach the
// disk is not testable here; that a flush does not get in the way is.
func TestSyncedWritesReplaceTheFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "project.json")

	err := WriteFileSynced(path, []byte("old"))
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	staged, err := StageSynced(path, []byte("new"))
	if err != nil {
		t.Fatalf("stage: %v", err)
	}

	assertContents(t, path, "old")

	err = staged.Commit()
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	assertContents(t, path, "new")
	assertOnlyEntries(t, dir, "project.json")
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	return info.Mode().Perm()
}

// A filesystem without a flush must not make a project unwritable; a flush that
// failed must still fail the write.
func TestCannotSyncTellsAMissingFlushFromAFailedOne(t *testing.T) {
	t.Parallel()

	for _, errno := range []syscall.Errno{syscall.ENOTSUP, syscall.EINVAL, syscall.ENOTTY} {
		if !cannotSync(&os.PathError{Op: "sync", Path: "x", Err: errno}) {
			t.Errorf("%v is taken for a failed flush", errno)
		}
	}

	for _, err := range []error{nil, syscall.EIO, syscall.ENOSPC} {
		if cannotSync(err) {
			t.Errorf("%v is taken for a filesystem without a flush", err)
		}
	}
}

// A replacement keeps the mode of the file it replaces, as writing in place
// did: a report made private stays private, one shared with a group stays shared.
func TestStreamingWritersKeepTheModeOfTheFileTheyReplace(t *testing.T) {
	t.Parallel()

	for _, tc := range streamWriters {
		for _, mode := range []os.FileMode{0o600, 0o640} {
			path := filepath.Join(t.TempDir(), "export")

			err := os.WriteFile(path, []byte("old"), 0o600)
			if err != nil {
				t.Fatalf("seed the file: %v", err)
			}

			err = os.Chmod(path, mode)
			if err != nil {
				t.Fatalf("chmod: %v", err)
			}

			want := fileMode(t, path)

			err = tc.replace(path, 0o666, func(put func(string) error) error { return put("new") })
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}

			assertContents(t, path, "new")

			if got := fileMode(t, path); got != want {
				t.Errorf("%s turned %v into %v", tc.name, want, got)
			}
		}
	}
}

func TestMkdirAllSyncedCreatesEveryLevel(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new", "project", ".noise")

	for range 2 { // the second time there is nothing to create
		err := MkdirAllSynced(path, 0o750)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("no directory at the path: %v", err)
	}
}

// A directory that cannot be flushed for a real reason is reported as written
// but unconfirmed, so a caller does not take the old file for still there.
func TestSyncDirReportsAMissingDirectory(t *testing.T) {
	t.Parallel()

	err := syncDir(filepath.Join(t.TempDir(), "missing"))
	if err == nil && runtime.GOOS != "windows" {
		t.Error("a directory that is not there was flushed")
	}
}
