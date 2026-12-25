package modules

import (
	"testing"

	"github.com/aconiq/backend/internal/standards/schall03"
)

// The searches round a pocket that passed their budget are summed over the
// receivers that carry normative levels; a preview receiver carries none.
func TestSchall03PocketBudgetFallbacksAreSummed(t *testing.T) {
	t.Parallel()

	outputs := []schall03.ReceiverOutput{
		{Normative: &schall03.NormativeReceiverLevels{PocketBudgetFallbacks: 2}},
		{},
		{Normative: &schall03.NormativeReceiverLevels{}},
		{Normative: &schall03.NormativeReceiverLevels{PocketBudgetFallbacks: 3}},
	}

	if got := schall03PocketBudgetFallbacks(outputs); got != 5 {
		t.Errorf("fallbacks %d, want 5", got)
	}

	if got := schall03PocketBudgetFallbacks(nil); got != 0 {
		t.Errorf("fallbacks %d without receivers, want 0", got)
	}
}
