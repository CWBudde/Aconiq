package schall03

import (
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// forReceiver is the scene as one receiver hears it: the caller's scene for a
// receiver that stands at no facade, and otherwise a scene in which the
// receiver's own facade neither reflects to it nor shields it, and no path
// reaches it through its own house.
//
// 16. BImSchV Anlage 2 Nr. 2.2.10 puts the Immissionsort "auf der Fassade" and
// leaves out reflections "an der zugehörigen Fassade". The own facade is every
// wall and panel of the linked building in the facade's plane
// (geo.FacadeKey.Coplanar); a neighbour's facade in the same plane is not.
//
//   - Reflection: the own facade's walls are taken out before any path is
//     enumerated, so no path of any order touches one.
//   - Through the own house: a path whose last leg runs through the own
//     building, off a neighbour's party wall seen from the own side say, is
//     none (ownHouse). That no path bounces off the inner side of a building's
//     wall holds at every receiver; see reflection_search.go.
//   - Shielding: the own facade's panels stay in the scene, because the ways
//     round the house pass all of it, and a ring with a gap would offer them
//     its ends. Only their crossings are ignored (BarrierSegment.transparent).
//     The rest of the building shields on.
//   - At a corner: a panel through the receiver's point, the flank or a
//     neighbour's wall at a party wall, stands behind it. A ray touches it only
//     where it ends, and that touch is no crossing
//     (BarrierSegment.touchesReceiver): any ray through a building crosses
//     another of its walls before it gets there.
//
// A link that names no building of the scene changes nothing, so that a
// receiver computes as an unlinked one wherever the link has nothing to say
// (PLAN.md §1.9).
//
// The receiver is the one onOwnFacade answers: a linked receiver a little way
// behind its facade, between its ends, has already been put on it.
//
// The run and the estimate both walk this scene. It shares what it does not
// change with the caller's and never writes to it: receivers are computed
// over one scene concurrently.
func (s NormativeScene) forReceiver(receiver ReceiverInput) NormativeScene {
	key := receiver.OwnFacade
	// A wall that states no building has an empty BuildingRef too.
	if key == nil || key.BuildingRef == "" {
		return s
	}

	own := &ownHouse{receiver: receiver.Point, facade: key, house: geo.House{}}
	ownPanels := false

	for _, b := range s.Barriers {
		if b.BuildingRef == key.BuildingRef {
			own.house.AddWall(b.ObstacleID, b.A, b.B)

			ownPanels = true
		}
	}

	ownWalls := slices.ContainsFunc(s.Walls, func(w ReflectingWall) bool { return w.BuildingRef == key.BuildingRef })
	if !ownPanels && !ownWalls {
		return s
	}

	walls := make([]ReflectingWall, 0, len(s.Walls))

	for _, w := range s.Walls {
		if w.BuildingRef == key.BuildingRef && key.Coplanar(w.A, w.B) {
			continue
		}

		w.ownHouse = own

		walls = append(walls, w)
	}

	barriers := slices.Clone(s.Barriers)

	for i, b := range barriers {
		if b.BuildingRef == key.BuildingRef && key.Coplanar(b.A, b.B) {
			barriers[i].transparent = true
		}

		barriers[i].touchesReceiver = geo.DistancePointToSegment(receiver.Point, b.A, b.B) <= receiverTouchToleranceM
	}

	s.Walls, s.Barriers = walls, barriers

	return s
}

// behindFacadeToleranceM is how far behind its own facade a linked receiver
// may stand and still be computed on it. It is the band within which a wall
// lies in the facade's plane and is part of the own facade
// (geo.FacadeCoplanarToleranceM): a receiver in it stands on that plane by the
// same reading. Rounding puts a facade point a nanometre behind it, and a model
// saved with seven decimals of a degree up to a centimetre.
const behindFacadeToleranceM = geo.FacadeCoplanarToleranceM

// onOwnFacade is the receiver as the scene computes it. A receiver linked to
// a facade of a building of the scene that stands behind that facade, on the
// house's side of it and within behindFacadeToleranceM of it, is moved onto
// it: to the point facade mode would have placed it at, as far along the edge
// and 0 m out (geo.FacadePoint, whose right-hand normal points out of the
// house). Every path is then measured from there, the shielding included, and
// from the ground there: where the scene's terrain reaches the new point,
// TerrainZ is sampled again, as the run samples it under a receiver placed
// there.
//
// The facade is the wall the scene holds, not the key's line: a key may stand
// up to a millimetre off its footprint edge (receiver.facade.moved), and a
// point that far behind the wall is shielded as if it had not been moved. It
// is the building's panel, or failing panels its wall, in the key's plane
// (geo.FacadeKey.Coplanar) that the receiver stands behind, the nearest if
// more than one is.
//
// Nr. 2.2.10 puts the Immissionsort on the facade. A point a little way
// behind it hears sound that runs almost in the facade's plane through the
// flank or the neighbour: that path meets the plane only beyond the facade's
// end, and lost up to about 20 dB to the house (PLAN.md Priority 2).
//
// The foot of the receiver's perpendicular must lie between the wall's ends,
// more than receiverTouchToleranceM from either. Facade mode places no point
// on a corner, and at a party wall that corner is the vertex the neighbour's
// facade and party wall start at: a point within touching distance of it has
// the flank and the neighbour's walls pass through it, and a ray along the
// party wall is solved a little way off it and shields it (owner,
// 2026-12-19). A receiver on its facade to within a rounding error, in front
// of it, further behind it, past or at an end, unlinked, or linked to a
// building the scene does not hold, is computed where it stands, to the bit.
func (s NormativeScene) onOwnFacade(receiver ReceiverInput) ReceiverInput {
	key := receiver.OwnFacade
	if key == nil || key.BuildingRef == "" {
		return receiver
	}

	point, ok := s.ownFacadePoint(receiver.Point, key)
	if !ok {
		return receiver
	}

	receiver.Point = point

	if s.Terrain != nil {
		if z, ok := s.Terrain.ElevationAt(point.X, point.Y); ok {
			receiver.TerrainZ = z
		}
	}

	return receiver
}

// ownFacadePoint is where onOwnFacade puts a receiver at p: on the nearest
// panel of the own facade it stands behind, or on the nearest wall when the
// scene holds no such panel. It reports false when p stands behind none.
func (s NormativeScene) ownFacadePoint(p geo.Point2D, key *geo.FacadeKey) (geo.Point2D, bool) {
	best, bestM := geo.Point2D{}, math.Inf(1)

	consider := func(ref string, a, b geo.Point2D) {
		if ref != key.BuildingRef || !key.Coplanar(a, b) {
			return
		}

		// Run the wall the way the key runs, so that out is out of the house.
		if (b.X-a.X)*(key.To.X-key.From.X)+(b.Y-a.Y)*(key.To.Y-key.From.Y) < 0 {
			a, b = b, a
		}

		length := math.Hypot(b.X-a.X, b.Y-a.Y)
		if !(length > 0) {
			return
		}

		tx, ty := (b.X-a.X)/length, (b.Y-a.Y)/length

		// Each product is rounded on its own, as geo.FacadePoint rounds them,
		// so that every architecture moves the point to the same bits.
		out := float64((p.X-a.X)*ty) - float64((p.Y-a.Y)*tx)
		u := float64((p.X-a.X)*tx) + float64((p.Y-a.Y)*ty)

		if !(out < -receiverTouchToleranceM && -out <= behindFacadeToleranceM && -out < bestM) ||
			!(u > receiverTouchToleranceM && u < length-receiverTouchToleranceM) {
			return
		}

		best, bestM = geo.FacadePoint(a, b, u, 0), -out
	}

	for _, panel := range s.Barriers {
		consider(panel.BuildingRef, panel.A, panel.B)
	}

	if math.IsInf(bestM, 1) {
		for _, wall := range s.Walls {
			consider(wall.BuildingRef, wall.A, wall.B)
		}
	}

	return best, !math.IsInf(bestM, 1)
}

// ownHouse is the building a linked receiver stands at, all its parts and
// courtyards among its walls.
type ownHouse struct {
	receiver geo.Point2D
	facade   *geo.FacadeKey
	house    geo.House
}

// endsPath reports whether a path whose last bounce is at point may end at the
// receiver; see geo.House.EndsPath.
func (h *ownHouse) endsPath(point geo.Point2D) bool {
	return h.house.EndsPath(point, h.receiver, h.facade)
}
