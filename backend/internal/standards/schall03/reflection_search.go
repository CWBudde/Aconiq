package schall03

import (
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// The search for the reflection paths of Nr. 6.6, by image sources.
//
// The source is mirrored over a sequence of one to three walls, and the path is
// walked back from the receiver: the ray from the last image to the receiver
// meets the last wall at the last bounce, the ray from the image before it to
// that bounce meets the wall before at the bounce before, and so on to the
// source. A sequence is a path ("konstruierbar") when, at every bounce,
//
//   - the bounce lies on its wall, with both its legs on one side of it, and
//     for a building's wall that is not the side the building is on;
//   - the wall is large enough for Gl. 27, with d_so and d_or the way the sound
//     has travelled from the source to this bounce and has yet to travel to the
//     receiver. The standard draws one bounce; this is its formula read along
//     a path of several.
//
// A path of two bounces does not need either of them to be one by itself, so
// no sequence is built on whether a shorter one is a path.
//
// A bounce where two walls meet is settled by two rules. A leg between two
// bounces has a length: two bounces that run together in a corner are no path.
// And two paths of one order, from the second up, with the same bounces are one
// path, off the walls that come first in the scene: a wall split in two
// reflects once at the joint. A single bounce on a joint counts for either
// half.
//
// So has the last leg, from the last bounce to the receiver: a bounce within
// coincidentBounceM of the receiver is no path either. A receiver on the line
// of a wall, on a facade or on the corner where the neighbour's facade starts,
// is met by the ray from every image over that wall at the receiver itself,
// and the leg that is left is a rounding error, 0 m, 1e-15 m or, for a point
// rounded onto the facade, 1e-7 m as it happens; FresnelCheck refuses only the
// first, so that the reflection came and went with the last bits. A receiver
// that close to a wall stands on it, and hears no reflection off it, as
// Nr. 2.2.10 hears none off the facade its Immissionsort is on.
//
// What a scene holds in sequences is far more than what it holds in paths, so
// the search passes over a wall that cannot belong to one. Every ground it has
// for that is a condition above that fails whatever comes after, with a margin
// far above a rounding error: Gl. 27 fails at the shortest way there can be over
// the wall (inReach, mayReflect), the sound would come from inside the building
// (mayReflect) or go on into it (wallFrame.endsHere), or no part of the wall
// lies in the beam the wall before it lets through (beam.lights).

// searchMarginM is how far a wall must miss a condition before the search
// passes over it. A coordinate rounds to a nanometre at UTM magnitude; a bounce
// solved from a ray at a grazing angle is off by up to some micrometres.
const searchMarginM = 1e-4

// coincidentBounceM is how close two bounces, or a bounce and the receiver,
// are to be at one point.
const coincidentBounceM = 1e-6

// reflectionSearch finds the reflection paths to one receiver. It holds what
// does not depend on the source and the buffers the paths are collected in, so
// it serves one goroutine.
type reflectionSearch struct {
	receiver geo.Point2D
	walls    []ReflectingWall
	maxOrder int

	// frames is the walls as the search measures them.
	frames []wallFrame

	// near is the walls in reach of a path from the current source, at any
	// bounce.
	near []int
	// found is the paths from the current source, by order less one.
	found [MaxReflectionOrder][]ReflectionPath
	paths []ReflectionPath
}

// wallFrame is a wall as a line with a direction, a length and, for a
// building's wall, the side the building is on.
type wallFrame struct {
	origin     geo.Point2D
	dirX, dirY float64 // the unit vector from A to B
	lengthM    float64
	lMin       float64      // smallest dimension, 0 for a degenerate wall
	interior   geo.LineSide // ReflectingWall.InteriorSide

	// toReceiverM is at most the distance from the wall to the receiver.
	toReceiverM float64
	// endsHere is whether a path may reach the receiver off this wall: not
	// where the receiver is on the side of the building.
	endsHere bool
}

// place is where p lies in the wall's frame: along the wall from A, and off it,
// positive to the left.
func (f *wallFrame) place(p geo.Point2D) (float64, float64) {
	dx, dy := p.X-f.origin.X, p.Y-f.origin.Y

	return dx*f.dirX + dy*f.dirY, f.dirX*dy - f.dirY*dx
}

// isInside reports whether a point off the wall by offM is on the side of the
// building, clear of the wall's line.
func (f *wallFrame) isInside(offM float64) bool {
	return float64(f.interior)*offM > searchMarginM
}

// distanceAtLeast is the distance from a point in the wall's frame to the wall,
// less the search's margin.
func (f *wallFrame) distanceAtLeast(alongM, offM float64) float64 {
	beyondM := max(-alongM, alongM-f.lengthM, 0)

	return max(math.Sqrt(beyondM*beyondM+offM*offM)-searchMarginM, 0)
}

func newReflectionSearch(receiver geo.Point2D, walls []ReflectingWall, maxOrder int) *reflectionSearch {
	s := &reflectionSearch{
		receiver: receiver,
		walls:    walls,
		maxOrder: min(maxOrder, MaxReflectionOrder),
		frames:   make([]wallFrame, len(walls)),
	}

	for i := range walls {
		w, f := &walls[i], &s.frames[i]

		length := w.Length()
		if !(length > 0) {
			continue
		}

		f.origin, f.lengthM = w.A, length
		f.dirX, f.dirY = (w.B.X-w.A.X)/length, (w.B.Y-w.A.Y)/length
		f.lMin, f.interior = min(length, w.HeightM), w.InteriorSide

		alongM, offM := f.place(receiver)
		f.toReceiverM, f.endsHere = f.distanceAtLeast(alongM, offM), !f.isInside(offM)
	}

	return s
}

// mirrorImage is a source mirrored over a sequence of walls.
type mirrorImage struct {
	order int
	walls [MaxReflectionOrder - 1]int
	// points[k] is the image after k walls; points[0] is the source.
	points [MaxReflectionOrder]geo.Point2D
}

// over is the image mirrored over one more wall.
func (m mirrorImage) over(index int, w *ReflectingWall) mirrorImage {
	m.points[m.order+1], _ = MirrorSource(m.points[m.order], *w)
	m.walls[m.order] = index
	m.order++

	return m
}

// from is every reflection path from source to the receiver: by order, and
// within one order by the indices of its walls. The slice is the search's and
// holds until the next call.
func (s *reflectionSearch) from(source geo.Point2D) []ReflectionPath {
	s.near = s.near[:0]

	for i := range s.walls {
		if s.inReach(source, i) {
			s.near = append(s.near, i)
		}
	}

	for i := range s.found {
		s.found[i] = s.found[i][:0]
	}

	var image mirrorImage

	image.points[0] = source
	s.extend(image)

	s.paths = s.paths[:0]
	for _, found := range s.found {
		s.paths = append(s.paths, found...)
	}

	return s.paths
}

// extend collects the paths that go over the walls of image and at least one
// more.
func (s *reflectionSearch) extend(image mirrorImage) {
	found := &s.found[image.order]
	goesOn := image.order+1 < s.maxOrder
	lit := s.beamOf(&image)

	for _, i := range s.near {
		if image.order > 0 && i == image.walls[image.order-1] {
			continue // a wall does not reflect onto itself
		}

		if !s.mayReflect(image.points[image.order], i) {
			continue
		}

		if s.frames[i].endsHere {
			path, ok := s.trace(&image, i)
			if ok && (image.order == 0 || !slices.ContainsFunc(*found, func(p ReflectionPath) bool { return p.sameBounces(&path) })) {
				*found = append(*found, path)
			}
		}

		if goesOn && lit.lights(&s.walls[i]) {
			s.extend(image.over(i, &s.walls[i]))
		}
	}
}

// trace walks the path over the walls of image and then the wall last back from
// the receiver, and reports whether it is one.
func (s *reflectionSearch) trace(image *mirrorImage, last int) (ReflectionPath, bool) {
	var bounces [MaxReflectionOrder]ReflectionGeometry

	next, travelled := s.receiver, 0.0

	for k := image.order; k >= 0; k-- {
		index := last
		if k < image.order {
			index = image.walls[k]
		}

		w := &s.walls[index]

		bounce, ok := reflectionGeometry(image.points[k], next, w)
		if !ok || bounce.DOR <= coincidentBounceM {
			return ReflectionPath{}, false
		}

		if w.bouncesInside(image.points[k], next) {
			return ReflectionPath{}, false
		}

		bounce.DOR += travelled

		if !FresnelCheck(bounce.LMin, bounce.Beta, bounce.DSO, bounce.DOR) {
			return ReflectionPath{}, false
		}

		bounces[k], next, travelled = bounce, bounce.ReflectionPoint, bounce.DOR
	}

	end := &bounces[image.order]
	if !s.walls[last].endsPathAt(end.ReflectionPoint) {
		return ReflectionPath{}, false
	}

	path := ReflectionPath{
		Order:      image.order + 1,
		Walls:      append(slices.Clone(image.walls[:image.order]), last),
		Geometries: slices.Clone(bounces[:image.order+1]),
		TotalDist:  end.DSO + end.DOR,
	}

	for _, i := range path.Walls {
		path.DRho += Table18AbsorptionLoss(s.walls[i].Surface)
	}

	return path, true
}

// inReach reports whether wall i may pass Gl. 27,
//
//	l_min · cos β > √(2λ / (1/d_so + 1/d_or)),
//
// at any bounce of any path from source. However many walls the sound has been
// over, it has travelled at least the distance from the source to this wall and
// has yet to travel at least the distance from there to the receiver, and the
// right side grows with both.
func (s *reflectionSearch) inReach(source geo.Point2D, i int) bool {
	f := &s.frames[i]
	if !(f.lMin > 0) {
		return false
	}

	before, after := f.distanceAtLeast(f.place(source)), f.toReceiverM

	return f.lMin*f.lMin*(before+after) >= 2*speedOfSound/63*before*after
}

// mayReflect reports whether wall i may be the next one of a path on which the
// sound comes from the image from: the image is not on the side of the building
// the wall belongs to, and Gl. 27 may hold. It is inReach with more to go by.
// The sound has travelled at least the distance from the image to the wall, and
// cos β is the image's distance from the line of the wall over d_so, so the
// left side falls with d_so.
func (s *reflectionSearch) mayReflect(from geo.Point2D, i int) bool {
	f := &s.frames[i]

	alongM, offM := f.place(from)
	if f.isInside(offM) {
		return false
	}

	before, after := f.distanceAtLeast(alongM, offM), f.toReceiverM
	lhs := f.lMin * (math.Abs(offM) + searchMarginM)

	return lhs*lhs*(before+after) >= 2*speedOfSound/63*before*before*before*after
}

// beam is what an image source sends through the wall it was last mirrored
// over: the area in front of the wall that a path may reach from it. It is
// bounded by the line of the wall and the two rays past its ends.
type beam struct {
	// open is the beam of the source itself, which nothing bounds yet.
	open bool

	// The wall's frame, the side of it the beam is on, and where the image
	// stands behind it.
	wall            *wallFrame
	side            float64
	alongM, behindM float64
}

func (s *reflectionSearch) beamOf(image *mirrorImage) beam {
	if image.order == 0 {
		return beam{open: true}
	}

	b := beam{wall: &s.frames[image.walls[image.order-1]], side: 1}

	b.alongM, b.behindM = b.wall.place(image.points[image.order])
	if b.behindM > 0 {
		b.side = -1
	} else {
		b.behindM = -b.behindM
	}

	return b
}

// lights reports whether any part of a wall may lie in the beam. It is certain
// only where it says no: both ends of the wall lie beyond one and the same
// edge of the beam, and then so does all of it.
func (b *beam) lights(w *ReflectingWall) bool {
	if b.open {
		return true
	}

	along1, off1 := b.wall.place(w.A)
	along2, off2 := b.wall.place(w.B)
	off1, off2 = b.side*off1, b.side*off2

	if off1 < -searchMarginM && off2 < -searchMarginM {
		return false
	}

	// A point in front of the wall is seen from the image at
	// alongM + (along-alongM)·behindM/(behindM+off) on the wall. Multiplied
	// out, the comparison with an end of the wall is linear in the point.
	before := func(along, off, endM float64) bool {
		return (along-b.alongM)*b.behindM < (endM-b.alongM)*(b.behindM+off)
	}

	fromM, toM := -searchMarginM, b.wall.lengthM+searchMarginM
	if before(along1, off1, fromM) && before(along2, off2, fromM) {
		return false
	}

	return before(along1, off1, toM) || before(along2, off2, toM)
}
