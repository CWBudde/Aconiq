package modules

import (
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
)

// What rls19_receiver_terrain_kernel_test.go compares with the WASM kernel. It
// is an external test, because the kernel imports this package.

// RLS19ReceiverGroundZ is the elevation rls19ReceiverGround answers.
func RLS19ReceiverGroundZ(receivers []geo.PointReceiver, model terrain.Model) (float64, error) {
	ground, err := rls19ReceiverGround(receivers, model)

	return ground.z, err
}

// RLS19TerrainReceivers are the receivers the terrains below are built around.
func RLS19TerrainReceivers() []geo.PointReceiver { return rls19TerrainReceivers() }

// RLS19SampledTerrains are DTMs with a height at the centre of those
// receivers, with none there, and with a NaN there or under a receiver.
func RLS19SampledTerrains() map[string]terrain.Model {
	models := map[string]terrain.Model{
		"centre":   bowlTerrain{hole: geo.Point2D{X: 900, Y: 900}, holeRadius: 1},
		"fallback": bowlTerrain{hole: geo.Point2D{X: 60, Y: 60}, holeRadius: 120},
	}
	for name, model := range nanTerrains() {
		models[name] = model
	}

	return models
}

// RLS19UncoveredTerrain has a height at none of those receivers.
func RLS19UncoveredTerrain() terrain.Model {
	return bowlTerrain{hole: geo.Point2D{X: 100, Y: 100}, holeRadius: 1000}
}
