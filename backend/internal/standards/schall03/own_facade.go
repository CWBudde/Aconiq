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
