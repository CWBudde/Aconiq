package geo

import (
	"math"
	"slices"
)

// House is a building by the walls of its footprint, as a receiver linked to
// one of its facades needs it: to tell whether a reflection path reaches that
// receiver through the building. The zero value has no walls, and no path runs
// through it.
type House struct {
	parts []housePart
}

// housePart is one obstacle of the house: a footprint with its courtyards, or
// one part of a MultiPolygon.
type housePart struct {
	id    string
	walls []houseWall
}

type houseWall struct {
	a, b Point2D
}

// AddWall adds the wall from a to b to the part of the house called part.
func (h *House) AddWall(part string, a, b Point2D) {
	i := slices.IndexFunc(h.parts, func(p housePart) bool { return p.id == part })
	if i < 0 {
		i = len(h.parts)
		h.parts = append(h.parts, housePart{id: part, walls: nil})
	}

	h.parts[i].walls = append(h.parts[i].walls, houseWall{a: a, b: b})
}

// legToleranceM is what counts as a rounding error along or beside a leg: far
// above that of a UTM coordinate, which is a nanometre, and far below the
// length of a wall.
const legToleranceM = 1e-6

// EndsPath reports whether a path whose last bounce is at bounce may end at
// receiver, which stands at facade, one of the house's own: whether its last
// leg gets there without running through the house.
//
// The leg is cut where it meets a wall, and the middle of each piece is
// tested, so a leg that only touches a corner or starts on a wall passes.
//
//   - A piece is inside when the house is on both sides of it. A leg along a
//     wall has the house on one side only and runs past it; one along the seam
//     of two touching parts has a part on either side and runs through.
//   - The last piece, from the own facade to the receiver, is not inside the
//     house, as the own facade does not shield its receiver either. A point on
//     a facade is rarely exactly on it: it rounds to a nanometre behind it, or
//     by a centimetre in a model saved with seven decimals of a degree, and
//     would lose every reflection from across the street.
//   - A bounce at the receiver itself is no reflection: the receiver stands on
//     that wall, the flank of a corner say.
func (h *House) EndsPath(bounce, receiver Point2D, facade *FacadeKey) bool {
	if len(h.parts) == 0 {
		return true
	}

	length := Distance(bounce, receiver)
	if length <= legToleranceM {
		return false
	}

	dx, dy := receiver.X-bounce.X, receiver.Y-bounce.Y
	sideX, sideY := -dy/length*legToleranceM, dx/length*legToleranceM

	cuts := make([]float64, 0, 8)
	cuts = append(cuts, 0, 1)

	// Where the leg meets the own facade last, if it does.
	behind := math.Inf(1)

	for _, part := range h.parts {
		for _, w := range part.walls {
			_, t, ok := SegmentIntersection(bounce, receiver, w.a, w.b)
			if !ok {
				continue
			}

			cuts = append(cuts, t)

			if facade.Coplanar(w.a, w.b) && (math.IsInf(behind, 1) || t > behind) {
				behind = t
			}
		}
	}

	slices.Sort(cuts)

	for k := 1; k < len(cuts); k++ {
		if cuts[k-1] >= behind {
			break
		}

		if (cuts[k]-cuts[k-1])*length <= legToleranceM {
			continue
		}

		mid := (cuts[k-1] + cuts[k]) / 2
		p := Point2D{X: bounce.X + float64(mid*dx), Y: bounce.Y + float64(mid*dy)}

		if h.contains(Point2D{X: p.X + sideX, Y: p.Y + sideY}) && h.contains(Point2D{X: p.X - sideX, Y: p.Y - sideY}) {
			return false
		}
	}

	return true
}

// contains reports whether p is inside one of the house's parts. It counts the
// crossings of a ray from p towards +x, per part.
func (h *House) contains(p Point2D) bool {
	for _, part := range h.parts {
		inside := false

		for _, w := range part.walls {
			if (w.a.Y > p.Y) == (w.b.Y > p.Y) {
				continue
			}

			x := w.a.X + float64((p.Y-w.a.Y)*(w.b.X-w.a.X))/(w.b.Y-w.a.Y)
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
