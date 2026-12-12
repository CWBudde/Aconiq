package road

import "github.com/aconiq/backend/internal/geo"

// Courtyards: the holes of a Building.
//
// A hole is one more ring of walls under the building's ID, a barrier and a
// reflector as the footprint is. Nothing else about a courtyard is special:
// a mirrored path is shielded along its legs by every wall (legs.go), and a
// bounce on a wall's inner side is left out, which for a yard wall is the side
// facing the building.

// asBarriers is the building's rings as barriers, the footprint first.
func (b Building) asBarriers() []Barrier {
	footprint := b.asBarrier()
	out := make([]Barrier, 0, 1+len(b.Holes))
	out = append(out, footprint)

	for _, hole := range b.Holes {
		ring := footprint
		ring.Geometry = closedPolygon(hole)
		out = append(out, ring)
	}

	return out
}

// asReflectors is the building's rings as reflectors, the footprint first.
func (b Building) asReflectors() []Reflector {
	footprint := b.asReflector()
	out := make([]Reflector, 0, 1+len(b.Holes))
	out = append(out, footprint)

	for _, hole := range b.Holes {
		ring := footprint
		ring.Geometry = closedPolygon(hole)
		// The building is outside the hole.
		ring.interior = -geo.RingInteriorSide(hole)
		out = append(out, ring)
	}

	return out
}
