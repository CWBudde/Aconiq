package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/spf13/cobra"
)

func newValidateCommand(a *app) *cobra.Command {
	var (
		inputPath   string
		writeReport bool
	)

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate GeoJSON model data for schema and geometry sanity",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runValidateCommand(cmd, a, inputPath, writeReport)
		},
	}

	cmd.Flags().StringVar(&inputPath, "input", "", "Path to GeoJSON file to validate (defaults to .noise/model/model.normalized.geojson)")
	cmd.Flags().BoolVar(&writeReport, "write-report", true, "Write validation report to .noise/model/validation-report.json")

	return cmd
}

func runValidateCommand(cmd *cobra.Command, a *app, inputPath string, writeReport bool) error {
	store, err := projectfs.New(a.Config.ProjectPath)
	if err != nil {
		return fmt.Errorf("open project %s: %w", a.Config.ProjectPath, err)
	}

	proj, err := store.Load()
	if err != nil {
		return fmt.Errorf("load project manifest: %w", err)
	}

	if inputPath == "" {
		inputPath = filepath.Join(".noise", "model", "model.normalized.geojson")
	}

	absoluteInput := projectio.ResolvePath(store.Root(), inputPath)

	payload, err := os.ReadFile(absoluteInput)
	if err != nil {
		return domainerrors.New(domainerrors.KindUserInput, "cli.validate", "read input file: "+absoluteInput, err)
	}

	relInput := projectio.RelativePath(store.Root(), absoluteInput)

	model, err := modelgeojson.Normalize(payload, proj.CRS, relInput)
	if err != nil {
		return domainerrors.New(domainerrors.KindValidation, "cli.validate", "invalid geojson input", err)
	}

	report := modelgeojson.Validate(model)

	if writeReport {
		err = persistValidationReport(store, &proj, report)
		if err != nil {
			return err
		}
	}

	a.Logger.Info(
		"validation completed",
		"input", relInput,
		"feature_count", len(model.Features),
		"errors", report.ErrorCount(),
		outputFieldWarnings, report.WarningCount(),
	)

	if a.Config.JSONLogs {
		jsonPayload := map[string]any{
			"command":           "validate",
			"input":             relInput,
			"feature_count":     len(model.Features),
			"errors":            report.ErrorCount(),
			outputFieldWarnings: report.WarningCount(),
		}

		if writeReport {
			reportPath := filepath.Join(store.Root(), ".noise", "model", "validation-report.json")
			jsonPayload["report_path"] = projectio.RelativePath(store.Root(), reportPath)
		}

		writeErr := writeCommandOutput(cmd.OutOrStdout(), true, jsonPayload)
		if writeErr != nil {
			return writeErr
		}

		return validationReportError(report)
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Validated %d features from %s\n", len(model.Features), relInput)
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Errors: %d\n", report.ErrorCount())
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Warnings: %d\n", report.WarningCount())

	return validationReportError(report)
}

func persistValidationReport(store projectfs.Store, proj *project.Project, report modelgeojson.ValidationReport) error {
	reportPath := filepath.Join(store.Root(), ".noise", "model", "validation-report.json")

	err := projectio.WriteJSONFile(reportPath, report)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	saved, err := saveArtifactRefs(store, project.ArtifactRef{
		ID:        project.ArtifactIDModelValidation,
		Kind:      project.ArtifactKindModelValidationReport,
		Path:      projectio.RelativePath(store.Root(), reportPath),
		CreatedAt: nowUTC(),
	})
	if err != nil {
		return err
	}

	*proj = saved

	return nil
}

func validationReportError(report modelgeojson.ValidationReport) error {
	if report.ErrorCount() == 0 {
		return nil
	}

	messages := make([]string, 0, len(report.Errors))
	for _, issue := range report.Errors {
		messages = append(messages, fmt.Sprintf("%s: %s", issue.Code, issue.Message))
	}

	return domainerrors.New(domainerrors.KindValidation, "cli.validate", projectio.SummarizeValidationErrors(messages, 5), nil)
}
