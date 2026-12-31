package modules_test

import (
	"math"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/aconiq/backend/internal/wasmkernel"
)

// The two targets have to agree: the browser computes the same model as
// `aconiq run`, so the ground both stand the receivers on is the same float,
// and a DTM one refuses the other refuses with the same sentence.
func TestRLS19ReceiverGroundMatchesTheKernel(t *testing.T) {
	t.Parallel()

	receivers := modules.RLS19TerrainReceivers()

	for name, model := range modules.RLS19SampledTerrains() {
		cli, err := modules.RLS19ReceiverGroundZ(receivers, model)
		if err != nil {
			t.Fatalf("%s: cli: %v", name, err)
		}

		kernel, err := wasmkernel.TerrainAtGridCenter(model, receivers)
		if err != nil {
			t.Fatalf("%s: kernel: %v", name, err)
		}

		if math.Float64bits(cli) != math.Float64bits(kernel) {
			t.Errorf("%s: cli ground %v, kernel ground %v", name, cli, kernel)
		}
	}

	none := modules.RLS19UncoveredTerrain()

	_, cliErr := modules.RLS19ReceiverGroundZ(receivers, none)
	_, kernelErr := wasmkernel.TerrainAtGridCenter(none, receivers)

	if cliErr == nil || kernelErr == nil {
		t.Fatalf("a DTM covering no receiver must be refused by both: cli %v, kernel %v", cliErr, kernelErr)
	}

	// The diagnosis is shared; only the remedy names each target's own way of
	// loading a DTM.
	cliMessage := cliErr.Error()
	kernelMessage := kernelErr.Error()

	from, to := strings.Index(kernelMessage, "covers none"), strings.Index(kernelMessage, "Check that")
	if from < 0 || to < from {
		t.Fatalf("the kernel's refusal has changed shape: %s", kernelMessage)
	}

	diagnosis := kernelMessage[from:to]

	if !strings.Contains(cliMessage, diagnosis) {
		t.Errorf("the two targets refuse in different words:\ncli:    %s\nkernel: %s", cliMessage, kernelMessage)
	}
}
