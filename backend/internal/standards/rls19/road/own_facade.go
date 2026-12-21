package road

import (
	"math"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

// behindFacadeToleranceM is how far behind its own facade a linked receiver
// may stand and still be computed on it. It is the band within which a wall
// lies in the facade's plane and is part of the own facade
// (geo.FacadeCoplanarToleranceM): a receiver in it stands on that plane by the
// same reading. Rounding puts a facade point a nanometre behind it, a model
// saved with seven decimals of a degree up to a centimetre, and a hand-placed
// point anywhere.
const behindFacadeToleranceM = geo.FacadeCoplanarToleranceM

// facadeTouchToleranceM is how close to its facade, or to one of the facade's
// ends, a receiver counts as on it or at it: a rounding error, not a position.
// It is legEndToleranceM, and Schall 03's receiverTouchToleranceM.
const facadeTouchToleranceM = 1e-6

// onOwnFacade is the point a receiver at p, linked to the facade key, is
// computed at. A receiver linked to a facade of a building of the field that
// stands behind that facade, on the house's side of it and within
// behindFacadeToleranceM of it, is moved onto it: as far along the wall as it
// stands and 0 m out (geo.FacadePoint, whose right-hand normal points out of
// the house). Every path is then measured from there, the shielding included.
// The ground is not sampled again: RLS-19 stands every receiver of a run on one
// ReceiverTerrainZ.
//
// RLS-19 puts the Immissionsort in front of its facade. A point a little way
// behind it hears sound that runs almost in the facade's plane through the
// flank or the neighbour: that path meets the plane only beyond the facade's
// end, and lost up to about 26 dB to the house (own_facade_behind_test.go).
// openOwnFacade opens the facade's own walls, and the flank, the party wall
// and the neighbour are none of them.
//
// The facade is the wall the field holds, not the key's line: a key may stand
// up to a millimetre off its footprint edge (validation's
// receiver.facade.moved), and a point that far behind the wall would be
// shielded as if it had not been moved. It is a wall of the linked building
// that the key names, both its ends within modelgeojson.FacadeMoveToleranceM of
// the key's segment (the edge itself, or a piece of it where the footprint
// splits it), and that faces the key's way by its own winding; the nearest if
// the receiver stands behind more than one.
//
// The foot of the receiver's perpendicular must lie between the wall's ends,
// more than facadeTouchToleranceM from either. Facade mode places no point on
// a corner, and at a party wall that corner is the vertex the neighbour's
// facade and party wall start at (owner, 2026-12-19). A receiver on its facade
// to within a rounding error, in front of it, further behind it, past or at an
// end, unlinked, or linked to a building the field does not hold, is computed
// where it stands, to the bit. This is Schall 03's rule
// (schall03.NormativeScene.onOwnFacade; owner, 2026-12-21).
func (f *reflectorField) onOwnFacade(p geo.Point2D, key *geo.FacadeKey) geo.Point2D {
	if key == nil || key.BuildingRef == "" {
		return p
	}

	building, ok := f.buildingOf[key.BuildingRef]
	if !ok {
		return p
	}

	keyLength := math.Hypot(key.To.X-key.From.X, key.To.Y-key.From.Y)
	if !(keyLength > 0) {
		return p
	}

	keyDir := geo.Point2D{X: (key.To.X - key.From.X) / keyLength, Y: (key.To.Y - key.From.Y) / keyLength}
	moved, nearest := p, math.Inf(1)

	for _, i := range f.buildingWalls[building] {
		wall := &f.walls[i]
		if !namedByKey(wall.a, wall.b, key) {
			continue
		}

		a, b, ok := outwardAlong(wall.a, wall.b, wall.interior, keyDir)
		if !ok {
			continue
		}

		u, behind, length := behindWall(p, a, b)
		if behind > facadeTouchToleranceM && behind <= behindFacadeToleranceM && behind < nearest &&
			u > facadeTouchToleranceM && u < length-facadeTouchToleranceM {
			moved, nearest = geo.FacadePoint(a, b, u, 0), behind
		}
	}

	return moved
}

// namedByKey reports whether the wall from a to b is the facade key's edge, or
// a piece of it: both its ends within modelgeojson.FacadeMoveToleranceM of the
// key's segment. A step or jog in the facade's plane is not on it.
func namedByKey(a, b geo.Point2D, key *geo.FacadeKey) bool {
	return geo.DistancePointToSegment(a, key.From, key.To) <= modelgeojson.FacadeMoveToleranceM &&
		geo.DistancePointToSegment(b, key.From, key.To) <= modelgeojson.FacadeMoveToleranceM
}

// outwardAlong is the wall from a to b run with the building on its left, as a
// facade key runs, so that its right-hand side is out of the house. It reports
// false when the wall's interior side is not known, when it has no length, or
// when it does not run the key's way (unit direction dir).
func outwardAlong(a, b geo.Point2D, interior geo.LineSide, dir geo.Point2D) (geo.Point2D, geo.Point2D, bool) {
	switch interior {
	case geo.LineSideLeft:
	case geo.LineSideRight:
		a, b = b, a
	default:
		return a, b, false
	}

	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	if !(length > 0) {
		return a, b, false
	}

	return a, b, (b.X-a.X)*dir.X+(b.Y-a.Y)*dir.Y > 0
}

// behindWall is where p stands against the wall from a to b, which has the
// building on its left: u metres along it, behind metres into the house (out
// of it where negative), and the wall's length. Each product is rounded on its
// own, as geo.FacadePoint rounds them, so that every architecture moves the
// point to the same bits.
func behindWall(p, a, b geo.Point2D) (u, behind, length float64) {
	length = math.Hypot(b.X-a.X, b.Y-a.Y)
	tx, ty := (b.X-a.X)/length, (b.Y-a.Y)/length

	u = float64((p.X-a.X)*tx) + float64((p.Y-a.Y)*ty)
	behind = float64((p.Y-a.Y)*tx) - float64((p.X-a.X)*ty)

	return u, behind, length
}
