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
// them.
func (g *pocketGrid) near(a, b geo.Point2D, fn func(i int) bool) {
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
			if !g.cell(r*g.cols+c, fn) {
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
// reports false where fn does.
func (g *pocketGrid) cell(cell int, fn func(i int) bool) bool {
	for _, i := range g.panels[g.first[cell]:g.first[cell+1]] {
		if i < len(g.panelSeen) {
			if g.panelSeen[i] == g.stamp {
				continue
			}

			g.panelSeen[i] = g.stamp
		} else {
			if g.endSeen[i-len(g.panelSeen)] == g.stamp {
				continue
			}

			g.endSeen[i-len(g.panelSeen)] = g.stamp
		}

		if !fn(i) {
			return false
		}
	}

	return true
}
