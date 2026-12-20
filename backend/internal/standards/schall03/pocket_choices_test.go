package schall03

import "testing"

// Many obstacles with tied classes multiply their choices past any int: 70
// with two each is 2^70. The count stops past maxPocketChoices rather than
// wrapping round to a small or negative number, so every one of them falls
// back to the corner of singleCorner and none loses its ways.
func TestPocketChoicesSaturateBeforeTheyOverflow(t *testing.T) {
	t.Parallel()

	const n = 70

	s := &pathShielding{obstacles: make([]legObstacle, n), pockets: make([]pocketObstacle, n)}

	for i := range n {
		s.obstacles[i] = legObstacle{searched: true, pocketOK: true, pocket: make([][2]pocketWay, 2)}
		s.pockets[i] = pocketObstacle{index: i, closes: [2]bool{true, true}}
	}

	s.searchPockets()

	for i, p := range s.pockets {
		if p.searched || p.alts != nil {
			t.Fatalf("obstacle %d keeps %d choices, want the fallback past %d choices", i, len(p.alts), maxPocketChoices)
		}
	}
}
