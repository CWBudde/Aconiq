package schall03

import (
	"cmp"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// The ways round an obstacle that closes a pocket (Nr. 6.5).
//
// Where an obstacle closes a side round the source or the receiver, or where
// the string round it would run through a part of it that meets the line only
// behind the source or beyond the receiver, no string pulled over one side of
// the line is a way. The way may have to coil: round the far end of a wall
// that winds round the receiver like a spiral, say, and back in.
//
// Close a way along the line from the receiver back to the source. How often
// that loop winds round the obstacle tells the ways apart: two ways that wind
// round it equally often can be pulled into each other without passing
// through it, and the shortest of each such class is a taut string that turns
// only at corners of the obstacle. The two sides of the obstacle are the two
// shortest of these classes, and the one that winds less often
// counterclockwise is the left one: a way over the left closes clockwise.
//
// The search is Dijkstra's, over the corners of the obstacle, with the
// winding count in the state. The count is that of the loop round a point in
// the middle of one panel, the reference: how often the way crosses a ray from
// there, counterclockwise less clockwise, plus what the line back does. A way
// passes no corner through the obstacle: it stays, at each corner, in the gap
// between the panels it came in by. One that runs along a panel keeps to one
// side of it, the side of its gap, or either side at a free end, round which
// it may turn.
//
// What is in the way is the obstacle's own panels, as for the string:
//
//   - The courtyards' walls are not; a leg into one has no way round at all
//     (yard.go).
//   - A corner behind the wall a leg bounces off is no way round, and a panel
//     between two such corners is not in the way: the sound is in front of the
//     wall. A panel from there to the front still is, and no way turns at its
//     hidden end.
//   - A receiver on its facade lies on a panel or at a corner. The ways end
//     there from the front, as the string does, and the last stretch of a way
//     passes the receiver's own facade, as the line does (appendCrossings).
//   - A corner within onLineToleranceM of the source or the receiver is no
//     corner to turn at: the way ends there.
//
// Where the classes cannot be counted, the obstacle's pockets keep the one
// corner of singleCorner, against the string round everything:
//
//   - A wall that crosses itself, or touches itself between its corners, has
//     parts that this frame does not join.
//   - An obstacle in several pieces, which a building on a reflected leg may
//     be once what is behind the wall is left out, has a winding round each.
//   - Only one class reaches the receiver within the count the search keeps:
//     where the obstacle shuts it in, say.
//   - More classes are tied than maxPocketTies, or a path has more choices
//     among tied classes than maxPocketChoices.
//   - The search would spend more than pocketBudget on the path. It runs from
//     the end that comes first in the scene's own coordinates, so a path and
//     the same path the other way round spend the same, and what the shape
//     keeps from earlier paths is charged as if made anew. The run counts
//     these (schall03_pocket_budget_fallbacks).

// pocketWay is the shortest way of one winding class, as the corners of the
// obstacle it turns at in order, with y off the line to the left.
type pocketWay struct {
	corners []stringCorner
	// winding is how often the closed way winds round the reference.
	winding int
}

// pocketSpoke is a panel that leaves a node of the search.
type pocketSpoke struct {
	dir     geo.Point2D
	lengthM float64
	other   int // the node at the panel's other end, -1 where that is none
	// facade marks a panel of the receiver's own facade.
	facade bool
}

// pocketNode is a corner a way may turn at, or one of the way's ends.
type pocketNode struct {
	at     geo.Point2D
	vertex int // index in placed, -1 at the ends
	// spokes are the panels that meet here, counterclockwise.
	spokes []pocketSpoke
	// states is the first of the node's states: one for each gap between its
	// panels, and one for a free end or an end of the way.
	states int
	// shut marks a corner all of whose gaps are narrow: no shortest way
	// turns there, as at a corner that points into the obstacle.
	shut bool
}

func (n *pocketNode) gaps() int {
	return max(len(n.spokes), 1)
}

// pocketSearch is the search round one obstacle on one path.
type pocketSearch struct {
	totalM float64
	nodes  []pocketNode
	// shape is the obstacle as the search goes round it, the obstacle's own
	// or, on a leg that bounces off it, own.
	shape *pocketShape
	own   pocketShape
	// panels are the panels in the way, and ends every corner of them, in the
	// frame of the path.
	panels [][2]geo.Point2D
	ends   []geo.Point2D
	// toReceiver opens the receiver's own facade to the last stretch of a
	// way. sourceAt, receiverAt and vertices are where the ends and the
	// corners are in the scene's own coordinates.
	toReceiver           bool
	sourceAt, receiverAt geo.Point2D
	vertices             []obstacleVertex

	// flip runs the search from the receiver to the source: it always runs
	// from the end that comes first in the scene's own coordinates
	// (pocketFlips), so that a path and the same path the other way round
	// search alike, to the bit, and spend the same work. recNode is the node
	// the receiver is then, and ux, uy and turned unfold the corners from it
	// as place does from the source.
	flip           bool
	recNode        int
	ux, uy, turned float64

	// work is what the search has spent on this path, in pocketBudget's unit;
	// over reports that it passed the budget. rowCharged marks the corners
	// whose sight has been charged on this path.
	work       int
	over       bool
	rowCharged []bool

	// corner is the corner of the obstacle the receiver stands at, at the end
	// of its own facade, -1 where it stands at none; flanks are the panels
	// that leave it other than the facade, as their directions from it.
	corner   int
	cornerAt geo.Point2D
	flanks   []geo.Point2D

	// ref is the panel the winding is counted round, its middle and its
	// normal to the left; refA and refB are the nodes at its ends, if any.
	refA, refB     int
	refFrom, refTo geo.Point2D
	refMid, refN   geo.Point2D

	// fromSource and toReceiverSeen are whether a shortest way may run
	// straight from the source to each node, and from each node to the
	// receiver, as far as known: 0 not yet, 1 it may, 2 it may not.
	fromSource, toReceiverSeen []int8

	// noPrune tries every straight way and every panel on it, as a check on
	// what tangent, shut and the grid leave out. Only tests set it.
	noPrune bool

	// lowC is the least winding the search keeps apart, and spanC how many.
	lowC, spanC int

	// The buffers, reused from search to search. index is where each state
	// reached is in dist and from, unless dense.
	index    map[int]int
	dense    bool
	used     []bool
	nodeOf   []int
	narrow   []bool // a gap narrower than a straight angle, at its node's states
	nodeAt   []int
	dist     []float64
	from     []int
	heap     []pocketItem
	reached  []bool
	arrivals []pocketArrival
}

// reset empties the search for another obstacle, keeping its buffers.
func (p *pocketSearch) reset(totalM float64, toReceiver bool) {
	p.totalM, p.toReceiver = totalM, toReceiver
	p.flip, p.recNode, p.work, p.over = false, receiverNode, 0, false
	p.nodes, p.panels, p.ends = p.nodes[:0], p.panels[:0], p.ends[:0]
	p.corner, p.flanks = -1, p.flanks[:0]
	p.heap, p.arrivals = p.heap[:0], p.arrivals[:0]
}

// addNode appends a node, keeping the spokes buffer of the one it replaces.
func (p *pocketSearch) addNode(at geo.Point2D, vertex int) {
	n := len(p.nodes)
	if n < cap(p.nodes) {
		p.nodes = p.nodes[:n+1]
		p.nodes[n] = pocketNode{at: at, vertex: vertex, spokes: p.nodes[n].spokes[:0]}

		return
	}

	p.nodes = append(p.nodes, pocketNode{at: at, vertex: vertex})
}

// resized is buf with n elements, all zero.
func resized[T any](buf []T, n int) []T {
	if cap(buf) < n {
		return make([]T, n)
	}

	buf = buf[:n]
	clear(buf)

	return buf
}

const (
	sourceNode = iota
	receiverNode
)

// pocketWays is the shortest ways round the obstacle in the two winding
// classes that make the shortest ways, left and right, appended to alts. ok
// is false where the classes cannot be counted round it.
//
// Where the second shortest is tied with another class (pocketTied), there
// is a pair for each choice, the one whose class winds round the reference
// less often first, and then the one whose corners come first in the
// obstacle's order. pullStrings chooses among them by what they leave on the
// path. Two classes whose ways differ only in which way round a loop they go
// are such a tie.
//
// toReceiver opens the receiver's own facade to the last stretch of a way that
// ends at the receiver, as it is open to the line (appendCrossings).
//
// p holds the buffers of the search, from path to path.
func (o *legObstacle) pocketWays(p *pocketSearch, leg *pathLeg, turned, totalM float64, alts [][2]pocketWay) ([][2]pocketWay, bool) {
	p.reset(totalM, leg.endsPath())
	p.orient(leg, turned, o.vertices)

	if !p.build(o) {
		return alts, false
	}

	arrivals := p.search()
	if p.over || len(arrivals) < 2 {
		return alts, false
	}

	slices.SortStableFunc(arrivals, func(a, b pocketArrival) int {
		switch {
		case a.lengthM < b.lengthM:
			return -1
		case a.lengthM > b.lengthM:
			return 1
		}

		return 0
	})

	// The classes clearly shorter than the second are sides; of those tied
	// with it, any may be the other.
	secondM := arrivals[1].lengthM
	fixed := slices.IndexFunc(arrivals, func(a pocketArrival) bool { return pocketTied(a.lengthM, secondM) })
	tied := arrivals[fixed:] // the search stops past the second's length

	slices.SortStableFunc(tied, func(a, b pocketArrival) int {
		if absInt(a.winding) != absInt(b.winding) {
			return absInt(a.winding) - absInt(b.winding)
		}

		return slices.Compare(a.vertices, b.vertices)
	})

	p.turnBack(arrivals)

	pair := func(a, b pocketArrival) [2]pocketWay {
		if a.winding > b.winding {
			a, b = b, a
		}

		// The one that winds less often is the left one.
		return [2]pocketWay{p.wayOf(o, a, leftSide), p.wayOf(o, b, rightSide)}
	}

	if len(tied) > maxPocketTies {
		return alts, false
	}

	if fixed == 1 {
		for _, t := range tied {
			alts = append(alts, pair(arrivals[0], t))
		}

		return alts, true
	}

	for i := range tied {
		for j := i + 1; j < len(tied); j++ {
			alts = append(alts, pair(tied[i], tied[j]))
		}
	}

	return alts, true
}

// maxPocketTies is how many tied classes a side may be chosen from. Past it,
// the obstacle keeps the corner of singleCorner, whichever end is the source.
const maxPocketTies = 4

// pocketTied reports whether two ways are equally long. The same way summed
// from its other end differs in the last bits, some 1e-15 of its length a
// stretch; a part in 10⁹ is far above that and a micrometre on a kilometre,
// far below what tells two ways round an obstacle apart.
func pocketTied(aM, bM float64) bool {
	return math.Abs(aM-bM) <= 1e-9*max(aM, bM)
}

// wayOf is the way of an arrival as the corners of the obstacle, on a side.
//
// At a receiver on the corner at the end of its own facade, a way whose last
// stretch runs along the flank, the other wall at that corner, to the
// receiver comes round that corner: it is its last edge, with d_r = 0. A
// receiver just in front of the facade there has that corner as an edge a
// hair before it, and the corner is the limit of that. Any other way ends at
// the receiver as it reaches it.
func (p *pocketSearch) wayOf(o *legObstacle, a pocketArrival, side pathSide) pocketWay {
	w := pocketWay{winding: a.winding, corners: make([]stringCorner, 0, len(a.vertices)+1)}
	vertices := a.vertices

	// The source, in the frame of the search.
	last := geo.Point2D{}
	if p.flip {
		last.X = p.totalM
	}

	if len(vertices) > 0 {
		last = p.at(o, vertices[len(vertices)-1])
	}

	for _, v := range vertices {
		c := stringCorner{xM: o.placed[v].xM, yM: o.placed[v].yM, topM: o.topM}
		if side == rightSide {
			c.yM = -c.yM
		}

		w.corners = append(w.corners, c)
	}

	if p.corner >= 0 && p.alongFlank(last) {
		w.corners = append(w.corners, stringCorner{xM: p.totalM, topM: o.topM})
	}

	return w
}

// findCorner finds the corner the receiver stands at, where it stands on its
// own facade's end: the corner place marks, a corner of the facade and a flank
// within geo.FacadeCoplanarToleranceM of the receiver, on the stretch of the
// path that ends there. As for the strings, that corner is the receiver: no
// way turns there before it ends.
func (p *pocketSearch) findCorner(o *legObstacle) {
	for i, v := range o.placed {
		if c := p.shape.canon[i]; v.atReceiver && p.used[c] {
			p.corner, p.cornerAt = c, p.at(o, c)

			break
		}
	}

	if p.corner < 0 {
		return
	}

	for k, ends := range p.shape.kept {
		switch {
		case !p.shape.flank[k]:
		case ends[0] == p.corner:
			p.flanks = append(p.flanks, minus(p.panels[k][1], p.panels[k][0]))
		case ends[1] == p.corner:
			p.flanks = append(p.flanks, minus(p.panels[k][0], p.panels[k][1]))
		}
	}
}

// alongFlank reports whether a straight way from a point to the receiver's
// corner runs along a flank there, to within onLineToleranceM.
func (p *pocketSearch) alongFlank(from geo.Point2D) bool {
	d := minus(from, p.cornerAt)

	return slices.ContainsFunc(p.flanks, func(f geo.Point2D) bool {
		return d.X*f.X+d.Y*f.Y > 0 && math.Abs(crossZ(f, d))/math.Hypot(f.X, f.Y) <= onLineToleranceM
	})
}

func absInt(i int) int {
	if i < 0 {
		return -i
	}

	return i
}

// build lists the panels in the way and the nodes, and picks the reference.
// It reports false where the classes cannot be counted round the obstacle.
//
// What does not depend on where the path runs, the obstacle's panels and
// which corners see each other, is its shape (pocketShape), in the scene's
// own coordinates. On a leg that bounces off none of the obstacle's walls
// the shape is the same on every path, and the obstacle keeps it.
func (p *pocketSearch) build(o *legObstacle) bool {
	if slices.ContainsFunc(o.placed, func(v placedVertex) bool { return v.hidden }) {
		p.own.build(o)
		p.shape = &p.own
	} else {
		if o.pocketShape == nil {
			o.pocketShape = &pocketShape{}
			o.pocketShape.build(o)
		}

		p.shape = o.pocketShape
	}

	// The shape's setup is charged on every path, whether it was made for
	// this one or kept from an earlier: the budget must not hang on which
	// paths came first.
	p.charge(p.shape.setupWork)

	if !p.shape.ok || p.over {
		return false
	}

	p.rowCharged = resized(p.rowCharged, len(o.placed))
	p.used = resized(p.used, len(o.placed))

	for _, k := range p.shape.kept {
		p.used[k[0]], p.used[k[1]] = true, true
		p.panels = append(p.panels, [2]geo.Point2D{p.at(o, k[0]), p.at(o, k[1])})
	}

	for i := range o.placed {
		if p.used[i] {
			p.ends = append(p.ends, p.at(o, i))
		}
	}

	p.findCorner(o)
	p.placeNodes(o)

	if !p.pickReference() {
		return false
	}

	p.countWindings()
	p.fromSource, p.toReceiverSeen = resized(p.fromSource, len(p.nodes)), resized(p.toReceiverSeen, len(p.nodes))
	p.markNarrow()

	return true
}

// at is a corner of the obstacle in the frame of the search: as place puts
// it, or, where the search runs from the receiver, unfolded from there the
// same way, which turns the frame through two right angles.
func (p *pocketSearch) at(o *legObstacle, i int) geo.Point2D {
	if !p.flip {
		return geo.Point2D{X: o.placed[i].xM, Y: o.placed[i].yM}
	}

	v := o.vertices[i].at
	dx, dy := v.X-p.sourceAt.X, v.Y-p.sourceAt.Y

	return geo.Point2D{X: dx*p.ux + dy*p.uy, Y: p.turned * (dy*p.ux - dx*p.uy)}
}

// orient sets the search up to run from the end of the leg that comes first
// in the scene's own coordinates (pocketFlips).
func (p *pocketSearch) orient(leg *pathLeg, turned float64, vertices []obstacleVertex) {
	p.sourceAt, p.receiverAt, p.vertices = leg.source, leg.receiver, vertices

	if pocketFlips(leg.source, leg.receiver) {
		p.flip, p.recNode, p.turned = true, sourceNode, turned
		p.sourceAt, p.receiverAt = leg.receiver, leg.source
		p.ux, p.uy = (leg.source.X-leg.receiver.X)/p.totalM, (leg.source.Y-leg.receiver.Y)/p.totalM
	}
}

// turnBack turns the arrivals of a search run from the receiver round: a
// class's way comes out the other way round, and the loop closed along the
// line winds round the other way.
func (p *pocketSearch) turnBack(arrivals []pocketArrival) {
	if !p.flip {
		return
	}

	for i := range arrivals {
		slices.Reverse(arrivals[i].vertices)
		arrivals[i].winding = -arrivals[i].winding
	}
}

// pocketFlips reports whether the search runs from the receiver: where the
// receiver comes before the source in the scene's own coordinates, x first.
func pocketFlips(source, receiver geo.Point2D) bool {
	return receiver.X < source.X || receiver.X == source.X && receiver.Y < source.Y
}

// pocketShape is an obstacle as the search goes round it, in the scene's own
// coordinates: the panels in the way, each once, and every corner of them.
type pocketShape struct {
	// canon is the corner that stands for each corner of the obstacle.
	canon, byX []int
	// kept are the panels in the way, as their corners, facade marks those of
	// the receiver's own facade and flank those through the receiver.
	kept          [][2]int
	facade, flank []bool
	// panels and ends are where they are; endVertex is the corner of each end.
	panels    [][2]geo.Point2D
	ends      []geo.Point2D
	endVertex []int
	grid      pocketGrid
	part      []int
	// spokes are the panels that leave each corner, as directions, and shutAt
	// marks the corners all of whose gaps are narrow.
	spokes [][]pocketSpoke
	shutAt []bool
	// nbrs are the corners each corner has an edge to (cornerEdge), where
	// listed: on a shape kept from path to path, for every path.
	nbrs   [][]int
	listed []bool

	// ok reports whether the classes can be counted round it: it neither
	// crosses nor touches itself between its corners, and is in one piece.
	ok bool

	// setupWork is what making the shape took, and rowWork what listing each
	// corner's neighbours took, in pocketBudget's unit.
	setupWork int
	rowWork   []int
}

// build makes the shape of an obstacle on a leg.
func (sh *pocketShape) build(o *legObstacle) {
	if sh.ok = sh.start(o); !sh.ok {
		return
	}

	sh.kept, sh.facade, sh.flank = sh.kept[:0], sh.facade[:0], sh.flank[:0]
	sh.panels, sh.ends, sh.endVertex = sh.panels[:0], sh.ends[:0], sh.endVertex[:0]

	if sh.ok = sh.keepPanels(o); !sh.ok {
		return
	}

	used := make([]bool, len(o.vertices))
	for _, k := range sh.kept {
		used[k[0]], used[k[1]] = true, true
	}

	for i, v := range o.vertices {
		if used[i] {
			sh.ends, sh.endVertex = append(sh.ends, v.at), append(sh.endVertex, i)
		}
	}

	sh.ok = len(sh.kept) > 0
	if !sh.ok {
		return
	}

	sh.spokes = resized(sh.spokes, len(o.vertices))
	for k, ends := range sh.kept {
		a, b := sh.panels[k][0], sh.panels[k][1]
		sh.spokes[ends[0]] = append(sh.spokes[ends[0]], pocketSpoke{dir: minus(b, a), lengthM: geo.Distance(a, b)})
		sh.spokes[ends[1]] = append(sh.spokes[ends[1]], pocketSpoke{dir: minus(a, b), lengthM: geo.Distance(a, b)})
	}

	sh.grid.build(sh.panels, sh.ends)
	sh.ok = !sh.crossesItself() && sh.isConnected(len(o.vertices))
	sh.listed, sh.nbrs = resized(sh.listed, len(o.vertices)), resized(sh.nbrs, len(o.vertices))
	sh.rowWork = resized(sh.rowWork, len(o.vertices))

	sh.shutAt = resized(sh.shutAt, len(o.vertices))
	for i, spokes := range sh.spokes {
		sh.shutAt[i] = isShut(spokes)
	}
}

// keepPanels lists the panels in the way, each pair of corners once, the first
// panel between them in the obstacle's order: none of no length, none between
// corners behind the wall a leg bounces off. The set only tells whether a pair
// is kept already, never the order. Each panel is looked at once, and charged:
// it reports false past the budget.
func (sh *pocketShape) keepPanels(o *legObstacle) bool {
	once := make(map[[2]int]struct{}, len(o.panels))

	for _, panel := range o.panels {
		if !sh.chargeSetup() {
			return false
		}

		ends := [2]int{min(sh.canon[panel.a], sh.canon[panel.b]), max(sh.canon[panel.a], sh.canon[panel.b])}
		if ends[0] == ends[1] || o.placed[ends[0]].hidden && o.placed[ends[1]].hidden {
			continue
		}

		if _, kept := once[ends]; kept {
			continue
		}

		once[ends] = struct{}{}
		sh.kept, sh.facade = append(sh.kept, ends), append(sh.facade, panel.facade)
		sh.flank = append(sh.flank, panel.atReceiver && !panel.facade)
		sh.panels = append(sh.panels, [2]geo.Point2D{o.vertices[ends[0]].at, o.vertices[ends[1]].at})
	}

	return true
}

// shut reports whether all the gaps at a corner are narrow (markNarrow).
func (sh *pocketShape) shut(i int) bool {
	return sh.shutAt[i]
}

// isShut reports whether all the gaps between the panels that leave a corner
// are narrow, as markNarrow tells a gap: no shortest way turns there.
func isShut(spokes []pocketSpoke) bool {
	if len(spokes) < 2 {
		return false
	}

	sorted := slices.Clone(spokes)
	slices.SortStableFunc(sorted, func(a, b pocketSpoke) int {
		switch {
		case angleBefore(a.dir, b.dir):
			return -1
		case angleBefore(b.dir, a.dir):
			return 1
		}

		return 0
	})

	for g := range sorted {
		if !isNarrow(sorted[(g-1+len(sorted))%len(sorted)].dir, sorted[g].dir) {
			return false
		}
	}

	return true
}

// isNarrow reports whether the gap from one panel counterclockwise to the next
// is narrower than a straight angle. The corner stands off the line between
// the far ends of its two panels by height. Within onLineToleranceM of it,
// the gap is a straight angle, as on a corner in the middle of a straight
// wall: a way passes it along the wall on either side. A gap of next to
// nothing, between two panels that lie on each other, is narrow too.
func isNarrow(lower, upper geo.Point2D) bool {
	turn, chord := crossZ(lower, upper), geo.Distance(lower, upper)
	height := turn / chord

	return height > onLineToleranceM || math.Abs(height) <= onLineToleranceM && lower.X*upper.X+lower.Y*upper.Y > 0
}

// start joins the corners (joinNearCorners), and reports false where the
// setup is past the budget. It charges a unit for each corner the shape lists,
// and joining tries each corner against itself at least, so the setup costs
// this much at least: where that alone is past the budget, it does not start.
// Each panel is charged as build looks at it.
func (sh *pocketShape) start(o *legObstacle) bool {
	sh.setupWork = len(o.vertices)
	if sh.setupWork+len(o.vertices) > pocketBudget {
		sh.setupWork += len(o.vertices)

		return false
	}

	sh.joinNearCorners(o)

	return sh.setupWork <= pocketBudget
}

// joinNearCorners makes corners nearer each other than onLineToleranceM one:
// the grid that joins the corners of panels (vertexKey) is finer, and two
// corners a hair apart either side of one of its lines would leave a gap a
// way could slip through. The first of them stands for all.
func (sh *pocketShape) joinNearCorners(o *legObstacle) {
	n := len(o.vertices)
	sh.canon = resized(sh.canon, n)
	sh.byX = resized(sh.byX, n)

	for i := range n {
		sh.canon[i], sh.byX[i] = i, i
	}

	x := func(i int) float64 { return o.vertices[i].at.X }

	slices.SortStableFunc(sh.byX, func(a, b int) int { return cmp.Compare(x(a), x(b)) })

	// In the order of the corners, each joins the first earlier corner near it
	// that stands for itself; only corners near in x can be.
	for i := range n {
		k, _ := slices.BinarySearchFunc(sh.byX, x(i)-onLineToleranceM, func(j int, at float64) int { return cmp.Compare(x(j), at) })

		for _, j := range sh.byX[k:] {
			if x(j) > x(i)+onLineToleranceM {
				break
			}

			if sh.setupWork++; sh.setupWork > pocketBudget {
				return // past the budget: the shape is not made
			}

			if j < sh.canon[i] && sh.canon[j] == j && geo.Distance(o.vertices[i].at, o.vertices[j].at) <= onLineToleranceM {
				sh.canon[i] = j
			}
		}
	}
}

// placeNodes lists the ends of the way and the corners it may turn at, with
// the panels that leave each, counterclockwise, and numbers their states.
func (p *pocketSearch) placeNodes(o *legObstacle) {
	source, receiver := geo.Point2D{}, geo.Point2D{X: p.totalM}
	p.addNode(source, -1)
	p.addNode(receiver, -1)

	p.nodeOf = resized(p.nodeOf, len(o.placed))

	for i := range o.placed {
		p.nodeOf[i] = -1

		v := p.at(o, i)
		if !p.used[i] || o.placed[i].hidden || i == p.corner ||
			geo.Distance(v, source) <= onLineToleranceM || geo.Distance(v, receiver) <= onLineToleranceM {
			continue
		}

		p.nodeOf[i] = len(p.nodes)
		p.addNode(v, i)
	}

	for k, ends := range p.shape.kept {
		a, b := p.panels[k][0], p.panels[k][1]
		if n := p.nodeOf[ends[0]]; n >= 0 {
			p.nodes[n].spokes = append(p.nodes[n].spokes, pocketSpoke{dir: minus(b, a), lengthM: geo.Distance(a, b), other: p.nodeOf[ends[1]], facade: p.shape.facade[k]})
		}

		if n := p.nodeOf[ends[1]]; n >= 0 {
			p.nodes[n].spokes = append(p.nodes[n].spokes, pocketSpoke{dir: minus(a, b), lengthM: geo.Distance(a, b), other: p.nodeOf[ends[0]], facade: p.shape.facade[k]})
		}
	}

	states := 0

	for i := range p.nodes {
		n := &p.nodes[i]
		slices.SortStableFunc(n.spokes, func(a, b pocketSpoke) int {
			switch {
			case angleBefore(a.dir, b.dir):
				return -1
			case angleBefore(b.dir, a.dir):
				return 1
			}

			return 0
		})

		n.states = states
		states += n.gaps()
	}
}

// pickReference picks the panel to count the winding round: the first clear
// of both ends, with its middle off the line back from the receiver to the
// source. It reports false where there is none.
func (p *pocketSearch) pickReference() bool {
	source, receiver := geo.Point2D{}, geo.Point2D{X: p.totalM}

	ref := slices.IndexFunc(p.panels, func(panel [2]geo.Point2D) bool {
		mid := geo.Point2D{X: (panel[0].X + panel[1].X) / 2, Y: (panel[0].Y + panel[1].Y) / 2}

		return geo.DistancePointToSegment(source, panel[0], panel[1]) > onLineToleranceM &&
			geo.DistancePointToSegment(receiver, panel[0], panel[1]) > onLineToleranceM &&
			geo.DistancePointToSegment(mid, source, receiver) > onLineToleranceM
	})
	if ref < 0 {
		return false
	}

	p.refFrom, p.refTo = p.panels[ref][0], p.panels[ref][1]
	p.refA, p.refB = p.nodeOf[p.shape.kept[ref][0]], p.nodeOf[p.shape.kept[ref][1]]
	p.refMid = geo.Point2D{X: (p.refFrom.X + p.refTo.X) / 2, Y: (p.refFrom.Y + p.refTo.Y) / 2}
	d := minus(p.refTo, p.refFrom)
	p.refN = geo.Point2D{X: -d.Y, Y: d.X}

	return true
}

// countWindings bounds the windings the search keeps apart.
//
// Across the line between source and receiver, the winding round the
// obstacle changes by one from one part of it to the next. A way of the two
// shortest classes winds round some part of it no more than once either way,
// so round the reference no more than once more than the obstacle crosses that
// line; the search counts one more.
func (p *pocketSearch) countWindings() {
	crossings := 0
	within := func(x float64) bool { return x >= -onLineToleranceM && x <= p.totalM+onLineToleranceM }

	for _, panel := range p.panels {
		a, b := panel[0], panel[1]
		if a.Y > onLineToleranceM && b.Y < -onLineToleranceM || a.Y < -onLineToleranceM && b.Y > onLineToleranceM {
			if within(a.X + (b.X-a.X)*(a.Y/(a.Y-b.Y))) {
				crossings++
			}
		}
	}

	for _, e := range p.ends {
		if math.Abs(e.Y) <= onLineToleranceM && within(e.X) {
			crossings++
		}
	}

	p.lowC, p.spanC = -crossings-2, 2*(crossings+2)+1
}

// markNarrow marks the gaps narrower than a straight angle. A shortest way
// turns round a corner only where the gap it is in is wider: in a narrower one,
// cutting the corner is shorter. A gap of next to nothing, between two panels
// that lie on each other, is narrow too.
func (p *pocketSearch) markNarrow() {
	states := 0
	for i := range p.nodes {
		states += p.nodes[i].gaps()
	}

	p.narrow = resized(p.narrow, states)

	for i := range p.nodes {
		n := &p.nodes[i]
		if len(n.spokes) < 2 {
			continue
		}

		n.shut = true

		for g := range n.gaps() {
			p.narrow[n.states+g] = isNarrow(n.spokes[(g-1+len(n.spokes))%len(n.spokes)].dir, n.spokes[g].dir)
			n.shut = n.shut && p.narrow[n.states+g]
		}
	}
}

// crossesItself reports whether two panels cross, or a corner touches a
// panel, other than at a corner they share.
func (sh *pocketShape) crossesItself() bool {
	crosses := false

	for i, panel := range sh.panels {
		ends := sh.kept[i]

		sh.grid.near(panel[0], panel[1], sh.chargeSetup, func(k int) bool {
			if !sh.chargeSetup() {
				crosses = true // past the budget: the shape is not made

				return false
			}

			if k < len(sh.panels) {
				other := sh.kept[k]
				shared := ends[0] == other[0] || ends[0] == other[1] || ends[1] == other[0] || ends[1] == other[1]
				crosses = k != i && !shared && crossesProperly(panel[0], panel[1], sh.panels[k][0], sh.panels[k][1])
			} else if v := sh.endVertex[k-len(sh.panels)]; v != ends[0] && v != ends[1] {
				crosses = passesThrough(sh.ends[k-len(sh.panels)], panel[0], panel[1])
			}

			return !crosses
		})

		if crosses || sh.setupWork > pocketBudget {
			return true // past the budget, it is not made either
		}
	}

	return false
}

// chargeSetup charges a unit of the shape's setup, and reports false once the
// setup is past the budget.
func (sh *pocketShape) chargeSetup() bool {
	sh.setupWork++

	return sh.setupWork <= pocketBudget
}

// isConnected reports whether the panels form one piece. Where they do not,
// a way may wind round each piece on its own, and one count does not tell the
// classes apart.
func (sh *pocketShape) isConnected(vertices int) bool {
	ends := sh.kept
	sh.part = resized(sh.part, vertices)
	part := sh.part

	for i := range part {
		part[i] = i
	}

	head := func(i int) int {
		for part[i] != i {
			part[i] = part[part[i]]
			i = part[i]
		}

		return i
	}

	for _, e := range ends {
		part[head(e[0])] = head(e[1])
	}

	return !slices.ContainsFunc(ends, func(e [2]int) bool { return head(e[0]) != head(ends[0][0]) })
}

func minus(a, b geo.Point2D) geo.Point2D {
	return geo.Point2D{X: a.X - b.X, Y: a.Y - b.Y}
}

func crossZ(a, b geo.Point2D) float64 {
	return a.X*b.Y - a.Y*b.X
}

// angleBefore reports whether direction a comes before b counterclockwise,
// counting from the positive x axis.
func angleBefore(a, b geo.Point2D) bool {
	half := func(v geo.Point2D) int {
		if v.Y > 0 || v.Y == 0 && v.X > 0 {
			return 0
		}

		return 1
	}

	if ha, hb := half(a), half(b); ha != hb {
		return ha < hb
	}

	return crossZ(a, b) > 0
}

// sees reports whether the straight way between two nodes runs through no panel
// and past no corner. It looks in the scene's own coordinates, where the
// shape is, and what two corners see is kept with the shape.
func (p *pocketSearch) sees(u, v int) bool {
	return p.seesBetween(p.world(u), p.world(v), u == p.recNode || v == p.recNode)
}

// seesBetween reports whether the straight way between two points runs through
// no panel and past no corner; toReceiver where it ends at the receiver.
func (p *pocketSearch) seesBetween(a, b geo.Point2D, toReceiver bool) bool {
	open := p.toReceiver && toReceiver
	free := true
	sh := p.shape

	try := func(i int) bool {
		if p.charge(1); p.over {
			return false
		}

		if i < len(sh.panels) {
			free = open && sh.facade[i] || !crossesProperly(a, b, sh.panels[i][0], sh.panels[i][1])
		} else {
			// The corner the receiver stands at is the receiver: a way to it
			// passes that corner as it ends.
			e := i - len(sh.panels)
			free = !passesThrough(sh.ends[e], a, b) || sh.endVertex[e] == p.corner && toReceiver
		}

		return free
	}

	if p.noPrune {
		for i := range len(sh.panels) + len(sh.ends) {
			if !try(i) {
				break
			}
		}

		return free
	}

	// Every cell the way passes through is charged, empty or not, and every
	// panel or corner it looks at again there.
	sh.grid.near(a, b, func() bool {
		p.charge(1)

		return !p.over
	}, try)

	return free
}

// edge reports whether a shortest way may run straight from the source to
// node v, or from node u to the receiver, in direction dir: the way touches
// the corner (tangent) and they see each other. On its last stretch a way
// passes the receiver's own facade, so it need not touch that.
func (p *pocketSearch) edge(u, v int, dir geo.Point2D) bool {
	seen := &p.fromSource[v]
	if u != sourceNode {
		seen = &p.toReceiverSeen[u]
	}

	if *seen == 0 {
		*seen = 2

		if p.noPrune || tangent(p.nodes[u].spokes, dir, p.toReceiver && v == p.recNode) &&
			tangent(p.nodes[v].spokes, geo.Point2D{X: -dir.X, Y: -dir.Y}, p.toReceiver && u == p.recNode) {
			if p.sees(u, v) && !p.over {
				*seen = 1
			}
		}
	}

	return *seen == 1
}

// world is where a node is in the scene's own coordinates.
func (p *pocketSearch) world(u int) geo.Point2D {
	switch u {
	case sourceNode:
		return p.sourceAt
	case receiverNode:
		return p.receiverAt
	}

	return p.vertices[p.nodes[u].vertex].at
}

// windingAcross is what a straight way from a to b adds to the winding round
// the reference: +1 where it crosses the ray from there counterclockwise, -1
// clockwise. A point on the ray's line counts as right of it.
func (p *pocketSearch) windingAcross(a, b geo.Point2D) int {
	sa, sb := crossZ(p.refN, minus(a, p.refMid)), crossZ(p.refN, minus(b, p.refMid))
	if sa > 0 == (sb > 0) {
		return 0
	}

	d := minus(b, a)
	if crossZ(minus(a, p.refMid), d)/crossZ(p.refN, d) <= 0 {
		return 0
	}

	if sb > 0 {
		return 1
	}

	return -1
}

// windingAlong is what a way from node u to node v adds. Along the reference
// panel, it crosses the ray where it keeps to the ray's side of the panel.
func (p *pocketSearch) windingAlong(u, v int, left bool) int {
	switch {
	case u == p.refA && v == p.refB:
		// Forward along the panel, the ray's side is the left one.
		if left {
			return -1
		}

		return 0
	case u == p.refB && v == p.refA:
		if !left {
			return 1
		}

		return 0
	}

	return p.windingAcross(p.nodes[u].at, p.nodes[v].at)
}

// gapOf is the gap between the panels at a node that a direction leaves by.
// Gap k lies between spoke k-1 and spoke k, gap 0 wrapping round.
func (n *pocketNode) gapOf(dir geo.Point2D) int {
	for k, s := range n.spokes {
		if angleBefore(dir, s.dir) {
			return k
		}
	}

	return 0
}

// spokeAlong is the panel that leaves a node in a direction, to within
// onLineToleranceM off its line at the far end, and -1 where there is none.
// A way along a panel keeps to one side of it, and rounding must not choose.
func (n *pocketNode) spokeAlong(dir geo.Point2D) int {
	return slices.IndexFunc(n.spokes, func(s pocketSpoke) bool {
		return dir.X*s.dir.X+dir.Y*s.dir.Y > 0 && math.Abs(crossZ(dir, s.dir)) <= onLineToleranceM*s.lengthM
	})
}

// pocketArrival is the shortest way of one class that reaches the receiver.
type pocketArrival struct {
	lengthM  float64
	winding  int
	vertices []int
}

type pocketItem struct {
	distM float64
	state int
}

// search finds the shortest way of each class until it has the two shortest,
// and every class as short as the second.
func (p *pocketSearch) search() []pocketArrival {
	total := 0
	for i := range p.nodes {
		total += p.nodes[i].gaps()
	}

	// A wall that crosses the line many times has as many windings, and most
	// are never reached: past denseStates, the states are listed as the
	// search reaches them.
	p.dense = total*p.spanC <= denseStates
	if p.dense {
		p.dist, p.from = resized(p.dist, total*p.spanC), resized(p.from, total*p.spanC)
		for i := range p.dist {
			p.dist[i], p.from[i] = math.Inf(1), -1
		}
	} else {
		if p.index == nil {
			p.index = map[int]int{}
		}

		clear(p.index)
		p.dist, p.from = p.dist[:0], p.from[:0]
	}

	p.nodeAt = resized(p.nodeAt, total)
	for i := range p.nodes {
		for g := range p.nodes[i].gaps() {
			p.nodeAt[p.nodes[i].states+g] = i
		}
	}

	p.reached = resized(p.reached, p.spanC)
	p.push(p.state(sourceNode, 0, p.windingAcross(p.nodes[receiverNode].at, p.nodes[sourceNode].at)), 0, -1)

	secondM := math.Inf(1)

	for len(p.heap) > 0 {
		var it pocketItem

		p.heap, it = popItem(p.heap)
		if it.distM > secondM && !pocketTied(it.distM, secondM) {
			break
		}

		if p.charge(1); p.over {
			break
		}

		if it.distM > p.dist[p.slot(it.state)] {
			continue // a shorter way to this state came out before
		}

		u, gap, c := p.decode(it.state)

		if u == receiverNode {
			if !p.reached[c-p.lowC] {
				p.reached[c-p.lowC] = true
				p.arrivals = append(p.arrivals, pocketArrival{lengthM: it.distM, winding: c, vertices: p.trace(it.state)})

				if len(p.arrivals) == 2 {
					secondM = it.distM
				}
			}

			continue
		}

		p.relax(u, gap, c, it)
	}

	return p.arrivals
}

// state is the index of a node, a gap at it and a winding among the states.
func (p *pocketSearch) state(node, gap, c int) int {
	return (p.nodes[node].states+gap)*p.spanC + c - p.lowC
}

func (p *pocketSearch) decode(s int) (node, gap, c int) {
	g := s / p.spanC
	node = p.nodeAt[g]

	return node, g - p.nodes[node].states, s%p.spanC + p.lowC
}

func (p *pocketSearch) push(s int, distM float64, prev int) {
	k := p.slot(s)
	if !(distM < p.dist[k]) {
		return
	}

	p.dist[k], p.from[k] = distM, prev
	p.heap = pushItem(p.heap, pocketItem{distM, s})
}

// pocketBudget is the most work one search round one obstacle may spend on
// one path, in tests of a panel or a corner against a straight way, cells of
// the grid a way passes through and what it looks at there again, panels and
// corners looked at in making the shape, corners tried as neighbours, states
// expanded and ways relaxed. Past it the obstacle keeps one corner
// (singleCorner), as one the classes cannot be counted round.
//
// Measured on an Apple M5 Pro (2026-12-20), the search spends about 1.35e8 to
// 1.8e8 of these a second. The 5,000 random pockets of
// TestPocketWaysAreTheShortestOfTheirClass need at most 1,743; the court and
// the coil of BenchmarkPocketPath 647 and 815; the sawtooth blocks of
// BenchmarkPocketBlock 110,720 at 300 corners, 1.27e6 at 1,000 and 1.29e7 at
// 3,000 (96 ms), and the same with a court of a square kilometre, whose ways
// cross many empty cells, 1.55e6 at 1,000 and 1.35e7 at 3,000 (99 ms); the
// wall zigzagging along the line of BenchmarkPocketZigzag 5.0e5 at 200
// corners, 3.2e7 at 1,000 and 2.28e8 at 2,000 (1.4 s). 2^29, 5.4e8, leaves
// every one of these inside by more than twice, and holds a search to about
// 3.5 s; the same wall with 20,000 corners passes it in 3.0 s, the block with
// 20,000 in 3.4 s.
const pocketBudget = 1 << 29

// charge adds work to what the search has spent on this path, and marks it
// over pocketBudget once it is past. A search that tries every way, as a
// check, has no budget.
//
// The search charges one unit at a time and stops at once when it is over,
// so it ends at the budget and one. What a shape keeps from an earlier path,
// its setup and its corners' neighbours, is charged at once; past the budget
// that too counts as the budget and one, where the search making it anew
// would have stopped. So a path ends with the same work, and the same
// fallback, on whatever paths came before.
func (p *pocketSearch) charge(work int) {
	p.work += work

	if !p.noPrune && p.work > pocketBudget {
		p.work, p.over = pocketBudget+1, true
	}
}

// denseStates is how many states the search keeps in plain arrays; past it,
// it keeps only the states it reaches.
const denseStates = 1 << 16

// slot is where a state is in dist and from, which it is added to the first
// time it is reached.
func (p *pocketSearch) slot(s int) int {
	if p.dense {
		return s
	}

	k, known := p.index[s]
	if !known {
		k = len(p.dist)
		p.index[s] = k
		p.dist, p.from = append(p.dist, math.Inf(1)), append(p.from, -1)
	}

	return k
}

// relax offers the ways from one state to every node it sees.
//
// Along a panel a way keeps to one side of it. At a corner between panels
// that is the side of the gap the way is in. At a free end it is either: the
// way may come back along the side it came by, or round the end and along the
// other.
func (p *pocketSearch) relax(u, gap, c int, it pocketItem) {
	if cu := p.nodes[u].vertex; cu >= 0 {
		// From a corner, to the corners it has an edge to, and to the
		// receiver.
		nbrs := p.shape.neighbours(p, cu)
		if p.over {
			return
		}

		for _, cv := range nbrs {
			if v := p.nodeOf[cv]; v >= 0 {
				p.relaxTo(u, v, gap, c, it)
			}
		}

		if dir := minus(p.nodes[receiverNode].at, p.nodes[u].at); p.edge(u, receiverNode, dir) {
			p.relaxTo(u, receiverNode, gap, c, it)
		}

		return
	}

	for v := range p.nodes {
		if p.over {
			return
		}

		if v != u && v != sourceNode && (p.noPrune || !p.nodes[v].shut) && p.edge(u, v, minus(p.nodes[v].at, p.nodes[u].at)) {
			p.relaxTo(u, v, gap, c, it)
		}
	}
}

// relaxTo offers the way from one state at node u to node v, which it has an
// edge to.
func (p *pocketSearch) relaxTo(u, v, gap, c int, it pocketItem) {
	p.charge(1)

	n := &p.nodes[u]
	dir := minus(p.nodes[v].at, n.at)
	along := n.spokeAlong(dir)

	for _, left := range n.sidesAlong(gap, dir, along) {
		next := c + p.windingAlong(u, v, left)
		if next < p.lowC || next >= p.lowC+p.spanC {
			continue
		}

		to := p.nodes[v].arrivalGap(dir, along >= 0, left)
		p.arrive(v, to, next, it.distM+geo.Distance(n.at, p.nodes[v].at), it.state)

		// From an end of the way that stands on a panel, the receiver on its
		// facade, say, a way along that panel may come in on either side of
		// it, as one that leaves along it to that end may leave from either.
		if k := p.nodes[v].spokeAlong(geo.Point2D{X: -dir.X, Y: -dir.Y}); len(n.spokes) == 0 && k >= 0 && len(p.nodes[v].spokes) >= 2 {
			for _, gap := range [2]int{k, (k + 1) % len(p.nodes[v].spokes)} {
				if gap != to {
					p.arrive(v, gap, next, it.distM+geo.Distance(n.at, p.nodes[v].at), it.state)
				}
			}
		}
	}
}

// arrive offers a state of node v, unless its gap is narrow.
func (p *pocketSearch) arrive(v, gap, c int, distM float64, prev int) {
	if !p.noPrune && p.narrow[p.nodes[v].states+gap] {
		return
	}

	p.push(p.state(v, gap, c), distM, prev)
}

// neighbours is the corners a corner has an edge to, in the order of the
// corners. They are found once for a shape, on the first path that needs
// them; a shape kept from path to path keeps them. That is all the search
// keeps of what the corners see: as many as there are edges.
func (sh *pocketShape) neighbours(p *pocketSearch, cu int) []int {
	if !sh.listed[cu] {
		// Charged as it is listed; a row the budget stops is left unlisted,
		// to be listed and stopped alike on the next path.
		before, row := p.work, sh.nbrs[cu][:0]

		for _, cv := range sh.endVertex {
			if p.charge(1); p.over {
				sh.nbrs[cu] = row[:0]

				return nil
			}

			if cv != cu && sh.cornerEdge(p, cu, cv) {
				row = append(row, cv)
			}

			if p.over {
				sh.nbrs[cu] = row[:0]

				return nil
			}
		}

		sh.nbrs[cu], sh.listed[cu], sh.rowWork[cu] = row, true, p.work-before
		p.rowCharged[cu] = true
	}

	if !p.rowCharged[cu] {
		p.rowCharged[cu] = true
		p.charge(sh.rowWork[cu])
	}

	return sh.nbrs[cu]
}

// cornerEdge reports whether a shortest way may run straight from one corner
// to another: it touches both (tangent), neither is shut, and they see each
// other. It is found in the scene's own coordinates, the same on every path.
func (sh *pocketShape) cornerEdge(p *pocketSearch, cu, cv int) bool {
	a, b := p.vertices[cu].at, p.vertices[cv].at
	if p.noPrune {
		return p.seesBetween(a, b, false)
	}

	d := minus(b, a)

	return !sh.shut(cv) && tangent(sh.spokes[cu], d, false) && tangent(sh.spokes[cv], geo.Point2D{X: -d.X, Y: -d.Y}, false) &&
		p.seesBetween(a, b, false)
}

var (
	rightOnly = []bool{false}
	leftOnly  = []bool{true}
	bothSides = []bool{false, true}
)

// sidesAlong is the sides, left or not, that a way in a gap of this node
// keeps to when it leaves in a direction: none where it may not leave that
// way, and one but along a panel from a free end. along is the panel it runs
// along, -1 where none.
func (n *pocketNode) sidesAlong(gap int, dir geo.Point2D, along int) []bool {
	switch {
	case len(n.spokes) >= 2 && along == gap:
		return rightOnly // the gap's clockwise edge: the way is right of it
	case len(n.spokes) >= 2 && along == (gap-1+len(n.spokes))%len(n.spokes):
		return leftOnly
	case len(n.spokes) >= 2 && along >= 0:
		return nil
	case len(n.spokes) >= 2 && n.gapOf(dir) != gap:
		return nil
	case len(n.spokes) == 1 && along >= 0:
		return bothSides
	}

	return rightOnly
}

// tangent reports whether a straight way through a corner in a direction
// leaves all the panels that leave it on one side, or runs along one. A
// shortest way only turns at a corner it touches so: one that cuts in between
// the panels can be pulled tighter. butFacade leaves out the receiver's own
// facade, which the last stretch of a way passes.
func tangent(spokes []pocketSpoke, dir geo.Point2D, butFacade bool) bool {
	left, right := false, false

	for _, s := range spokes {
		if butFacade && s.facade {
			continue
		}

		switch c := crossZ(dir, s.dir); {
		case c > onLineToleranceM*s.lengthM:
			left = true
		case c < -onLineToleranceM*s.lengthM:
			right = true
		}
	}

	return !left || !right
}

// arrivalGap is the gap a way ends in at this node: dir is its direction, and
// along and left whether it runs along a panel, on its left. A free end and
// the ends of the way have one gap, all round them.
func (n *pocketNode) arrivalGap(dir geo.Point2D, along, left bool) int {
	if len(n.spokes) < 2 {
		return 0
	}

	back := geo.Point2D{X: -dir.X, Y: -dir.Y}

	if k := n.spokeAlong(back); along && k >= 0 {
		// Looking back along the panel, the way's left is to the right.
		if left {
			return k
		}

		return (k + 1) % len(n.spokes)
	}

	return n.gapOf(back)
}

// trace is the obstacle's corners on the way that ends in state s.
func (p *pocketSearch) trace(s int) []int {
	var vertices []int

	for at := p.from[p.slot(s)]; at >= 0; at = p.from[p.slot(at)] {
		if node, _, _ := p.decode(at); node != sourceNode {
			vertices = append(vertices, p.nodes[node].vertex)
		}
	}

	slices.Reverse(vertices)

	return vertices
}
