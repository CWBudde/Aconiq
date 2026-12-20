package schall03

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

// budgetOr is pocketBudget where budget is not set, and budget where a test
// sets a smaller one, so that a search runs to it in milliseconds.
func budgetOr(budget int) int {
	if budget > 0 {
		return budget
	}

	return pocketBudget
}

// charge adds work to what the search has spent on this path, and marks it
// over its budget (pocketBudget) once it is past. A search that tries every way, as a
// check, has no budget.
//
// The search charges one unit at a time and stops at once when it is over,
// so it ends at the budget and one. What a shape keeps from an earlier path,
// its setup and its corners' neighbours, is charged at once; past the budget
// that too counts as the budget and one, where the search making it anew
// would have stopped. So a path ends with the same work, and the same
// fallback, on whatever paths came before.
//
// Every pocketPollEvery units it looks whether done is closed, and stops the
// search where it is. That reads nothing the search computes, so a search that
// is not stopped comes out the same.
func (p *pocketSearch) charge(work int) {
	p.work += work

	if limit := budgetOr(p.budget); !p.noPrune && p.work > limit {
		p.work, p.over = limit+1, true
	}

	if p.done == nil {
		return
	}

	if p.sincePoll += work; p.sincePoll >= pocketPollEvery {
		p.sincePoll = 0

		if isClosed(p.done) {
			p.cancelled, p.over = true, true
		}
	}
}

// pocketPollEvery is how much work a search, or the making of a shape, does
// between two looks at whether it is to stop: some 0.5 ms (pocketBudget).
const pocketPollEvery = 1 << 16

// isClosed reports whether done is closed, without waiting.
func isClosed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}
