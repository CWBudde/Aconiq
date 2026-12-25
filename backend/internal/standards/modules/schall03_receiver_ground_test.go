package modules

import (
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
)

// halfSlope is ground that rises a metre in 16 northwards, with a height only
// where x is not negative.
type halfSlope struct{}

func (halfSlope) ElevationAt(x, y float64) (float64, bool) { return 100 + y/16, x >= 0 }
func (halfSlope) Bounds() [4]float64                       { return [4]float64{0, -1000, 1000, 1000} }
func (halfSlope) Info() terrain.Info                       { return terrain.Info{} }

// Schall 03 stands each receiver on its own ground. One the terrain does not
// reach stands on the mean of the others, not at sea level, and a terrain that
// reaches none is refused.
func TestSchall03ReceiversStandOnTheirOwnGround(t *testing.T) {
	t.Parallel()

	receivers := []geo.PointReceiver{
		{ID: "low", Point: geo.Point2D{X: 10, Y: 0}, HeightM: 4},
		{ID: "off", Point: geo.Point2D{X: -10, Y: 64}, HeightM: 4},
		{ID: "high", Point: geo.Point2D{X: 10, Y: 32}, HeightM: 4},
	}

	inputs, sampled, err := schall03ReceiverInputs(receivers, halfSlope{})
	if err != nil {
		t.Fatalf("schall03ReceiverInputs: %v", err)
	}

	if sampled != 2 {
		t.Errorf("sampled %d receivers, want 2", sampled)
	}

	for i, want := range []float64{100, 101, 102} {
		if inputs[i].TerrainZ != want || inputs[i].ID != receivers[i].ID {
			t.Errorf("receiver %q stands on %v m, want %v m", inputs[i].ID, inputs[i].TerrainZ, want)
		}
	}

	_, _, err = schall03ReceiverInputs(receivers[1:2], halfSlope{})
	if err == nil || !strings.Contains(err.Error(), "covers none of the 1 receivers") {
		t.Errorf("a terrain that reaches no receiver: %v", err)
	}
}
