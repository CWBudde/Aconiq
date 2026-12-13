package tin

import (
	"errors"
	"slices"
)

// errInconsistent reports a triangulation that contradicts itself. Exact
// predicates rule it out; the checks that return it stand where a mistake would
// otherwise turn into an endless walk or an index out of range.
var errInconsistent = errors.New("tin: internal error: inconsistent triangulation")

// mesh is a triangulation in half-edges. Half-edges 3t, 3t+1 and 3t+2 are the
// sides of triangle t in counter-clockwise order.
type mesh struct {
	vertices []vertex

	from  []int  // the vertex a half-edge starts at
	twin  []int  // the same side seen from the neighbour, -1 on the hull
	fixed []bool // the side lies on an enforced segment

	// out is one half-edge starting at each vertex. For a vertex on the hull it
	// is the one that runs along the hull, so turning counter-clockwise from it
	// passes every triangle of the vertex.
	out    []int
	degree []int // number of edges at each vertex

	// Scratch space of insert, kept to save allocations.
	pieces  []piece
	crossed []int
	chain   []int
	border  []borderEdge
	slots   []int
	stack   []cavity
}

func nextSide(e int) int {
	if e%3 == 2 {
		return e - 2
	}

	return e + 1
}

func prevSide(e int) int {
	if e%3 == 0 {
		return e + 2
	}

	return e - 1
}

// newMesh reads the triangles out of a finished quad-edge structure.
func newMesh(q *quadEdges) *mesh {
	m := &mesh{
		vertices: q.vertices,
		from:     make([]int, 0, 6*len(q.vertices)),
		out:      make([]int, len(q.vertices)),
		degree:   make([]int, len(q.vertices)),
	}

	// halfEdge maps a directed edge to its half-edge; 0 stands for none, so the
	// numbers are shifted by one.
	halfEdge := make([]int, len(q.next))

	for i := 0; i < len(q.next); i += 2 {
		a := edgeRef(i)
		if q.org(a) < 0 {
			continue
		}

		m.degree[q.org(a)]++

		b := q.lNext(a)
		c := q.lNext(b)

		// The face on the left is a triangle when three steps close it. The
		// outside of a triangular hull does that too, but clockwise.
		if halfEdge[a] != 0 || q.lNext(c) != a || q.side(q.org(c), a) <= 0 {
			continue
		}

		for _, e := range [...]edgeRef{a, b, c} {
			m.from = append(m.from, q.org(e))
			halfEdge[e] = len(m.from)
		}
	}

	m.twin = make([]int, len(m.from))
	m.fixed = make([]bool, len(m.from))

	for i := 0; i < len(q.next); i += 2 {
		if e := edgeRef(i); halfEdge[e] != 0 {
			m.twin[halfEdge[e]-1] = halfEdge[e.sym()] - 1
		}
	}

	for v := range m.out {
		m.out[v] = -1
	}

	for e, v := range m.from {
		if m.out[v] < 0 || m.twin[e] < 0 {
			m.out[v] = e
		}
	}

	return m
}

// piece is the part of a segment between two successive vertices on it. It is
// either an edge already, or it crosses the edges crossed[lo:hi] of the mesh.
type piece struct {
	from, to int
	edge     int // the half-edge along the piece, -1 when there is none yet
	lo, hi   int
}

// insert enforces a segment: afterwards a chain of fixed edges joins its ends,
// broken only at vertices that lie on it. It answers false, and leaves the mesh
// as it was, when the segment would have to cross a fixed edge.
func (m *mesh) insert(s segment) (bool, error) {
	// Where the edge exists already, the fan of the vertex with fewer edges
	// finds it sooner. A star of segments would otherwise cost its square.
	from, to := s.from, s.to
	if m.degree[to] < m.degree[from] {
		from, to = to, from
	}

	m.pieces, m.crossed = m.pieces[:0], m.crossed[:0]

	for at := from; at != to; {
		p, free, err := m.trace(at, to)
		if err != nil || !free {
			return false, err
		}

		m.pieces = append(m.pieces, p)
		at = p.to
	}

	// The pieces share no triangle, so enforcing one leaves the others' lists
	// of crossed edges valid.
	for _, p := range m.pieces {
		if p.edge < 0 {
			err := m.carve(p)
			if err != nil {
				return false, err
			}

			continue
		}

		m.fixed[p.edge] = true
		if twin := m.twin[p.edge]; twin >= 0 {
			m.fixed[twin] = true
		}
	}

	return true, nil
}

// trace follows the line from one vertex towards another up to the next vertex
// on it. It answers false when a fixed edge is in the way.
func (m *mesh) trace(from, target int) (piece, bool, error) {
	a, b := m.vertices[from], m.vertices[target]
	start := m.out[from]

	for e := start; ; {
		right, left := m.from[nextSide(e)], m.from[prevSide(e)]
		rightSide := orient(a, b, m.vertices[right])
		leftSide := orient(a, b, m.vertices[left])

		switch {
		case rightSide == 0 && ahead(a, b, m.vertices[right]):
			return piece{from: from, to: right, edge: e}, true, nil
		case leftSide == 0 && ahead(a, b, m.vertices[left]):
			return piece{from: from, to: left, edge: prevSide(e)}, true, nil
		case rightSide < 0 && leftSide > 0:
			return m.cross(from, target, nextSide(e))
		}

		e = m.twin[prevSide(e)]
		if e < 0 || e == start {
			return piece{}, false, errInconsistent
		}
	}
}

// ahead reports whether c, on the line through a and b, lies on b's side of a.
func ahead(a, b, c vertex) bool {
	return (b.x-a.x)*(c.x-a.x)+(b.y-a.y)*(c.y-a.y) > 0
}

// cross continues trace through the triangles, beginning with the first edge
// crossed. Each such edge runs from the right of the line to its left.
func (m *mesh) cross(from, target, e int) (piece, bool, error) {
	a, b := m.vertices[from], m.vertices[target]
	lo := len(m.crossed)

	for range len(m.from) {
		if m.fixed[e] {
			return piece{}, false, nil
		}

		twin := m.twin[e]
		if twin < 0 {
			return piece{}, false, errInconsistent
		}

		m.crossed = append(m.crossed, e)
		apex := m.from[prevSide(twin)]

		switch side := orient(a, b, m.vertices[apex]); {
		case side == 0:
			return piece{from: from, to: apex, edge: -1, lo: lo, hi: len(m.crossed)}, true, nil
		case side > 0:
			e = nextSide(twin)
		default:
			e = prevSide(twin)
		}
	}

	return piece{}, false, errInconsistent
}

// borderEdge is a side of the channel that carve empties, between two
// successive vertices of chain.
type borderEdge struct {
	inner int // the half-edge inside the channel, first the old one, then the new
	outer int // its twin outside, -1 on the hull

	// partner is the border edge that is the twin, or -1. The channel can lie on
	// both sides of an edge that reaches into it without crossing the line.
	partner int
	fixed   bool
}

// cavity is a polygon still to fill: chain[i] to chain[j], closed by an edge
// between these two. base is that edge's half-edge on the far side, -1 for the
// piece itself.
type cavity struct{ i, j, base int }

// carve removes the edges a piece crosses and triangulates the two polygons
// this leaves beside it, after Anglada, "An improved incremental algorithm for
// constructing restricted Delaunay triangulations" (1997). It touches only the
// triangles crossed. Their number does not change, so the new ones take their
// places.
func (m *mesh) carve(p piece) error {
	leftLen := m.openChannel(p)

	used := 0

	left, err := m.fill(0, leftLen-1, 0, &used)
	if err != nil {
		return err
	}

	right, err := m.fill(leftLen, len(m.chain)-1, 1, &used)
	if err != nil {
		return err
	}

	if used != len(m.slots) {
		return errInconsistent
	}

	m.twin[left], m.twin[right] = right, left
	m.fixed[left], m.fixed[right] = true, true
	m.degree[p.from]++
	m.degree[p.to]++

	m.closeChannel()

	return nil
}

// openChannel takes the triangles a piece crosses out of the mesh. It leaves
// their numbers in slots and the outline in chain and border: first the left
// side from p.from to p.to, then the right side from p.to to p.from. Either way
// the polygon to fill lies left of the edge from the first vertex to the last.
// It returns the number of vertices on the left side.
func (m *mesh) openChannel(p piece) int {
	crossed := m.crossed[p.lo:p.hi]

	m.chain, m.border = m.chain[:0], m.border[:0]
	m.slots = append(m.slots[:0], crossed[0]/3)

	m.outline(p.from, crossed, m.from[nextSide(crossed[0])], nextSide, prevSide)
	leftLen := len(m.chain)

	m.outline(p.from, crossed, m.from[crossed[0]], prevSide, nextSide)
	slices.Reverse(m.chain[leftLen:])
	slices.Reverse(m.border[leftLen-1:])

	for _, e := range crossed {
		m.slots = append(m.slots, m.twin[e]/3)
		m.degree[m.from[e]]--
		m.degree[m.from[nextSide(e)]]--
	}

	// Two border edges that are each other's twin would look up a half-edge
	// that no longer exists. Leave each one's number at its twin, and read what
	// was left at the own half-edge.
	for i, side := range m.border {
		if side.outer >= 0 {
			m.twin[side.outer] = -2 - i
		}
	}

	for i := range m.border {
		if mark := m.twin[m.border[i].inner]; mark <= -2 {
			m.border[i].partner = -2 - mark
		}
	}

	return leftLen
}

// outline appends one side of the channel to chain and border, in the direction
// of the piece. first is the crossed[0] end on that side. near and far turn
// from a crossed edge to the border of the triangle before and behind it.
func (m *mesh) outline(start int, crossed []int, first int, near, far func(int) int) {
	add := func(v, e int) {
		m.chain = append(m.chain, v)
		m.border = append(m.border, borderEdge{inner: e, outer: m.twin[e], partner: -1, fixed: m.fixed[e]})
	}

	m.chain = append(m.chain, start)

	add(first, near(crossed[0]))

	for i, e := range crossed {
		twin := m.twin[e]

		// The line leaves the triangle behind e through the near side when its
		// apex is on this side of the line, and stops there at the last one.
		if i+1 == len(crossed) || crossed[i+1] == near(twin) {
			add(m.from[prevSide(twin)], far(twin))
		}
	}
}

// fill triangulates the polygon chain[first:last+1] and returns the half-edge
// from its first vertex to its last, whose twin it leaves to the caller. offset
// is the difference between a vertex's place in chain and that of the side
// after it in border. used counts the slots taken.
func (m *mesh) fill(first, last, offset int, used *int) (int, error) {
	root := m.slots[min(*used, len(m.slots)-1)] * 3
	m.stack = append(m.stack[:0], cavity{first, last, -1})

	for len(m.stack) > 0 {
		c := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]

		apex := m.apex(c.i, c.j)
		a, b, w := m.chain[c.i], m.chain[c.j], m.chain[apex]

		if *used == len(m.slots) || orient(m.vertices[a], m.vertices[b], m.vertices[w]) <= 0 {
			return 0, errInconsistent
		}

		e := m.slots[*used] * 3
		*used++

		m.from[e], m.from[e+1], m.from[e+2] = a, b, w
		m.fixed[e], m.fixed[e+1], m.fixed[e+2] = false, false, false

		if c.base >= 0 {
			m.twin[e], m.twin[c.base] = c.base, e
			m.degree[a]++
			m.degree[b]++
		}

		for _, next := range [...]cavity{{apex, c.j, e + 1}, {c.i, apex, e + 2}} {
			if next.j-next.i == 1 {
				m.border[next.i-offset].inner = next.base
			} else {
				m.stack = append(m.stack, next)
			}
		}
	}

	return root, nil
}

// apex picks the vertex between chain[i] and chain[j] whose circle through
// these two holds no other vertex of the chain. The first one wins a tie.
func (m *mesh) apex(i, j int) int {
	a, b := m.vertices[m.chain[i]], m.vertices[m.chain[j]]
	best := i + 1

	for k := i + 2; k < j; k++ {
		if inCircle(a, b, m.vertices[m.chain[best]], m.vertices[m.chain[k]]) {
			best = k
		}
	}

	return best
}

// closeChannel joins the new triangles to what surrounds them.
func (m *mesh) closeChannel() {
	for _, side := range m.border {
		m.fixed[side.inner] = side.fixed

		if side.partner >= 0 {
			m.twin[side.inner] = m.border[side.partner].inner

			continue
		}

		m.twin[side.inner] = side.outer
		if side.outer >= 0 {
			m.twin[side.outer] = side.inner
		}
	}

	for _, t := range m.slots {
		for e := 3 * t; e < 3*t+3; e++ {
			if v := m.from[e]; m.from[m.out[v]] != v || m.twin[e] < 0 {
				m.out[v] = e
			}
		}
	}
}
