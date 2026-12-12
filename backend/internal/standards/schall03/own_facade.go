package schall03

import (
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// forReceiver is the scene as one receiver hears it: the caller's scene for a
// receiver that stands at no facade, and otherwise a scene in which the
// receiver's own facade neither reflects to it nor shields it, and no path
// reaches it through a building.
//
// 16. BImSchV Anlage 2 Nr. 2.2.10 puts the Immissionsort "auf der Fassade" and
// leaves out reflections "an der zugehörigen Fassade". The own facade is every
// wall and panel of the linked building in the facade's plane
// (geo.FacadeKey.Coplanar); a neighbour's facade in the same plane is not.
//
//   - Reflection: the own facade's walls are taken out before any path is
//     enumerated, so no path of any order touches one.
//   - Inner faces: a path that ends on the inner side of a building's wall, the
//     own building's or a neighbour's back wall in a row, has run through that
//     building to get there. Such a wall ends no path (ReflectingWall.endsNoPath).
//   - Through the own house: a path whose last leg runs through the own
//     building, off a neighbour's party wall seen from the own side say, ends
//     nowhere either (ownHouse).
//   - Shielding: the own facade's panels stay in the scene, because the lateral
//     paths round the whole obstacle, and a ring with a gap would offer them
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
// The run and the estimate both walk this scene. It shares what it does not
// change with the caller's and never writes to it: receivers are computed
// over one scene concurrently.
func (s NormativeScene) forReceiver(receiver ReceiverInput) NormativeScene {
	key := receiver.OwnFacade
	// A wall that states no building has an empty BuildingRef too.
	if key == nil || key.BuildingRef == "" {
		return s
	}

	own := &ownHouse{receiver: receiver.Point}

	for _, b := range s.Barriers {
		if b.BuildingRef == key.BuildingRef {
			own.panels = append(own.panels, b)
		}
	}

	ownWalls := slices.ContainsFunc(s.Walls, func(w ReflectingWall) bool { return w.BuildingRef == key.BuildingRef })
	if len(own.panels) == 0 && !ownWalls {
		return s
	}

	if len(own.panels) == 0 {
		own = nil
	}

	walls := make([]ReflectingWall, 0, len(s.Walls))

	for _, w := range s.Walls {
		if w.BuildingRef == key.BuildingRef && key.Coplanar(w.A, w.B) {
			continue
		}

		w.endsNoPath = w.InteriorSide != geo.LineSideNone &&
			geo.SideOfLine(w.A, w.B, receiver.Point) == w.InteriorSide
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

// ownHouse is the building a linked receiver stands at, by its footprint
// panels, all its parts and courtyards among them.
type ownHouse struct {
	receiver geo.Point2D
	panels   []BarrierSegment
}

// lastLegRunsThrough reports whether the leg from a last bounce at point to
// the receiver passes through the inside of the house. The leg is cut where it
// meets a panel, and the middle of each piece is tested, so a leg that only
// touches a corner, starts on a wall or ends on the facade is not inside for
// that.
func (h *ownHouse) lastLegRunsThrough(point geo.Point2D) bool {
	from, to := point, h.receiver

	cuts := make([]float64, 0, 8)
	cuts = append(cuts, 0, 1)

	for _, p := range h.panels {
		if _, t, ok := geo.SegmentIntersection(from, to, p.A, p.B); ok {
			cuts = append(cuts, t)
		}
	}

	slices.Sort(cuts)

	for k := 1; k < len(cuts); k++ {
		if cuts[k]-cuts[k-1] <= 1e-12 {
			continue
		}

		mid := (cuts[k-1] + cuts[k]) / 2
		if h.contains(geo.Point2D{X: from.X + float64(mid*(to.X-from.X)), Y: from.Y + float64(mid*(to.Y-from.Y))}) {
			return true
		}
	}

	return false
}

// contains reports whether p is inside one of the house's obstacles: a
// footprint with its courtyards, or one part of a MultiPolygon, each of which
// shares an ObstacleID. It counts the crossings of a ray from p towards +x,
// per obstacle.
func (h *ownHouse) contains(p geo.Point2D) bool {
	for i, first := range h.panels {
		id := first.ObstacleID

		if slices.ContainsFunc(h.panels[:i], func(b BarrierSegment) bool { return b.ObstacleID == id }) {
			continue
		}

		inside := false

		for _, b := range h.panels[i:] {
			if b.ObstacleID != id || (b.A.Y > p.Y) == (b.B.Y > p.Y) {
				continue
			}

			x := b.A.X + float64((p.Y-b.A.Y)*(b.B.X-b.A.X))/(b.B.Y-b.A.Y)
			if p.X < x {
				inside = !inside
			}
		}

		if inside {
			return true
		}
	}

	return false
}
