package schall03

import "github.com/aconiq/backend/internal/geo"

// neighbours is the corners a corner has an edge to, in the order of the
// corners. They are found once for a shape, on the first path that needs
// them, and a shape kept from path to path keeps them. That is all the search
// keeps of what the corners see: as many as there are edges.
//
// Where corners see many others, a row as long as the shape, the rows come to
// the square of its corners. A path holds pocketNeighbourLimit of them at most,
// in the rows it uses, in the order it first uses them; a row past that it
// lists again each time it uses it, and is charged each time. Which rows a
// path holds hangs on that path alone, and a row kept from an earlier path is
// charged as if it were listed anew, so what a path spends does not hang on
// what came before it.
func (sh *pocketShape) neighbours(p *pocketSearch, cu int) []int {
	switch p.rowUse[cu] {
	case rowHeld:
		return sh.nbrs[cu]
	case rowUnheld:
		if sh.listed[cu] {
			p.charge(sh.rowWork[cu])

			return sh.nbrs[cu]
		}

		if !sh.list(p, cu) {
			return nil
		}

		return p.scratch
	}

	if sh.listed[cu] {
		p.charge(sh.rowWork[cu])
		p.rowUse[cu] = rowUnheld

		if n := len(sh.nbrs[cu]); p.rowsHeld+n <= p.neighbourLimit() {
			p.rowUse[cu], p.rowsHeld = rowHeld, p.rowsHeld+n
		}

		return sh.nbrs[cu]
	}

	// A row the budget stops is left unlisted, to be listed and stopped alike
	// on the next path.
	before := p.work
	if !sh.list(p, cu) {
		return nil
	}

	if p.rowUse[cu] = rowUnheld; p.rowsHeld+len(p.scratch) > p.neighbourLimit() {
		return p.scratch
	}

	held := cap(sh.nbrs[cu])
	sh.nbrs[cu] = append(sh.nbrs[cu][:0], p.scratch...)
	sh.listed[cu], sh.rowWork[cu], sh.held = true, p.work-before, sh.held+cap(sh.nbrs[cu])-held
	p.rowUse[cu], p.rowsHeld = rowHeld, p.rowsHeld+len(p.scratch)

	return sh.nbrs[cu]
}

// How a path uses a corner's neighbours: not yet, held from its first use on,
// or listed and charged at each use (neighbours).
const (
	rowUnused int8 = iota
	rowHeld
	rowUnheld
)

// list lists the corners a corner has an edge to into p.scratch, charged as it
// lists them. It reports false where the budget stops it.
func (sh *pocketShape) list(p *pocketSearch, cu int) bool {
	p.scratch = p.scratch[:0]

	for _, cv := range sh.endVertex {
		if p.charge(1); p.over {
			return false
		}

		if cv != cu && sh.cornerEdge(p, cu, cv) {
			p.scratch = append(p.scratch, cv)
		}

		if p.over {
			return false
		}
	}

	return true
}

// letGo lets go of the neighbours a shape kept from earlier paths, where they
// are more than pocketNeighbourLimit: each path holds as many, and from path
// to path they would come to the square of the corners again. A path lists
// again those it needs, and is charged as it would be for them kept
// (neighbours).
func (sh *pocketShape) letGo(limit int) {
	if sh.held <= limit {
		return
	}

	clear(sh.listed)
	clear(sh.nbrs)
	sh.held = 0
}

// pocketNeighbourLimit is how many neighbours a path holds, in all the rows it
// uses, and a shape keeps from path to path: some 8 MB. The blocks of
// BenchmarkPocketBlock and the zigzag walls have a few at each corner, 18,342
// in all for 20,000 corners; a wall of needles whose tips all see each other
// has the square of their count.
const pocketNeighbourLimit = 1 << 20

// neighbourLimit is pocketNeighbourLimit, or the lower limit a test sets.
func (p *pocketSearch) neighbourLimit() int {
	if p.rowLimit > 0 {
		return p.rowLimit
	}

	return pocketNeighbourLimit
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
