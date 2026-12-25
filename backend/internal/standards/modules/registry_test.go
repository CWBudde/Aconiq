package modules

import (
	"strings"
	"testing"
)

func TestEveryModuleIsRegisteredCompleteAndOnce(t *testing.T) {
	t.Parallel()

	registered := All()
	if len(registered) == 0 {
		t.Fatal("no module is registered")
	}

	seen := make(map[string]bool, len(registered))

	for _, module := range registered {
		id := module.Descriptor.ID

		err := module.Validate()
		if err != nil {
			t.Errorf("standard %q: %v", id, err)
		}

		if seen[id] {
			t.Errorf("standard %q is registered twice", id)
		}

		seen[id] = true

		found, ok := For(id)
		if !ok || found.Descriptor.ID != id {
			t.Errorf("For(%q) = %q, %v", id, found.Descriptor.ID, ok)
		}
	}

	_, ok := For("not-a-standard")
	if ok {
		t.Error("For found a module for a standard nobody registered")
	}
}

// A registration that forgets a part names the part, rather than leaving a run
// to find out.
func TestValidateNamesWhatARegistrationLeavesOut(t *testing.T) {
	t.Parallel()

	for field, forget := range map[string]func(*Module){
		"ParamKeys":    func(m *Module) { m.ParamKeys = nil },
		"Provenance":   func(m *Module) { m.Provenance = nil },
		"StandardData": func(m *Module) { m.StandardData = nil },
		"Run":          func(m *Module) { m.Run = nil },
		"Estimate":     func(m *Module) { m.Estimate = nil },
	} {
		module := rls19RoadModule()
		forget(&module)

		err := module.Validate()
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("without %s: %v", field, err)
		}
	}

	module := rls19RoadModule()
	module.Descriptor.EvidenceTier = ""

	if module.Validate() == nil {
		t.Error("a descriptor without an evidence tier is accepted")
	}
}
