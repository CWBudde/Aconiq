package schall03

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// These tests pin the rule of Nr. 6.5 for low noise walls: "Für niedrige
// Schallschutzwände 1,0 m > h_LSW > 0,5 m mit einem Abstand von d_s < 2 m zur
// nächstgelegenen Gleisachse ist die Höhe h_LSW über der Schienenoberkante für
// die Schallausbreitungsberechnung um 30 Prozent zu reduzieren."

// lowWallTrack is a straight track 600 m long on the x axis, its rail at
// elevationM.
func lowWallTrack(t *testing.T, id string, elevationM float64) TrackSegment {
	t.Helper()

	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	return TrackSegment{
		ID:              id,
		TrackCenterline: []geo.Point2D{{X: -300, Y: 0}, {X: 300, Y: 0}},
		ElevationM:      elevationM,
		Fahrbahn:        FahrbahnartSchwellengleis,
		Surface:         SurfaceCondNone,
		StreckeMaxKPH:   250,
		Operations:      []TrainOperation{*op},
	}
}

// lowWall is a wall along the track, offsetM from its axis, topM high.
func lowWall(offsetM, topM float64) BarrierSegment {
	return BarrierSegment{
		A: geo.Point2D{X: -300, Y: offsetM}, B: geo.Point2D{X: 300, Y: offsetM},
		TopHeightM: topM, ObstacleID: "wall",
	}
}

// reducedTop is the top the rule gives a wall topM high whose top stands hLSW
// above the rail: hLSW less by 30 percent, the wall's foot where it is.
func reducedTop(topM, hLSW float64) float64 {
	return topM - float64(0.3*hLSW)
}

// aboveRail is h_LSW, computed at run time as the rule computes it: a constant
// expression would be folded exactly and miss the rule's rounding.
func aboveRail(groundZ, topM, railZ float64) float64 {
	return groundZ + topM - railZ
}

// lowWallReceiver stands 50 m behind the wall, low enough that both the wall
// as built and the wall as reduced stand over the sight line from the rail.
func lowWallReceiver() ReceiverInput {
	return ReceiverInput{ID: "r1", Point: geo.Point2D{X: 0, Y: 50}, HeightM: 1.5}
}

// levelsOf is the kernel over a scene as it is given, the rule left out: what
// the scene would compute to if its heights were the ones in it.
func levelsOf(t *testing.T, receiver ReceiverInput, scene NormativeScene) NormativeReceiverLevels {
	t.Helper()

	levels, err := computeNormativeReceiverLevels(context.Background(), receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	return levels
}

func TestLowNoiseWallIsReducedByThirtyPercentAboveTheRail(t *testing.T) {
	t.Parallel()

	track := lowWallTrack(t, "seg1", 0)
	scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}

	got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
	if want := 0.56; math.Abs(got-want) > 1e-12 {
		t.Fatalf("top = %.15g m, want %.15g m (0.8 m less 30 percent of 0.8 m)", got, want)
	}

	// The level is the one of the same scene with the wall entered 0.56 m high
	// by hand, and not the one of the wall at its full height.
	receiver := lowWallReceiver()

	levels, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	byHand := levelsOf(t, receiver, NormativeScene{Segments: scene.Segments, Barriers: []BarrierSegment{lowWall(1.5, reducedTop(0.8, 0.8))}})
	asBuilt := levelsOf(t, receiver, scene)

	if levels != byHand {
		t.Fatalf("levels = %+v, want those of a wall entered 0.56 m high %+v", levels, byHand)
	}

	if !(levels.LrDay > asBuilt.LrDay+0.1) {
		t.Fatalf("L_r,day = %.4f dB, want more than 0.1 dB above the wall at full height (%.4f dB)", levels.LrDay, asBuilt.LrDay)
	}
}

// TestLowNoiseWallLimitsAreExcluded walks the three limits of the rule: the
// text has 1,0 m > h_LSW > 0,5 m and d_s < 2 m, so a wall exactly on one of
// them keeps its height.
func TestLowNoiseWallLimitsAreExcluded(t *testing.T) {
	t.Parallel()

	track := lowWallTrack(t, "seg1", 0)

	cases := []struct {
		name    string
		offsetM float64
		topM    float64
		want    float64
	}{
		{name: "h_LSW = 0.5 m", offsetM: 1.5, topM: 0.5, want: 0.5},
		{name: "h_LSW just over 0.5 m", offsetM: 1.5, topM: 0.501, want: reducedTop(0.501, 0.501)},
		{name: "h_LSW = 1.0 m", offsetM: 1.5, topM: 1.0, want: 1.0},
		{name: "h_LSW just under 1.0 m", offsetM: 1.5, topM: 0.999, want: reducedTop(0.999, 0.999)},
		{name: "d_s = 2.0 m", offsetM: 2.0, topM: 0.8, want: 0.8},
		{name: "d_s just under 2.0 m", offsetM: 1.999, topM: 0.8, want: reducedTop(0.8, 0.8)},
		{name: "d_s = 2.0 m on the other side", offsetM: -2.0, topM: 0.8, want: 0.8},
		{name: "d_s = 0.5 m on the other side", offsetM: -0.5, topM: 0.8, want: reducedTop(0.8, 0.8)},
		{name: "h_LSW = 0.3 m", offsetM: 1.5, topM: 0.3, want: 0.3},
		{name: "h_LSW = 2.0 m", offsetM: 1.5, topM: 2.0, want: 2.0},
	}

	for _, tc := range cases {
		scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{lowWall(tc.offsetM, tc.topM)}}

		got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
		if got != tc.want {
			t.Errorf("%s: top = %.15g m, want %.15g m", tc.name, got, tc.want)
		}
	}
}

// TestLowNoiseWallCountsFromItsNearestPoint: d_s is the distance of the piece's
// nearest point, so a piece that reaches into the 2 m zone at one end only is a
// low wall all along.
func TestLowNoiseWallCountsFromItsNearestPoint(t *testing.T) {
	t.Parallel()

	track := lowWallTrack(t, "seg1", 0)

	cases := []struct {
		name  string
		piece BarrierSegment
		want  float64
	}{
		{
			name:  "across the track, one end 1.8 m from it",
			piece: BarrierSegment{A: geo.Point2D{X: 10, Y: 1.8}, B: geo.Point2D{X: 10, Y: 12}, TopHeightM: 0.8},
			want:  reducedTop(0.8, 0.8),
		},
		{
			name:  "slanting away, one end 1.9 m from it",
			piece: BarrierSegment{A: geo.Point2D{X: -5, Y: 1.9}, B: geo.Point2D{X: 5, Y: 8}, TopHeightM: 0.8},
			want:  reducedTop(0.8, 0.8),
		},
		{
			name:  "beyond the end of the track, 1.5 m from its last point",
			piece: BarrierSegment{A: geo.Point2D{X: 301.5, Y: -5}, B: geo.Point2D{X: 301.5, Y: 5}, TopHeightM: 0.8},
			want:  reducedTop(0.8, 0.8),
		},
		{
			name:  "across the track, one end 2.0 m from it",
			piece: BarrierSegment{A: geo.Point2D{X: 10, Y: 2}, B: geo.Point2D{X: 10, Y: 12}, TopHeightM: 0.8},
			want:  0.8,
		},
	}

	for _, tc := range cases {
		scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{tc.piece}}

		got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
		if got != tc.want {
			t.Errorf("%s: top = %.15g m, want %.15g m", tc.name, got, tc.want)
		}
	}

	// Each piece of a polyline is a wall of its own: the one near the track is
	// reduced, the one that turns away from it is not.
	bent := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{
		{A: geo.Point2D{X: -20, Y: 1.5}, B: geo.Point2D{X: 0, Y: 1.5}, TopHeightM: 0.8, ObstacleID: "bent"},
		{A: geo.Point2D{X: 0, Y: 1.5}, B: geo.Point2D{X: 20, Y: 1.5}, TopHeightM: 0.8, ObstacleID: "bent"},
		{A: geo.Point2D{X: 20, Y: 2.5}, B: geo.Point2D{X: 40, Y: 6}, TopHeightM: 0.8, ObstacleID: "bent"},
	}}

	got := bent.withLowNoiseWalls().Barriers
	for i, want := range []float64{reducedTop(0.8, 0.8), reducedTop(0.8, 0.8), 0.8} {
		if got[i].TopHeightM != want {
			t.Errorf("bent wall piece %d: top = %.15g m, want %.15g m", i, got[i].TopHeightM, want)
		}
	}
}

// TestLowNoiseWallIsMeasuredAboveTheRail: h_LSW is the height above the
// Schienenoberkante, not above the ground the wall stands on.
func TestLowNoiseWallIsMeasuredAboveTheRail(t *testing.T) {
	t.Parallel()

	// A wall 2.8 m high beside a rail 2 m above the ground stands 0.8 m over
	// the rail, and is a low wall.
	embankment := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 2)},
		Barriers: []BarrierSegment{lowWall(1.5, 2.8)},
	}

	got := embankment.withLowNoiseWalls().Barriers[0].TopHeightM
	if want := reducedTop(2.8, aboveRail(0, 2.8, 2)); got != want {
		t.Errorf("embankment: top = %.15g m, want %.15g m", got, want)
	}

	if math.Abs(got-2.56) > 1e-12 {
		t.Errorf("embankment: top = %.15g m, want 2.56 m", got)
	}

	// The same wall beside a rail on the ground stands 2.8 m over it.
	level := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)},
		Barriers: []BarrierSegment{lowWall(1.5, 2.8)},
	}

	got = level.withLowNoiseWalls().Barriers[0].TopHeightM
	if got != 2.8 {
		t.Errorf("rail on the ground: top = %.15g m, want 2.8 m", got)
	}

	// A wall 0.8 m high beside a rail 0.5 m up stands 0.3 m over it.
	below := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 0.5)},
		Barriers: []BarrierSegment{lowWall(1.5, 0.8)},
	}

	got = below.withLowNoiseWalls().Barriers[0].TopHeightM
	if got != 0.8 {
		t.Errorf("rail 0.5 m up: top = %.15g m, want 0.8 m", got)
	}
}

// TestLowNoiseWallStandsOnTheTerrain: with a terrain, the wall's foot is the
// ground under its point nearest to the track.
func TestLowNoiseWallStandsOnTheTerrain(t *testing.T) {
	t.Parallel()

	// Ground rising away from the track, 0.1 m per metre: under a piece at
	// right angles to the track it is 0.15 m at the near end and 0.8 m at the
	// far one.
	slope := profileTerrain{
		bounds: [4]float64{-400, -100, 400, 100},
		z:      func(_, y float64) float64 { return 0.1 * y },
	}

	piece := BarrierSegment{A: geo.Point2D{X: 10, Y: 1.5}, B: geo.Point2D{X: 10, Y: 8}, TopHeightM: 1.0}

	// The rail is 0.35 m up: the near end's top stands 0.15 + 1.0 − 0.35 =
	// 0.8 m over it, the far end's 1.45 m.
	scene := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 0.35)},
		Barriers: []BarrierSegment{piece},
		Terrain:  slope,
	}

	got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
	if want := reducedTop(1.0, aboveRail(slope.z(10, 1.5), 1.0, 0.35)); got != want {
		t.Errorf("on the slope: top = %.15g m, want %.15g m", got, want)
	}

	if math.Abs(got-0.76) > 1e-12 {
		t.Errorf("on the slope: top = %.15g m, want 0.76 m", got)
	}

	// Without the terrain the foot is the reference plane: the top stands
	// 1.0 − 0.35 = 0.65 m over the rail.
	scene.Terrain = nil

	got = scene.withLowNoiseWalls().Barriers[0].TopHeightM
	if want := reducedTop(1.0, aboveRail(0, 1.0, 0.35)); got != want {
		t.Errorf("without a terrain: top = %.15g m, want %.15g m", got, want)
	}

	// A piece across the line beyond the end of the track is nearest to it
	// opposite the track's last point, where the slope puts the ground at 0,
	// and not at either of its ends, 0.5 m under and over that.
	beyond := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)},
		Barriers: []BarrierSegment{{A: geo.Point2D{X: 301.5, Y: -5}, B: geo.Point2D{X: 301.5, Y: 5}, TopHeightM: 0.8}},
		Terrain:  slope,
	}

	got = beyond.withLowNoiseWalls().Barriers[0].TopHeightM
	if want := reducedTop(0.8, aboveRail(slope.z(301.5, 0), 0.8, 0)); got != want {
		t.Errorf("beyond the end of the track: top = %.15g m, want %.15g m", got, want)
	}

	// Where the terrain has no height under the nearest point, nothing says
	// where the foot is, and the wall keeps its height.
	scene.Terrain = profileTerrain{bounds: [4]float64{100, 100, 200, 200}, z: slope.z}

	got = scene.withLowNoiseWalls().Barriers[0].TopHeightM
	if got != 1.0 {
		t.Errorf("off the terrain: top = %.15g m, want 1.0 m", got)
	}
}

// TestLowNoiseWallStandsOnTheMiddleOfItsNearestStretch: a piece parallel to
// the track is nearest to it all along the stretch where the two overlap. The
// ground is taken at the middle of that stretch, whichever way the piece and
// the track are drawn, and however the track is cut into legs.
func TestLowNoiseWallStandsOnTheMiddleOfItsNearestStretch(t *testing.T) {
	t.Parallel()

	reverse := func(points []geo.Point2D) []geo.Point2D {
		out := slices.Clone(points)
		slices.Reverse(out)

		return out
	}

	// Ground rising along the track, 0.5 mm per metre from its west end: the
	// wall's top stands 0.8 m over the rail at the west end, 0.95 m at the
	// middle and 1.1 m at the east end, so the end the ground is read at
	// decides.
	rising := profileTerrain{
		bounds: [4]float64{-400, -100, 400, 100},
		z:      func(x, _ float64) float64 { return 0.0005 * (x + 300) },
	}

	westToEast := []geo.Point2D{{X: -300, Y: 0}, {X: 0, Y: 0}, {X: 300, Y: 0}}
	want := reducedTop(0.8, aboveRail(rising.z(0, 1.5), 0.8, 0))

	for _, track := range [][]geo.Point2D{westToEast, reverse(westToEast), {{X: -300, Y: 0}, {X: 300, Y: 0}}} {
		for _, piece := range []BarrierSegment{lowWall(1.5, 0.8), {A: geo.Point2D{X: 300, Y: 1.5}, B: geo.Point2D{X: -300, Y: 1.5}, TopHeightM: 0.8}} {
			segment := lowWallTrack(t, "seg1", 0)
			segment.TrackCenterline = track

			scene := NormativeScene{Segments: []TrackSegment{segment}, Barriers: []BarrierSegment{piece}, Terrain: rising}

			got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
			if got != want {
				t.Errorf("track %v, piece %v→%v: top = %.15g m, want %.15g m", track, piece.A, piece.B, got, want)
			}
		}
	}

	// A piece parallel to the track over part of it, from x = 200 m to 400 m
	// beside a track that ends at 300 m: it is nearest from 200 m to 300 m, and
	// stands on the ground at 250 m.
	sloping := profileTerrain{
		bounds: [4]float64{-400, -100, 500, 100},
		z:      func(x, _ float64) float64 { return 0.001 * (x - 200) },
	}

	wantPart := reducedTop(0.8, aboveRail(sloping.z(250, 1.5), 0.8, 0))

	for _, piece := range []BarrierSegment{
		{A: geo.Point2D{X: 200, Y: 1.5}, B: geo.Point2D{X: 400, Y: 1.5}, TopHeightM: 0.8},
		{A: geo.Point2D{X: 400, Y: 1.5}, B: geo.Point2D{X: 200, Y: 1.5}, TopHeightM: 0.8},
	} {
		scene := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)}, Barriers: []BarrierSegment{piece}, Terrain: sloping}

		got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
		if got != wantPart {
			t.Errorf("part of the track, piece %v→%v: top = %.15g m, want %.15g m", piece.A, piece.B, got, wantPart)
		}
	}
}

// TestLowNoiseWallIsTheSameDrawnEitherWay pins the bits, not only the metres:
// a piece and a track drawn the other way round give the same height and the
// same d_s to the last bit, so that no limit can be crossed by the direction a
// line was digitised in.
func TestLowNoiseWallIsTheSameDrawnEitherWay(t *testing.T) {
	t.Parallel()

	// The middle of a piece from x = -299.3 m to 300.1 m, beside a track that
	// runs past both its ends, is 0.4 m, but computed from its west end it is
	// 0.4000000000000341 and from its east end 0.39999999999997726. A ground
	// this steep turns that into heights apart by 6e-11 m.
	steep := profileTerrain{
		bounds: [4]float64{-500, -100, 500, 100},
		z:      func(x, _ float64) float64 { return 0.15 + 1000*(x-0.4) },
	}

	long := lowWallTrack(t, "seg1", 0)
	long.TrackCenterline = []geo.Point2D{{X: -400, Y: 0}, {X: 400, Y: 0}}

	west, east := geo.Point2D{X: -299.3, Y: 1.5}, geo.Point2D{X: 300.1, Y: 1.5}

	var tops []float64

	for _, piece := range []BarrierSegment{{A: west, B: east, TopHeightM: 0.8}, {A: east, B: west, TopHeightM: 0.8}} {
		scene := NormativeScene{Segments: []TrackSegment{long}, Barriers: []BarrierSegment{piece}, Terrain: steep}
		tops = append(tops, scene.withLowNoiseWalls().Barriers[0].TopHeightM)
	}

	if tops[0] != tops[1] || math.Abs(tops[0]-0.515) > 1e-9 {
		t.Errorf("tops drawn west to east and east to west = %.17g m and %.17g m, want both 0.515 m to the bit", tops[0], tops[1])
	}

	// The same turned a quarter round: a track running north, and a piece
	// whose ends share their x.
	steepNorth := profileTerrain{
		bounds: [4]float64{-100, -500, 100, 500},
		z:      func(_, y float64) float64 { return 0.15 + 1000*(y-0.4) },
	}

	north := lowWallTrack(t, "seg1", 0)
	north.TrackCenterline = []geo.Point2D{{X: 0, Y: -400}, {X: 0, Y: 400}}

	south, top := geo.Point2D{X: 1.5, Y: -299.3}, geo.Point2D{X: 1.5, Y: 300.1}
	tops = tops[:0]

	for _, piece := range []BarrierSegment{{A: south, B: top, TopHeightM: 0.8}, {A: top, B: south, TopHeightM: 0.8}} {
		scene := NormativeScene{Segments: []TrackSegment{north}, Barriers: []BarrierSegment{piece}, Terrain: steepNorth}
		tops = append(tops, scene.withLowNoiseWalls().Barriers[0].TopHeightM)
	}

	if tops[0] != tops[1] || math.Abs(tops[0]-0.515) > 1e-9 {
		t.Errorf("tops drawn south to north and north to south = %.17g m and %.17g m, want both 0.515 m to the bit", tops[0], tops[1])
	}

	// The distance from (69.5, 6.6) to a leg from (-85.5, 4.5) to (76, 9.6)
	// comes out 2.7933443858736164 m measured from one end of the leg and
	// 2.793344385873617 m from the other.
	piece := [2]geo.Point2D{{X: 69.5, Y: 6.6}, {X: 69.5, Y: -20}}
	leg := []geo.Point2D{{X: -85.5, Y: 4.5}, {X: 76, Y: 9.6}}

	distances := make([]float64, 0, 2)

	for _, line := range [][]geo.Point2D{leg, {leg[1], leg[0]}} {
		segment := lowWallTrack(t, "seg1", 0)
		segment.TrackCenterline = line

		_, distanceM, _, found := NormativeScene{Segments: []TrackSegment{segment}}.nearestTrackAxis(piece[0], piece[1])
		if !found {
			t.Fatal("no track found")
		}

		distances = append(distances, distanceM)
	}

	if distances[0] != distances[1] {
		t.Errorf("d_s with the track drawn either way = %.17g m and %.17g m, want them equal to the bit", distances[0], distances[1])
	}
}

// TestLowNoiseWallNearTolerance: points of a piece less than 1 µm farther from
// the track than its nearest point are as near as it, and so is a track less
// than 1 µm farther than the nearest one.
func TestLowNoiseWallNearTolerance(t *testing.T) {
	t.Parallel()

	rising := profileTerrain{
		bounds: [4]float64{-400, -100, 400, 100},
		z:      func(x, _ float64) float64 { return 0.0005 * (x + 300) },
	}

	// A piece 0.5 µm farther from the track at its east end than at its west
	// end runs side by side with it, and stands on the ground at its middle,
	// 0.15 m up, not on the ground at its west end.
	slant := BarrierSegment{A: geo.Point2D{X: -300, Y: 1.5}, B: geo.Point2D{X: 300, Y: 1.5000005}, TopHeightM: 0.8}
	scene := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)}, Barriers: []BarrierSegment{slant}, Terrain: rising}

	got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
	if math.Abs(got-0.515) > 1e-9 {
		t.Errorf("a piece side by side within 1 µm: top = %.15g m, want 0.515 m", got)
	}

	// The second track is 0.5 µm nearer than the first, and its rail 0.5 m
	// up: the first one decides all the same.
	near := lowWallTrack(t, "near", 0)
	nearer := lowWallTrack(t, "nearer", 0.5)
	nearer.TrackCenterline = []geo.Point2D{{X: -300, Y: 2.9999995}, {X: 300, Y: 2.9999995}}

	tied := NormativeScene{Segments: []TrackSegment{near, nearer}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}
	if got := tied.withLowNoiseWalls().Barriers[0].TopHeightM; got != reducedTop(0.8, 0.8) {
		t.Errorf("a track nearer by 0.5 µm second in the scene: top = %.15g m, want %.15g m", got, reducedTop(0.8, 0.8))
	}
}

// TestLowNoiseWallAcrossTheTrack: a piece that crosses the track is 0 m from
// it, at the crossing.
func TestLowNoiseWallAcrossTheTrack(t *testing.T) {
	t.Parallel()

	across := BarrierSegment{A: geo.Point2D{X: 10, Y: -5}, B: geo.Point2D{X: 10, Y: 5}, TopHeightM: 0.8}
	scene := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)}, Barriers: []BarrierSegment{across}}

	if got := scene.withLowNoiseWalls().Barriers[0].TopHeightM; got != reducedTop(0.8, 0.8) {
		t.Errorf("top = %.15g m, want %.15g m", got, reducedTop(0.8, 0.8))
	}
}

// TestLowNoiseWallNearestTrack: d_s and h_LSW are taken from the nearest
// track, and of two that are equally near, from the first in the scene.
func TestLowNoiseWallNearestTrack(t *testing.T) {
	t.Parallel()

	near := lowWallTrack(t, "near", 0)
	far := lowWallTrack(t, "far", 0.6)
	far.TrackCenterline = []geo.Point2D{{X: -300, Y: 4.5}, {X: 300, Y: 4.5}}

	// The wall is 1.5 m from the near track and 3.0 m from the far one, whose
	// rail would make it 0.2 m high.
	for _, segments := range [][]TrackSegment{{near, far}, {far, near}} {
		scene := NormativeScene{Segments: segments, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}

		got := scene.withLowNoiseWalls().Barriers[0].TopHeightM
		if want := reducedTop(0.8, 0.8); got != want {
			t.Errorf("first %q: top = %.15g m, want %.15g m", segments[0].ID, got, want)
		}
	}

	// Two tracks 1.5 m either side of the wall, the second one's rail 0.5 m
	// up: the first track in the scene decides.
	other := lowWallTrack(t, "other", 0.5)
	other.TrackCenterline = []geo.Point2D{{X: -300, Y: 3}, {X: 300, Y: 3}}

	first := NormativeScene{Segments: []TrackSegment{near, other}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}
	if got, want := first.withLowNoiseWalls().Barriers[0].TopHeightM, reducedTop(0.8, 0.8); got != want {
		t.Errorf("tie, rail on the ground first: top = %.15g m, want %.15g m", got, want)
	}

	second := NormativeScene{Segments: []TrackSegment{other, near}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}
	if got := second.withLowNoiseWalls().Barriers[0].TopHeightM; got != 0.8 {
		t.Errorf("tie, rail 0.5 m up first: top = %.15g m, want 0.8 m", got)
	}
}

// TestLowNoiseWallLeavesBuildingsAlone: a house is no Schallschutzwand, however
// low and near the track.
func TestLowNoiseWallLeavesBuildingsAlone(t *testing.T) {
	t.Parallel()

	shed := BarrierSegment{A: geo.Point2D{X: -5, Y: 1.5}, B: geo.Point2D{X: 5, Y: 1.5}, TopHeightM: 0.8, ObstacleID: "shed", BuildingRef: "shed"}
	shedWall := ReflectingWall{A: shed.A, B: shed.B, HeightM: 0.8, Surface: WallSurfaceHard, ObstacleID: "shed", BuildingRef: "shed"}

	scene := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)},
		Barriers: []BarrierSegment{shed},
		Walls:    []ReflectingWall{shedWall},
	}

	got := scene.withLowNoiseWalls()
	if got.Barriers[0] != shed {
		t.Errorf("building panel = %+v, want it untouched %+v", got.Barriers[0], shed)
	}

	if got.Walls[0].HeightM != 0.8 {
		t.Errorf("building wall height = %.15g m, want 0.8 m", got.Walls[0].HeightM)
	}
}

// TestLowNoiseWallReflectsWithItsReducedHeight: a reflective low wall is a
// shielding panel and a reflecting wall, and the rule reduces both alike.
func TestLowNoiseWallReflectsWithItsReducedHeight(t *testing.T) {
	t.Parallel()

	// A wall 4.2 m high beside a rail 3.4 m up stands 0.8 m over it, and is
	// reduced to 3.96 m. Gl. 27 lets it reflect to a receiver across the track
	// at its full height and not at the reduced one.
	barrier := lowWall(1.5, 4.2)
	barrier.Reflective = true
	wall := ReflectingWall{A: barrier.A, B: barrier.B, HeightM: 4.2, Surface: WallSurfaceHard, ObstacleID: "wall"}

	scene := NormativeScene{
		Segments: []TrackSegment{lowWallTrack(t, "seg1", 3.4)},
		Barriers: []BarrierSegment{barrier},
		Walls:    []ReflectingWall{wall},
	}

	reduced := scene.withLowNoiseWalls()

	top := reduced.Barriers[0].TopHeightM
	if want := reducedTop(4.2, aboveRail(0, 4.2, 3.4)); top != want {
		t.Fatalf("top = %.15g m, want %.15g m", top, want)
	}

	if reduced.Walls[0].HeightM != top {
		t.Fatalf("reflecting wall height = %.15g m, want the reduced top %.15g m", reduced.Walls[0].HeightM, top)
	}

	receiver := ReceiverInput{ID: "r1", Point: geo.Point2D{X: 0, Y: -40}, HeightM: 4}

	levels, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	reducedBarrier := barrier
	reducedBarrier.TopHeightM = top
	reducedWall := wall
	reducedWall.HeightM = top

	byHand := levelsOf(t, receiver, NormativeScene{Segments: scene.Segments, Barriers: []BarrierSegment{reducedBarrier}, Walls: []ReflectingWall{reducedWall}})
	if levels != byHand {
		t.Fatalf("levels = %+v, want those of the wall entered %.4f m high %+v", levels, top, byHand)
	}

	fullReflector := levelsOf(t, receiver, NormativeScene{Segments: scene.Segments, Barriers: []BarrierSegment{reducedBarrier}, Walls: []ReflectingWall{wall}})
	if !(fullReflector.LrDay > levels.LrDay) {
		t.Fatalf("L_r,day with the reflector at full height = %.4f dB, want it above %.4f dB: the test no longer sees the reflection", fullReflector.LrDay, levels.LrDay)
	}
}

// TestLowNoiseWallIsAppliedOnce: the rule is not idempotent on the heights —
// 0.95 m becomes 0.665 m, which would become 0.4655 m — so every entry point
// must apply it exactly once, and applying it to a scene it has finished must
// change nothing.
func TestLowNoiseWallIsAppliedOnce(t *testing.T) {
	t.Parallel()

	track := lowWallTrack(t, "seg1", 0)
	barriers := []BarrierSegment{lowWall(1.5, 0.95)}
	scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: barriers}

	reflecting := NormativeScene{Segments: scene.Segments, Barriers: barriers, Walls: []ReflectingWall{
		{A: barriers[0].A, B: barriers[0].B, HeightM: 0.95, Surface: WallSurfaceHard, ObstacleID: "wall"},
	}}

	once := reflecting.withLowNoiseWalls()
	twice := once.withLowNoiseWalls()

	want := reducedTop(0.95, 0.95)
	if once.Barriers[0].TopHeightM != want || twice.Barriers[0].TopHeightM != want {
		t.Fatalf("top once = %.15g m, twice = %.15g m, want %.15g m both", once.Barriers[0].TopHeightM, twice.Barriers[0].TopHeightM, want)
	}

	if once.Walls[0].HeightM != want || twice.Walls[0].HeightM != want {
		t.Fatalf("reflecting wall once = %.15g m, twice = %.15g m, want %.15g m both", once.Walls[0].HeightM, twice.Walls[0].HeightM, want)
	}

	if barriers[0].TopHeightM != 0.95 {
		t.Fatalf("the caller's wall moved to %.15g m", barriers[0].TopHeightM)
	}

	receiver := lowWallReceiver()
	byHand := levelsOf(t, receiver, NormativeScene{Segments: scene.Segments, Barriers: []BarrierSegment{lowWall(1.5, reducedTop(0.95, 0.95))}})
	twiceByHand := levelsOf(t, receiver, NormativeScene{Segments: scene.Segments, Barriers: []BarrierSegment{lowWall(1.5, reducedTop(0.665, 0.665))}})

	if byHand == twiceByHand {
		t.Fatal("a wall reduced twice computes as one reduced once: the test cannot tell them apart")
	}

	single, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	outputs, err := ComputeNormativeReceiverOutputsForScene([]ReceiverInput{receiver}, scene)
	if err != nil {
		t.Fatal(err)
	}

	wrapped, err := ComputeNormativeReceiverLevelsWithScene(receiver, scene.Segments, nil, barriers)
	if err != nil {
		t.Fatal(err)
	}

	if single != byHand || wrapped != byHand {
		t.Errorf("levels = %+v and %+v, want those of the wall reduced once %+v", single, wrapped, byHand)
	}

	if outputs[0].Indicators.LrDay != byHand.LrDay || outputs[0].Indicators.LrNight != byHand.LrNight {
		t.Errorf("outputs = %+v, want L_r of the wall reduced once %+v", outputs[0].Indicators, byHand)
	}

	if barriers[0].TopHeightM != 0.95 {
		t.Errorf("computing moved the caller's wall to %.15g m", barriers[0].TopHeightM)
	}
}

// TestLowNoiseWallIsProbedAsItIsRun: the estimate walks the scene the run
// walks, low noise walls lowered.
func TestLowNoiseWallIsProbedAsItIsRun(t *testing.T) {
	t.Parallel()

	scene := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}

	parts, err := prepareSpeedZoneParts(scene.Segments)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newNormativeKernel([]ReceiverInput{lowWallReceiver()}, scene, parts)
	if got, want := kernel.scene.Barriers[0].TopHeightM, reducedTop(0.8, 0.8); got != want {
		t.Errorf("probed top = %.15g m, want %.15g m", got, want)
	}
}

// TestLowNoiseWallKeepsItsInputChecks: the input checks read a wall as built.
// A reflective low wall with an absorbing base 0.6 m high is valid, though its
// reduced top of 0.56 m is below the base, and so is one the rule lowers under
// the ground. An invalid wall is refused as before.
func TestLowNoiseWallKeepsItsInputChecks(t *testing.T) {
	t.Parallel()

	track := lowWallTrack(t, "seg1", 0)
	based := lowWall(1.5, 0.8)
	based.Reflective, based.BaseHeightM = true, 0.6

	scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{based}}

	_, err := ComputeNormativeReceiverLevelsForScene(lowWallReceiver(), scene)
	if err != nil {
		t.Fatalf("a valid low wall with a base was refused: %v", err)
	}

	// A kerb 5 cm high beside a rail 0.9 m below the ground stands 0.95 m over
	// it, and the rule puts its top 0.235 m under the ground. That is the
	// rule's answer, not a broken input, and the kerb shields and reflects
	// nothing.
	kerb := lowWall(1.5, 0.05)
	kerb.Reflective = true
	kerbWall := ReflectingWall{A: kerb.A, B: kerb.B, HeightM: 0.05, Surface: WallSurfaceHard, ObstacleID: "wall"}
	sunk := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", -0.9)}, Barriers: []BarrierSegment{kerb}, Walls: []ReflectingWall{kerbWall}}

	if top := sunk.withLowNoiseWalls().Walls[0].HeightM; !(top < 0) {
		t.Fatalf("kerb top = %.15g m, want it under the ground", top)
	}

	_, err = ComputeNormativeReceiverLevelsForScene(lowWallReceiver(), sunk)
	if err != nil {
		t.Fatalf("a valid kerb was refused: %v", err)
	}

	broken := lowWall(1.5, 0.8)
	broken.BaseHeightM = 0.9

	_, err = ComputeNormativeReceiverLevelsForScene(lowWallReceiver(), NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{broken}})
	if err == nil || err.Error() != "barrier[0]: BarrierSegment: BaseHeightM must be less than TopHeightM" {
		t.Fatalf("err = %v, want the base refused as before", err)
	}
}

// TestLowNoiseWallLeavesOtherWallsAlone: a wall that is not low, or not near a
// track, keeps every bit of the scene it was given.
func TestLowNoiseWallLeavesOtherWallsAlone(t *testing.T) {
	t.Parallel()

	barriers := []BarrierSegment{lowWall(1.5, 4), lowWall(5, 0.8), lowWall(-15, 2)}
	walls := []ReflectingWall{{A: barriers[0].A, B: barriers[0].B, HeightM: 4, Surface: WallSurfaceHard}}
	scene := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", 0)}, Barriers: barriers, Walls: walls}

	got := scene.withLowNoiseWalls()
	if !slices.Equal(got.Barriers, barriers) || !slices.Equal(got.Walls, walls) {
		t.Errorf("scene = %+v / %+v, want it as given", got.Barriers, got.Walls)
	}
}

// TestLoweredTopBelowTheGround: the rule can put a top under the ground plane,
// and an obstacle's top is then that height, not the 0 m it would be read as if
// the highest top were sought from 0.
func TestLoweredTopBelowTheGround(t *testing.T) {
	t.Parallel()

	// The kerb of TestLowNoiseWallKeepsItsInputChecks: 0.05 m high beside a
	// rail 0.9 m below the ground, lowered to -0.235 m. The rail's
	// Teilquelle is 0.9 m under the plane, so the kerb still stands over the
	// sight line to a receiver 50 m away and 1.5 m up.
	kerb := lowWall(1.5, 0.05)
	sunk := NormativeScene{Segments: []TrackSegment{lowWallTrack(t, "seg1", -0.9)}, Barriers: []BarrierSegment{kerb}}

	lowered := sunk.withLowNoiseWalls()
	top := lowered.Barriers[0].TopHeightM

	if !(top < 0) {
		t.Fatalf("kerb top = %.15g m, want it under the ground", top)
	}

	if got := newPathShielding(lowered.Barriers).obstacleAt(0).topM; got != top {
		t.Errorf("obstacle top = %.15g m, want the kerb's %.15g m", got, top)
	}

	// Of two panels of one obstacle under the ground, the higher top is the
	// obstacle's.
	pair := []BarrierSegment{
		{A: geo.Point2D{X: -10, Y: 5}, B: geo.Point2D{X: 0, Y: 5}, TopHeightM: -0.3, ObstacleID: "pair"},
		{A: geo.Point2D{X: 0, Y: 5}, B: geo.Point2D{X: 10, Y: 5}, TopHeightM: -0.2, ObstacleID: "pair"},
	}

	if got := newPathShielding(pair).obstacleAt(1).topM; got != -0.2 {
		t.Errorf("obstacle top of two panels under the ground = %.15g m, want -0.2 m", got)
	}

	receiver := lowWallReceiver()

	levels, err := ComputeNormativeReceiverLevelsForScene(receiver, sunk)
	if err != nil {
		t.Fatal(err)
	}

	asBuilt := levelsOf(t, receiver, sunk)
	free := levelsOf(t, receiver, NormativeScene{Segments: sunk.Segments})

	for _, l := range []float64{levels.LrDay, levels.LrNight} {
		if math.IsNaN(l) || math.IsInf(l, 0) {
			t.Fatalf("levels = %+v, want finite", levels)
		}
	}

	if !(levels.LrDay >= asBuilt.LrDay && levels.LrDay <= free.LrDay) {
		t.Errorf("L_r,day = %.4f dB, want it between the kerb as built (%.4f dB) and free field (%.4f dB)", levels.LrDay, asBuilt.LrDay, free.LrDay)
	}
}

// TestCoincidentCrossingKeepsTheHigherTop: since the rule lowers one panel of
// an obstacle and not another, two panels of one obstacle can meet at a vertex
// with different tops. A ray through that vertex crosses the obstacle once, as
// high as the higher of the two, whichever panel comes first in the scene.
func TestCoincidentCrossingKeepsTheHigherTop(t *testing.T) {
	t.Parallel()

	lowered := BarrierSegment{A: geo.Point2D{X: -20, Y: 1.5}, B: geo.Point2D{X: 0, Y: 3}, TopHeightM: reducedTop(0.8, 0.8), ObstacleID: "wall"}
	kept := BarrierSegment{A: geo.Point2D{X: 0, Y: 3}, B: geo.Point2D{X: 20, Y: 3}, TopHeightM: 0.8, ObstacleID: "wall"}

	source, receiver := geo.Point2D{X: 0, Y: 0}, geo.Point2D{X: 0, Y: 50}

	attenuations := make([]BeiblattSpectrum, 0, 2)

	for _, barriers := range [][]BarrierSegment{{lowered, kept}, {kept, lowered}} {
		crossings := FindBarrierCrossings(source, receiver, barriers)
		if len(crossings) != 1 || crossings[0].Barrier.TopHeightM != 0.8 {
			t.Errorf("panels %v first: crossings = %+v, want one at 0.8 m", barriers[0].A, crossings)
		}

		attenuations = append(attenuations, ComputePathBarrierAttenuation(source, receiver, 0, 1.5, barriers, BeiblattSpectrum{}))
	}

	if attenuations[0] != attenuations[1] {
		t.Errorf("A_bar = %v and %v, want the same whichever panel comes first", attenuations[0], attenuations[1])
	}

	// Of two as high, the first in the scene is kept, as before.
	level := lowered
	level.TopHeightM = 0.8

	if crossings := FindBarrierCrossings(source, receiver, []BarrierSegment{level, kept}); len(crossings) != 1 || crossings[0].BarrierIdx != 0 {
		t.Errorf("two panels as high: crossings = %+v, want the first one", crossings)
	}
}
