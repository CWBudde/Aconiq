package cli

import (
	"errors"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

var failureConditions = []error{
	projectfs.ErrNotInitialized, projectfs.ErrNoModel, projectfs.ErrNoTerrain, projectfs.ErrManifestDamaged, projectfs.ErrModelDamaged, projectfs.ErrTerrainDamaged, run.ErrModelFileMissing,
	framework.ErrUnknownStandard, framework.ErrUnknownVersion, framework.ErrUnknownProfile, framework.ErrInvalidParameter,
	acoustics.ErrNoSources, acoustics.ErrNoReceivers, acoustics.ErrReceiverIDRequired, acoustics.ErrReceiverNotFinite, acoustics.ErrRefusedInput,
}

// commandError runs a row of the failure tables in this process and returns
// the error its command ends with, the one Execute takes the exit code from.
func commandError(t *testing.T, name string) error {
	t.Helper()

	rows := slices.Concat(cliRunFailures, cliModelFailures, cliOtherFailures)

	index := slices.IndexFunc(rows, func(row cliFailure) bool { return row.name == name })
	if index < 0 {
		t.Fatalf("no failure is called %q", name)
	}

	row := rows[index]

	projectDir := row.project(t)
	for file, content := range row.files {
		writeProjectFile(t, projectDir, file, content)
	}

	return runCLI(append([]string{"--project", projectDir}, row.args...)...)
}

// A failure is still the condition it started as when it leaves the command,
// and none of the others.
func TestCommandErrorsAreTheConditionTheyStartedAs(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]error{
		"project not initialised: run":                  projectfs.ErrNotInitialized,
		"project not initialised: run estimate":         projectfs.ErrNotInitialized,
		"project not initialised: import":               projectfs.ErrNotInitialized,
		"project not initialised: export":               projectfs.ErrNotInitialized,
		"project not initialised: status":               projectfs.ErrNotInitialized,
		"project not initialised: validate":             projectfs.ErrNotInitialized,
		"project not initialised: delete-run":           projectfs.ErrNotInitialized,
		"project not initialised: reattach-facades":     projectfs.ErrNotInitialized,
		"no model: import windows":                      projectfs.ErrNoModel,
		"no model: run":                                 projectfs.ErrNoModel,
		"no model: run estimate":                        projectfs.ErrNoModel,
		"model file is missing":                         run.ErrModelFileMissing,
		"no model: reattach-facades":                    projectfs.ErrNoModel,
		"unknown standard":                              framework.ErrUnknownStandard,
		"unknown standard: estimate":                    framework.ErrUnknownStandard,
		"unknown standard version":                      framework.ErrUnknownVersion,
		"unknown standard profile":                      framework.ErrUnknownProfile,
		"unknown parameter":                             framework.ErrInvalidParameter,
		"parameter is not a float":                      framework.ErrInvalidParameter,
		"parameter is below its minimum":                framework.ErrInvalidParameter,
		"parameter is not in its enum":                  framework.ErrInvalidParameter,
		"no receivers in custom mode":                   acoustics.ErrNoReceivers,
		"no receivers in custom mode: estimate":         acoustics.ErrNoReceivers,
		"no sources: beb-exposure":                      acoustics.ErrNoSources,
		"no sources: cnossos-road":                      acoustics.ErrNoSources,
		"no sources: cnossos-industry":                  acoustics.ErrNoSources,
		"no sources: buf-aircraft":                      acoustics.ErrNoSources,
		"no sources: dummy-freefield":                   acoustics.ErrNoSources,
		"no sources: iso9613":                           acoustics.ErrNoSources,
		"no sources: rls19-road":                        acoustics.ErrNoSources,
		"every source is rejected":                      acoustics.ErrNoSources,
		"manifest is not JSON: run":                     projectfs.ErrManifestDamaged,
		"invalid receiver mode":                         nil,
		"terrain file is gone":                          projectfs.ErrNoTerrain,
		"terrain file is damaged":                       projectfs.ErrTerrainDamaged,
		"cnossos-road source of negative speed":         acoustics.ErrRefusedInput,
		"custom mode over proposed receivers":           nil,
		"scaffold without --experimental: cnossos-road": nil,
		"proposed source under a normative standard":    nil,
		"facade mode for a standard without a rule":     nil,
		"import windows into a damaged model":           nil,
		"export of an unknown run":                      nil,
		"run id is taken":                               nil,
		"unknown scenario":                              nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := commandError(t, name)
			if err == nil {
				t.Fatal("the command did not fail")
			}

			for _, condition := range failureConditions {
				if got := errors.Is(err, condition); got != errors.Is(want, condition) {
					t.Errorf("%v: errors.Is(%q) = %t", err, condition, got)
				}
			}
		})
	}
}

func TestCommandErrorsCarryTheGeometryReason(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]modules.GeometryReason{
		"line with a height at some points only":           modules.GeometryReasonMixedDimensions,
		"line with a height at some points only: estimate": modules.GeometryReasonMixedDimensions,
		"line height is not a number":                      modules.GeometryReasonNumber,
		"line height is a bool":                            modules.GeometryReasonNumber,
		"line height is not finite":                        modules.GeometryReasonNotFinite,
		"track height is not a number: cnossos-aircraft":   modules.GeometryReasonNumber,
		"track height is not a number: buf-aircraft":       modules.GeometryReasonNumber,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var refused *modules.GeometryError

			err := commandError(t, name)
			if !errors.As(err, &refused) || refused.Reason != want {
				t.Errorf("%v: found %+v, want reason %q", err, refused, want)
			}
		})
	}
}
