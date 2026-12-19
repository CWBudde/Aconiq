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
// (geo.FacadeKey.Coplanar), running along the key and facing its way by its
// own winding, that the receiver stands behind, the nearest if more than one
// is (ownFacadePoint).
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
//
// A panel or wall of the own facade is one of the linked building in the key's
// plane (geo.FacadeKey.Coplanar) that runs along the key and faces the way it
// does. Which way a wall faces is its own: a wall's InteriorSide, a panel's
// from the winding of its ring (panelInteriorSides), never the key's, so that
// another part's wall facing the facade across a gap narrower than the plane
// is not read as the facade turned round. It runs along the key when it turns
// off it by no more than a wall as long as the facade could within the plane:
// sin θ ≤ 2 · behindFacadeToleranceM / |key|, the angle between one end on
// either side of the band. A step or jog a few centimetres long between two
// stretches of the facade is in the plane too, but runs across it.
func (s NormativeScene) ownFacadePoint(p geo.Point2D, key *geo.FacadeKey) (geo.Point2D, bool) {
	keyLength := math.Hypot(key.To.X-key.From.X, key.To.Y-key.From.Y)
	if !(keyLength > 0) {
		return geo.Point2D{}, false
	}

	kx, ky := (key.To.X-key.From.X)/keyLength, (key.To.Y-key.From.Y)/keyLength
	maxSin := 2 * behindFacadeToleranceM / keyLength

	best, bestM := geo.Point2D{}, math.Inf(1)

	consider := func(ref string, a, b geo.Point2D, interior geo.LineSide) {
		if ref != key.BuildingRef || !key.Coplanar(a, b) {
			return
		}

		a, b, ok := runAlongKey(a, b, interior, kx, ky, maxSin)
		if !ok {
			return
		}

		length := math.Hypot(b.X-a.X, b.Y-a.Y)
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

	interiors := s.panelInteriorSides(key.BuildingRef)

	for i, panel := range s.Barriers {
		consider(panel.BuildingRef, panel.A, panel.B, interiors[i])
	}

	if math.IsInf(bestM, 1) {
		for _, wall := range s.Walls {
			consider(wall.BuildingRef, wall.A, wall.B, wall.InteriorSide)
		}
	}

	return best, !math.IsInf(bestM, 1)
}

// runAlongKey is the wall from a to b run with the building on its left, as a
// facade key runs, so that its right-hand side is out of the house. It reports
// false when the wall's interior side is not known, when it has no length, or
// when it does not run along the key (unit direction kx, ky) and face its way:
// turned off it by more than maxSin, or round.
func runAlongKey(a, b geo.Point2D, interior geo.LineSide, kx, ky, maxSin float64) (geo.Point2D, geo.Point2D, bool) {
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

	tx, ty := (b.X-a.X)/length, (b.Y-a.Y)/length

	return a, b, tx*kx+ty*ky > 0 && math.Abs(tx*ky-ty*kx) <= maxSin
}

// panelInteriorSides is, by index into the scene's panels, the side of A→B
// the building lies on, for the panels of building ref; LineSideNone for every
// other panel, and for one that names no obstacle and so no ring.
//
// A panel does not carry it, as a wall does (ReflectingWall.InteriorSide); the
// ring it is an edge of says it. The panels of one obstacle and one courtyard
// number are one ring, in whatever order: twice its signed area is the sum of
// the cross products of their ends, taken from one of its corners so that
// coordinates at UTM magnitude do not cancel. The building lies inside its
// outline and outside a courtyard, as the CLI winds its walls.
func (s NormativeScene) panelInteriorSides(ref string) []geo.LineSide {
	type ringKey struct {
		obstacle string
		yard     int
	}

	origins := make(map[ringKey]geo.Point2D)
	doubled := make(map[ringKey]float64)

	for _, b := range s.Barriers {
		if b.BuildingRef != ref || b.ObstacleID == "" {
			continue
		}

		k := ringKey{b.ObstacleID, b.Yard}

		o, ok := origins[k]
		if !ok {
			o = b.A
			origins[k] = o
		}

		doubled[k] += (b.A.X-o.X)*(b.B.Y-o.Y) - (b.A.Y-o.Y)*(b.B.X-o.X)
	}

	sides := make([]geo.LineSide, len(s.Barriers))

	for i, b := range s.Barriers {
		area, ok := doubled[ringKey{b.ObstacleID, b.Yard}]
		if b.BuildingRef != ref || b.ObstacleID == "" || !ok {
			continue
		}

		switch {
		case area > 0 && b.Yard == 0, area < 0 && b.Yard > 0:
			sides[i] = geo.LineSideLeft
		case area < 0 && b.Yard == 0, area > 0 && b.Yard > 0:
			sides[i] = geo.LineSideRight
		}
	}

	return sides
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
