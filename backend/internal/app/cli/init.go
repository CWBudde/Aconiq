package cli

import (
	"fmt"
	"log/slog"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var (
		projectName string
		crs         string
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a project folder and manifest",
		RunE: func(cmd *cobra.Command, args []string) error {
			state, ok := stateFromCommand(cmd)
			if !ok {
				return domainerrors.New(domainerrors.KindInternal, "cli.init", "command state unavailable", nil)
			}

			store, err := projectfs.New(state.Config.ProjectPath)
			if err != nil {
				return fmt.Errorf("open project %s: %w", state.Config.ProjectPath, err)
			}

			proj, err := store.Init(projectName, crs)
			if err != nil {
				return fmt.Errorf("initialize project %s: %w", projectName, err)
			}

			state.Logger.Info(
				"project initialized",
				"project_id", proj.ProjectID,
				"project", store.Root(),
				"manifest", store.ManifestPath(),
			)

			warnUntransformableCRS(state.Logger, proj.CRS)

			if state.Config.JSONLogs {
				return writeCommandOutput(cmd.OutOrStdout(), true, map[string]string{
					"command":       "init",
					"project_id":    proj.ProjectID,
					"project_name":  proj.Name,
					"project_path":  store.Root(),
					"manifest_path": store.ManifestPath(),
					"crs":           proj.CRS,
				})
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Initialized project %q at %s\n", proj.Name, store.Root())
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Manifest: %s\n", store.ManifestPath())

			return nil
		},
	}

	cmd.Flags().StringVar(&projectName, "name", "", "Project display name (defaults to project directory name)")
	cmd.Flags().StringVar(&crs, "crs", "EPSG:4326", "Project CRS identifier, EPSG:<code> or WKT:<definition> (a geographic CRS is projected into ETRS89 / UTM at run time)")

	return cmd
}

// warnUntransformableCRS logs a warning when crs is an EPSG code no transform
// exists for. The project works as long as everything imported is already in
// that CRS. A WKT identifier carries no code to check.
func warnUntransformableCRS(logger *slog.Logger, crs string) {
	parsed, err := geo.ParseCRS(crs)
	if err != nil {
		return
	}

	code := parsed.EPSGCode()
	if code == 0 || geo.IsSupportedEPSG(code) {
		return
	}

	codes := geo.SupportedEPSGCodes()

	supported := make([]string, 0, len(codes))
	for _, supportedCode := range codes {
		supported = append(supported, fmt.Sprintf("EPSG:%d", supportedCode))
	}

	logger.Warn(
		"project CRS is not supported for coordinate transforms; data in any other CRS cannot be imported",
		"crs", parsed.ID,
		"supported", strings.Join(supported, ", "),
	)
}
