package cli

import (
	"fmt"
	"path/filepath"

	"github.com/aconiq/backend/internal/api/httpv1"
	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/spf13/cobra"
)

func newOpenAPICommand(a *app) *cobra.Command {
	var (
		outPath   string
		serverURL string
	)

	cmd := &cobra.Command{
		Use:   "openapi",
		Short: "Export OpenAPI contract for local API v1",
		RunE: func(cmd *cobra.Command, args []string) error {
			if outPath == "" {
				outPath = filepath.Join(".noise", "api", "openapi.v1.json")
			}

			resolvedOut := projectio.ResolvePath(a.Config.ProjectPath, outPath)

			err := httpv1.WriteOpenAPISpec(resolvedOut, serverURL)
			if err != nil {
				return domainerrors.New(domainerrors.KindInternal, "cli.openapi", "write openapi spec", err)
			}

			if a.Config.JSONLogs {
				return writeCommandOutput(cmd.OutOrStdout(), true, map[string]any{
					"command": "openapi",
					"out":     resolvedOut,
				})
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "OpenAPI exported: %s\n", resolvedOut)

			return nil
		},
	}

	cmd.Flags().StringVar(&outPath, "out", filepath.Join(".noise", "api", "openapi.v1.json"), "Output path for OpenAPI JSON file")
	cmd.Flags().StringVar(&serverURL, "server-url", "", "Server URL to embed in OpenAPI servers[0].url")

	return cmd
}
