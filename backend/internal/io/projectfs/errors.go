package projectfs

import "errors"

// What a project can lack. The store returns each as a KindNotFound AppError,
// marked with the one it is: the kind alone does not tell a missing model from
// a missing project, and the two have different remedies.
var (
	ErrNotInitialized = errors.New("project is not initialized")
	ErrNoModel        = errors.New("project has no model")
	ErrNoTerrain      = errors.New("project has no terrain")
)
