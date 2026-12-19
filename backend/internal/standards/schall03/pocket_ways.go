package schall03

import (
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

// pocketWay is the shortest way of one winding class, as the corners of the
// obstacle it turns at in order, with y off the line to the left.
type pocketWay struct {
	corners []stringCorner
	// winding is how often the closed way winds round the reference.
	winding int
}

// pocketSpoke is a panel that leaves a node of the search.
type pocketSpoke struct {
	dir   geo.Point2D
	other int // the node at the panel's other end, -1 where that is none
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
}

func (n *pocketNode) gaps() int {
	return max(len(n.spokes), 1)
}

// pocketSearch is the search round one obstacle on one path.
type pocketSearch struct {
	totalM float64
	nodes  []pocketNode
	// panels are the panels in the way, and ends every corner of them.
	// facade marks the panels of the receiver's own facade, which the last
	// stretch of a way passes where toReceiver is set.
	panels     [][2]geo.Point2D
	facade     []bool
	ends       []geo.Point2D
	toReceiver bool

	// corner is the corner of the obstacle the receiver stands at, at the end
	// of its own facade, -1 where it stands at none; flanks are the panels
	// that leave it other than the facade, as their directions from it.
	// flank marks those panels among the panels in the way.
	corner   int
	cornerAt geo.Point2D
	flanks   []geo.Point2D
	flank    []bool

	// ref is the panel the winding is counted round, its middle and its
	// normal to the left; refA and refB are the nodes at its ends, if any.
	refA, refB     int
	refFrom, refTo geo.Point2D
	refMid, refN   geo.Point2D

	visible []int8 // 0 not yet known, 1 visible, 2 blocked

	// lowC is the least winding the search keeps apart, and spanC how many.
	lowC, spanC int

	// The buffers, reused from search to search. canon is the corner that
	// stands for each corner of the obstacle.
	canon    []int
	kept     [][2]int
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
	p.nodes, p.panels, p.facade, p.ends = p.nodes[:0], p.panels[:0], p.facade[:0], p.ends[:0]
	p.corner, p.flanks, p.flank = -1, p.flanks[:0], p.flank[:0]
	p.kept, p.heap, p.arrivals = p.kept[:0], p.heap[:0], p.arrivals[:0]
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
func (o *legObstacle) pocketWays(p *pocketSearch, totalM float64, toReceiver bool, alts [][2]pocketWay) ([][2]pocketWay, bool) {
	p.reset(totalM, toReceiver)

	if !p.build(o) {
		return alts, false
	}

	arrivals := p.search()
	if len(arrivals) < 2 {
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

	last := geo.Point2D{}
	if len(vertices) > 0 {
		last = at(o, vertices[len(vertices)-1])
	}

	if p.corner >= 0 && p.alongFlank(last) {
		vertices = append(vertices[:len(vertices):len(vertices)], p.corner)
	}

	for _, v := range vertices {
		c := stringCorner{xM: o.placed[v].xM, yM: o.placed[v].yM, topM: o.topM}
		if side == rightSide {
			c.yM = -c.yM
		}

		w.corners = append(w.corners, c)
	}

	return w
}

// findCorner finds the corner the receiver stands at, where it stands on its
// own facade's end: a corner of the facade and a flank, within
// onLineToleranceM of the receiver, on the stretch of the path that ends there.
func (p *pocketSearch) findCorner(o *legObstacle) {
	if !p.toReceiver {
		return
	}

	receiver := geo.Point2D{X: p.totalM}

	for i, v := range o.vertices {
		if c := p.canon[i]; p.used[c] && v.endsFacade && v.endsFlank && geo.Distance(at(o, i), receiver) <= onLineToleranceM {
			p.corner, p.cornerAt = c, at(o, c)

			break
		}
	}

	if p.corner < 0 {
		return
	}

	for k, ends := range p.kept {
		switch {
		case !p.flank[k]:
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
func (p *pocketSearch) build(o *legObstacle) bool {
	if !p.keep(o) {
		return false
	}

	p.placeNodes(o)
	p.findCorner(o)

	if !p.pickReference() {
		return false
	}

	p.countWindings()
	p.visible = resized(p.visible, len(p.nodes)*len(p.nodes))
	p.markNarrow()

	return true
}

// at is a corner of the obstacle in the frame of the search.
func at(o *legObstacle, i int) geo.Point2D {
	return geo.Point2D{X: o.placed[i].xM, Y: o.placed[i].yM}
}

// keep lists the panels in the way, each once, and every corner of them. It
// reports false where the obstacle crosses or touches itself between its
// corners, or is in several pieces.
func (p *pocketSearch) keep(o *legObstacle) bool {
	p.joinNearCorners(o)

	for _, panel := range o.panels {
		a, b := min(p.canon[panel.a], p.canon[panel.b]), max(p.canon[panel.a], p.canon[panel.b])
		if a == b || o.placed[a].hidden && o.placed[b].hidden || slices.Contains(p.kept, [2]int{a, b}) {
			continue
		}

		p.kept = append(p.kept, [2]int{a, b})
		p.facade = append(p.facade, panel.facade)
		p.flank = append(p.flank, panel.atReceiver && !panel.facade)
		p.panels = append(p.panels, [2]geo.Point2D{at(o, a), at(o, b)})
	}

	p.used = resized(p.used, len(o.placed))
	for _, k := range p.kept {
		p.used[k[0]], p.used[k[1]] = true, true
	}

	for i := range o.placed {
		if p.used[i] {
			p.ends = append(p.ends, at(o, i))
		}
	}

	return len(p.kept) > 0 && !crossesItself(p.kept, p.panels) && p.isConnected(len(o.placed))
}

// joinNearCorners makes corners nearer each other than onLineToleranceM one:
// the grid that joins the corners of panels (vertexKey) is finer, and two
// corners a hair apart either side of one of its lines would leave a gap a
// way could slip through. The first of them stands for all.
func (p *pocketSearch) joinNearCorners(o *legObstacle) {
	p.canon = resized(p.canon, len(o.placed))

	for i := range o.placed {
		p.canon[i] = i

		for j := range i {
			if p.canon[j] == j && geo.Distance(at(o, i), at(o, j)) <= onLineToleranceM {
				p.canon[i] = j

				break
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

		v := at(o, i)
		if !p.used[i] || o.placed[i].hidden ||
			geo.Distance(v, source) <= onLineToleranceM || geo.Distance(v, receiver) <= onLineToleranceM {
			continue
		}

		p.nodeOf[i] = len(p.nodes)
		p.addNode(v, i)
	}

	for k, ends := range p.kept {
		a, b := p.panels[k][0], p.panels[k][1]
		if n := p.nodeOf[ends[0]]; n >= 0 {
			p.nodes[n].spokes = append(p.nodes[n].spokes, pocketSpoke{dir: minus(b, a), other: p.nodeOf[ends[1]]})
		}

		if n := p.nodeOf[ends[1]]; n >= 0 {
			p.nodes[n].spokes = append(p.nodes[n].spokes, pocketSpoke{dir: minus(a, b), other: p.nodeOf[ends[0]]})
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
	p.refA, p.refB = p.nodeOf[p.kept[ref][0]], p.nodeOf[p.kept[ref][1]]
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

		for g := range n.gaps() {
			// The corner stands off the line between the far ends of its two
			// panels by height. Within onLineToleranceM of it, the gap is a
			// straight angle, as on a corner in the middle of a straight wall:
			// a way passes it along the wall on either side.
			lower, upper := n.spokes[(g-1+len(n.spokes))%len(n.spokes)].dir, n.spokes[g].dir
			turn, chord := crossZ(lower, upper), geo.Distance(lower, upper)
			height := turn / chord
			p.narrow[n.states+g] = height > onLineToleranceM ||
				math.Abs(height) <= onLineToleranceM && lower.X*upper.X+lower.Y*upper.Y > 0
		}
	}
}

// crossesItself reports whether two panels cross or touch other than at a
// corner they share.
func crossesItself(ends [][2]int, panels [][2]geo.Point2D) bool {
	for i := range panels {
		for j := i + 1; j < len(panels); j++ {
			shared := ends[i][0] == ends[j][0] || ends[i][0] == ends[j][1] || ends[i][1] == ends[j][0] || ends[i][1] == ends[j][1]
			if !shared && crossesProperly(panels[i][0], panels[i][1], panels[j][0], panels[j][1]) {
				return true
			}

			for _, e := range [][2]int{{i, j}, {j, i}} {
				for k, v := range panels[e[0]] {
					if ends[e[0]][k] == ends[e[1]][0] || ends[e[0]][k] == ends[e[1]][1] {
						continue
					}

					if passesThrough(v, panels[e[1]][0], panels[e[1]][1]) {
						return true
					}
				}
			}
		}
	}

	return false
}

// isConnected reports whether the panels form one piece. Where they do not,
// a way may wind round each piece on its own, and one count does not tell the
// classes apart.
func (p *pocketSearch) isConnected(vertices int) bool {
	ends := p.kept
	p.nodeOf = resized(p.nodeOf, vertices)
	part := p.nodeOf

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

// crossesProperly reports whether two segments cross at a point clear of the
// ends of both by more than onLineToleranceM.
func crossesProperly(p, q, a, b geo.Point2D) bool {
	d, e := minus(q, p), minus(b, a)
	sa, sb := crossZ(d, minus(a, p)), crossZ(d, minus(b, p))

	if sa > 0 && sb > 0 || sa < 0 && sb < 0 {
		return false // both ends of a-b on one side: the common case
	}

	pq, ab := math.Sqrt(d.X*d.X+d.Y*d.Y), math.Sqrt(e.X*e.X+e.Y*e.Y)
	if pq <= onLineToleranceM || ab <= onLineToleranceM {
		return false
	}

	apart := func(s, t, length float64) bool {
		tol := onLineToleranceM * length
		return s > tol && t < -tol || s < -tol && t > tol
	}

	return apart(sa, sb, pq) && apart(crossZ(e, minus(p, a)), crossZ(e, minus(q, a)), ab)
}

// passesThrough reports whether a segment passes a point between its ends.
func passesThrough(v, p, q geo.Point2D) bool {
	const tol2 = onLineToleranceM * onLineToleranceM

	vp, vq, d := minus(v, p), minus(v, q), minus(q, p)
	if vp.X*vp.X+vp.Y*vp.Y <= tol2 || vq.X*vq.X+vq.Y*vq.Y <= tol2 {
		return false
	}

	// Nearer the line than the tolerance, and between the ends.
	c := crossZ(d, vp)
	length2 := d.X*d.X + d.Y*d.Y
	along := d.X*vp.X + d.Y*vp.Y

	return c*c <= tol2*length2 && along >= 0 && along <= length2
}

// sees reports whether the straight way between two nodes runs through no panel
// and past no corner.
func (p *pocketSearch) sees(u, v int) bool {
	k := u*len(p.nodes) + v
	if p.visible[k] == 0 {
		a, b := p.nodes[u].at, p.nodes[v].at
		open := p.toReceiver && (u == receiverNode || v == receiverNode)
		free := !slices.ContainsFunc(p.ends, func(e geo.Point2D) bool { return passesThrough(e, a, b) })

		for i, panel := range p.panels {
			if !free {
				break
			}

			free = open && p.facade[i] || !crossesProperly(a, b, panel[0], panel[1])
		}

		p.visible[k], p.visible[v*len(p.nodes)+u] = 2, 2
		if free {
			p.visible[k], p.visible[v*len(p.nodes)+u] = 1, 1
		}
	}

	return p.visible[k] == 1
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
		return dir.X*s.dir.X+dir.Y*s.dir.Y > 0 && math.Abs(crossZ(dir, s.dir))/math.Hypot(s.dir.X, s.dir.Y) <= onLineToleranceM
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

	states := total * p.spanC
	p.dist, p.from = resized(p.dist, states), resized(p.from, states)

	for i := range p.dist {
		p.dist[i], p.from[i] = math.Inf(1), -1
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

		if it.distM > p.dist[it.state] {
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
	if !(distM < p.dist[s]) {
		return
	}

	p.dist[s], p.from[s] = distM, prev
	p.heap = pushItem(p.heap, pocketItem{distM, s})
}

// relax offers the ways from one state to every node it sees.
//
// Along a panel a way keeps to one side of it. At a corner between panels
// that is the side of the gap the way is in. At a free end it is either: the
// way may come back along the side it came by, or round the end and along the
// other.
func (p *pocketSearch) relax(u, gap, c int, it pocketItem) {
	n := &p.nodes[u]

	for v := range p.nodes {
		if v == u || v == sourceNode || !p.sees(u, v) {
			continue
		}

		dir := minus(p.nodes[v].at, n.at)
		along := n.spokeAlong(dir)

		for _, left := range n.sidesAlong(gap, dir, along) {
			next := c + p.windingAlong(u, v, left)
			if next < p.lowC || next >= p.lowC+p.spanC {
				continue
			}

			to := p.nodes[v].arrivalGap(dir, along >= 0, left)
			if p.narrow[p.nodes[v].states+to] {
				continue
			}

			p.push(p.state(v, to, next), it.distM+geo.Distance(n.at, p.nodes[v].at), it.state)
		}
	}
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

	for at := p.from[s]; at >= 0; at = p.from[at] {
		if node, _, _ := p.decode(at); node != sourceNode {
			vertices = append(vertices, p.nodes[node].vertex)
		}
	}

	slices.Reverse(vertices)

	return vertices
}

// pocketBefore orders the queue: by distance, then by state, so that equal
// distances come out in the same order on every run.
func pocketBefore(a, b pocketItem) bool {
	return a.distM < b.distM || a.distM == b.distM && a.state < b.state
}

func pushItem(h []pocketItem, it pocketItem) []pocketItem {
	h = append(h, it)

	for i := len(h) - 1; i > 0; {
		parent := (i - 1) / 2
		if !pocketBefore(h[i], h[parent]) {
			break
		}

		h[i], h[parent] = h[parent], h[i]
		i = parent
	}

	return h
}

func popItem(h []pocketItem) ([]pocketItem, pocketItem) {
	top := h[0]
	last := len(h) - 1
	h[0] = h[last]
	h = h[:last]

	for i := 0; ; {
		least, l, r := i, 2*i+1, 2*i+2
		if l < len(h) && pocketBefore(h[l], h[least]) {
			least = l
		}

		if r < len(h) && pocketBefore(h[r], h[least]) {
			least = r
		}

		if least == i {
			break
		}

		h[i], h[least] = h[least], h[i]
		i = least
	}

	return h, top
}
