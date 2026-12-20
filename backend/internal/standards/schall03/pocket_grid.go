package schall03

import (
	"math"

	"github.com/aconiq/backend/internal/geo"
)

// pocketGrid finds the panels and corners near a straight way quickly: they are
// listed in the cells of a grid that they come within onLineToleranceM of, and
// a way looks only into the cells it passes through. Whether a way sees from
// one node to another is the same as when every panel and corner is tried.
type pocketGrid struct {
	minX, minY, cellM float64
	cols, rows        int

	// panels and ends are the indices listed in each cell, cell by cell from
	// first[c] to first[c+1].
	first, panels, ends []int

	// seen stamps what a query has tried already.
	panelSeen, endSeen []int
	stamp              int
}

// build lists the panels and corners of a search in the cells.
func (g *pocketGrid) build(panels [][2]geo.Point2D, ends []geo.Point2D) {
	g.minX, g.minY = math.Inf(1), math.Inf(1)
	maxX, maxY, lengthM := math.Inf(-1), math.Inf(-1), 0.0

	for _, e := range ends {
		g.minX, g.minY, maxX, maxY = min(g.minX, e.X), min(g.minY, e.Y), max(maxX, e.X), max(maxY, e.Y)
	}

	for _, panel := range panels {
		lengthM += geo.Distance(panel[0], panel[1])
	}

	// Cells about twice as long as a panel on average.
	g.cellM = max(2*lengthM/float64(max(len(panels), 1)), 1e-3, (maxX-g.minX+maxY-g.minY)/256)
	g.minX, g.minY = g.minX-2*onLineToleranceM, g.minY-2*onLineToleranceM
	g.cols = int((maxX-g.minX+2*onLineToleranceM)/g.cellM) + 1
	g.rows = int((maxY-g.minY+2*onLineToleranceM)/g.cellM) + 1

	cells := g.cols * g.rows
	g.first = resized(g.first, cells+1)

	// Count, then fill: the lists come out in the order of the panels.
	g.each(panels, ends, func(c, _ int, _ bool) { g.first[c+1]++ })

	for c := range cells {
		g.first[c+1] += g.first[c]
	}

	g.panels, g.ends = g.panels[:0], g.ends[:0]
	fill := resized(g.panelSeen, cells)
	g.panels = resized(g.panels, g.first[cells])

	g.each(panels, ends, func(c, i int, _ bool) {
		g.panels[g.first[c]+fill[c]] = i
		fill[c]++
	})

	g.panelSeen, g.endSeen, g.stamp = resized(fill, len(panels)), resized(g.endSeen, len(ends)), 0
	clear(g.panelSeen)
}

// each calls fn for every cell a panel or a corner comes within
// onLineToleranceM of; isEnd tells which. Corners are listed with the panels,
// as indices from len(panels) on.
func (g *pocketGrid) each(panels [][2]geo.Point2D, ends []geo.Point2D, fn func(c, i int, isEnd bool)) {
	box := func(a, b geo.Point2D, i int, isEnd bool) {
		c0, c1 := g.col(min(a.X, b.X)-onLineToleranceM), g.col(max(a.X, b.X)+onLineToleranceM)
		r0, r1 := g.row(min(a.Y, b.Y)-onLineToleranceM), g.row(max(a.Y, b.Y)+onLineToleranceM)

		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				fn(r*g.cols+c, i, isEnd)
			}
		}
	}

	for i, panel := range panels {
		box(panel[0], panel[1], i, false)
	}

	for i, e := range ends {
		box(e, e, len(panels)+i, true)
	}
}

func (g *pocketGrid) col(x float64) int {
	return min(max(int(math.Floor((x-g.minX)/g.cellM)), 0), g.cols-1)
}

func (g *pocketGrid) row(y float64) int {
	return min(max(int(math.Floor((y-g.minY)/g.cellM)), 0), g.rows-1)
}

// near calls fn for every panel and corner listed in a cell the way from a to
// b passes through, each once, cell by cell from a, and stops where fn
// reports false. Panels have the indices of the panels; corners come after
// them. It calls look for every cell it passes through, and for every panel
// and corner listed there that it has tried in an earlier cell, and stops
// where look reports false too: a caller with a budget charges there what
// fn does not see, so that a way across many cells costs, empty or not.
func (g *pocketGrid) near(a, b geo.Point2D, look func() bool, fn func(i int) bool) {
	g.stamp++

	// Column by column from a towards b, the rows the way passes through
	// there, widened by the tolerance so that a way along the border of two
	// cells sees both. What blocks a way is mostly near where it starts, so
	// it is found first.
	left, right := min(a.X, b.X), max(a.X, b.X)
	c0, c1, dc := g.col(left-onLineToleranceM), g.col(right+onLineToleranceM), 1

	if a.X > b.X {
		c0, c1, dc = c1, c0, -1
	}

	dx := b.X - a.X

	for c := c0; ; c += dc {
		x0 := max(left, g.minX+float64(c)*g.cellM)
		x1 := min(right, g.minX+float64(c+1)*g.cellM)

		y0, y1 := a.Y, b.Y
		if dx != 0 {
			y0 = a.Y + (b.Y-a.Y)*((min(max(x0, left), right)-a.X)/dx)
			y1 = a.Y + (b.Y-a.Y)*((min(max(x1, left), right)-a.X)/dx)
		}

		r0, r1, dr := g.row(min(y0, y1)-onLineToleranceM), g.row(max(y0, y1)+onLineToleranceM), 1
		if a.Y > b.Y {
			r0, r1, dr = r1, r0, -1
		}

		for r := r0; ; r += dr {
			if !look() || !g.cell(r*g.cols+c, look, fn) {
				return
			}

			if r == r1 {
				break
			}
		}

		if c == c1 {
			break
		}
	}
}

// cell calls fn for what a cell lists that the query has not tried yet, and
// look for what it has tried in an earlier cell, and reports false where
// either does.
func (g *pocketGrid) cell(cell int, look func() bool, fn func(i int) bool) bool {
	for _, i := range g.panels[g.first[cell]:g.first[cell+1]] {
		seen, k := g.panelSeen, i
		if i >= len(g.panelSeen) {
			seen, k = g.endSeen, i-len(g.panelSeen)
		}

		if seen[k] == g.stamp {
			if !look() {
				return false
			}

			continue
		}

		seen[k] = g.stamp

		if !fn(i) {
			return false
		}
	}

	return true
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
