package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

func mergeInputPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))

	for _, rawPath := range paths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}

		normalized := filepath.ToSlash(trimmed)
		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}

	return out
}

var (
	// ErrModelFileMissing is a request for a model file that is not there. The
	// project's own model missing is projectfs.ErrNoModel.
	ErrModelFileMissing = errors.New("model file is missing")

	// errNoModelFile is a path that holds no model document: a directory, a path
	// that leads through a file, or a file that is not one.
	errNoModelFile = errors.New("not a model file")
)

// isNoFilePath reports whether reading path failed with err because the path
// itself can name no file: it is a directory, or it leads through a file.
func isNoFilePath(path string, err error) bool {
	if errors.Is(err, syscall.ENOTDIR) {
		return true
	}

	info, statErr := os.Stat(path)

	return statErr == nil && info.IsDir()
}

func LoadValidatedModel(modelPath string, projectCRS string, sourcePath string) (modelgeojson.Model, error) {
	payload, err := os.ReadFile(modelPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return modelgeojson.Model{}, domainerrors.New(domainerrors.KindNotFound, "cli.loadValidatedModel", "model file not found: "+modelPath, err)
		}

		if isNoFilePath(modelPath, err) {
			return modelgeojson.Model{}, domainerrors.New(domainerrors.KindUserInput, "cli.loadValidatedModel", "read model file "+modelPath, domainerrors.Mark(err, errNoModelFile))
		}

		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindInternal, "cli.loadValidatedModel", "read model file "+modelPath, err)
	}

	model, err := modelgeojson.Normalize(payload, projectCRS, sourcePath)
	if err != nil {
		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindValidation, "cli.loadValidatedModel", "normalize model file", domainerrors.Mark(err, errNoModelFile))
	}

	report := modelgeojson.Validate(model)
	if report.ErrorCount() > 0 {
		messages := make([]string, 0, len(report.Errors))
		for _, issue := range report.Errors {
			messages = append(messages, fmt.Sprintf("%s: %s", issue.Code, issue.Message))
		}

		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindValidation, "cli.loadValidatedModel", projectio.SummarizeValidationErrors(messages, 5), nil)
	}

	return model, nil
}
