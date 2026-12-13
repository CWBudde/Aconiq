package tin

// edgeRef names one directed edge of a quadEdges structure. Four consecutive
// numbers belong to one undirected edge: e and sym(e) are its two directions,
// rot(e) and invRot(e) the two directions of its dual.
type edgeRef int

func (e edgeRef) rot() edgeRef    { return e&^3 | (e+1)&3 }
func (e edgeRef) sym() edgeRef    { return e ^ 2 }
func (e edgeRef) invRot() edgeRef { return e&^3 | (e+3)&3 }

// quadEdges is the edge structure of Guibas and Stolfi, "Primitives for the
// manipulation of general subdivisions and the computation of Voronoi
// diagrams" (1985), held in slices. Their divide-and-conquer algorithm on it is
// O(n log n) for every input, unlike an incremental one, and it needs no
// bounding triangle that could leak into the hull.
type quadEdges struct {
	vertices []vertex
	next     []edgeRef // the next edge counter-clockwise around the origin
	from     []int     // origin vertex; only primal edges have one
	free     []edgeRef // deleted edges to use again
}

func (q *quadEdges) org(e edgeRef) int { return q.from[e] }
func (q *quadEdges) dst(e edgeRef) int { return q.from[e.sym()] }

func (q *quadEdges) oPrev(e edgeRef) edgeRef { return q.next[e.rot()].rot() }
func (q *quadEdges) lNext(e edgeRef) edgeRef { return q.next[e.invRot()].rot() }
func (q *quadEdges) rPrev(e edgeRef) edgeRef { return q.next[e.sym()] }

func (q *quadEdges) makeEdge(from, to int) edgeRef {
	var e edgeRef

	if last := len(q.free) - 1; last >= 0 {
		e = q.free[last]
		q.free = q.free[:last]
	} else {
		e = edgeRef(len(q.next))
		q.next = append(q.next, 0, 0, 0, 0)
		q.from = append(q.from, 0, 0, 0, 0)
	}

	q.next[e], q.next[e.sym()] = e, e.sym()
	q.next[e.rot()], q.next[e.invRot()] = e.invRot(), e.rot()
	q.from[e], q.from[e.sym()] = from, to

	return e
}

// splice joins or separates the edge rings around the origins of a and b.
func (q *quadEdges) splice(a, b edgeRef) {
	alpha, beta := q.next[a].rot(), q.next[b].rot()

	q.next[a], q.next[b] = q.next[b], q.next[a]
	q.next[alpha], q.next[beta] = q.next[beta], q.next[alpha]
}

// connect adds an edge from the destination of a to the origin of b.
func (q *quadEdges) connect(a, b edgeRef) edgeRef {
	e := q.makeEdge(q.dst(a), q.org(b))
	q.splice(e, q.lNext(a))
	q.splice(e.sym(), b)

	return e
}

func (q *quadEdges) remove(e edgeRef) {
	q.splice(e, q.oPrev(e))
	q.splice(e.sym(), q.oPrev(e.sym()))
	q.from[e], q.from[e.sym()] = -1, -1
	q.free = append(q.free, e&^3)
}

// side is positive when vertex v lies left of e, negative when right of it.
func (q *quadEdges) side(v int, e edgeRef) int64 {
	return orient(q.vertices[q.org(e)], q.vertices[q.dst(e)], q.vertices[v])
}

func (q *quadEdges) inCircle(a, b, c, d int) bool {
	return inCircle(q.vertices[a], q.vertices[b], q.vertices[c], q.vertices[d])
}

// newDelaunay triangulates vertices in strict (x, y) order.
//
// Four or more cocircular vertices have several Delaunay triangulations, and a
// regular grid is full of them. Every decision below is a function of the
// sorted vertices alone, so the same one comes out whatever the input order.
func newDelaunay(vertices []vertex) *quadEdges {
	q := &quadEdges{
		vertices: vertices,
		next:     make([]edgeRef, 0, 4*3*len(vertices)),
		from:     make([]int, 0, 4*3*len(vertices)),
	}

	if len(vertices) >= 2 {
		q.triangulate(0, len(vertices))
	}

	return q
}

// triangulate builds the Delaunay triangulation of vertices lo to hi-1. It
// returns the counter-clockwise hull edge out of the leftmost vertex and the
// clockwise one out of the rightmost. It halves the range at each call, so it
// recurses no deeper than the base-2 logarithm of the vertex count.
func (q *quadEdges) triangulate(lo, hi int) (edgeRef, edgeRef) {
	switch hi - lo {
	case 2:
		e := q.makeEdge(lo, lo+1)

		return e, e.sym()
	case 3:
		return q.triangulateThree(lo)
	}

	mid := lo + (hi-lo)/2
	leftOuter, leftInner := q.triangulate(lo, mid)
	rightInner, rightOuter := q.triangulate(mid, hi)

	// Find the lower common tangent of the two halves.
	for found := false; !found; {
		switch {
		case q.side(q.org(rightInner), leftInner) > 0:
			leftInner = q.lNext(leftInner)
		case q.side(q.org(leftInner), rightInner) < 0:
			rightInner = q.rPrev(rightInner)
		default:
			found = true
		}
	}

	base := q.connect(rightInner.sym(), leftInner)

	if q.org(leftInner) == q.org(leftOuter) {
		leftOuter = base.sym()
	}

	if q.org(rightInner) == q.org(rightOuter) {
		rightOuter = base
	}

	q.zip(base)

	return leftOuter, rightOuter
}

func (q *quadEdges) triangulateThree(lo int) (edgeRef, edgeRef) {
	a := q.makeEdge(lo, lo+1)
	b := q.makeEdge(lo+1, lo+2)
	q.splice(a.sym(), b)

	turn := q.side(lo+2, a)
	if turn == 0 {
		return a, b.sym()
	}

	c := q.connect(b, a)
	if turn > 0 {
		return a, b.sym()
	}

	return c.sym(), c
}

// zip merges two triangulated halves upwards from their lower common tangent,
// which base runs along from right to left.
func (q *quadEdges) zip(base edgeRef) {
	above := func(e edgeRef) bool { return q.side(q.dst(e), base) < 0 }

	for {
		left := q.next[base.sym()]
		if above(left) {
			for q.inCircle(q.dst(base), q.org(base), q.dst(left), q.dst(q.next[left])) {
				next := q.next[left]
				q.remove(left)
				left = next
			}
		}

		right := q.oPrev(base)
		if above(right) {
			for q.inCircle(q.dst(base), q.org(base), q.dst(right), q.dst(q.oPrev(right))) {
				next := q.oPrev(right)
				q.remove(right)
				right = next
			}
		}

		leftAbove, rightAbove := above(left), above(right)

		switch {
		case !leftAbove && !rightAbove:
			return
		case !leftAbove,
			rightAbove && q.inCircle(q.dst(left), q.org(left), q.org(right), q.dst(right)):
			base = q.connect(right, base.sym())
		default:
			base = q.connect(base.sym(), left.sym())
		}
	}
}
