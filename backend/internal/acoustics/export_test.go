package acoustics

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// A band no indicator is called like would be written as a grid of 0 dB.
func TestExportRefusesABandThatIsNoIndicator(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "results")

	_, err := ExportResultBundle(dir, ResultBundle{
		StandardID: "std",
		Indicators: []string{"Lden"},
		Bands:      []string{"Lden", "Lngiht"},
		Receivers:  1,
		Receiver: func(int) (geo.PointReceiver, map[string]float64) {
			return geo.PointReceiver{ID: "r1", HeightM: 4}, map[string]float64{"Lden": 50}
		},
	}, results.GridLayout{Width: 1, Height: 1})

	const want = `raster band "Lngiht" is not one of the indicators ["Lden"]`
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}

	_, err = os.Stat(dir)
	if !os.IsNotExist(err) {
		t.Errorf("the refused bundle made its directory: %v", err)
	}
}
