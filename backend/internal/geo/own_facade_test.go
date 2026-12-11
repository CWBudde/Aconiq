package geo

import (
	"slices"
	"testing"
)

func TestFacadeKeyCoplanar(t *testing.T) {
	t.Parallel()

	// UTM-sized coordinates, the facade running 3-4-5 so it is axis-parallel
	// to nothing.
	at := func(along, off float64) Point2D {
		return Point2D{X: 550000 + 0.8*along - 0.6*off, Y: 5800000 + 0.6*along + 0.8*off}
	}

	key := FacadeKey{BuildingRef: "house", From: at(0, 0), To: at(10, 0)}

	for name, tc := range map[string]struct {
		a, b Point2D
		want bool
	}{
		"the edge itself":            {at(0, 0), at(10, 0), true},
		"reversed":                   {at(10, 0), at(0, 0), true},
		"split off, further along":   {at(10, 0), at(25, 0), true},
		"split off, 3 cm out":        {at(10, 0), at(25, 0.03), true},
		"8 cm projection":            {at(10, 0.08), at(25, 0.08), false},
		"one end coplanar, a return": {at(10, 0), at(10, 8), false},
		"parallel back wall":         {at(0, 10), at(10, 10), false},
	} {
		if got := key.Coplanar(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: Coplanar = %v, want %v", name, got, tc.want)
		}
	}

	var degenerate FacadeKey
	if degenerate.Coplanar(at(0, 0), at(0, 0)) {
		t.Error("a key with no extent has no plane")
	}
}

func TestRingInteriorSide(t *testing.T) {
	t.Parallel()

	ring := []Point2D{
		{X: 550000, Y: 5800000},
		{X: 550010, Y: 5800000},
		{X: 550010, Y: 5800010},
		{X: 550000, Y: 5800010},
		{X: 550000, Y: 5800000},
	}

	if got := RingInteriorSide(ring); got != LineSideLeft {
		t.Errorf("counter-clockwise ring: %v, want left", got)
	}

	if got := RingInteriorSide(ring[:4]); got != LineSideLeft {
		t.Errorf("open counter-clockwise ring: %v, want left", got)
	}

	inside := Point2D{X: 550005, Y: 5800005}
	if got := SideOfLine(ring[0], ring[1], inside); got != LineSideLeft {
		t.Errorf("inside point: %v, want left of the first edge", got)
	}

	slices.Reverse(ring)

	if got := RingInteriorSide(ring); got != LineSideRight {
		t.Errorf("clockwise ring: %v, want right", got)
	}

	if got := RingInteriorSide(ring[:2]); got != LineSideNone {
		t.Errorf("two points: %v, want none", got)
	}
}
