package schall03

import (
	"math"
	"reflect"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Both chains compute the same outputs, unrounded shares included, on one
// goroutine and on several. The normative scene has walls, a barrier and
// several trains, so the workers share everything a walk reads.
func TestTheWorkersMoveNoLevel(t *testing.T) {
	t.Parallel()

	receivers, scene := probeNormativeScene(t, 200, 4)

	want, err := ComputeNormativeReceiverOutputsForScene(receivers, scene)
	if err != nil {
		t.Fatal(err)
	}

	previewReceivers, sources := probePreviewScene(6, 6)
	cfg, pack := DefaultPropagationConfig(), BuiltinDataPack()

	wantPreview, err := ComputeReceiverOutputsWithDataPack(previewReceivers, sources, cfg, pack)
	if err != nil {
		t.Fatal(err)
	}

	for _, workers := range []int{2, 5, 32} {
		got, err := ComputeNormativeReceiverOutputsForSceneProgress(t.Context(), receivers, scene, workers, nil)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("normative on %d workers differs from one (%v)", workers, err)
		}

		gotPreview, err := ComputeReceiverOutputsWithDataPackProgress(t.Context(), previewReceivers, sources, cfg, pack, workers, nil)
		if err != nil || !reflect.DeepEqual(gotPreview, wantPreview) {
			t.Errorf("preview on %d workers differs from one (%v)", workers, err)
		}
	}

	// A refusal names the receiver the serial walk would have stopped at.
	bad := append([]geo.PointReceiver(nil), previewReceivers...)
	bad[7].ID, bad[20].ID = "", ""
	bad[5].Point.X = math.NaN()

	_, serial := ComputeReceiverOutputsWithDataPack(bad, sources, cfg, pack)
	_, parallel := ComputeReceiverOutputsWithDataPackProgress(t.Context(), bad, sources, cfg, pack, 8, nil)

	if serial == nil || parallel == nil || serial.Error() != parallel.Error() {
		t.Errorf("refusals differ: %v, on 8 workers %v", serial, parallel)
	}
}
