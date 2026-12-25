package projectio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aconiq/backend/internal/atomicfile"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/jsonio"
)

// ResolvePath reads a path a person or the manifest gave: an absolute one is
// itself, any other is relative to baseDir.
func ResolvePath(baseDir string, value string) string {
	if filepath.IsAbs(value) {
		return value
	}

	return filepath.Join(baseDir, value)
}

// RelativePath is absPath as the manifest and the reports record it: relative to
// baseDir and with forward slashes, or absolute when no relative path exists.
func RelativePath(baseDir string, absPath string) string {
	rel, err := filepath.Rel(baseDir, absPath)
	if err != nil {
		return filepath.ToSlash(absPath)
	}

	return filepath.ToSlash(rel)
}

// WriteJSONFile replaces the JSON artifact at path whole, creating its directory
// when there is none.
func WriteJSONFile(path string, value any) error {
	return writeJSONFileWith(path, value, atomicfile.WriteFile)
}

// WriteModelJSONFile is WriteJSONFile for the project model, which no run can
// recompute and which is therefore flushed to disk, as projectfs.SaveModel does.
func WriteModelJSONFile(path string, value any) error {
	return writeJSONFileWith(path, value, atomicfile.WriteFileSynced)
}

func writeJSONFileWith(path string, value any, write func(path string, data []byte) error) error {
	encoded, err := jsonio.Marshal(value)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.writeJSONFile", "encode "+path, err)
	}

	err = os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.writeJSONFile", "create directory for "+path, err)
	}

	// Atomic, so a crash part-way through leaves the previous artifact rather
	// than a truncated one. This used to be a bare os.WriteFile while the
	// projectfs twin renamed a temporary file into place, which meant the same
	// model files were replaced atomically through the HTTP API and
	// non-atomically through the CLI.
	//
	// The G703 suppression the direct write carried is gone with it: the taint
	// followed the CLI's --project / --out flags into os.WriteFile, and callers
	// build path from the project root plus a fixed artifact name.
	err = write(path, encoded)
	if err != nil {
		return domainerrors.New(domainerrors.KindInternal, "cli.writeJSONFile", "write "+path, err)
	}

	return nil
}

// UpsertArtifact returns artifacts with artifact in it, in place of any that
// carries its id.
func UpsertArtifact(artifacts []project.ArtifactRef, artifact project.ArtifactRef) []project.ArtifactRef {
	out := make([]project.ArtifactRef, 0, len(artifacts)+1)
	for _, current := range artifacts {
		if current.ID == artifact.ID {
			continue
		}

		out = append(out, current)
	}

	out = append(out, artifact)

	return out
}

// SummarizeValidationErrors joins the first limit errors into one line and counts
// the rest. A limit of 0 or less joins them all.
func SummarizeValidationErrors(errors []string, limit int) string {
	if len(errors) == 0 {
		return ""
	}

	if limit <= 0 || limit > len(errors) {
		limit = len(errors)
	}

	parts := make([]string, 0, limit)
	parts = append(parts, errors[:limit]...)

	summary := strings.Join(parts, "; ")
	if len(errors) > limit {
		summary += fmt.Sprintf(" (+%d more)", len(errors)-limit)
	}

	return summary
}
