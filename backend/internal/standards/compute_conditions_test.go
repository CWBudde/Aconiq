package standards

import (
	"errors"
	"testing"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
)

var computeConditions = []error{
	acoustics.ErrNoReceivers, acoustics.ErrReceiverIDRequired, acoustics.ErrReceiverNotFinite, acoustics.ErrNoSources,
}

// requireOnlyCondition fails unless err is want and none of the other
// conditions.
func requireOnlyCondition(t *testing.T, name string, err error, want error) {
	t.Helper()

	for _, condition := range computeConditions {
		if got := errors.Is(err, condition); got != errors.Is(want, condition) {
			t.Errorf("%s: %v: errors.Is(%q) = %t", name, err, condition, got)
		}
	}
}

// Whatever words a kernel has for it, and however its entry point wraps them,
// the condition is found.
func TestKernelRefusalsAreTheConditionTheyName(t *testing.T) {
	t.Parallel()

	for _, tc := range computeRefusals {
		requireOnlyCondition(t, tc.name, tc.compute(nil), acoustics.ErrNoReceivers)
		requireOnlyCondition(t, tc.name, tc.compute([]geo.PointReceiver{{}}), acoustics.ErrReceiverIDRequired)
		requireOnlyCondition(t, tc.name, tc.compute([]geo.PointReceiver{{ID: "r1", Point: nowhere}}), acoustics.ErrReceiverNotFinite)
		requireOnlyCondition(t, tc.name, tc.compute([]geo.PointReceiver{{ID: "r1"}}), acoustics.ErrNoSources)
	}

	want := map[string]error{
		"schall03 normative: no receivers":            acoustics.ErrNoReceivers,
		"schall03 normative: no sources":              acoustics.ErrNoSources,
		"schall03 normative: no receiver id":          acoustics.ErrReceiverIDRequired,
		"schall03 normative: receiver not finite":     acoustics.ErrReceiverNotFinite,
		"schall03 preview level: receiver not finite": acoustics.ErrReceiverNotFinite,
		"rls19-road level: receiver not finite":       acoustics.ErrReceiverNotFinite,
		"rls19-road level: no sources":                acoustics.ErrNoSources,
		"rls19-road scene: no receivers":              acoustics.ErrNoReceivers,
		"rls19-road receivers: no id":                 acoustics.ErrReceiverIDRequired,
		"rls19-road receivers: not finite":            acoustics.ErrReceiverNotFinite,
		"cnossos-road level: receiver not finite":     acoustics.ErrReceiverNotFinite,
		"cnossos-rail level: receiver not finite":     acoustics.ErrReceiverNotFinite,
		"cnossos-industry level: receiver not finite": acoustics.ErrReceiverNotFinite,
		"cnossos-industry level: no receiver id":      acoustics.ErrReceiverIDRequired,
		"cnossos-aircraft level: receiver not finite": acoustics.ErrReceiverNotFinite,
		"cnossos-aircraft level: no receiver id":      acoustics.ErrReceiverIDRequired,
		"bub-road level: receiver not finite":         acoustics.ErrReceiverNotFinite,
		"iso9613 receiver: no id":                     acoustics.ErrReceiverIDRequired,
		"iso9613 receiver: not finite":                acoustics.ErrReceiverNotFinite,
		"estimate: no receivers":                      acoustics.ErrNoReceivers,
		"beb-exposure: no road sources":               acoustics.ErrNoSources,
		"beb-exposure: no aircraft sources":           acoustics.ErrNoSources,
	}

	for _, tc := range singleRefusals {
		condition, ok := want[tc.name]
		if !ok {
			t.Errorf("%s: no condition is declared for it", tc.name)

			continue
		}

		requireOnlyCondition(t, tc.name, tc.compute(), condition)
	}
}
