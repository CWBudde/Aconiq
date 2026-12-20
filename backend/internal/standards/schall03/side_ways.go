package schall03

import (
	"cmp"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// The ways round the obstacles on a path, on its left and on its right
// (Nr. 6.5, Gl. 18).
//
// Each is a string pulled tight in plan view from source to receiver, past all
// obstacles that count together, and touching as many of their corners as it
// must. It is found in the unfolded frame of the path: x runs along the
// straight line from the last image source to the receiver, y off it to the
// left. A corner has the same x and y seen from any leg, up to the side y
// points to, so these two numbers are the whole unfolding.
//
// An obstacle that counts stands across the line between source and receiver.
// What it has on one side of the line is joined to the line there, and a string
// past it stays on that side. So the string is the convex hull of the line and
// of the parts on its side. It may touch a corner behind the source or beyond
// the receiver, where a wall bends back past them.
//
// # Pockets
//
// No such string exists where an obstacle, on the string's side, reaches from
// the line between source and receiver to the line behind the source or beyond
// the receiver. That end of the path then stands in a pocket that is closed on
// this side, the court of a U-shaped house say. Nor does it where the string
// would run through a part that meets the line behind the source or beyond the
// receiver only, such as the other wing of that court. The ways round such an
// obstacle are the shortest of the two winding classes with the shortest ways
// (pocket_ways.go), on both sides; see pullStrings. Where the classes cannot
// be counted round it, a wall that crosses itself say, the closed side keeps
// the way round one corner (singleCorner), with the limits deviation 8 of the
// conformance document gives.
//
// # The facade a receiver stands at
//
// A house stands between, and is to be gone round up to the receiver's facade,
// where the sound comes through it. A source in front of the facade is another
// matter, though an oriel or a wing of the same house stands in its way: the
// string goes round that and ends at the facade, and what the house has behind
// the receiver closes no side. See aroundReceiver.
//
// # The building a path bounces off
//
// The sound is in front of the wall. Nothing the building has behind the wall's
// plane is in its way, and no corner there is a way round. What stands out in
// front of the wall, a wing say, has no way past it where it joins the wall.

// onLineToleranceM is how near the line from source to receiver a corner is on
// that line, and how near a string a corner is not touched by it. A second
// corner switches C₃ on, so rounding must not decide it: what
// geo.HullCollinearToleranceM says holds here too.
const onLineToleranceM = geo.HullCollinearToleranceM

// obstacle is one physical obstacle in plan view, whatever the path: the panels
// that share an ObstacleID, or one panel without a name.
//
// It is taken from the whole scene, not from the crossings: a ray through a
// footprint crosses two of its walls, and the others carry the corners a string
// touches.
type obstacle struct {
	name string  // ObstacleID
	topM float64 // the highest top of its panels, which may lie under 0 m

	// vertices are the corners, each once, in the order of the panels.
	vertices []obstacleVertex
	panels   []obstaclePanel

	// yards are the walls of the obstacle's courtyards. They lie within it and
	// are in no string's way.
	yards []BarrierSegment

	// pocketShape is the obstacle as the search round a pocket goes round it,
	// once it has, on a leg that bounces off none of its walls.
	pocketShape *pocketShape
}

type obstacleVertex struct {
	at geo.Point2D
	// panels is how many panels meet here. One makes the vertex a free end.
	panels int
	// endsFacade and endsFlank mark an end of the receiver's own facade, and of
	// another panel that goes through the receiver.
	endsFacade, endsFlank bool
}

type obstaclePanel struct {
	a, b int // indices of the vertices

	// atReceiver marks a panel the receiver stands at: one of its own facade,
	// or one through its point. facade marks one of its own facade.
	atReceiver, facade bool
}

// vertexKey quantises a plan-view coordinate so that two panels meeting at a
// shared vertex are recognised as meeting there.  Quantising is deterministic:
// identical inputs always produce identical keys.
type vertexKey [2]float64

const vertexQuantumM = 1e-6

func makeVertexKey(p geo.Point2D) vertexKey {
	return vertexKey{
		math.Round(p.X/vertexQuantumM) * vertexQuantumM,
		math.Round(p.Y/vertexQuantumM) * vertexQuantumM,
	}
}

// obstacleAt is the obstacle that panel i of the scene belongs to. A panel with
// an empty ObstacleID is an obstacle of its own.
func (s *pathShielding) obstacleAt(i int) *obstacle {
	if s.known == nil {
		s.known = make([]*obstacle, len(s.barriers))
	}

	if s.known[i] != nil {
		return s.known[i]
	}

	// The top is sought from below every height: a low noise wall lowered under
	// the ground plane (NormativeScene.withLowNoiseWalls) has a top below 0 m,
	// and starting from 0 would raise it there.
	o := &obstacle{name: s.barriers[i].ObstacleID, topM: math.Inf(-1)}
	seen := make(map[vertexKey]int)

	if o.name == "" {
		s.known[i] = o
		o.add(&s.barriers[i], seen)

		return o
	}

	for k := range s.barriers {
		if s.barriers[k].ObstacleID == o.name {
			s.known[k] = o
			o.add(&s.barriers[k], seen)
		}
	}

	return o
}

func (o *obstacle) add(panel *BarrierSegment, seen map[vertexKey]int) {
	o.topM = max(o.topM, panel.TopHeightM)

	if panel.Yard != 0 {
		o.yards = append(o.yards, *panel)

		return
	}

	vertex := func(p geo.Point2D) int {
		key := makeVertexKey(p)

		i, known := seen[key]
		if !known {
			i = len(o.vertices)
			o.vertices = append(o.vertices, obstacleVertex{at: p})
			seen[key] = i
		}

		v := &o.vertices[i]
		v.panels++
		v.endsFacade = v.endsFacade || panel.transparent
		v.endsFlank = v.endsFlank || panel.touchesReceiver && !panel.transparent

		return i
	}

	o.panels = append(o.panels, obstaclePanel{
		a: vertex(panel.A), b: vertex(panel.B), atReceiver: panel.transparent || panel.touchesReceiver, facade: panel.transparent,
	})
}

// contains reports whether a reflecting wall, which may be nil, is part of the
// obstacle. A wall or an obstacle without a name is part of nothing.
func (o *obstacle) contains(wall *ReflectingWall) bool {
	return wall != nil && wall.ObstacleID != "" && wall.ObstacleID == o.name
}

// pathSide is a side of the line from source to receiver in the unfolded frame.
type pathSide int

const (
	leftSide pathSide = iota
	rightSide
	onLine
)

// placedVertex is a corner of an obstacle as it stands to the path.
type placedVertex struct {
	xM, yM  float64
	side    pathSide
	freeEnd bool

	// hidden marks a corner behind the wall the leg bounces off.
	hidden bool

	// atReceiver marks the corner at the end of the receiver's own facade
	// that the receiver stands at, though it may lie a little way behind the
	// facade, on the flank. It is on the line.
	atReceiver bool

	// joins marks a corner whose part of the obstacle meets the line between
	// source and receiver. leaves marks one whose part meets the line outside
	// them, or goes behind the wall the leg bounces off. A part that does both
	// closes its side. They are settled only where something leaves.
	joins, leaves bool
}

// stringCorner is a corner of an obstacle that a string may touch. Its yM is
// off the line to the string's own side, so it is positive.
type stringCorner struct {
	xM, yM, topM float64
}

func (c stringCorner) point() geo.Point2D {
	return geo.Point2D{X: c.xM, Y: c.yM}
}

// legObstacle is one obstacle as it stands on one leg. An obstacle that stands
// on two legs is two in the unfolded frame.
type legObstacle struct {
	*obstacle

	leg int

	// placed is empty until the obstacle first obstructs the path, and what
	// follows is not known before.
	placed []placedVertex

	// widthM is l_l + l_r of Gl. 17: how wide the whole obstacle stands across
	// the line from source to receiver.
	widthM float64

	// closed marks the sides on which the obstacle leaves no way past it.
	closed [2]bool

	// inYard marks a leg that starts or ends in one of the obstacle's
	// courtyards. There is no way round anything then. See yard.go.
	inYard bool

	// pocket is the ways round the obstacle from the winding classes, once
	// searched, a pair for each choice among tied classes; pocketOK reports
	// whether the search had an answer.
	pocket             [][2]pocketWay
	searched, pocketOK bool

	// pocketWork is what the search spent on this path, and pocketOver
	// reports that it passed pocketBudget and the obstacle keeps one corner.
	pocketWork int
	pocketOver bool
}

// place puts the obstacle into the unfolded frame.
func (s *pathShielding) place(o *legObstacle) {
	leg := &s.legs[o.leg]
	ux, uy := (leg.receiver.X-leg.source.X)/s.totalM, (leg.receiver.Y-leg.source.Y)/s.totalM

	// Each bounce after the leg turns left into right.
	turned := 1.0
	if (len(s.legs)-1-o.leg)%2 > 0 {
		turned = -1
	}

	least, most := math.Inf(1), math.Inf(-1)

	for _, v := range o.vertices {
		dx, dy := v.at.X-leg.source.X, v.at.Y-leg.source.Y
		p := placedVertex{
			xM: dx*ux + dy*uy, yM: turned * (dy*ux - dx*uy),
			side: onLine, freeEnd: v.panels == 1, hidden: leg.hides(o.obstacle, v.at),
		}

		switch {
		case v.endsFacade && v.endsFlank && leg.endsPath() && geo.Distance(v.at, leg.receiver) <= geo.FacadeCoplanarToleranceM:
			// The receiver stands at this corner. Though it may lie a little way
			// behind the facade, on the flank, the sound need not go round it.
			p.atReceiver = true
		case p.yM > onLineToleranceM:
			p.side = leftSide
		case p.yM < -onLineToleranceM:
			p.side = rightSide
		}

		least, most = min(least, p.yM), max(most, p.yM)
		o.placed = append(o.placed, p)
	}

	o.widthM = most - least

	if len(o.yards) > 0 {
		o.inYard = yardAt(o.yards, leg.start) != 0 || yardAt(o.yards, leg.end) != 0
	}

	s.findPockets(o, leg)
}

// hides reports whether a corner of the obstacle is behind the wall the leg
// starts or ends on, or on its line, where that wall is part of the obstacle. A
// corner of any other obstacle counts wherever it stands, as it does on a
// direct path.
func (l *pathLeg) hides(o *obstacle, corner geo.Point2D) bool {
	// The image behind a wall is out of sight of it; the other end of the path
	// is in front.
	return o.contains(l.before) && !isInFront(l.before, l.receiver, corner) ||
		o.contains(l.after) && !isInFront(l.after, l.source, corner)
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

// findPockets tells the parts of an obstacle that a string goes round from
// those that close a side and those it must only not run through.
func (s *pathShielding) findPockets(o *legObstacle, leg *pathLeg) {
	// The line the sound is on. What the building it bounces off has behind the
	// bounce is not in its way.
	from, to := 0.0, s.totalM
	if o.contains(leg.before) {
		from = leg.fromM
	}

	if o.contains(leg.after) {
		to = leg.toM
	}

	leaves := false

	for _, panel := range o.panels {
		a, b := &o.placed[panel.a], &o.placed[panel.b]

		if a.side != b.side {
			xM := meetsLineAt(a, b)
			between := xM >= from-onLineToleranceM && xM <= to+onLineToleranceM
			inside := xM > from+bounceTouchM && xM < to-bounceTouchM

			if leg.endsPath() && s.isAtReceiver(panel, xM) {
				before, after := s.aroundReceiver(o)
				if !before && !after {
					continue // the line runs past a corner, with the house to one side
				}

				between = before
			}

			leaves = o.crossesLine(a, between, inside) || leaves
			leaves = o.crossesLine(b, between, inside) || leaves
		} else if a.hidden != b.hidden {
			a.leaves, b.leaves, leaves = true, true, true
		}
	}

	if leaves {
		s.settleParts(o)
	}
}

// isAtReceiver reports whether a panel that meets the line at xM meets it at
// the receiver. The facade the receiver stands at may lie a little way before or
// behind it.
func (s *pathShielding) isAtReceiver(panel obstaclePanel, xM float64) bool {
	return panel.atReceiver || math.Abs(xM-s.totalM) <= onLineToleranceM
}

// aroundReceiver reports whether the line from source to receiver is within the
// obstacle just before the receiver, and whether it would be just past it.
//
// It tells what a panel at the receiver is to the sound. Where the line is within
// before, the house stands between, and the sound goes round it up to that
// panel. Where it is within past the receiver only, the sound arrives in front of
// the house, which begins there, and no string goes round that.
//
// The line comes from outside, and each panel it crosses leads into the obstacle
// or out of it. An open wall has no inside, but it is no different there: one that
// the path has not crossed before begins at the receiver.
func (s *pathShielding) aroundReceiver(o *legObstacle) (before, after bool) {
	for _, panel := range o.panels {
		a, b := &o.placed[panel.a], &o.placed[panel.b]
		if (a.yM > 0) == (b.yM > 0) {
			continue
		}

		switch xM := a.xM + (b.xM-a.xM)*(a.yM/(a.yM-b.yM)); {
		case s.isAtReceiver(panel, xM):
			after = !after
		case xM < s.totalM:
			before = !before
		}
	}

	return before, before != after
}

// crossesLine notes of one corner of a panel that the panel meets the line:
// between source and receiver, inside that stretch, clear of its ends, or neither.
// It reports whether the corner's part leaves the stretch between them.
func (o *legObstacle) crossesLine(v *placedVertex, between, inside bool) bool {
	switch {
	case v.side == onLine:
		return false
	case v.hidden:
		// The panel comes out from behind the wall and crosses the leg.
		o.closed[v.side] = o.closed[v.side] || inside

		return false
	case between:
		v.joins = true

		return false
	default:
		v.leaves = true

		return true
	}
}

// meetsLineAt is where a panel between two corners that are not on the same
// side meets the line.
func meetsLineAt(a, b *placedVertex) float64 {
	switch {
	case a.side == onLine:
		return a.xM
	case b.side == onLine:
		return b.xM
	default:
		return a.xM + (b.xM-a.xM)*(a.yM/(a.yM-b.yM))
	}
}

// settleParts gives every corner what is known of any corner of its part, which
// is the corners joined by panels on one side of the line.
func (s *pathShielding) settleParts(o *legObstacle) {
	part := s.part[:0]
	for i := range o.placed {
		part = append(part, i)
	}

	s.part = part

	head := func(i int) int {
		for part[i] != i {
			part[i] = part[part[i]]
			i = part[i]
		}

		return i
	}

	for _, panel := range o.panels {
		a, b := &o.placed[panel.a], &o.placed[panel.b]
		if a.side == b.side && !a.hidden && !b.hidden {
			part[head(panel.a)] = head(panel.b)
		}
	}

	for i := range o.placed {
		v, whole := o.placed[i], &o.placed[head(i)]
		whole.joins, whole.leaves = whole.joins || v.joins, whole.leaves || v.leaves
	}

	for i := range o.placed {
		v, whole := &o.placed[i], o.placed[head(i)]
		v.joins, v.leaves = whole.joins, whole.leaves

		if v.joins && v.leaves && v.side != onLine {
			o.closed[v.side] = true
		}
	}
}

// sideWay is the way round the counting obstacles on one side.
type sideWay struct {
	corners []stringCorner
	// open reports whether there is a way on this side.
	open bool
	// pocket reports whether an obstacle closes a pocket on this path and has
	// a say in the way on this side.
	pocket bool
}

// pullStrings pulls the strings round the counting obstacles on both sides,
// and goes round the pockets.
//
// The strings are pulled round everything first, and which obstacles close a
// pocket is told from these, on both sides, before any way is replaced: the
// order of the obstacles along the path must not decide it.
//
// An obstacle that closes a pocket on one side has both its ways from the
// winding classes (pocket_ways.go). On a side such an obstacle closes, the
// string is then pulled round the others only; a side none closes keeps its
// string round everything. Each side has the longest of these ways, no shorter
// than the way round any one of the obstacles, and its corners are as high as
// the highest obstacle that meets there. An obstacle the classes cannot be
// counted round keeps the corner of singleCorner on the side it closes,
// against the string round everything.
func (s *pathShielding) pullStrings() {
	for side := range s.sides {
		s.pullString(pathSide(side), false)
	}

	if !s.findPocketObstacles() {
		return
	}

	// A way round a pocket goes round its own obstacle only. Where it, or the
	// string round the others, runs through a part of another obstacle that
	// meets the line only behind the source or beyond the receiver, that
	// obstacle closes a pocket too, and the ways are found again. Each round
	// adds every such obstacle at once, so the order of the obstacles does not
	// matter, and each obstacle at most once.
	for range 3*len(s.counting) + 1 {
		s.searchPockets()

		// A side no searched obstacle closes keeps its string round
		// everything: it is the taut way round all of them there, as it is
		// without a pocket.
		for side := range s.sides {
			s.pullString(pathSide(side), s.searchedCloses(pathSide(side)))
		}

		s.choosePocketWays()

		if !s.findCutObstacles() {
			break
		}
	}

	s.raiseSharedTops()
}

// findCutObstacles adds the counting obstacles that a way on either side now
// runs through to the pockets, and closes the sides of those that keep one
// corner where a way runs through them now. It reports whether anything
// changed. Sides are only ever closed, never opened again, so the rounds end.
func (s *pathShielding) findCutObstacles() bool {
	n, changed := len(s.pockets), false

	for _, i := range s.counting {
		k := slices.IndexFunc(s.pockets[:n], func(p pocketObstacle) bool { return p.index == i })
		if k >= 0 && s.pockets[k].searched {
			continue // its ways go round it already
		}

		closes, crossed := s.waysThrough(&s.obstacles[i])

		switch {
		case k >= 0:
			// An obstacle that keeps one corner: what a way that has changed
			// since runs through closes its side too.
			p := &s.pockets[k]
			for side := range closes {
				changed = changed || closes[side] && !p.closes[side]
				p.closes[side] = p.closes[side] || closes[side]
			}
		case crossed:
			s.pockets = append(s.pockets, pocketObstacle{index: i, closes: closes})
			changed = true
		}
	}

	return changed
}

// waysThrough is which sides an obstacle closes, as the ways on them run
// through it now, and whether any does.
func (s *pathShielding) waysThrough(o *legObstacle) (closes [2]bool, crossed bool) {
	for side := range closes {
		if !s.sides[side].open {
			continue
		}

		own, other := o.isCrossed(pathSide(side), s.totalM, s.sides[side].corners)
		crossed = crossed || own || other

		// A part on the side of the way closes that side, as isCut has it. A
		// part on the other side, which a way winding across the line runs
		// through, closes it only where the obstacle has a corner to stand
		// for the way there (singleCorner); without one, it would leave the
		// side no way at all.
		if own {
			closes[side] = true
		} else if other {
			_, closes[side] = o.singleCorner(pathSide(side), s.totalM)
		}
	}

	return closes, crossed
}

// isCrossed reports whether a way on a side runs through a part of the
// obstacle that meets the line only behind the source or beyond the receiver,
// where it cuts it on the way's own side of the line (own) or on the other
// (other): a way round a pocket may wind across it. A panel of such a part
// may itself cross the line, from a corner behind the wall a leg bounces off
// say; what counts is where the way cuts it. It does not where it ends at the
// panel the receiver stands at, as isCut.
func (o *legObstacle) isCrossed(side pathSide, totalM float64, corners []stringCorner) (own, other bool) {
	aside := func(v placedVertex) bool { return v.side != onLine && !v.hidden && v.leaves && !v.joins }

	for _, panel := range o.panels {
		a, b := o.placed[panel.a], o.placed[panel.b]
		if !aside(a) && !aside(b) {
			continue
		}

		// The side of the line the way cuts the panel on; on the line, that
		// of the corners the panel leaves from.
		panel.cutsBy(side, totalM, corners, a, b, func(y float64) {
			for _, cut := range cutSides(y, a, b, aside) {
				own, other = own || cut == side, other || cut != side
			}
		})
	}

	return own, other
}

// cutSides is the side of the line a cut at y off it lies on, or, where it is
// on the line, the sides of the panel's corners that aside tells.
func cutSides(y float64, a, b placedVertex, aside func(placedVertex) bool) []pathSide {
	switch {
	case y > onLineToleranceM:
		return []pathSide{leftSide}
	case y < -onLineToleranceM:
		return []pathSide{rightSide}
	}

	var sides []pathSide

	for _, v := range []placedVertex{a, b} {
		if aside(v) {
			sides = append(sides, v.side)
		}
	}

	return sides
}

// cutsBy calls cut with where a way on a side runs through a panel between
// two corners, as y off the line to the left, other than where it ends at the
// panel the receiver stands at.
func (panel obstaclePanel) cutsBy(side pathSide, totalM float64, corners []stringCorner, a, b placedVertex, cut func(y float64)) {
	// The way as the obstacle's corners stand, y to the left.
	flip := 1.0
	if side == rightSide {
		flip = -1
	}

	from := geo.Point2D{}

	for i := range len(corners) + 1 {
		to := geo.Point2D{X: totalM}
		if i < len(corners) {
			to = geo.Point2D{X: corners[i].xM, Y: flip * corners[i].yM}
		}

		at, _, cuts := geo.SegmentIntersection(from, to, geo.Point2D{X: a.xM, Y: a.yM}, geo.Point2D{X: b.xM, Y: b.yM})
		if cuts && !(i == len(corners) && (panel.atReceiver || geo.Distance(at, to) <= onLineToleranceM)) {
			cut(at.Y)
		}

		from = to
	}
}

// searchedCloses reports whether an obstacle whose ways come from the winding
// classes closes a side.
func (s *pathShielding) searchedCloses(side pathSide) bool {
	return slices.ContainsFunc(s.pockets, func(p pocketObstacle) bool { return p.searched && p.closes[side] })
}

// choosePocketWays goes round the pockets on both sides.
//
// Where an obstacle has tied winding classes, the ways of the tied classes
// are equally long, but which of them is the second side decides which side
// it is the longest way on. Every choice is tried, and the one kept leaves the
// ways that shield least (pocketChoice.before): it lets the most sound
// through, which is the safe side. What is compared does not depend on which
// end of the path is the source, nor on the order of the obstacles or the
// classes, and the choices come in the other order the other way round: the
// choice is made from all of them at once (leastShielding), and between
// choices that leave ways equal in all of it, the one first by its ways as
// they stand in the scene is kept (choiceRanksBefore).
func (s *pathShielding) choosePocketWays() {
	choices := 1
	for k := range s.pockets {
		choices *= max(len(s.pockets[k].alts), 1)
	}

	if choices == 1 {
		for side := range s.sides {
			s.goRoundPockets(pathSide(side))
		}

		return
	}

	var base [2][]stringCorner

	all := make([]pocketChoice, 0, choices)

	for side := range s.sides {
		base[side] = slices.Clone(s.sides[side].corners)
	}

	for choice := range choices {
		rest := choice

		for k := range s.pockets {
			p := &s.pockets[k]
			if len(p.alts) > 0 {
				p.ways, rest = p.alts[rest%len(p.alts)], rest/len(p.alts)
			}
		}

		var c pocketChoice

		for side := range s.sides {
			way := &s.sides[side]
			way.corners, way.open = append(way.corners[:0], base[side]...), true
			s.goRoundPockets(pathSide(side))

			// The tops are compared as they will be raised.
			if way.open {
				s.raiseTops(pathSide(side), way.corners)
			}

			c.ways[side] = sideWayKey(s.totalM, way)
			c.corners[side], c.open[side] = slices.Clone(way.corners), way.open
		}

		if c.ways[1].before(c.ways[0]) {
			c.ways[0], c.ways[1] = c.ways[1], c.ways[0]
		}

		all = append(all, c)
	}

	best := &all[s.leastShielding(len(all),
		func(i, j int) bool { return all[i].before(all[j]) },
		func(i, j int) bool { return s.choiceRanksBefore(&all[i], &all[j]) })]

	for side := range s.sides {
		s.sides[side].corners, s.sides[side].open = append(s.sides[side].corners[:0], best.corners[side]...), best.open[side]
	}
}

// pocketChoice is what one choice among tied classes leaves on the path: the
// ways on the two sides, and what shields along them, the one that shields
// less first.
type pocketChoice struct {
	ways    [2]wayKey
	corners [2][]stringCorner
	open    [2]bool
}

// before reports whether a choice leaves ways that shield less than another.
func (c *pocketChoice) before(other pocketChoice) bool {
	for i := range c.ways {
		if c.ways[i].before(other.ways[i]) {
			return true
		}

		if other.ways[i].before(c.ways[i]) {
			return false
		}
	}

	return false
}

// wayKey is what of a way round the side Gl. 26 reads, as far as it does not
// depend on which end is the source: its length, its edges, the run e between
// the first and the last, d_s·d_r, and the top of its lowest corner. A way
// that does not exist shields all.
type wayKey struct {
	lengthM, eM, dsdr, topM float64
	edges                   int
}

func sideWayKey(totalM float64, way *sideWay) wayKey {
	if !way.open {
		return wayKey{lengthM: math.Inf(1)}
	}

	k := wayKey{lengthM: stringLength(totalM, way.corners...), edges: len(way.corners), topM: math.Inf(1)}
	for _, c := range way.corners {
		k.topM = min(k.topM, c.topM)
	}

	if k.edges > 0 {
		ds := math.Hypot(way.corners[0].xM, way.corners[0].yM)
		last := way.corners[k.edges-1]
		dr := math.Hypot(totalM-last.xM, last.yM)
		k.dsdr = ds * dr

		// e is summed along the way, not what its length leaves over d_s and
		// d_r: that leaves a rounding error of the whole length, which
		// pocketTied does not tie with the nothing a way round one edge has.
		for i := 1; i < k.edges; i++ {
			k.eM += geo.Distance(way.corners[i-1].point(), way.corners[i].point())
		}
	}

	return k
}

// before reports whether a way shields less than another: it is shorter, or
// as long and round fewer edges (C₃), with a shorter run between them (C₃
// again), with a larger d_s·d_r (K_met), or with its lowest corner higher,
// which holds the way down later. Lengths as pocketTied says are equal.
func (k wayKey) before(other wayKey) bool {
	less := func(a, b float64) (bool, bool) {
		if math.IsInf(a, 1) || math.IsInf(b, 1) || !pocketTied(a, b) {
			return a < b, a != b
		}

		return false, false
	}

	if lt, differ := less(k.lengthM, other.lengthM); differ {
		return lt
	}

	if k.edges != other.edges {
		return k.edges < other.edges
	}

	if lt, differ := less(k.eM, other.eM); differ {
		return lt
	}

	if gt, differ := less(other.dsdr, k.dsdr); differ {
		return gt
	}

	return k.topM > other.topM
}

// raiseSharedTops makes a corner of a way round a pocket, where two obstacles
// meet, as high as the higher one, as pullString does for its string.
func (s *pathShielding) raiseSharedTops() {
	for side := range s.sides {
		s.raiseTops(pathSide(side), s.sides[side].corners)
	}
}

// raiseTops makes the corners of a way on one side as high as the highest
// counting obstacle with a corner there.
//
// Each corner of an obstacle looks only at the corners of the way near it in
// x, which byX lists in order: a way round a pocket may have hundreds of
// corners, and a detailed obstacle beside it thousands. Which corners are near
// is told by the same distance as before, and the highest top wins, in
// whatever order the corners are looked at, so the tops come out the same.
// Raising them again changes nothing.
func (s *pathShielding) raiseTops(side pathSide, corners []stringCorner) {
	if len(corners) == 0 {
		return
	}

	s.byX = s.byX[:0]
	for i := range corners {
		s.byX = append(s.byX, i)
	}

	slices.SortFunc(s.byX, func(a, b int) int { return cmp.Compare(corners[a].xM, corners[b].xM) })

	for _, k := range s.counting {
		o := &s.obstacles[k]

		for _, v := range o.placed {
			if v.hidden {
				continue
			}

			y := v.yM
			if side == rightSide {
				y = -y
			}

			raiseNear(corners, s.byX, geo.Point2D{X: v.xM, Y: y}, o.topM)
		}
	}
}

// raiseNear makes the corners of a way within onLineToleranceM of a point as
// high as topM, where they are lower. byX lists the corners in order of x.
func raiseNear(corners []stringCorner, byX []int, at geo.Point2D, topM float64) {
	// A corner within onLineToleranceM is no farther in x; twice that leaves
	// room for rounding.
	const windowM = 2 * onLineToleranceM

	from, _ := slices.BinarySearchFunc(byX, at.X-windowM, func(i int, x float64) int { return cmp.Compare(corners[i].xM, x) })

	for _, i := range byX[from:] {
		c := &corners[i]
		if c.xM > at.X+windowM {
			break
		}

		if geo.Distance(c.point(), at) <= onLineToleranceM {
			c.topM = max(c.topM, topM)
		}
	}
}

// maxPocketChoices is how many choices among tied classes a path may have.
// Past it, the obstacles with tied classes keep the corner of singleCorner.
// Whether a path is past it does not depend on its direction.
const maxPocketChoices = 64

// findPocketObstacles lists the counting obstacles that close a pocket, and
// reports whether there are any.
func (s *pathShielding) findPocketObstacles() bool {
	s.pockets = s.pockets[:0]

	for _, i := range s.counting {
		o := &s.obstacles[i]

		var closes [2]bool
		for side := range closes {
			closes[side] = o.closed[side] || o.isCut(pathSide(side), s.totalM, s.sides[side].corners)
		}

		if closes[leftSide] || closes[rightSide] {
			s.pockets = append(s.pockets, pocketObstacle{index: i, closes: closes})
		}
	}

	return len(s.pockets) > 0
}

// searchPockets finds the ways round each obstacle that closes a pocket. The
// ways round one obstacle do not depend on what else counts, so each is
// searched once on a path.
func (s *pathShielding) searchPockets() {
	choices := 1

	for k := range s.pockets {
		p := &s.pockets[k]

		o := &s.obstacles[p.index]
		if !o.searched {
			// The frame turns as place has it, for a search from the receiver.
			turned := 1.0
			if (len(s.legs)-1-o.leg)%2 > 0 {
				turned = -1
			}

			s.search.done, s.search.budget = s.done, s.pocketBudget
			o.pocket, o.pocketOK = o.pocketWays(&s.search, &s.legs[o.leg], turned, s.totalM, o.pocket[:0])
			o.pocketWork, o.pocketOver = s.search.work, s.search.over

			// A search that was stopped did not pass the budget: the walk it
			// served is abandoned, and its levels with it.
			if o.pocketOver && !s.search.cancelled && s.pocketFallbacks != nil {
				*s.pocketFallbacks++
			}

			o.searched = true
		}

		p.alts, p.searched = nil, o.pocketOK
		if p.searched {
			p.alts, p.ways = o.pocket, o.pocket[0]
			// Past maxPocketChoices the count stays there, so that it
			// cannot wrap round to a count inside it.
			choices = min(choices*len(p.alts), maxPocketChoices+1)
		}
	}

	if choices <= maxPocketChoices {
		return
	}

	for k := range s.pockets {
		if p := &s.pockets[k]; len(p.alts) > 1 {
			p.alts, p.searched = nil, false
		}
	}
}

// goRoundPockets makes the way on one side no shorter than the way round any
// one obstacle that closes a pocket.
//
// Of the string and the ways round the pockets, those as long as the longest,
// as pocketTied says, all count as the longest, and of these the one that
// shields least is kept (wayKey.before), with the tops of its corners as
// raiseTops leaves them, as among tied classes (choosePocketWays). Of ways
// equal in all of that, the string comes first and then the obstacle that
// comes first in the scene (pocketRanksBefore).
//
// The pockets are in their order along the path, which turns round with it;
// what is kept must not. pocketTied is not transitive, so no way is compared
// only with the one kept so far: the longest length is the largest of all,
// which ways are tied with it is asked of each against that one length, and
// the way kept is chosen from all of the tied ones at once.
// Each step is asked of the whole set, so the order it comes in does not
// matter (leastShielding).
func (s *pathShielding) goRoundPockets(side pathSide) {
	way := &s.sides[side]
	way.pocket = true

	s.candidates = append(s.candidates[:0], pocketCandidate{by: -1, corners: way.corners, key: sideWayKey(s.totalM, way)})
	longestM := s.candidates[0].key.lengthM

	for k := range s.pockets {
		p := &s.pockets[k]

		corners := p.ways[side].corners
		if !p.searched {
			if !p.closes[side] {
				continue
			}

			corner, ok := s.obstacles[p.index].singleCorner(side, s.totalM)
			if !ok {
				way.open = false

				return
			}

			corners = []stringCorner{corner}
		}

		key := sideWayKey(s.totalM, &sideWay{corners: corners, open: true})
		s.candidates = append(s.candidates, pocketCandidate{by: k, corners: corners, key: key})
		longestM = max(longestM, key.lengthM)
	}

	tied := s.candidates[:0]
	for _, c := range s.candidates {
		if pocketTied(c.key.lengthM, longestM) {
			tied = append(tied, c)
		}
	}

	if len(tied) > 1 {
		// The corners of the way kept are raised after the choice; a way
		// whose corners another obstacle meets shields as they will be.
		for i := range tied {
			c := &tied[i]
			s.raised = append(s.raised[:0], c.corners...)
			s.raiseTops(side, s.raised)
			c.key = sideWayKey(s.totalM, &sideWay{corners: s.raised, open: true})
			c.key.lengthM = longestM
		}
	}

	kept := s.leastShielding(len(tied),
		func(i, j int) bool { return tied[i].key.before(tied[j].key) },
		func(i, j int) bool { return s.pocketRanksBefore(tied[i].by, tied[j].by) })
	way.corners = append(way.corners[:0], tied[kept].corners...)
}

// pocketCandidate is a way goRoundPockets may keep: the string, by -1, or the
// way round the obstacle of pocket by.
type pocketCandidate struct {
	by      int
	corners []stringCorner
	key     wayKey
}

// leastShielding is which of n candidates shields least: beats(i, j)
// reports that i shields less than j, and ranksBefore orders candidates that
// beats does not tell apart, in a way that does not turn round with the path.
//
// beats compares lengths and runs as pocketTied says, which is not
// transitive: a beats b and b beats c, but c beats a, as c is too much longer
// than a to be tied with it. No candidate is then unbeaten, and the first of
// them all might be one that each of the cycle beats outright. What is kept
// is a candidate that only those it beats in turn beat, through any number of
// others: one of a cycle that nothing outside it beats, or one nothing beats
// at all, which is a cycle of one. There is always such a cycle, as following
// what beats a candidate back must end in one. Of these, the first by
// ranksBefore is kept. All of it is asked of the whole set of candidates, so
// the order they come in does not matter.
func (s *pathShielding) leastShielding(n int, beats, ranksBefore func(i, j int) bool) int {
	// reach[i*n+j] reports that i beats j, or one that beats j, and so on.
	s.reach = slices.Grow(s.reach[:0], n*n)[:n*n]
	for i := range n {
		for j := range n {
			s.reach[i*n+j] = i != j && beats(i, j)
		}
	}

	for k := range n {
		for i := range n {
			if !s.reach[i*n+k] {
				continue
			}

			for j := range n {
				s.reach[i*n+j] = s.reach[i*n+j] || s.reach[k*n+j]
			}
		}
	}

	kept := -1

	for i := range n {
		if !s.beatenFromOutside(n, i) && (kept < 0 || ranksBefore(i, kept)) {
			kept = i
		}
	}

	return kept
}

// beatenFromOutside reports whether a candidate that i does not beat in turn
// beats it, as reach of leastShielding has it.
func (s *pathShielding) beatenFromOutside(n, i int) bool {
	for j := range n {
		if s.reach[j*n+i] && !s.reach[i*n+j] {
			return true
		}
	}

	return false
}

// choiceRanksBefore reports whether one choice among tied classes comes before
// another in an order that does not turn round with the path: by their ways,
// side by side and corner by corner, along the path, then out from it, then
// by the top, as they stand seen from the end that comes first in the
// scene's own coordinates (pocketFlips).
//
// From the other end, a corner xM along the path is totalM - xM along it, and
// the corners come in the other order. place turns the frame at each bounce
// from the receiver's leg back, so the sides are the other way round where
// the path has an even number of bounces, none included, and the same where
// it has an odd one. A corner's yM counts towards its way's own side (wayOf),
// which is the same side in the scene either way, so it is the same from
// either end: a corner of a way that winds across the line keeps its sign,
// and is not taken for its mirror image.
//
// Choices that are told apart by none of this leave the same corners, with
// the same tops, on the same sides, and the ways round them shield alike,
// whichever is kept. Rounding tells corners apart from the other end only
// where they stand in the same place.
func (s *pathShielding) choiceRanksBefore(a, b *pocketChoice) bool {
	flip := pocketFlips(s.legs[0].start, s.legs[len(s.legs)-1].end)
	swap := flip && (len(s.legs)-1)%2 == 0

	at := func(corners []stringCorner, i int) stringCorner {
		if !flip {
			return corners[i]
		}

		c := corners[len(corners)-1-i]
		c.xM = s.totalM - c.xM

		return c
	}

	for k := range a.corners {
		side := k
		if swap {
			side = len(a.corners) - 1 - k
		}

		if a.open[side] != b.open[side] {
			return a.open[side]
		}

		if !a.open[side] {
			continue
		}

		ca, cb := a.corners[side], b.corners[side]
		for i := range min(len(ca), len(cb)) {
			if c, d := at(ca, i), at(cb, i); c != d {
				return c.xM < d.xM || c.xM == d.xM && (c.yM < d.yM || c.yM == d.yM && c.topM < d.topM)
			}
		}

		if len(ca) != len(cb) {
			return len(ca) < len(cb)
		}
	}

	return false
}

// pocketRanksBefore reports whether pocket k comes before pocket other, -1
// the string, in an order that does not turn round with the path: by the
// first corner of its obstacle in the scene's own coordinates, as pocketFlips
// orders the ends, then by its leg, counted from the end that comes first
// there, and then by the next corner where the two obstacles part, and the
// one with fewer corners. The string comes first.
//
// Two obstacles alike in all of that stand in the same place on the same leg:
// the ways round them are the same, their corners raised alike, and whichever
// is kept gives the same level.
func (s *pathShielding) pocketRanksBefore(k, other int) bool {
	if k < 0 || other < 0 {
		return k < 0 && other >= 0
	}

	a, b := &s.obstacles[s.pockets[k].index], &s.obstacles[s.pockets[other].index]
	if at, bt := a.vertices[0].at, b.vertices[0].at; at != bt {
		return pocketFlips(bt, at)
	}

	legA, legB := a.leg, b.leg
	if pocketFlips(s.legs[0].start, s.legs[len(s.legs)-1].end) {
		legA, legB = -legA, -legB
	}

	if legA != legB {
		return legA < legB
	}

	for i := 1; i < min(len(a.vertices), len(b.vertices)); i++ {
		if at, bt := a.vertices[i].at, b.vertices[i].at; at != bt {
			return pocketFlips(bt, at)
		}
	}

	return len(a.vertices) < len(b.vertices)
}

// pocketObstacle is a counting obstacle that closes a pocket on a path.
type pocketObstacle struct {
	index int
	// closes marks the sides it closes.
	closes [2]bool
	// ways are its ways from the winding classes, where searched: one of
	// alts, the pairs to choose from where classes are tied.
	ways     [2]pocketWay
	alts     [][2]pocketWay
	searched bool
}

// pullString pulls the string round the counting obstacles on one side: round
// all of them, or round all but those whose ways come from the winding classes
// and that close this side.
func (s *pathShielding) pullString(side pathSide, butSearched bool) {
	way := &s.sides[side]
	way.corners, way.open, way.pocket = way.corners[:0], true, false
	s.around = s.around[:0]

	for _, i := range s.counting {
		if butSearched && slices.ContainsFunc(s.pockets, func(p pocketObstacle) bool { return p.index == i && p.searched && p.closes[side] }) {
			continue
		}

		o := &s.obstacles[i]
		for _, v := range o.placed {
			if v.side == side && !v.hidden && !v.leaves {
				s.around = append(s.around, stringCorner{xM: v.xM, yM: math.Abs(v.yM), topM: o.topM})
			}
		}
	}

	s.hull = appendHull(s.hull[:0], s.around, s.totalM)
	way.corners = appendTouched(way.corners, stringCorner{}, stringCorner{xM: s.totalM}, s.hull)

	// Where two houses meet, the corner is as high as the higher one.
	for i := range way.corners {
		c := &way.corners[i]
		for _, other := range s.around {
			if geo.Distance(c.point(), other.point()) <= onLineToleranceM {
				c.topM = max(c.topM, other.topM)
			}
		}
	}
}

// appendHull appends the corners of the convex hull of the line from source to
// receiver, totalM long, and the corners around it, which all lie to one side.
// They are in order from the source.
func appendHull(dst, around []stringCorner, totalM float64) []stringCorner {
	at, receiver := stringCorner{}, stringCorner{xM: totalM}

	for i := range around {
		next := receiver

		for _, c := range around {
			// Seen from the source, the hull's corners come from left to right.
			// Rounding must not lead back along a wall with three of them.
			if i > 0 && at.xM*c.yM-at.yM*c.xM >= 0 {
				continue
			}

			dx, dy := next.xM-at.xM, next.yM-at.yM
			cx, cy := c.xM-at.xM, c.yM-at.yM

			if turn := dx*cy - dy*cx; turn > 0 || turn == 0 && cx*cx+cy*cy > dx*dx+dy*dy {
				next = c
			}
		}

		if next == receiver {
			break
		}

		dst = append(dst, next)
		at = next
	}

	return dst
}

// appendTouched appends the corners of a hull, between two points of it, that a
// string pulled between these two touches: all but those no more than
// onLineToleranceM off the string that results. It works top-down, as
// geo.UpperConvexHull does and for the same reason.
func appendTouched(dst []stringCorner, from, to stringCorner, hull []stringCorner) []stringCorner {
	farthest, farthestM := -1, onLineToleranceM

	for i, c := range hull {
		if m := geo.DistancePointToSegment(c.point(), from.point(), to.point()); m > farthestM {
			farthest, farthestM = i, m
		}
	}

	if farthest < 0 {
		return dst
	}

	dst = appendTouched(dst, from, hull[farthest], hull[:farthest])
	dst = append(dst, hull[farthest])

	return appendTouched(dst, hull[farthest], to, hull[farthest+1:])
}

// stringLength is the length in plan view of the way from source to receiver,
// totalM apart, round the corners.
func stringLength(totalM float64, corners ...stringCorner) float64 {
	lengthM, at := 0.0, geo.Point2D{}

	for _, c := range corners {
		lengthM += geo.Distance(at, c.point())
		at = c.point()
	}

	return lengthM + geo.Distance(at, geo.Point2D{X: totalM})
}

// isCut reports whether the string runs through a part of the obstacle that
// meets the line only behind the source or beyond the receiver. It does not where
// it ends at the panel the receiver stands at.
func (o *legObstacle) isCut(side pathSide, totalM float64, corners []stringCorner) bool {
	aside := func(v placedVertex) bool { return v.side == side && !v.hidden && v.leaves && !v.joins }

	for _, panel := range o.panels {
		a, b := o.placed[panel.a], o.placed[panel.b]
		if !aside(a) && !aside(b) {
			continue
		}

		if side == rightSide {
			a.yM, b.yM = -a.yM, -b.yM
		}

		from := geo.Point2D{}

		for i := range len(corners) + 1 {
			to := geo.Point2D{X: totalM}
			if i < len(corners) {
				to = corners[i].point()
			}

			at, _, cut := geo.SegmentIntersection(from, to, geo.Point2D{X: a.xM, Y: a.yM}, geo.Point2D{X: b.xM, Y: b.yM})
			if cut && !(i == len(corners) && (panel.atReceiver || geo.Distance(at, to) <= onLineToleranceM)) {
				return true
			}

			from = to
		}
	}

	return false
}

// singleCorner is the corner that stands for the way round an obstacle on a
// side where no string can be pulled, where the winding classes cannot be
// counted round it (pocketWays): of a closed obstacle the outermost, of an
// open one a free end, and of several the one with the least detour. An open
// obstacle may have no end on this side. The way past it is then round its other
// end, the one that the other side's string does not pass: it lies on that side,
// or on the line behind the source or beyond the receiver.
func (o *legObstacle) singleCorner(side pathSide, totalM float64) (stringCorner, bool) {
	open := slices.ContainsFunc(o.placed, func(v placedVertex) bool { return v.freeEnd })

	var outermostM float64

	for _, v := range o.placed {
		if v.side == side && !v.hidden {
			outermostM = max(outermostM, math.Abs(v.yM))
		}
	}

	best, bestM := stringCorner{}, math.Inf(1)

	least := func(stands func(v placedVertex) bool) bool {
		for _, v := range o.placed {
			if v.hidden || !stands(v) {
				continue
			}

			c := stringCorner{xM: v.xM, yM: math.Abs(v.yM), topM: o.topM}
			if m := stringLength(totalM, c); m < bestM {
				best, bestM = c, m
			}
		}

		return !math.IsInf(bestM, 1)
	}

	if !open {
		return best, least(func(v placedVertex) bool {
			return v.side == side && math.Abs(v.yM) >= outermostM-onLineToleranceM
		})
	}

	found := least(func(v placedVertex) bool { return v.freeEnd && v.side == side }) ||
		least(func(v placedVertex) bool { return v.freeEnd && v.side != side && v.endsOutside(totalM) })

	return best, found
}

// endsOutside reports whether a free end belongs to a part that meets the line
// behind the source or beyond the receiver, or lies there on the line itself.
func (v *placedVertex) endsOutside(totalM float64) bool {
	return v.leaves || v.side == onLine && (v.xM < 0 || v.xM > totalM)
}

// touchingDetourM stands for the detour of a string that lies on the line from
// source to receiver, where the sight line only touches the obstacle. D_z of
// Gl. 21 tends to 10·lg 3 there, and it must not matter whether rounding leaves
// a detour of next to nothing or of nothing.
const touchingDetourM = 1e-12

// geometry is the diffraction round the corners of the string. The way climbs
// evenly from source to receiver along the string, as the shortest one does, but
// passes no corner above the top of its obstacle: a Seitenkante is a vertical
// straight line (Nr. 6.5), and it ends there. The length is that of Gl. 25 for
// parallel edges, and of Gl. 26.
func (w *sideWay) geometry(sourceHeightM, receiverHeightM, totalM float64) BarrierGeometry {
	climbM := receiverHeightM - sourceHeightM
	lengthM := stringLength(totalM, w.corners...)
	g := BarrierGeometry{D: math.Sqrt(totalM*totalM + climbM*climbM), IsDouble: len(w.corners) > 1}

	at, runM, heightM := geo.Point2D{}, 0.0, sourceHeightM

	for i, c := range w.corners {
		planM := geo.Distance(at, c.point())
		runM += planM
		cornerM := min(sourceHeightM+climbM*runM/lengthM, c.topM)
		wayM := math.Sqrt(planM*planM + (cornerM-heightM)*(cornerM-heightM))

		if i == 0 {
			g.Ds = wayM
		} else {
			g.E += wayM
		}

		at, heightM = c.point(), cornerM
	}

	planM := geo.Distance(at, geo.Point2D{X: totalM})
	g.Dr = math.Sqrt(planM*planM + (receiverHeightM-heightM)*(receiverHeightM-heightM))
	g.Z = max(pathDifferenceNonParallel(g.Ds, g.Dr, g.E, g.D), touchingDetourM)

	return g
}
