package schall03

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

const (
	legSourceH   = 0.5
	legReceiverH = 4.0
)

// shieldingAlong is A_bar of one reflection path, without ground attenuation.
func shieldingAlong(source, receiver geo.Point2D, p *ReflectionPath, walls []ReflectingWall, barriers []BarrierSegment) BeiblattSpectrum {
	s := newPathShielding(barriers)
	s.along(source, receiver, p, walls)

	return s.attenuation(legSourceH, legReceiverH, BeiblattSpectrum{})
}

// mirroredByHand is the straight, unfolded path the legs stand for: from the
// source's last image to the receiver, with a copy of every barrier for each
// leg, mirrored over the walls the sound meets after that leg. The barriers must
// lie between the walls, clear of them, so that a copy meets the straight ray
// on its own leg only.
func mirroredByHand(p *ReflectionPath, walls []ReflectingWall, barriers []BarrierSegment) []BarrierSegment {
	copies := make([]BarrierSegment, 0, len(barriers)*(p.Order+1))

	for leg := range p.Order + 1 {
		for _, b := range barriers {
			for _, i := range p.Walls[leg:] {
				b.A, b.B = mirroredPoint(b.A, walls[i]), mirroredPoint(b.B, walls[i])
			}

			if b.ObstacleID != "" {
				b.ObstacleID = fmt.Sprintf("%s on leg %d", b.ObstacleID, leg)
			}

			copies = append(copies, b)
		}
	}

	return copies
}

func assertSpectrum(t *testing.T, what string, got, want BeiblattSpectrum, tolerance float64) {
	t.Helper()

	for f := range got {
		if !(math.Abs(got[f]-want[f]) <= tolerance) {
			t.Errorf("%s: A_bar %.6f, want %.6f", what, got, want)

			return
		}
	}
}

// legScene is a street between two walls, turned by angle and moved to origin,
// with a path of each order along it.
func legScene(angle float64, origin geo.Point2D) (geo.Point2D, geo.Point2D, []ReflectingWall, func(x, y float64) geo.Point2D) {
	sin, cos := math.Sincos(angle)
	place := func(x, y float64) geo.Point2D {
		return geo.Point2D{X: origin.X + cos*x - sin*y, Y: origin.Y + sin*x + cos*y}
	}

	walls := []ReflectingWall{
		{A: place(-200, 100), B: place(600, 100), HeightM: 150},
		{A: place(600, -100), B: place(-200, -100), HeightM: 150},
	}

	return place(0, -10), place(400, 20), walls, place
}

// A path is shielded as the straight, unfolded path past the mirrored
// obstacles is: free screens, polylines and houses, on any leg or several, at
// the roof and round the ends, at every order.
func TestLegShieldingEqualsTheHandMirroredScene(t *testing.T) {
	t.Parallel()

	var shielded, sideways, severalLegs [MaxReflectionOrder + 1]int

	for seed := range uint64(150) {
		rng := rand.New(rand.NewPCG(seed, 3))

		angle, origin := 0.0, geo.Point2D{}
		if seed%3 > 0 {
			angle = rng.Float64() * 2 * math.Pi
		}

		if seed%2 > 0 {
			origin = geo.Point2D{X: 549_944.64, Y: 5_799_975.52}
		}

		source, receiver, walls, place := legScene(angle, origin)

		var barriers []BarrierSegment

		for i := range 12 {
			x, y := 20+rng.Float64()*360, rng.Float64()*150-80
			w, d := 2+rng.Float64()*30, 2+rng.Float64()*15

			if i%4 == 1 {
				w = 60 + rng.Float64()*200 // wide enough to stand across two legs
			}

			panel := BarrierSegment{TopHeightM: 2 + rng.Float64()*12, Reflective: i == 0, IsParallel: i%2 == 0}

			corners := []geo.Point2D{place(x, y), place(x+w, y), place(x+w, y+d), place(x, y+d)}

			switch i % 3 {
			case 0: // one panel without a name, across the street
				corners = []geo.Point2D{place(x, y), place(x+3, y+d)}
			case 1: // a bent screen
				panel.ObstacleID = fmt.Sprintf("screen-%d", i)
				corners = corners[:3]
			default: // a house
				panel.ObstacleID = fmt.Sprintf("house-%d", i)

				corners = append(corners, corners[0])
			}

			for k := range len(corners) - 1 {
				panel.A, panel.B = corners[k], corners[k+1]
				barriers = append(barriers, panel)
			}
		}

		for _, p := range EnumerateReflectionPaths(source, receiver, walls, MaxReflectionOrder) {
			mirrored := mirroredByHand(&p, walls, barriers)
			want := ComputePathBarrierAttenuation(p.EffectiveSource(), receiver, legSourceH, legReceiverH, mirrored, BeiblattSpectrum{})
			got := shieldingAlong(source, receiver, &p, walls, barriers)

			assertSpectrum(t, fmt.Sprintf("seed %d, path %v", seed, p.Walls), got, want, 1e-6)

			s := newPathShielding(barriers)
			s.along(source, receiver, &p, walls)

			legs := map[int]bool{}
			for _, c := range s.crossings {
				legs[c.leg] = true
			}

			severalLegs[p.Order] += boolCount(len(legs) > 1)

			if want != (BeiblattSpectrum{}) {
				shielded[p.Order]++

				crossed := FindBarrierCrossings(p.EffectiveSource(), receiver, mirrored)
				crossed = slices.DeleteFunc(crossed, func(c BarrierCrossing) bool {
					return !IsObstructing(c, legSourceH, legReceiverH, p.TotalDist)
				})
				edges := SelectDiffractionEdges(legSourceH, legReceiverH, p.TotalDist, crossed)
				top := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, legSourceH, legReceiverH, p.TotalDist), BeiblattSpectrum{})
				sideways[p.Order] += boolCount(want[7] < top[7]-0.1)
			}
		}
	}

	t.Logf("paths by order: shielded %v, sideways %v, met on several legs %v", shielded[1:], sideways[1:], severalLegs[1:])

	for order := 1; order <= MaxReflectionOrder; order++ {
		if shielded[order] < 20 || sideways[order] < 10 || severalLegs[order] < 10 {
			t.Errorf("order %d is hardly tested", order)
		}
	}
}

// onePath is the path off the given walls.
func onePath(t *testing.T, source, receiver geo.Point2D, walls []ReflectingWall, sequence ...int) *ReflectionPath {
	t.Helper()

	paths := EnumerateReflectionPaths(source, receiver, walls, MaxReflectionOrder)

	i := slices.IndexFunc(paths, func(p ReflectionPath) bool { return slices.Equal(p.Walls, sequence) })
	if i < 0 {
		t.Fatalf("paths %v, want one off %v", pathWallLists(paths), sequence)
	}

	return &paths[i]
}

// One screen on each leg of a path of each order, and each is an edge of one
// and the same diffraction.
func TestLegShieldingSeesAScreenOnEveryLeg(t *testing.T) {
	t.Parallel()

	source, receiver, walls, _ := legScene(0, geo.Point2D{})

	for _, sequence := range [][]int{{0}, {0, 1}, {0, 1, 0}} {
		p := onePath(t, source, receiver, walls, sequence...)

		route := []geo.Point2D{source}
		for _, g := range p.Geometries {
			route = append(route, g.ReflectionPoint)
		}

		route = append(route, receiver)

		screens := make([]BarrierSegment, 0, len(route)-1)
		edges := make([]DiffractionEdge, 0, len(route)-1)
		at := 0.0

		// Heights on an arch, so that the rubber band touches every screen.
		for i := range len(route) - 1 {
			mid := geo.Point2D{X: (route[i].X + route[i+1].X) / 2, Y: (route[i].Y + route[i+1].Y) / 2}
			half := geo.Distance(route[i], mid)
			share := (at + half) / p.TotalDist
			height := 4 + 80*share*(1-share)

			screens = append(screens, BarrierSegment{
				A: geo.Point2D{X: mid.X - 15, Y: mid.Y}, B: geo.Point2D{X: mid.X + 15, Y: mid.Y}, TopHeightM: height,
			})
			edges = append(edges, DiffractionEdge{DistFromSource: at + half, HeightM: height})
			at += 2 * half
		}

		s := newPathShielding(screens)
		s.along(source, receiver, p, walls)

		if len(s.crossings) != len(route)-1 {
			t.Fatalf("path %v: %d crossings, want one per leg", sequence, len(s.crossings))
		}

		for i, c := range s.crossings {
			if c.leg != i || math.Abs(c.DistFromSource-edges[i].DistFromSource) > 1e-9 {
				t.Errorf("path %v: crossing %d on leg %d at %v m, want leg %d at %v m",
					sequence, i, c.leg, c.DistFromSource, i, edges[i].DistFromSource)
			}
		}

		// Less than the way over the top of all of them, for the ways round
		// them add to it.
		top := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, legSourceH, legReceiverH, p.TotalDist), BeiblattSpectrum{})

		got := s.attenuation(legSourceH, legReceiverH, BeiblattSpectrum{})
		for f := range got {
			if !(got[f] > 2) || got[f] >= top[f] {
				t.Errorf("path %v, band %d: %.3f dB, want more than 2 and less than the %.3f dB over the top", sequence, f, got[f], top[f])
			}
		}
	}
}

// Where only the last leg meets a screen, the mirrored source and the obstacles
// as they stand are the whole truth, and shielding along the legs is that to
// the bit.
func TestLegShieldingOnTheLastLegIsTheMirroredSources(t *testing.T) {
	t.Parallel()

	source, receiver, walls, _ := legScene(0.3, geo.Point2D{X: 549_944.64, Y: 5_799_975.52})
	p := onePath(t, source, receiver, walls, 0)

	bounce := p.Geometries[0].ReflectionPoint
	mid := geo.Point2D{X: (bounce.X + receiver.X) / 2, Y: (bounce.Y + receiver.Y) / 2}

	screens := []BarrierSegment{
		{A: geo.Point2D{X: mid.X - 9, Y: mid.Y - 9}, B: geo.Point2D{X: mid.X + 11, Y: mid.Y + 12}, TopHeightM: 8},
		{A: geo.Point2D{X: mid.X + 20, Y: mid.Y - 60}, B: geo.Point2D{X: mid.X + 24, Y: mid.Y + 30}, TopHeightM: 7, ObstacleID: "screen"},
	}

	want := ComputePathBarrierAttenuation(p.EffectiveSource(), receiver, legSourceH, legReceiverH, screens, BeiblattSpectrum{})
	if want == (BeiblattSpectrum{}) {
		t.Fatal("nothing shields the path: the scene tests nothing")
	}

	if got := shieldingAlong(source, receiver, p, walls, screens); got != want {
		t.Errorf("A_bar %v, want %v", got, want)
	}
}

// reflectedLegLevel is the reflected level of a metre of track at source.
func reflectedLegLevel(source, receiver geo.Point2D, walls []ReflectingWall, barriers []BarrierSegment) float64 {
	emission := &StreckeEmissionResult{PerHeight: map[int]BeiblattSpectrum{1: {90, 90, 90, 90, 90, 90, 90, 90}}}
	track := []geo.Point2D{{X: source.X - 0.5, Y: source.Y}, {X: source.X + 0.5, Y: source.Y}}

	return ComputeReflectedLineSourceLpAeqWithBarriers(
		emission, track, 0, ReceiverInput{Point: receiver, HeightM: legReceiverH}, 0, walls, barriers,
	)
}

// A screen behind the wall a path bounces off stands in the way of the image
// source and not of the sound, and changes nothing. One on the first leg alone
// stands in the way of the sound and not of the image source.
func TestReflectedLevelMeetsScreensOnRealLegsOnly(t *testing.T) {
	t.Parallel()

	source, receiver, walls, _ := legScene(0, geo.Point2D{})
	walls = walls[:1]

	free := reflectedLegLevel(source, receiver, walls, nil)

	// The image source stands at (0, 210), behind the wall at y = 100.
	behind := []BarrierSegment{{A: geo.Point2D{X: -100, Y: 150}, B: geo.Point2D{X: 500, Y: 150}, TopHeightM: 30}}
	if got := reflectedLegLevel(source, receiver, walls, behind); got != free {
		t.Errorf("screen behind the wall: %v dB, want the %v dB without it", got, free)
	}

	// The path bounces at x = 232 and is back at y = 45 at x = 347.
	first := []BarrierSegment{{A: geo.Point2D{X: -100, Y: 45}, B: geo.Point2D{X: 300, Y: 45}, TopHeightM: 25}}
	if got := reflectedLegLevel(source, receiver, walls, first); !(got < free-5) {
		t.Errorf("screen across the first leg: %v dB, want at least 5 dB below %v dB", got, free)
	}
}

const wingTopM = 70.0

// wingedHouse is an L-shaped house: its long wall on y = 0 from x = −80 to 20,
// the house below it, and a wing up to y = 17 from x = 20 to 30. It is 70 m
// high, for Gl. 27 to let it reflect. The long wall is wall 5; the bit of facade
// between it and the wing is a centimetre out of its line, as imported footprints
// are.
func wingedHouse() ([]ReflectingWall, []BarrierSegment) {
	ring := []geo.Point2D{
		{X: -80, Y: -70}, {X: 30, Y: -70}, {X: 30, Y: 17}, {X: 20, Y: 17}, {X: 20, Y: 0}, {X: 10, Y: -0.01}, {X: -80, Y: 0},
	}

	walls := make([]ReflectingWall, 0, len(ring))
	panels := make([]BarrierSegment, 0, len(ring))

	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		walls = append(walls, ReflectingWall{
			A: a, B: b, HeightM: wingTopM, ObstacleID: "house", BuildingRef: "house", InteriorSide: geo.RingInteriorSide(ring),
		})
		panels = append(panels, BarrierSegment{A: a, B: b, TopHeightM: wingTopM, ObstacleID: "house", BuildingRef: "house"})
	}

	return walls, panels
}

// A house reflects sound off its long wall, and its own wing stands across the
// way on. The wing shields, over its roof and round its tip. The corners of the
// house behind the long wall are no way round, for the sound is in front of it;
// nor are those on its line, where the wing joins the house; nor is the tip's far
// corner a way round the wing's other side.
func TestLegShieldingByTheReflectingHousesOwnWing(t *testing.T) {
	t.Parallel()

	walls, panels := wingedHouse()
	source, receiver := geo.Point2D{X: -60, Y: 30}, geo.Point2D{X: 60, Y: 30}
	p := onePath(t, source, receiver, walls, 5) // the bounce is at (0, 0), to the centimetre

	s := newPathShielding(panels)
	s.along(source, receiver, p, walls)

	// The second leg runs from (0, 0) through the wing, x = 20 to 30, to (60, 30).
	if len(s.crossings) != 2 || s.crossings[0].leg != 1 || s.crossings[1].leg != 1 {
		t.Fatalf("crossings %+v, want the wing's two walls on the second leg", s.crossings)
	}

	total := p.TotalDist
	edges := []DiffractionEdge{
		{DistFromSource: s.crossings[0].DistFromSource, HeightM: wingTopM}, {DistFromSource: s.crossings[1].DistFromSource, HeightM: wingTopM},
	}
	want := ComputeAbar(ComputeBarrierGeometryFromEdges(edges, legSourceH, legReceiverH, total), BeiblattSpectrum{})

	// On the tip's side of the leg the house reaches furthest at (−80, 0), on
	// the long wall's line, and in front of it at the wing's corner (20, 17). A
	// string round that corner clears the tip's other one, (30, 17). There is no
	// way on the other side, where the wing joins the house.
	toTip, fromTip := geo.Distance(p.EffectiveSource(), geo.Point2D{X: 20, Y: 17}), geo.Distance(geo.Point2D{X: 20, Y: 17}, receiver)
	want = addedUp(want, abarRound(total, legSourceH, legReceiverH, toTip, fromTip))

	assertSpectrum(t, "wing", s.attenuation(legSourceH, legReceiverH, BeiblattSpectrum{}), want, 1e-9)

	// The same way backwards: the wing stands across the first leg.
	q := onePath(t, receiver, source, walls, 5)

	back := newPathShielding(panels)
	back.along(receiver, source, q, walls)

	if len(back.crossings) != 2 || back.crossings[0].leg != 0 {
		t.Fatalf("crossings %+v, want the wing's two walls on the first leg", back.crossings)
	}

	assertSpectrum(t, "wing, the other way", back.attenuation(legReceiverH, legSourceH, BeiblattSpectrum{}), want, 1e-9)
}

// Where the wing joins the long wall, a step and an oriel stand out in front of
// the wall, on the side of the path on which the wing closes the way. No string
// goes round them, for it would run through the wing. That side has the one
// corner it had: the outermost in front of the wall.
func TestLegShieldingBesideTheFootOfAWing(t *testing.T) {
	t.Parallel()

	ring := []geo.Point2D{
		{X: -80, Y: -70},
		{X: 30, Y: -70},
		{X: 30, Y: 8},
		{X: 31, Y: 8},
		{X: 31, Y: 9},
		{X: 30, Y: 9},
		{X: 30, Y: 17},
		{X: 20, Y: 17},
		{X: 20, Y: 1},
		{X: 19, Y: 1},
		{X: 19, Y: 0},
		{X: -80, Y: 0},
		{X: -80, Y: -70},
	}
	panels := ringBarriers(ring, wingTopM, "house")
	wall := ReflectingWall{
		A: ring[10], B: ring[11], HeightM: wingTopM, ObstacleID: "house", InteriorSide: geo.RingInteriorSide(ring[:12]),
	}

	source, receiver := geo.Point2D{X: -60, Y: 30}, geo.Point2D{X: 60, Y: 30}
	p := onePath(t, source, receiver, []ReflectingWall{wall}, 0) // bounces at (0, 0)

	s := newPathShielding(panels)
	s.along(source, receiver, p, []ReflectingWall{wall})
	s.attenuation(legSourceH, legReceiverH, BeiblattSpectrum{})

	// (20, 1) as it lies to the line from the image source (−60, −30) to the
	// receiver, which runs along (2, 1)/√5.
	corner := geo.Point2D{X: (80*2 + 31) / math.Sqrt(5), Y: (80 - 31*2) / math.Sqrt(5)}

	assertCorners(t, "beside the foot", s.sides[rightSide].corners, corner)
}

// lightWellHouse is an L-shaped house 15 m high with its long wall, wall 4, on
// y = 0 from x = −80 to 20 and a wing from x = 20 to 60 up to y = 90, and the
// same house with light wells cut out of it.
func lightWellHouse(wells ...[]geo.Point2D) ([]ReflectingWall, []BarrierSegment) {
	outline := []geo.Point2D{
		{X: -80, Y: -20}, {X: 60, Y: -20}, {X: 60, Y: 90}, {X: 20, Y: 90}, {X: 20, Y: 0}, {X: -80, Y: 0}, {X: -80, Y: -20},
	}

	walls, panels := yardScene(append([][]geo.Point2D{outline}, wells...))
	for i := range walls {
		walls[i].HeightM, panels[i].TopHeightM = 15, 15
	}

	return walls, panels
}

// A light well is a hole in the roof. Sound that neither starts, bounces nor
// ends in it is shielded as by the house without it: no way round leads through
// the masonry to a corner of the well.
func TestLegShieldingIsTheSameWithALightWell(t *testing.T) {
	t.Parallel()

	walls, solid := lightWellHouse()
	wellWalls, well := lightWellHouse(rectRing(30, 45, 36, 50))
	source, receiver := geo.Point2D{X: -12.5, Y: 10}, geo.Point2D{X: 75, Y: 320.0 / 3}

	for _, ends := range [][2]geo.Point2D{{source, receiver}, {receiver, source}} {
		p := onePath(t, ends[0], ends[1], walls, 4) // the bounce is at (−5, 0)
		q := onePath(t, ends[0], ends[1], wellWalls, 4)

		without, with := newPathShielding(solid), newPathShielding(well)
		without.along(ends[0], ends[1], p, walls)
		with.along(ends[0], ends[1], q, wellWalls)

		for _, h := range [][2]float64{{0.5, 4}, {4.5, 4}, {5.5, 12}, {0.5, 1.5}} {
			want := without.attenuation(h[0], h[1], BeiblattSpectrum{})
			if want[4] < 19 {
				t.Fatalf("heights %v: the house shields only %v: the scene tests nothing", h, want)
			}

			assertSpectrum(t, fmt.Sprintf("%v to %v, heights %v", ends[0], ends[1], h),
				with.attenuation(h[0], h[1], BeiblattSpectrum{}), want, 1e-9)
		}
	}
}

// The same over random wells, sources and receivers, on the direct path and on
// every reflected one.
func TestShieldingIsTheSameWithAnyLightWell(t *testing.T) {
	t.Parallel()

	walls, solid := lightWellHouse()
	street := ReflectingWall{A: geo.Point2D{X: -200, Y: 180}, B: geo.Point2D{X: 250, Y: 180}, HeightM: 60}

	var direct, reflected int

	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 4))
		x, y := 22+rng.Float64()*25, 2+rng.Float64()*75
		_, well := lightWellHouse(
			rectRing(x, y, x+1+rng.Float64()*10, y+1+rng.Float64()*9),
			rectRing(-75+rng.Float64()*60, -18, -10+rng.Float64()*25, -2-rng.Float64()*10),
		)

		// Any point but one within the house.
		outside := func() geo.Point2D {
			for {
				p := geo.Point2D{X: -100 + rng.Float64()*200, Y: -40 + rng.Float64()*200}
				if !geo.PointInPolygonInterior(p, [][]geo.Point2D{{
					{X: -80, Y: -20}, {X: 60, Y: -20}, {X: 60, Y: 90}, {X: 20, Y: 90}, {X: 20, Y: 0}, {X: -80, Y: 0}, {X: -80, Y: -20},
				}}) {
					return p
				}
			}
		}

		source, receiver := outside(), outside()

		want := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, solid, BeiblattSpectrum{})
		got := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, well, BeiblattSpectrum{})
		assertSpectrum(t, fmt.Sprintf("seed %d, direct", seed), got, want, 1e-9)

		direct += boolCount(want != (BeiblattSpectrum{}))

		scene := append(slices.Clone(walls), street)
		for _, p := range EnumerateReflectionPaths(source, receiver, scene, MaxReflectionOrder) {
			want := shieldingAlong(source, receiver, &p, scene, solid)
			assertSpectrum(t, fmt.Sprintf("seed %d, path %v", seed, p.Walls), shieldingAlong(source, receiver, &p, scene, well), want, 1e-9)

			reflected += boolCount(want != (BeiblattSpectrum{}))
		}
	}

	t.Logf("%d direct and %d reflected paths shielded", direct, reflected)

	if direct < 50 || reflected < 50 {
		t.Error("the scenes test too little")
	}
}

// Any other obstacle is rounded at its ends as it is on a direct path, also at
// an end beyond the line of the wall the sound came from: which corners count
// is settled for the reflecting building alone.
func TestLegShieldingRoundsAnotherObstacleAtEitherEnd(t *testing.T) {
	t.Parallel()

	wall := ReflectingWall{A: geo.Point2D{X: -60}, B: geo.Point2D{X: 30}, HeightM: 60, ObstacleID: "wall"}
	source, receiver := geo.Point2D{X: -60, Y: 30}, geo.Point2D{X: 60, Y: 30}
	p := onePath(t, source, receiver, []ReflectingWall{wall}, 0)

	// Past the end of the wall, from 2 m behind its line to 90 m in front.
	screen := BarrierSegment{A: geo.Point2D{X: 40, Y: -2}, B: geo.Point2D{X: 40, Y: 90}, TopHeightM: 30, ObstacleID: "screen"}

	want := ComputePathBarrierAttenuation(p.EffectiveSource(), receiver, legSourceH, legReceiverH, []BarrierSegment{screen}, BeiblattSpectrum{})
	if got := shieldingAlong(source, receiver, p, []ReflectingWall{wall}, []BarrierSegment{screen}); got != want {
		t.Errorf("A_bar %v, want %v", got, want)
	}

	screen.ObstacleID = "wall"
	if got := shieldingAlong(source, receiver, p, []ReflectingWall{wall}, []BarrierSegment{screen}); !(got[0] > want[0]+2) {
		t.Errorf("part of the reflecting obstacle: A_bar %v, want well over the %v round its hidden end", got, want)
	}
}

// The receiver's own facade is open to the leg that ends there and to no other:
// a path that has run through the house on its way out is shielded by all of it.
func TestLegShieldingOfAnEarlyLegThroughTheOwnHouse(t *testing.T) {
	t.Parallel()

	walls, panels, key := ownFacadeTestHouse()
	across := ReflectingWall{A: geo.Point2D{X: -100, Y: -20}, B: geo.Point2D{X: 100, Y: -20}, HeightM: 40}

	source := geo.Point2D{X: 1, Y: 60}
	receiver := ReceiverInput{Point: geo.Point2D{X: 0, Y: 20}, HeightM: legReceiverH, OwnFacade: key}
	scene := NormativeScene{Walls: append(walls, across), Barriers: panels}.forReceiver(receiver)

	p := onePath(t, source, receiver.Point, scene.Walls, len(scene.Walls)-1)

	s := newPathShielding(scene.Barriers)
	s.along(source, receiver.Point, p, scene.Walls)

	crossed := make([]int, 0, 2)
	for _, c := range s.crossings {
		crossed = append(crossed, c.BarrierIdx)
	}

	// Panel 2 is the back wall, panel 0 the own facade.
	if !slices.Equal(crossed, []int{2, 0}) {
		t.Errorf("crossed panels %v, want the back wall and the facade on the way out, and nothing on the way back", crossed)
	}
}

// A path goes round what stands in its way and nothing else: a low wall it
// passes over offers no way past the high screen behind it.
func TestLateralPathsRoundObstructingObstaclesOnly(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	screen := BarrierSegment{A: geo.Point2D{X: 50, Y: -200}, B: geo.Point2D{X: 50, Y: 200}, TopHeightM: 8, ObstacleID: "screen"}
	low := BarrierSegment{A: geo.Point2D{X: 60, Y: -1}, B: geo.Point2D{X: 60, Y: 1}, TopHeightM: 1, ObstacleID: "low wall"}

	want := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, []BarrierSegment{screen}, BeiblattSpectrum{})
	got := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, []BarrierSegment{screen, low}, BeiblattSpectrum{})

	if want[0] < 5 || got != want {
		t.Errorf("A_bar %v with a low wall behind the screen, %v without it", got, want)
	}
}

// Sound gets into a courtyard over the roof alone. A post in the yard that
// stands across the last leg cannot be walked round to undo that.
func TestLegShieldingIntoAYardIsOverTheRoof(t *testing.T) {
	t.Parallel()

	walls, panels := yardScene(yardBlockRings())
	post := BarrierSegment{A: geo.Point2D{X: -1, Y: 60}, B: geo.Point2D{X: 5, Y: 60}, TopHeightM: 8, ObstacleID: "post"} // wider than any wavelength
	barriers := append(slices.Clone(panels), post)

	source, receiver := geo.Point2D{}, geo.Point2D{X: 2, Y: 55}
	p := onePath(t, source, receiver, walls, 6) // wall 6 is the yard's far wall, y = 65

	s := newPathShielding(barriers)
	s.along(source, receiver, p, walls)

	edges := make([]BarrierCrossing, 0, len(s.crossings))
	onLastLeg := 0

	for _, c := range s.crossings {
		edges = append(edges, c.BarrierCrossing)
		onLastLeg += boolCount(c.leg == 1 && c.Barrier.ObstacleID == "post")
	}

	if onLastLeg != 1 {
		t.Fatalf("crossings %+v: the post is not on the last leg", s.crossings)
	}

	total := p.TotalDist
	edges = slices.DeleteFunc(edges, func(c BarrierCrossing) bool { return !IsObstructing(c, legSourceH, legReceiverH, total) })
	selected := SelectDiffractionEdges(legSourceH, legReceiverH, total, edges)
	want := ComputeAbar(ComputeBarrierGeometryFromEdges(selected, legSourceH, legReceiverH, total), BeiblattSpectrum{})

	assertSpectrum(t, "into the yard", s.attenuation(legSourceH, legReceiverH, BeiblattSpectrum{}), want, 1e-9)

	// From within the yard, sound does go round the post.
	inside := geo.Point2D{X: 2, Y: 45}
	q := onePath(t, inside, receiver, walls, 6)

	got := shieldingAlong(inside, receiver, q, walls, barriers)
	around := ComputePathBarrierAttenuation(q.EffectiveSource(), receiver, legSourceH, legReceiverH, mirroredByHand(q, walls, []BarrierSegment{post}), BeiblattSpectrum{})

	if around == (BeiblattSpectrum{}) {
		t.Fatal("the post shields nothing within the yard")
	}

	assertSpectrum(t, "within the yard", got, around, 1e-6)
}
