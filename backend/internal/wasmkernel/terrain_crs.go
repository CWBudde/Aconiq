package wasmkernel

import (
	"encoding/json"
	"fmt"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
)

// TerrainCRSResponse is what `aconiq.terrainCRS` answers.
type TerrainCRSResponse struct {
	// Named is the CRS the file names, or empty when it names none.
	Named string `json:"named"`
	// Choices are the CRS LoadTerrain can be told for such a file, the best one
	// first: those with the coordinates of Named. Empty beside a Named that this
	// build cannot transform.
	Choices []string `json:"choices"`
}

// TerrainCRS answers which CRS a GeoTIFF names, for the import form to preselect.
// It reads the tags only, touches no loaded terrain, and has nothing to refuse:
// a file that is no GeoTIFF names no CRS, and LoadTerrain says what is wrong with
// it. LoadTerrain is still told the CRS, because files are sometimes labelled
// wrongly and the user decides.
func TerrainCRS(data []byte) ([]byte, error) {
	resp := TerrainCRSResponse{Choices: []string{}}

	code, named := terrain.NamedEPSG(data)
	if named {
		resp.Named = epsgID(code)
		for _, choice := range geo.SupportedEPSGWithCoordinatesOf(code) {
			resp.Choices = append(resp.Choices, epsgID(choice))
		}
	}

	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("marshal terrain CRS: %w", err)
	}

	return out, nil
}

func epsgID(code int) string { return fmt.Sprintf("EPSG:%d", code) }
