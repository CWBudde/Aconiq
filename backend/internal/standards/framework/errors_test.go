package framework

import (
	"errors"
	"testing"
)

func TestRefusalsNameWhatIsUnknownOrInvalid(t *testing.T) {
	t.Parallel()

	registry, err := NewRegistry(descriptorWithTier(EvidenceTierTestFixture))
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}

	resolve := func(id, version, profile string) error {
		_, err := registry.Resolve(id, version, profile)

		return err
	}

	limit := 1.0
	schema := ParameterSchema{Parameters: []ParameterDefinition{
		{Name: "needed", Kind: ParameterKindInt, Required: true, Min: &limit},
	}}

	normalize := func(raw map[string]string) error {
		_, err := schema.NormalizeAndValidate(raw)

		return err
	}

	conditions := []error{ErrUnknownStandard, ErrUnknownVersion, ErrUnknownProfile, ErrInvalidParameter}

	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"standard":            {resolve("nope", "", ""), ErrUnknownStandard},
		"version":             {resolve("dummy", "nope", ""), ErrUnknownVersion},
		"profile":             {resolve("dummy", "", "nope"), ErrUnknownProfile},
		"undeclared":          {normalize(map[string]string{"nope": "1"}), ErrInvalidParameter},
		"missing":             {normalize(nil), ErrInvalidParameter},
		"of the wrong kind":   {normalize(map[string]string{"needed": "x"}), ErrInvalidParameter},
		"outside its bounds":  {normalize(map[string]string{"needed": "0"}), ErrInvalidParameter},
		"no standard is none": {resolve("", "", ""), nil},
	} {
		if tc.err == nil {
			t.Errorf("%s: not refused", name)
		}

		for _, condition := range conditions {
			if got := errors.Is(tc.err, condition); got != errors.Is(tc.want, condition) {
				t.Errorf("%s: %v: errors.Is(%q) = %t", name, tc.err, condition, got)
			}
		}
	}
}
