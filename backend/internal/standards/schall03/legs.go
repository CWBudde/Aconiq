package schall03

import (
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// The obstacles on a propagation path (Nr. 6.5), leg by leg.
//
// For a reflected path, Nr. 6.6 takes the attenuations "entsprechend dem
// Ausbreitungsweg des reflektierten Schalls". Unfolded, that way is the straight
// line from the source's last image to the receiver, and every obstacle that
// stands across one of its legs is mirrored over the walls the sound meets after
// that leg. Nothing has to be mirrored but the two ends of the line: seen from
// leg k, the source is its image after the walls before the leg, and the
// receiver is its image before the walls after it. Between these two the leg
// lies on one straight line among obstacles that stay where they are, and as
// long as the unfolded path, so crossings, their distance along the path and
// the ways round an obstacle's ends all come out in the unfolded frame.
//
// There is one diffraction for the whole path, over the edges of all legs. A
// path without a reflection is the case of one leg.
//
// The walls a path bounces off are obstacles like any other here, as are the
// other walls of their building. A leg begins or ends on the wall of its
// bounce, and that touch is no crossing.

// bounceTouchM is how near a bounce a panel crossing is the bounce itself.
const bounceTouchM = 1e-6

// pathLeg is the stretch of a path between two bounces, or between a bounce and
// an end of the path.
type pathLeg struct {
	// start and end are where the leg runs, in the scene.
	start, end geo.Point2D
	// source and receiver are the ends of the whole path as the leg sees them,
	// on the line through start and end.
	source, receiver geo.Point2D
	// fromM and toM are the leg's start and end along the path. They are
	// infinite at the path's own ends, where there is no bounce to touch.
	fromM, toM float64
	// before and after are the walls the leg starts and ends on, nil at the
	// path's own ends.
	before, after *ReflectingWall
}

// endsPath reports whether the leg is the one that reaches the receiver.
func (l *pathLeg) endsPath() bool {
	return l.after == nil
}

// legCrossing is a panel that stands across a leg. Its DistFromSource is
// measured along the whole path.
type legCrossing struct {
	BarrierCrossing

	leg int
	// obstacle is the index of the panel's obstacle in pathShielding.obstacles,
	// once they are listed.
	obstacle int
}

// legObstacle is one obstacle as it stands on one leg: where a lateral path may
// round it. An obstacle that stands on two legs is two in the unfolded frame.
type legObstacle struct {
	leg     int
	name    string // ObstacleID
	corners []geo.Point2D
	topM    float64

	// overRoof marks a leg that leads into one of the obstacle's courtyards or
	// out of it, inYard one that stays within it. See yard.go.
	overRoof, inYard bool
}

// pathShielding is what stands on one propagation path. It does not depend on
// the height of the Teilquelle, so it is found once for the three of them. Its
// buffers are reused from path to path; it serves one goroutine.
type pathShielding struct {
	barriers []BarrierSegment

	legs      []pathLeg
	totalM    float64
	crossings []legCrossing

	// obstacles is listed when the first crossing obstructs the path.
	obstacles []legObstacle
	listed    bool

	onLeg       []BarrierCrossing
	obstructing []BarrierCrossing
	stands      []bool
}

func newPathShielding(barriers []BarrierSegment) *pathShielding {
	return &pathShielding{barriers: barriers}
}

// direct takes the straight path from source to receiver.
func (s *pathShielding) direct(source, receiver geo.Point2D) {
	s.legs = append(s.legs[:0], directLeg(source, receiver))
	s.totalM = geo.Distance(source, receiver)
	s.find()
}

func directLeg(source, receiver geo.Point2D) pathLeg {
	return pathLeg{
		start: source, end: receiver, source: source, receiver: receiver,
		fromM: math.Inf(-1), toM: math.Inf(1),
	}
}

// along takes a reflection path from source to receiver.
func (s *pathShielding) along(source, receiver geo.Point2D, p *ReflectionPath, walls []ReflectingWall) {
	s.legs = append(s.legs[:0], directLeg(source, receiver))
	s.totalM = geo.Distance(p.EffectiveSource(), receiver)

	for k := range p.Geometries {
		bounce, wall := &p.Geometries[k], &walls[p.Walls[k]]

		// The leg before ends here, and the next one starts with the source
		// mirrored over this wall too. How far the sound has come to the
		// bounce is d_so.
		last := &s.legs[len(s.legs)-1]
		last.end, last.toM, last.after = bounce.ReflectionPoint, bounce.DSO, wall

		next := directLeg(bounce.ReflectionPoint, receiver)
		next.source, next.fromM, next.before = bounce.ImageSource, bounce.DSO, wall
		s.legs = append(s.legs, next)
	}

	// Backwards, the receiver is mirrored over the walls after each leg.
	for k := len(s.legs) - 2; k >= 0; k-- {
		s.legs[k].receiver, _ = MirrorSource(s.legs[k+1].receiver, *s.legs[k].after)
	}

	s.find()
}

// find lists the crossings of every leg, in order along the path.
func (s *pathShielding) find() {
	s.crossings, s.obstacles, s.listed = s.crossings[:0], s.obstacles[:0], false

	for k := range s.legs {
		s.onLeg = s.legs[k].appendCrossings(s.onLeg[:0], s.barriers)
		for _, c := range s.onLeg {
			s.crossings = append(s.crossings, legCrossing{BarrierCrossing: c, leg: k})
		}
	}
}

// attenuation is A_bar of the path per octave band, for one height of source and
// receiver above ground, and zero where nothing obstructs it: the least, band
// by band, of the way over the top of everything and the ways round each
// obstacle.
func (s *pathShielding) attenuation(sourceHeightM, receiverHeightM float64, agrBandValues BeiblattSpectrum) BeiblattSpectrum {
	if len(s.crossings) == 0 || s.totalM <= 0 {
		return BeiblattSpectrum{}
	}

	s.obstructing = s.obstructing[:0]
	for i := range s.crossings {
		if c := &s.crossings[i].BarrierCrossing; IsObstructing(*c, sourceHeightM, receiverHeightM, s.totalM) {
			s.obstructing = append(s.obstructing, *c)
		}
	}

	edges := SelectDiffractionEdges(sourceHeightM, receiverHeightM, s.totalM, s.obstructing)
	if len(edges) == 0 {
		return BeiblattSpectrum{}
	}

	best := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, sourceHeightM, receiverHeightM, s.totalM), agrBandValues)

	// Round each obstacle once, not each panel: a footprint split into wall
	// panels would otherwise offer a way round the end of a single panel,
	// which runs straight through the building.
	if !s.listed {
		s.listObstacles()
	}

	if !s.markStanding(sourceHeightM, receiverHeightM) {
		return best
	}

	dh := receiverHeightM - sourceHeightM
	directDist := math.Sqrt(s.totalM*s.totalM + dh*dh)

	for i := range s.obstacles {
		o := &s.obstacles[i]
		if !s.stands[i] || o.inYard {
			continue
		}

		leg := &s.legs[o.leg]

		abar, ok := leastLateralAbar(leg.source, leg.receiver, o.corners, sourceHeightM, receiverHeightM, o.topM, directDist)
		if !ok {
			continue
		}

		for f := range best {
			best[f] = min(best[f], abar[f])
		}
	}

	return best
}

// markStanding marks the obstacles that obstruct the path at this height, and
// reports whether there may be a way round them. There is none once one leg
// leads from a courtyard to the outside: the path gets through over the roof
// alone, and no way round anything, on that leg or another, undoes that.
func (s *pathShielding) markStanding(sourceHeightM, receiverHeightM float64) bool {
	s.stands = append(s.stands[:0], make([]bool, len(s.obstacles))...)

	for i := range s.crossings {
		c := &s.crossings[i]
		if s.stands[c.obstacle] || !IsObstructing(c.BarrierCrossing, sourceHeightM, receiverHeightM, s.totalM) {
			continue
		}

		if s.obstacles[c.obstacle].overRoof {
			return false
		}

		s.stands[c.obstacle] = true
	}

	return true
}

// listObstacles names the obstacle of every crossing.
func (s *pathShielding) listObstacles() {
	s.listed = true

	for i := range s.crossings {
		c := &s.crossings[i]
		id := c.Barrier.ObstacleID

		// A panel without a name is an obstacle of its own.
		c.obstacle = -1
		if id != "" {
			c.obstacle = slices.IndexFunc(s.obstacles, func(o legObstacle) bool { return o.leg == c.leg && o.name == id })
		}

		if c.obstacle >= 0 {
			continue
		}

		leg := &s.legs[c.leg]
		group := obstacleOf(s.barriers, &c.Barrier)
		o := legObstacle{leg: c.leg, name: id, topM: group.topHeightM, corners: leg.lateralCorners(group)}

		if group.hasYard() {
			from, to := yardAt(group.segments, leg.start), yardAt(group.segments, leg.end)
			o.overRoof, o.inYard = from != to, from != 0
		}

		c.obstacle = len(s.obstacles)
		s.obstacles = append(s.obstacles, o)
	}
}

// lateralCorners is the corners of an obstacle that a lateral path on the leg
// may round: obstacleLateralCandidates, but for the building the leg starts or
// ends at. The sound is in front of the wall it bounces off, so a corner of
// that same building on the line of the wall or behind it is no way round. It
// is round what stands out in front of the wall, a wing say.
//
// A corner of any other obstacle counts wherever it stands, as it does on a
// direct path.
func (l *pathLeg) lateralCorners(group obstacleGroup) []geo.Point2D {
	before, after := l.before, l.after
	if !group.contains(before) {
		before = nil
	}

	if !group.contains(after) {
		after = nil
	}

	if before == nil && after == nil {
		return obstacleLateralCandidates(l.source, l.receiver, group)
	}

	// The image behind a wall is out of sight of it; the other end of the path
	// is in front.
	inFront := func(p geo.Point2D) bool {
		return (before == nil || isInFront(before, l.receiver, p)) && (after == nil || isInFront(after, l.source, p))
	}

	if ends := freeEnds(group); len(ends) > 0 {
		return slices.DeleteFunc(ends, func(p geo.Point2D) bool { return !inFront(p) })
	}

	return outermostInFront(l.source, l.receiver, group, inFront)
}

// isInFront reports whether p lies on the same side of a wall as ref, clear of
// the wall's line. Walls of one facade are rarely quite in line, so clear is
// the distance within which they count as one plane.
func isInFront(wall *ReflectingWall, ref, p geo.Point2D) bool {
	offM := func(q geo.Point2D) float64 {
		return ((wall.B.X-wall.A.X)*(q.Y-wall.A.Y) - (wall.B.Y-wall.A.Y)*(q.X-wall.A.X)) / wall.Length()
	}

	if offM(ref) < 0 {
		return offM(p) < -geo.FacadeCoplanarToleranceM
	}

	return offM(p) > geo.FacadeCoplanarToleranceM
}

// outermostInFront is silhouetteVertices among the vertices in front of the
// reflecting wall. Those may all lie to one side of the path, and then the
// building itself closes the other: only a vertex on a side is the way round
// that side.
//
// A courtyard's corners are no way round, for they lie within the building.
// silhouetteVertices needs no such rule, because the outermost of all vertices
// is never one of them; among those in front of a wall it may be.
func outermostInFront(source, receiver geo.Point2D, group obstacleGroup, inFront func(geo.Point2D) bool) []geo.Point2D {
	dx, dy := receiver.X-source.X, receiver.Y-source.Y

	var (
		left, right       geo.Point2D
		leftOff, rightOff float64
		corners           []geo.Point2D
	)

	for i := range group.segments {
		if group.segments[i].Yard != 0 {
			continue
		}

		for _, p := range [2]geo.Point2D{group.segments[i].A, group.segments[i].B} {
			if !inFront(p) {
				continue
			}

			switch offset := dx*(p.Y-source.Y) - dy*(p.X-source.X); {
			case offset > leftOff:
				left, leftOff = p, offset
			case offset < rightOff:
				right, rightOff = p, offset
			}
		}
	}

	if leftOff > 0 {
		corners = append(corners, left)
	}

	if rightOff < 0 {
		corners = append(corners, right)
	}

	return corners
}
