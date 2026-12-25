package standards

import (
	"fmt"

	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// NewRegistry returns the local standards registry used by CLI runs: the
// descriptor of every module `aconiq run` can compute, and of nothing else. A
// module whose registration leaves something out is refused here, so it cannot
// be offered either.
func NewRegistry() (framework.Registry, error) {
	registered := modules.All()
	descriptors := make([]framework.StandardDescriptor, 0, len(registered))

	for _, module := range registered {
		err := module.Validate()
		if err != nil {
			return framework.Registry{}, fmt.Errorf("build standards registry: %w", err)
		}

		descriptors = append(descriptors, module.Descriptor)
	}

	registry, err := framework.NewRegistry(descriptors...)
	if err != nil {
		return framework.Registry{}, fmt.Errorf("build standards registry: %w", err)
	}

	return registry, nil
}
