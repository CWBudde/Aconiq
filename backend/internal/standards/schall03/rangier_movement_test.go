package schall03

import (
	"math"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// These tests pin Tabelle 10 rows 2, 3 and 5: the movements in a Rangier- oder
// Umschlagbahnhof, computed from Beiblatt 1 at 70 km/h, and the Abdrücken over
// the Ablaufberg, from Beiblatt 1 Fz 7 or 8 at the given speed. Both are yard
// sources: C₂ = 20, no D_I, and the Rangier share of Gl. 35 and Gl. 36.

// rangierTrack is a yard movement track 10 m long on the x axis, one
// Teilstück, with a Güterzug of one E-Lok and two Güterwagen moving three times
// an hour by day and once by night.
func rangierTrack() TrackSegment {
	return TrackSegment{
		ID:              "y1",
		Rangier:         true,
		TrackCenterline: []geo.Point2D{{X: -5}, {X: 5}},
		Operations: []TrainOperation{{
			TrainType:          "custom",
			FzComposition:      []FzCount{{Fz: 7, Count: 1}, {Fz: 10, Count: 2}},
			TrainsPerHourDay:   3,
			TrainsPerHourNight: 1,
		}},
	}
}

// abdrueckenSource is an Abdrücken path 10 m long on the x axis, one
// Teilstück: a V-Lok pushing at 10 km/h six times an hour by day and twice by
// night.
func abdrueckenSource() RangierSource {
	return RangierSource{
		ID:                 "ab1",
		Kind:               RangierAbdruecken,
		Geometry:           []geo.Point2D{{X: -5}, {X: 5}},
		Fz:                 8,
		SpeedKPH:           10,
		EventsPerHourDay:   6,
		EventsPerHourNight: 2,
	}
}

// beiblatt1Term is one Teilquelle of Beiblatt 1 written out: a_A, Δa_f and
// the Tabelle 6 speed factor b of its kind, all the same in every band except
// for rolling noise.
type beiblatt1Term struct {
	aA    float64
	delta BeiblattSpectrum
	b     BeiblattSpectrum
	nFz   float64
}

var (
	bRolling   = BeiblattSpectrum{-5, -5, -5, 0, 10, 25, 25, 25}
	bAggregate = BeiblattSpectrum{-10, -10, -10, -10, -10, -10, -10, -10}
	bDrive     = BeiblattSpectrum{20, 20, 20, 20, 20, 20, 20, 20}
)

// gl2 is Gl. 1 and Gl. 2 written out for one height: 10·lg Σ n_Fz ·
// 10^(0.1·(a_A + Δa_f + b_f·lg(v/v0))), on Schwellengleis with the reference
// number of axles, no bridge and no curve.
func gl2(speedKPH float64, terms ...beiblatt1Term) BeiblattSpectrum {
	var out BeiblattSpectrum

	for f := range out {
		sum := 0.0
		for _, term := range terms {
			sum += term.nFz * math.Pow(10, 0.1*(term.aA+term.delta[f]+term.b[f]*math.Log10(speedKPH/100)))
		}

		out[f] = 10 * math.Log10(sum)
	}

	return out
}

// plus adds a constant to every band: 10·lg l_kS of Gl. 6.
func plus(s BeiblattSpectrum, db float64) BeiblattSpectrum {
	for f := range s {
		s[f] += db
	}

	return s
}

func energetic(levels ...float64) float64 {
	sum := 0.0
	for _, l := range levels {
		sum += math.Pow(10, 0.1*l)
	}

	return 10 * math.Log10(sum)
}

// TestRangierMovementByHand computes rangierTrack by hand: Beiblatt 1 at
// 70 km/h, whatever the vehicles could do, with the rolling noise of the
// E-Lok and the Güterwagen and the E-Lok's aggregates and drive at
// Höhenbereich 1 and 2, and none of the aerodynamic Teilquellen (m = 5, 6,
// 7). Every movement is one event. It propagates without D_I into the
// Rangier share.
func TestRangierMovementByHand(t *testing.T) {
	t.Parallel()

	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 30}, HeightM: 4}
	levels := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{rangierTrack()}})

	rolling1 := BeiblattSpectrum{-50, -40, -24, -8, -3, -6, -11, -30}
	rolling2 := BeiblattSpectrum{-50, -40, -25, -9, -4, -4, -11, -23}

	hand := func(movements float64) float64 {
		eLok, wagen := movements*1, movements*2

		h1 := gl2(
			70,
			beiblatt1Term{66, rolling1, bRolling, eLok},                                                // Fz 7, m = 1
			beiblatt1Term{55, rolling2, bRolling, eLok},                                                // Fz 7, m = 2
			beiblatt1Term{54, BeiblattSpectrum{-30, -22, -5, -4, -7, -11, -17, -26}, bAggregate, eLok}, // Fz 7, m = 9
			beiblatt1Term{50, BeiblattSpectrum{-32, -24, -5, -4, -8, -12, -18, -29}, bDrive, eLok},     // Fz 7, m = 11
			beiblatt1Term{67, rolling1, bRolling, wagen},                                               // Fz 10, m = 1
			beiblatt1Term{58, rolling2, bRolling, wagen},                                               // Fz 10, m = 2
		)
		h2 := gl2(
			70,
			beiblatt1Term{61, BeiblattSpectrum{-28, -19, -6, -4, -6, -10, -14, -23}, bAggregate, eLok}, // Fz 7, m = 8
		)

		// One Teilstück of 10 m: L_W' + 10·lg 10 (Gl. 6).
		return energetic(
			rangierHand{dpM: 30, sourceHeightM: 0, receiverHeightM: 4}.level(plus(h1, 10)),
			rangierHand{dpM: 30, sourceHeightM: 4, receiverHeightM: 4}.level(plus(h2, 10)),
		)
	}

	assertNear(t, "day", levels.LpAeqDayRangier, hand(3), 1e-9)
	assertNear(t, "night", levels.LpAeqNightRangier, hand(1), 1e-9)

	if !math.IsInf(levels.LpAeqDayStrecke, -1) || !math.IsInf(levels.LpAeqNightStrecke, -1) {
		t.Fatalf("a yard movement counted into the Strecke share: %+v", levels)
	}

	if levels.LrDay != levels.LpAeqDayRangier || levels.LrNight != levels.LpAeqNightRangier {
		t.Fatalf("yard-only totals differ from the yard share: %+v", levels)
	}
}

// TestRangierMovementLeavesOutNonDrivenAggregates puts a Reisezugwagen, as in
// an Autoreisezuganlage, on a yard track: its rolling noise counts, its
// aggregate (Fz 9, m = 8) does not, because Tabelle 10 names the aggregates and
// the drive "der Lok" only.
func TestRangierMovementLeavesOutNonDrivenAggregates(t *testing.T) {
	t.Parallel()

	track := rangierTrack()
	track.Operations[0].FzComposition = []FzCount{{Fz: 9, Count: 1}}

	emission, err := normativeEmission(speedZonePart{segment: track}, track.Operations[0], periodDay)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := emission.PerHeight[2]; ok {
		t.Fatalf("a Reisezugwagen emits at Höhenbereich 2 on a yard track: %v", emission.PerHeight)
	}

	want := gl2(
		70,
		beiblatt1Term{67, BeiblattSpectrum{-50, -40, -24, -8, -3, -6, -11, -30}, bRolling, 3},
		beiblatt1Term{56, BeiblattSpectrum{-50, -40, -25, -9, -4, -4, -11, -23}, bRolling, 3},
	)

	for f := range want {
		assertNear(t, "Fz 9 rolling", emission.PerHeight[1][f], want[f], 1e-9)
	}
}

// TestRangierMovementIsAt70KPHWhateverTheVehicle shows the speed is the
// Festlegung's: a yard track computes at 70 km/h, and an operation that names
// the Zugart's speed, or a track that names its own, is refused rather than
// overridden.
func TestRangierMovementIsAt70KPHWhateverTheVehicle(t *testing.T) {
	t.Parallel()

	track := rangierTrack()

	input := buildVehicleInputs(speedZonePart{segment: track}, track.Operations[0], 3)
	if input.SpeedKPH != RangierMovementSpeedKPH || RangierMovementSpeedKPH != 70 {
		t.Fatalf("yard movement at %v km/h, want 70", input.SpeedKPH)
	}

	refused := map[string]func(*TrackSegment){
		"speed_kph":            func(s *TrackSegment) { s.Operations[0].SpeedKPH = 100 },
		"speed_kph 70":         func(s *TrackSegment) { s.Operations[0].SpeedKPH = 70 },
		"strecke_max_kph":      func(s *TrackSegment) { s.StreckeMaxKPH = 100 },
		"is_station":           func(s *TrackSegment) { s.IsStation = true },
		"curve_radius_m":       func(s *TrackSegment) { s.CurveRadiusM = 250 },
		"permanently_slow":     func(s *TrackSegment) { s.PermanentlySlow = true },
		"features":             func(s *TrackSegment) { s.Features = []TrackFeature{{Kind: TrackFeatureWeiche, Point: geo.Point2D{}}} },
		"strassenbahn":         func(s *TrackSegment) { s.Operations[0].FzComposition = []FzCount{{Fz: 21, Count: 1}} },
		"no movements":         func(s *TrackSegment) { s.Operations = nil },
		"negative movements":   func(s *TrackSegment) { s.Operations[0].TrainsPerHourDay = -1 },
		"unknown fz":           func(s *TrackSegment) { s.Operations[0].FzComposition = []FzCount{{Fz: 11, Count: 1}} },
		"no composition":       func(s *TrackSegment) { s.Operations[0].FzComposition = nil },
		"speed_kph not finite": func(s *TrackSegment) { s.Operations[0].SpeedKPH = math.NaN() },
	}

	for name, mutate := range refused {
		segment := rangierTrack()
		mutate(&segment)

		if err := segment.Validate(); err == nil {
			t.Errorf("%s: a yard track was accepted", name)
		}
	}

	// A Zugart's operation, as NewTrainOperationFromZugart builds it, carries
	// the Zugart's speed. With it taken off, the movement computes.
	op, err := NewTrainOperationFromZugart("Gueterzug-V-Lok", 2, 1)
	if err != nil {
		t.Fatal(err)
	}

	segment := rangierTrack()
	segment.Operations = []TrainOperation{*op}

	err = segment.Validate()
	if err == nil || !strings.Contains(err.Error(), "70 km/h") {
		t.Fatalf("a Zugart's speed on a yard track: %v, want a refusal naming 70 km/h", err)
	}

	segment.Operations[0].SpeedKPH = 0
	if err := segment.Validate(); err != nil {
		t.Fatalf("a yard track without a speed: %v", err)
	}
}

// TestRangierMovementKeepsTrackCorrections applies a bridge (K_Br, Tabelle 9)
// and a Fahrbahnart (c1, Tabelle 7) to a yard track as to a Strecke: they are
// not about speed.
func TestRangierMovementKeepsTrackCorrections(t *testing.T) {
	t.Parallel()

	plain := rangierTrack()
	bridge := rangierTrack()
	bridge.BridgeType = 1

	op := plain.Operations[0]

	a, err := normativeEmission(speedZonePart{segment: plain}, op, periodDay)
	if err != nil {
		t.Fatal(err)
	}

	b, err := normativeEmission(speedZonePart{segment: bridge}, op, periodDay)
	if err != nil {
		t.Fatal(err)
	}

	// Rolling noise dominates Höhenbereich 1 at 500 Hz, so K_Br raises it by
	// nearly its own amount; Höhenbereich 2 (an aggregate) keeps its level.
	kBr := BridgeCorrectionTable[0].KBr
	if got := b.PerHeight[1][3] - a.PerHeight[1][3]; !(got > kBr-1 && got <= kBr) {
		t.Fatalf("K_Br moved Höhenbereich 1 by %v dB, want nearly %v", got, kBr)
	}

	if b.PerHeight[2] != a.PerHeight[2] {
		t.Fatalf("K_Br moved the aggregate at Höhenbereich 2: %v against %v", b.PerHeight[2], a.PerHeight[2])
	}
}

// TestRangierMovementHasNoDirectivity turns the 10 m yard track from
// broadside to end-on: a Strecke would lose 8.3 dB, a yard movement nothing.
func TestRangierMovementHasNoDirectivity(t *testing.T) {
	t.Parallel()

	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 30}, HeightM: 4}
	broadside := rangierTrack()
	endOn := rangierTrack()
	endOn.TrackCenterline = []geo.Point2D{{Y: -5}, {Y: 5}}

	a := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{broadside}})
	b := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{endOn}})

	if a.LpAeqDayRangier != b.LpAeqDayRangier || a.LpAeqNightRangier != b.LpAeqNightRangier {
		t.Fatalf("turning the yard track moved the level: %v against %v", a.LpAeqDayRangier, b.LpAeqDayRangier)
	}
}

// TestRangierMovementBarrierUsesC2Of20 shields the yard track with a wall: its
// level is the Strecke chain's with C₂ = 20 rather than 40, so it differs from
// the same track computed as a Strecke class.
func TestRangierMovementBarrierUsesC2Of20(t *testing.T) {
	t.Parallel()

	track := rangierTrack()
	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 50}, HeightM: 3.5}
	barrier := BarrierSegment{A: geo.Point2D{X: -30, Y: 25}, B: geo.Point2D{X: 30, Y: 25}, TopHeightM: 6}
	scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{barrier}}

	levels := rangierLevels(t, receiver, scene)

	emission, err := normativeEmission(speedZonePart{segment: track}, track.Operations[0], periodDay)
	if err != nil {
		t.Fatal(err)
	}

	walk := func(class sourceClass) float64 {
		src := streckeWalked(emission, track.TrackCenterline, 0, 0)
		src.class = class

		return normativeLineSourceLpAeqWithBarriers(&src, receiver, scene.Barriers, nil, nil)
	}

	assertNear(t, "C₂ = 20", levels.LpAeqDayRangier, walk(rangierClass), 1e-9)

	if strecke := walk(streckeClass); math.Abs(strecke-levels.LpAeqDayRangier) < 0.5 {
		t.Fatalf("the case does not tell C₂ = 20 from 40: %v against %v", levels.LpAeqDayRangier, strecke)
	}
}

// TestRangierMovementAndStreckeShares computes a Strecke and a yard track
// together: the Strecke share is bit for bit what the Strecke computes alone,
// the yard share what the yard track does, and the totals are Gl. 35/36.
func TestRangierMovementAndStreckeShares(t *testing.T) {
	t.Parallel()

	strecke, receiver := testScene(t, 0)
	receiver.Point = geo.Point2D{X: 0, Y: 60}

	yard := rangierTrack()
	yard.TrackCenterline = []geo.Point2D{{X: -200, Y: 20}, {X: 200, Y: 20}}

	alone := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{strecke}})
	yardAlone := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{yard}})
	both := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{yard, strecke}})

	if both.LpAeqDayStrecke != alone.LpAeqDay || both.LpAeqNightStrecke != alone.LpAeqNight {
		t.Fatalf("the Strecke share moved: %+v against %+v", both, alone)
	}

	if both.LpAeqDayRangier != yardAlone.LpAeqDay || both.LpAeqNightRangier != yardAlone.LpAeqNight {
		t.Fatalf("the yard share moved: %+v against %+v", both, yardAlone)
	}

	assertNear(t, "L_r,Tag", both.LrDay, energetic(yardAlone.LpAeqDay, alone.LpAeqDay), 1e-12)
	assertNear(t, "L_r,Nacht", both.LrNight, energetic(yardAlone.LpAeqNight, alone.LpAeqNight), 1e-12)

	if math.Abs(yardAlone.LpAeqDay-alone.LpAeqDay) > 15 {
		t.Fatalf("one share swamps the other: yard %v, Strecke %v", yardAlone.LpAeqDay, alone.LpAeqDay)
	}
}

// TestAbdrueckenSoundPowerByHand is Gl. 1 and Gl. 2 for the pushing loco:
// Beiblatt 1 Fz 8 at the given 10 km/h, Höhenbereich 2 only — the aggregate
// (m = 8) and the drive (m = 10) — and n the pushing operations per hour.
// Fz 7 has no drive at Höhenbereich 2, so only its aggregate counts. Rolling
// noise (m = 1, 2), the drive at the rail (m = 11) and the aerodynamic m = 6
// do not.
func TestAbdrueckenSoundPowerByHand(t *testing.T) {
	t.Parallel()

	vLok := abdrueckenSource()
	if err := vLok.Validate(); err != nil {
		t.Fatal(err)
	}

	want := gl2(
		10,
		beiblatt1Term{60, BeiblattSpectrum{-44, -17, -10, -5, -5, -7, -13, -20}, bAggregate, 6}, // m = 8
		beiblatt1Term{47, BeiblattSpectrum{-12, -5, -4, -8, -12, -20, -30, -30}, bDrive, 6},     // m = 10
	)

	got := vLok.SoundPower(6)
	for f := range want {
		assertNear(t, "Fz 8", got[f], want[f], 1e-9)
	}

	eLok := vLok
	eLok.Fz = 7
	eLok.SpeedKPH = 5

	want = gl2(5, beiblatt1Term{61, BeiblattSpectrum{-28, -19, -6, -4, -6, -10, -14, -23}, bAggregate, 6})

	got = eLok.SoundPower(6)
	for f := range want {
		assertNear(t, "Fz 7", got[f], want[f], 1e-9)
	}
}

// TestAbdrueckenFreeFieldByHand walks the Abdrücken path: a 10 m line at
// h_s = 4 m, no D_I, into the Rangier share.
func TestAbdrueckenFreeFieldByHand(t *testing.T) {
	t.Parallel()

	source := abdrueckenSource()
	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 30}, HeightM: 2}

	levels := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{source}})

	hand := func(n float64) float64 {
		lw := gl2(
			10,
			beiblatt1Term{60, BeiblattSpectrum{-44, -17, -10, -5, -5, -7, -13, -20}, bAggregate, n},
			beiblatt1Term{47, BeiblattSpectrum{-12, -5, -4, -8, -12, -20, -30, -30}, bDrive, n},
		)

		return rangierHand{dpM: 30, sourceHeightM: 4, receiverHeightM: 2}.level(plus(lw, 10))
	}

	assertNear(t, "day", levels.LpAeqDayRangier, hand(6), 1e-9)
	assertNear(t, "night", levels.LpAeqNightRangier, hand(2), 1e-9)

	if !math.IsInf(levels.LpAeqDayStrecke, -1) {
		t.Fatalf("Abdrücken counted into the Strecke share: %+v", levels)
	}

	endOn := source
	endOn.Geometry = []geo.Point2D{{Y: -5}, {Y: 5}}

	turned := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{endOn}})
	if turned.LpAeqDayRangier != levels.LpAeqDayRangier {
		t.Fatalf("turning the Abdrücken path moved the level: %v against %v", turned.LpAeqDayRangier, levels.LpAeqDayRangier)
	}
}

// TestAbdrueckenNeedsItsSpeedAndAPushingLoco pins the owner's decision: the
// Abdrück speed is an input, and there is no default for it. Tabelle 10 says
// Fz 7 or 8.
func TestAbdrueckenNeedsItsSpeedAndAPushingLoco(t *testing.T) {
	t.Parallel()

	refused := map[string]func(*RangierSource){
		"no speed":          func(s *RangierSource) { s.SpeedKPH = 0 },
		"negative speed":    func(s *RangierSource) { s.SpeedKPH = -5 },
		"NaN speed":         func(s *RangierSource) { s.SpeedKPH = math.NaN() },
		"infinite speed":    func(s *RangierSource) { s.SpeedKPH = math.Inf(1) },
		"no fz":             func(s *RangierSource) { s.Fz = 0 },
		"fz 10":             func(s *RangierSource) { s.Fz = 10 },
		"fz 6":              func(s *RangierSource) { s.Fz = 6 },
		"a point":           func(s *RangierSource) { s.Geometry = []geo.Point2D{{}} },
		"friction modifier": func(s *RangierSource) { s.FrictionModifier = true },
	}

	for name, mutate := range refused {
		source := abdrueckenSource()
		mutate(&source)

		if err := source.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	source := abdrueckenSource()
	source.SpeedKPH = 0

	err := source.Validate()
	if err == nil || !strings.Contains(err.Error(), "speed_kph") {
		t.Fatalf("Abdrücken without a speed: %v, want a refusal naming speed_kph", err)
	}

	// Only Abdrücken takes a loco and a speed.
	curve := RangierSource{
		ID: "c", Kind: RangierKurvenfahrgeraeusch, Geometry: []geo.Point2D{{}, {X: 10}},
		Fz: 8,
	}
	if err := curve.Validate(); err == nil {
		t.Error("fz on a Kurvenfahrgeräusch accepted")
	}

	curve.Fz, curve.SpeedKPH = 0, 10
	if err := curve.Validate(); err == nil {
		t.Error("speed_kph on a Kurvenfahrgeräusch accepted")
	}
}

// TestAbdrueckenSpeedIsNoted makes the speed the run computed with visible to
// the caller, so the run log can name it.
func TestAbdrueckenSpeedIsNoted(t *testing.T) {
	t.Parallel()

	scene := NormativeScene{RangierSources: []RangierSource{abdrueckenSource()}}

	notes := scene.RangierNotes()
	if len(notes) != 1 || notes[0].Code != RangierNoteAbdrueckenSpeed || notes[0].SourceID != "ab1" ||
		!strings.Contains(notes[0].Message, "10 km/h") || !strings.Contains(notes[0].Message, "Fz 8") {
		t.Fatalf("notes %+v, want the Abdrück speed and the loco", notes)
	}
}

// TestLowNoiseWallBesideAYardMovementTrack lowers a low wall beside a yard
// movement track: its axis is a Gleisachse with movements on it, as a
// Strecke's is.
func TestLowNoiseWallBesideAYardMovementTrack(t *testing.T) {
	t.Parallel()

	track := rangierTrack()
	track.TrackCenterline = []geo.Point2D{{X: -300}, {X: 300}}

	scene := NormativeScene{Segments: []TrackSegment{track}, Barriers: []BarrierSegment{lowWall(1.5, 0.8)}}.withLowNoiseWalls()

	if got, want := scene.Barriers[0].TopHeightM, reducedTop(0.8, aboveRail(0, 0.8, 0)); got != want {
		t.Fatalf("low wall beside a yard track: top %v, want %v", got, want)
	}
}

// TestLowNoiseWallBesideBeiblatt3SourcesKeepsItsHeight leaves a low wall
// beside a Beiblatt 3 line source, and beside an Abdrücken path, as it is
// built: neither is a Gleisachse the rule measures from. A Strecke 50 m off is
// the nearest axis, and it is too far.
func TestLowNoiseWallBesideBeiblatt3SourcesKeepsItsHeight(t *testing.T) {
	t.Parallel()

	far := lowWallTrack(t, "far", 0)
	far.TrackCenterline = []geo.Point2D{{X: -300, Y: 50}, {X: 300, Y: 50}}

	curve := RangierSource{
		ID: "c", Kind: RangierKurvenfahrgeraeusch,
		Geometry: []geo.Point2D{{X: -300}, {X: 300}}, EventsPerHourDay: 10,
	}
	push := abdrueckenSource()
	push.Geometry = []geo.Point2D{{X: -300}, {X: 300}}

	for _, source := range []RangierSource{curve, push} {
		for _, segments := range [][]TrackSegment{nil, {far}} {
			scene := NormativeScene{
				Segments:       segments,
				RangierSources: []RangierSource{source},
				Barriers:       []BarrierSegment{lowWall(1.5, 0.8)},
			}.withLowNoiseWalls()

			if got := scene.Barriers[0].TopHeightM; got != 0.8 {
				t.Fatalf("low wall beside %s (%d tracks): top %v, want 0.8 as built", source.Kind, len(segments), got)
			}
		}
	}
}

// TestRangierMovementUnitsAreTheWalk pins the estimate's kernel to the run for
// a scene with a Strecke, a yard track and an Abdrücken path: its units,
// summed as the walk sums them, give the walk's sums to the bit.
func TestRangierMovementUnitsAreTheWalk(t *testing.T) {
	t.Parallel()

	segment, receiver := testScene(t, 0)
	yard := rangierTrack()
	yard.TrackCenterline = []geo.Point2D{{X: -40, Y: 20}, {X: 40, Y: 20}}
	push := abdrueckenSource()
	push.Geometry = []geo.Point2D{{X: -30, Y: 40}, {X: 30, Y: 40}}

	scene := NormativeScene{Segments: []TrackSegment{segment, yard}, RangierSources: []RangierSource{push}}
	receivers := []ReceiverInput{receiver}

	parts, err := refuseNormative(receivers, scene)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newNormativeKernel(receivers, scene, parts)
	if got := kernel.Units(0); got != 2*(2+1) {
		t.Fatalf("units %d, want 6", got)
	}

	want, err := walkNormativeReceiver(t.Context(), receiver, scene)
	if err != nil {
		t.Fatal(err)
	}

	walker := kernel.newWalker()
	walker.Begin(0)

	for u := range kernel.Units(0) {
		walker.addUnit(u)
	}

	for _, p := range [2]normativePeriod{periodDay, periodNight} {
		if walker.sums.strecke[p].Sum() != want.strecke[p].Sum() || walker.sums.rangier[p].Sum() != want.rangier[p].Sum() {
			t.Fatalf("period %d: units sum to %v / %v, the walk to %v / %v", p,
				walker.sums.strecke[p].Sum(), walker.sums.rangier[p].Sum(), want.strecke[p].Sum(), want.rangier[p].Sum())
		}
	}

	// The yard track and the push path both carry energy into the yard share.
	yardOnly, err := walkNormativeReceiver(t.Context(), receiver, NormativeScene{Segments: []TrackSegment{yard}})
	if err != nil {
		t.Fatal(err)
	}

	if !(yardOnly.rangier[periodDay].Sum() > 0) || !(want.rangier[periodDay].Sum() > yardOnly.rangier[periodDay].Sum()) {
		t.Fatal("the yard track or the push path collected no energy: the comparison proves nothing")
	}

	if got := kernel.estimateCounts()["subsegments"]; got != subsegmentCount(segment.TrackCenterline, false)+8+6 {
		t.Fatalf("estimate counts %d subsegments", got)
	}
}
