// Package atomicfile holds one way of replacing a file's contents: write a
// temporary file beside the destination, then rename it over the top.
//
// The rule is that every writer that replaces a project or export artifact
// from a finished buffer goes through it - the manifest and the other JSON
// artifacts, terrain.tif, run.log, the engine's run state and chunk caches,
// result rasters and receiver tables, reports, bundle files and the OpenAPI
// document. A reader of any of them, in this process or in an `aconiq run`
// subprocess, sees the old file or the new one, never a prefix.
//
// It exists for the reason internal/jsonio exists: the bytes were already
// shared, the mechanism around them was not. `io/projectfs` replaced a file
// through a temporary file and a rename while `app/cli` called os.WriteFile
// directly, so the same artifact was written atomically through the HTTP API
// and non-atomically through the CLI - a crash part-way through the second
// left a truncated run summary, validation report or import report where a
// reader expects whole JSON.
//
// A writer that holds no finished buffer uses WriteStream, which hands out the
// temporary file as an io.Writer: the report PDF, the receiver-table CSV, the
// export bundle's file copies, the SoundPLAN terrain and the LGLN tile cache.
// One that needs a path, because something else opens the file, uses WriteVia:
// the three GeoPackage exports, which SQLite writes itself. Writers that
// replace nothing are out of scope: an append (projectfs.appendRunLogNote), an
// http.ResponseWriter, and the golden and acceptance snapshot writers, which
// run only under UPDATE_GOLDEN. So is cli's run profile, whose temporary file
// is open for as long as the run it measures.
//
// A rename makes the replacement atomic for readers, not durable: without an
// fsync, a power loss can still leave an empty or stale file behind. Only what
// a user cannot recompute pays for one - the project manifest, the model and
// the terrain, through WriteFileSynced and StageSynced (owner decision,
// 2026-12-22). Results, reports, exports and caches are not synced.
//
// What stays with the callers is the encoding and the error taxonomy, because
// neither is shared. `app/cli` and `io/projectfs` wrap a failure as
// domainerrors.New under their own op string, which is what the CLI derives
// its exit code from, and the rest wrap it with fmt.Errorf in their own words;
// jsonio.Marshal says only that marshalling failed. This package says only
// that the write failed, and names the file by its base name alone.
package atomicfile

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
)

// createAttempts bounds the search for an unused temporary name, as
// os.CreateTemp bounds its own.
const createAttempts = 10000

// errWindowsInvalidFunction is ERROR_INVALID_FUNCTION. Only on Windows: the same
// number is EPERM elsewhere.
const errWindowsInvalidFunction = syscall.Errno(1)

// ErrNotFlushed is a synced write that is in place for every reader and that
// the disk has not confirmed: the old bytes are gone, and a power loss may
// still lose the new ones.
var ErrNotFlushed = errors.New("written, but not confirmed on disk")

// WriteFile replaces path with data through a temporary file in the same
// directory, so a reader sees either the old bytes or the new ones.
//
// The temporary name is unique per call, and that is the point rather than a
// detail. Both writers this was lifted from used to derive it from the
// destination, so every writer in every process shared one name: two
// concurrent writes truncated and refilled the same temp file, the first
// rename carried the second writer's bytes, and the second rename failed
// because the file it had written was already gone. The project manifest has a
// cross-process writer - the `aconiq run` subprocess - so no in-process lock
// can close that; a unique name can.
//
// The parent directory is not created. A caller that may be writing into a new
// directory calls os.MkdirAll first, which is what both do today, because the
// mode that directory should carry is theirs to decide.
//
// os.CreateTemp creates with 0o600, which is the mode every call site wrote.
//
// The rename replaces an existing destination on every target this project
// releases for, Windows included: os.Rename documents that contract, and on
// Windows it reaches MoveFileEx with MOVEFILE_REPLACE_EXISTING rather than the
// bare MoveFile that syscall.Rename uses and that does refuse an existing
// name. io/projectfs has replaced the manifest this way since before this
// package existed.
func WriteFile(path string, data []byte) error {
	staged, err := Stage(path, data)
	if err != nil {
		return err
	}

	return staged.Commit()
}

// WriteFileSynced is WriteFile for a file that must survive a power loss: the
// bytes are flushed to disk before the rename, and the rename after it.
func WriteFileSynced(path string, data []byte) error {
	staged, err := StageSynced(path, data)
	if err != nil {
		return err
	}

	return staged.Commit()
}

// WriteStream replaces path with whatever write puts into the io.Writer it is
// given, for a caller that holds no finished buffer. When write fails, the
// temporary file is removed and path keeps its old bytes.
//
// perm is the mode a new file gets before the umask, as in os.OpenFile. It is a
// parameter because these writers did not all create 0o600 files, and moving
// them here must not lock a group out of an export it could read before. A file
// already at path passes its own mode on, as it did when it was written in
// place: replacing a report somebody made private must not publish it.
//
// write's error is returned unwrapped, so a caller's own classification and
// wording survive; an error of this package names the file by its base name.
func WriteStream(path string, perm os.FileMode, write func(w io.Writer) error) error {
	mode, replacing := existingMode(path)
	if replacing {
		perm = 0o600 // until the content is complete and takes over mode
	}

	tmp, err := createTemp(path, perm)
	if err != nil {
		return err
	}

	staged := &Staged{tmpPath: tmp.Name(), path: path, synced: false}
	// Also on a panic in write; after the Commit it does nothing.
	defer staged.Discard()

	err = write(tmp)
	if err != nil {
		_ = tmp.Close()

		return err
	}

	err = tmp.Close()
	if err != nil {
		return fmt.Errorf("close temporary %s: %w", filepath.Base(path), err)
	}

	return staged.commitWithMode(mode)
}

// WriteVia is WriteStream for a file something else opens by name: write gets
// the path of an empty temporary file beside the destination. It must have
// closed the file by the time it returns, because Windows renames no open one,
// and must remove any other file it created next to it.
func WriteVia(path string, perm os.FileMode, write func(tmpPath string) error) error {
	mode, replacing := existingMode(path)
	if replacing {
		perm = 0o600 // until the content is complete and takes over mode
	}

	tmp, err := createTemp(path, perm)
	if err != nil {
		return err
	}

	staged := &Staged{tmpPath: tmp.Name(), path: path, synced: false}
	defer staged.Discard()

	err = tmp.Close()
	if err != nil {
		return fmt.Errorf("close temporary %s: %w", filepath.Base(path), err)
	}

	err = write(staged.tmpPath)
	if err != nil {
		return err
	}

	return staged.commitWithMode(mode)
}

// existingMode returns the permission bits of the regular file at path, and
// whether there is one.
func existingMode(path string) (os.FileMode, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}

	return info.Mode().Perm(), true
}

// createTemp is os.CreateTemp with a mode: that one always creates 0o600, and a
// chmod afterwards could not honour a umask it cannot read.
func createTemp(path string, perm os.FileMode) (*os.File, error) {
	for range createAttempts {
		//nolint:gosec // the name only has to be unused, not unpredictable: O_EXCL refuses one that exists
		name := path + "." + strconv.FormatUint(rand.Uint64(), 10) + ".tmp"

		file, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			return file, nil
		}

		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create temporary file for %s: %w", filepath.Base(path), err)
		}
	}

	return nil, fmt.Errorf("create temporary file for %s: %w", filepath.Base(path), os.ErrExist)
}

// Staged is a temporary file written beside its destination and not yet
// renamed over it: WriteFile split in two, for a caller that has to check a
// precondition after the bytes are on disk and before anyone can see them.
//
// The case it exists for is a compare-and-write. A writer that stages first,
// then takes its lock, checks and commits, holds the lock for a rename rather
// than for the encoding and the write; and a refused write is a Discard that
// never touched the destination. Checking under the lock while writing the
// destination outside it does not hold: the refused write has already landed.
//
// The temporary file shares the destination's directory, so Commit is a
// rename on one filesystem and atomic like WriteFile's.
type Staged struct {
	tmpPath string
	path    string
	// synced says the bytes were flushed, so Commit flushes the rename too.
	synced bool
}

// Stage writes data to a uniquely named temporary file beside path and returns
// it uncommitted. The destination is not touched. The caller must Commit or
// Discard it.
func Stage(path string, data []byte) (*Staged, error) {
	return stage(path, data, false)
}

// StageSynced is Stage for a file that must survive a power loss. The flush of
// the bytes happens here, before a caller takes its lock; Commit adds only the
// flush of the directory.
func StageSynced(path string, data []byte) (*Staged, error) {
	return stage(path, data, true)
}

func stage(path string, data []byte, synced bool) (*Staged, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create temporary file for %s: %w", filepath.Base(path), err)
	}

	tmpPath := tmp.Name()

	_, err = tmp.Write(data)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)

		return nil, fmt.Errorf("write temporary %s: %w", filepath.Base(path), err)
	}

	if synced {
		err = syncFile(tmp)
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)

			return nil, fmt.Errorf("sync temporary %s: %w", filepath.Base(path), err)
		}
	}

	err = tmp.Close()
	if err != nil {
		_ = os.Remove(tmpPath)

		return nil, fmt.Errorf("close temporary %s: %w", filepath.Base(path), err)
	}

	return &Staged{tmpPath: tmpPath, path: path, synced: synced}, nil
}

// Commit renames the staged file over its destination. On failure the
// temporary file is removed and the destination keeps its old bytes. Either
// way the Staged is spent: a later Discard does nothing, so a caller may defer
// Discard for every staged file and Commit the ones it keeps.
//
// A synced file has one more way to fail, ErrNotFlushed: the destination holds
// the new bytes, but the disk has not confirmed the rename.
func (s *Staged) Commit() error {
	tmpPath := s.tmpPath
	s.tmpPath = ""

	err := os.Rename(tmpPath, s.path)
	if err != nil {
		_ = os.Remove(tmpPath)

		return fmt.Errorf("rename temporary %s: %w", filepath.Base(s.path), err)
	}

	if s.synced {
		err = syncDir(filepath.Dir(s.path))
		if err != nil {
			return fmt.Errorf("%s: %w: %w", filepath.Base(s.path), ErrNotFlushed, err)
		}
	}

	return nil
}

// MkdirAllSynced is os.MkdirAll for a directory that must survive a power loss:
// it also flushes the parent of every directory it created, which is where the
// new name is stored. Flushing a file inside does not reach it.
func MkdirAllSynced(path string, perm os.FileMode) error {
	var parents []string

	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		_, err := os.Stat(dir)
		if !errors.Is(err, os.ErrNotExist) || dir == filepath.Dir(dir) {
			break
		}

		parents = append(parents, filepath.Dir(dir))
	}

	err := os.MkdirAll(path, perm)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	for _, parent := range parents {
		err = syncDir(parent)
		if err != nil {
			return fmt.Errorf("%s: %w: %w", filepath.Base(parent), ErrNotFlushed, err)
		}
	}

	return nil
}

// syncFile flushes file, and accepts a filesystem that cannot: a project on a
// network share must stay writable there, as it was before anything was synced.
func syncFile(file *os.File) error {
	err := file.Sync()
	if cannotSync(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("flush to disk: %w", err)
	}

	return nil
}

// cannotSync reports whether err says that the filesystem has no flush, rather
// than that a flush failed. Drivers do not agree on the code: beside the ones
// errors.ErrUnsupported covers, EINVAL is POSIX's, ENOTTY is what some macOS
// drivers answer F_FULLFSYNC with, and Windows has ERROR_INVALID_FUNCTION.
func cannotSync(err error) bool {
	return errors.Is(err, errors.ErrUnsupported) ||
		errors.Is(err, syscall.EINVAL) ||
		errors.Is(err, syscall.ENOTTY) ||
		(runtime.GOOS == "windows" && errors.Is(err, errWindowsInvalidFunction))
}

// syncDir flushes the names in dir. Windows cannot flush a directory, and a
// directory that may be written but not read cannot be opened for it; neither
// is a failed flush.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	handle, err := os.Open(dir)
	if errors.Is(err, os.ErrPermission) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open directory: %w", err)
	}

	defer func() { _ = handle.Close() }()

	err = handle.Sync()
	// EBADF is what some network filesystems answer for a directory.
	if cannotSync(err) || errors.Is(err, syscall.EBADF) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("flush directory to disk: %w", err)
	}

	return nil
}

// Discard removes the staged file without touching the destination. It does
// nothing on a nil Staged or one already committed or discarded — after a
// Commit the temporary name is free again, and removing it blind could delete
// another writer's file.
func (s *Staged) Discard() {
	if s == nil || s.tmpPath == "" {
		return
	}

	_ = os.Remove(s.tmpPath)
	s.tmpPath = ""
}

// commitWithMode is Commit after giving the staged file mode, the bits of the
// file it replaces; zero keeps the ones it was created with. A filesystem that
// refuses the change leaves 0o600, which shows the file to nobody new.
func (s *Staged) commitWithMode(mode os.FileMode) error {
	if mode != 0 {
		_ = os.Chmod(s.tmpPath, mode)
	}

	return s.Commit()
}
