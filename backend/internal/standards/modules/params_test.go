package modules

import (
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/standards/framework"
)

// A parameter name used to be written three times over — once in the standards
// module's published schema, once in the CLI parse, once in the module's
// provenance key list — with nothing tying the three together. The binding
// tables remove the repetition; this test is what makes the single-source claim
// enforceable rather than aspirational.
//
// It runs both directions. A parameter the schema declares but the CLI never
// binds is silently ignored at run time: the operator passes --param and the run
// keeps its default. A parameter the CLI binds but the schema does not declare
// can never be present in the normalized map, so the run fails with an internal
// error on a name the user cannot even pass.
func TestRunOptionsCoverParameterSchema(t *testing.T) {
	t.Parallel()

	for _, module := range All() {
		t.Run(module.Descriptor.ID, func(t *testing.T) {
			t.Parallel()

			boundKeys := module.ParamKeys

			bound := make(map[string]struct{}, len(boundKeys))
			for _, key := range boundKeys {
				if _, duplicate := bound[key]; duplicate {
					t.Errorf("parameter %q is bound twice", key)
				}

				bound[key] = struct{}{}
			}

			declared := framework.ParameterNames(module.Descriptor)

			for _, name := range declared {
				if _, found := bound[name]; !found {
					t.Errorf("parameter %q is declared by the schema but bound by no run option; passing --param %s=... would be silently ignored", name, name)
				}
			}

			for _, key := range boundKeys {
				if !slices.Contains(declared, key) {
					t.Errorf("parameter %q is bound by a run option but declared by no profile schema; it can never reach the parser", key)
				}
			}
		})
	}
}
