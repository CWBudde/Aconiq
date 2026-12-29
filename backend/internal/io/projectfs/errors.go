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

// What a project can hold that nothing can read. The kind is KindValidation:
// the file is there and is not what it should be, which no request changes.
var (
	ErrManifestDamaged = errors.New("project manifest is damaged")
	ErrModelDamaged    = errors.New("project model is damaged")
	ErrTerrainDamaged  = errors.New("project terrain is damaged")
)
