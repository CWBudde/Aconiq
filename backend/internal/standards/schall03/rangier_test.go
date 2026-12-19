package schall03

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// These tests pin the Rangier- und Umschlagbahnhof chain (Nr. 3.3, 4.8, 4.9
// and 7) against hand calculations: Gl. 3/4 with Tabelle 11's K_L, the same
// propagation as a Strecke with C₂ = 20 and without D_I, Gl. 30 and Gl. 35/36.

// rangierBand is one octave band of the hand calculation: the source's level in
// that band and what the path takes from it, all written out from the
// equations rather than from the package's helpers.
type rangierHand struct {
	dpM, sourceHeightM, receiverHeightM float64
	groundOffsetM                       float64
	dRho                                float64
	abar                                BeiblattSpectrum
}

// level is 10·lg Σ_f 10^(0.1·(L_W,f + D_ρ + D_Ω − A_div − A_atm − A_gr − A_bar)),
// one term of Gl. 30: no D_I.
func (h rangierHand) level(lw BeiblattSpectrum) float64 {
	dz := h.sourceHeightM - h.receiverHeightM
	d := math.Sqrt(h.dpM*h.dpM + dz*dz)
	dOmega := 10 * math.Log10(1+(h.dpM*h.dpM+dz*dz)/(h.dpM*h.dpM+(h.sourceHeightM+h.receiverHeightM)*(h.sourceHeightM+h.receiverHeightM)))
	aDiv := 10 * math.Log10(4*math.Pi*d*d)
	hm := max((h.sourceHeightM+h.receiverHeightM)/2-h.groundOffsetM, 0)
	aGr := max(4.8-(2*hm/d)*(17+300/d), 0)

	alpha := [8]float64{0.1, 0.4, 1.0, 1.9, 3.7, 9.7, 32.8, 117.0}

	var sum float64
	for f := range 8 {
		sum += math.Pow(10, 0.1*(lw[f]+h.dRho+dOmega-aDiv-alpha[f]*d/1000-aGr-h.abar[f]))
	}

	return 10 * math.Log10(sum)
}

// gl3 is Gl. 3 written out: L_WA + ΔL_W,f + 10·lg n + K.
func gl3(lwa float64, delta BeiblattSpectrum, n, k float64) BeiblattSpectrum {
	var out BeiblattSpectrum
	for f := range out {
		out[f] = lwa + delta[f] + 10*math.Log10(n) + k
	}

	return out
}

func rangierLevels(t *testing.T, receiver ReceiverInput, scene NormativeScene) NormativeReceiverLevels {
	t.Helper()

	levels, err := ComputeNormativeReceiverLevelsForScene(receiver, scene)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}

	return levels
}

func assertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()

	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.10f, want %.10f (tol %g)", label, got, want, tol)
	}
}

// retarderPoint is the r2 scenario: a Retarder on a Verzögerungsstrecke 50 m
// from a receiver 3.5 m above the ground, 200 events by day and 20 by night.
func retarderPoint() (RangierSource, ReceiverInput) {
	return RangierSource{
			ID:                 "ret1",
			Kind:               RangierRetarderVerzoegerung,
			Geometry:           []geo.Point2D{{X: 0, Y: 0}},
			EventsPerHourDay:   200,
			EventsPerHourNight: 20,
		}, ReceiverInput{
			ID: "r1", Point: geo.Point2D{X: 50, Y: 0}, HeightM: 3.5,
		}
}

func TestTabelle11RangierRows(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  RangierSource
		row     int
		kl      float64
		kla     float64
		withKLA bool
	}{
		{"curve", RangierSource{Kind: RangierKurvenfahrgeraeusch}, 4, 6, -3, true},
		{"zulauf", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeZulauf}, 5, 6, -3, true},
		{"talbremse ohne", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeTalbremseOhneSegmente}, 6, 6, -3, true},
		{"talbremse mit", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeTalbremseSegmente}, 6, 6, -3, true},
		{"richtung TWE", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeRichtungsgleisbremse}, 6, 6, -3, true},
		{"FEW", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeFEWTalbremse}, 6, 6, -3, true},
		{"GG", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeTalbremseGGSegmente}, 7, 3, 0, false},
		{"schalloptimiert", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeSchalloptimiert}, 7, 3, 0, false},
		{"schraube", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeSchraubenbremse}, 8, 3, 0, false},
		{"gummiwalk", RangierSource{Kind: RangierGleisbremse, Brake: RangierBrakeGummiwalk}, 0, 0, 0, false},
		{"retarder V", RangierSource{Kind: RangierRetarderVerzoegerung}, 9, 3, 0, false},
		{"retarder B", RangierSource{Kind: RangierRetarderBeharrung}, 9, 3, 0, false},
		{"retarder R", RangierSource{Kind: RangierRetarderRangieren}, 9, 3, 0, false},
		{"hemmschuh", RangierSource{Kind: RangierHemmschuhauflauf}, 10, 6, 0, false},
		{"auflauf modern", RangierSource{Kind: RangierAuflaufstoss, Technik: RangierTechnikModern}, 11, 3, 0, false},
		{"auflauf aelter", RangierSource{Kind: RangierAuflaufstoss, Technik: RangierTechnikAelter}, 12, 6, 0, false},
		{"anreissen", RangierSource{Kind: RangierAnreissenAbbremsen}, 13, 6, 0, false},
	}

	for _, c := range cases {
		got := c.source.Tabelle11()
		if got.Row != c.row || got.KL != c.kl || got.KLA != c.kla || got.HasKLA != c.withKLA {
			t.Errorf("%s: Tabelle 11 %+v, want row %d K_L %v K_LA %v (%v)", c.name, got, c.row, c.kl, c.kla, c.withKLA)
		}
	}
}

// TestRangierEmissionIsGl3WithKL checks Gl. 3 and Gl. 4 with Tabelle 11's K_L,
// the K_LA of a friction modifier, the Schraubenbremse's elements and the
// retarders per metre.
func TestRangierEmissionIsGl3WithKL(t *testing.T) {
	t.Parallel()

	screw := RangierSource{
		ID: "s", Kind: RangierGleisbremse, Brake: RangierBrakeSchraubenbremse, BrakeElements: 3,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 10,
	}
	beharrung := RangierSource{
		ID: "b", Kind: RangierRetarderBeharrung, RetardersPerM: 0.5,
		Geometry: []geo.Point2D{{}, {X: 100}}, EventsPerHourDay: 40,
	}
	zulauf := RangierSource{
		ID: "z", Kind: RangierGleisbremse, Brake: RangierBrakeZulauf, FrictionModifier: true,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 100,
	}
	curve := RangierSource{
		ID: "c", Kind: RangierKurvenfahrgeraeusch,
		Geometry: []geo.Point2D{{}, {X: 50}}, EventsPerHourDay: 200,
	}

	cases := []struct {
		source RangierSource
		want   BeiblattSpectrum
	}{
		{screw, gl3(72+10*math.Log10(3), BeiblattSpectrum{-29, -21, -9, -10, -8, -4, -9, -13}, 10, 3)},
		{beharrung, gl3(62+10*math.Log10(0.5), BeiblattSpectrum{-28, -23, -16, -12, -9, -3, -8, -14}, 40, 3)},
		{zulauf, gl3(110, BeiblattSpectrum{-56, -50, -42, -32, -24, -13, -1, -12}, 100, 6-3)},
		{curve, gl3(69, BeiblattSpectrum{-27, -19, -12, -10, -8, -5, -6, -8}, 200, 6)},
	}

	for _, c := range cases {
		if err := c.source.Validate(); err != nil {
			t.Fatalf("%s: %v", c.source.ID, err)
		}

		got := c.source.SoundPower(c.source.EventsPerHourDay)
		for f := range got {
			assertNear(t, c.source.ID, got[f], c.want[f], 1e-9)
		}
	}
}

func TestRangierFrictionModifierOnlyWhereTabelle11GivesKLA(t *testing.T) {
	t.Parallel()

	refused := []RangierSource{
		{ID: "a", Kind: RangierHemmschuhauflauf, Geometry: []geo.Point2D{{}}, FrictionModifier: true},
		{ID: "b", Kind: RangierRetarderVerzoegerung, Geometry: []geo.Point2D{{}}, FrictionModifier: true},
		{ID: "c", Kind: RangierGleisbremse, Brake: RangierBrakeGummiwalk, Geometry: []geo.Point2D{{}}, FrictionModifier: true},
		{ID: "d", Kind: RangierGleisbremse, Brake: RangierBrakeSchalloptimiert, Geometry: []geo.Point2D{{}}, FrictionModifier: true},
		{ID: "e", Kind: RangierAnreissenAbbremsen, Geometry: []geo.Point2D{{}, {X: 10}}, FrictionModifier: true},
	}

	for _, s := range refused {
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), "K_LA") {
			t.Errorf("%s (%s): friction modifier accepted (%v)", s.ID, s.Kind, err)
		}
	}

	curve := RangierSource{ID: "c", Kind: RangierKurvenfahrgeraeusch, Geometry: []geo.Point2D{{}, {X: 10}}, FrictionModifier: true}
	if err := curve.Validate(); err != nil {
		t.Fatalf("curve with friction modifier refused: %v", err)
	}

	plain := curve
	plain.FrictionModifier = false

	assertNear(t, "K_LA", curve.SoundPower(1)[3], plain.SoundPower(1)[3]-3, 1e-12)
}

// TestRangierGapsAreNotedNotSilent pins the two owner decisions: the
// Gummiwalkbremse has no Tabelle 11 row and gets K_L = 0, and Anreißen und
// Abbremsen keeps Beiblatt 3's 75 dB unscaled. Both say so.
func TestRangierGapsAreNotedNotSilent(t *testing.T) {
	t.Parallel()

	gummi := RangierSource{
		ID: "g", Kind: RangierGleisbremse, Brake: RangierBrakeGummiwalk,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 10,
	}
	anreissen := RangierSource{
		ID: "a", Kind: RangierAnreissenAbbremsen,
		Geometry: []geo.Point2D{{}, {X: 400}}, EventsPerHourDay: 2,
	}
	hemmschuh := RangierSource{ID: "h", Kind: RangierHemmschuhauflauf, Geometry: []geo.Point2D{{}}, EventsPerHourDay: 1}

	want := gl3(83, BeiblattSpectrum{-28, -18, -12, -7, -6, -7, -8, -11}, 10, 0)
	if got := gummi.SoundPower(10); got != want {
		t.Fatalf("Gummiwalkbremse: %v, want %v (K_L = 0)", got, want)
	}

	if got, want := anreissen.SoundPower(2)[0], 75-26+10*math.Log10(2)+6; got != want {
		t.Fatalf("Anreißen: %v, want %v (75 dB unscaled, K_L 6)", got, want)
	}

	scene := NormativeScene{RangierSources: []RangierSource{hemmschuh, gummi, anreissen}}

	notes := scene.RangierNotes()
	codes := make([]string, 0, len(notes))

	for _, n := range notes {
		codes = append(codes, n.SourceID+":"+n.Code)
		if n.Message == "" {
			t.Errorf("note %s has no message", n.Code)
		}
	}

	wantCodes := []string{"g:" + RangierNoteGummiwalkNoKL, "a:" + RangierNoteAnreissenUnscaled}
	if !slices.Equal(codes, wantCodes) {
		t.Fatalf("notes %v, want %v", codes, wantCodes)
	}
}

func TestRangierSourceValidation(t *testing.T) {
	t.Parallel()

	point := []geo.Point2D{{}}
	line := []geo.Point2D{{}, {X: 10}}

	refused := map[string]RangierSource{
		"no id":                {Kind: RangierHemmschuhauflauf, Geometry: point},
		"unknown kind":         {ID: "x", Kind: "lokomotive", Geometry: point},
		"point kind on a line": {ID: "x", Kind: RangierHemmschuhauflauf, Geometry: line},
		"line kind on a point": {ID: "x", Kind: RangierKurvenfahrgeraeusch, Geometry: point},
		"zero-length line":     {ID: "x", Kind: RangierKurvenfahrgeraeusch, Geometry: []geo.Point2D{{}, {}}},
		"no brake":             {ID: "x", Kind: RangierGleisbremse, Geometry: point},
		"unknown brake":        {ID: "x", Kind: RangierGleisbremse, Brake: "magnetschiene", Geometry: point},
		"brake elsewhere":      {ID: "x", Kind: RangierHemmschuhauflauf, Brake: RangierBrakeZulauf, Geometry: point},
		"screw no elements":    {ID: "x", Kind: RangierGleisbremse, Brake: RangierBrakeSchraubenbremse, Geometry: point},
		"elements elsewhere":   {ID: "x", Kind: RangierGleisbremse, Brake: RangierBrakeZulauf, BrakeElements: 2, Geometry: point},
		"no retarders":         {ID: "x", Kind: RangierRetarderBeharrung, Geometry: line},
		"retarders elsewhere":  {ID: "x", Kind: RangierRetarderVerzoegerung, RetardersPerM: 1, Geometry: point},
		"no technik":           {ID: "x", Kind: RangierAuflaufstoss, Geometry: point},
		"technik elsewhere":    {ID: "x", Kind: RangierHemmschuhauflauf, Technik: RangierTechnikModern, Geometry: point},
		"negative events":      {ID: "x", Kind: RangierHemmschuhauflauf, Geometry: point, EventsPerHourNight: -1},
		"NaN events":           {ID: "x", Kind: RangierHemmschuhauflauf, Geometry: point, EventsPerHourDay: math.NaN()},
		"water out of range":   {ID: "x", Kind: RangierHemmschuhauflauf, Geometry: point, WaterBodyFractionW: 1.5},
		"not finite elevation": {ID: "x", Kind: RangierHemmschuhauflauf, Geometry: point, ElevationM: math.Inf(1)},
	}

	for name, s := range refused {
		if err := s.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	// The scene names the source it refuses.
	_, err := ComputeNormativeReceiverLevelsForScene(
		ReceiverInput{ID: "r", Point: geo.Point2D{X: 10}, HeightM: 4},
		NormativeScene{RangierSources: []RangierSource{refused["no brake"]}},
	)
	if err == nil || !strings.Contains(err.Error(), "rangier_source[0]") {
		t.Fatalf("scene accepted a broken source or did not name it: %v", err)
	}

	// A scene with nothing in it is still refused.
	_, err = ComputeNormativeReceiverLevelsForScene(ReceiverInput{ID: "r", Point: geo.Point2D{X: 10}, HeightM: 4}, NormativeScene{})
	if err == nil {
		t.Fatal("an empty scene computed")
	}
}

// TestRangierPointSourceFreeFieldByHand is the r2 scenario, now on the scene
// chain: Gl. 3 with K_L = 3 (Tabelle 11 Zeile 9), D_Ω, A_div, A_atm and A_gr
// over flat ground, no D_I. A yard-only scene computes, and its Strecke share
// is silent.
func TestRangierPointSourceFreeFieldByHand(t *testing.T) {
	t.Parallel()

	source, receiver := retarderPoint()
	levels := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{source}})

	delta := BeiblattSpectrum{-11, -15, -15, -16, -9, -5, -8, -15}
	hand := rangierHand{dpM: 50, receiverHeightM: 3.5}

	assertNear(t, "day", levels.LpAeqDayRangier, hand.level(gl3(90, delta, 200, 3)), 1e-9)
	assertNear(t, "night", levels.LpAeqNightRangier, hand.level(gl3(90, delta, 20, 3)), 1e-9)

	if !math.IsInf(levels.LpAeqDayStrecke, -1) || !math.IsInf(levels.LpAeqNightStrecke, -1) {
		t.Fatalf("a yard-only scene has a Strecke share: %+v", levels)
	}

	if levels.LpAeqDay != levels.LpAeqDayRangier || levels.LrDay != levels.LpAeqDayRangier || levels.LrNight != levels.LpAeqNightRangier {
		t.Fatalf("yard-only totals differ from the yard share: %+v", levels)
	}

	// Before Tabelle 11 reached the chain, this scenario computed 66.2009 dB.
	assertNear(t, "r2", levels.LpAeqDayRangier, 69.2009, 5e-5)
}

// TestRangierBarrierUsesC2Of20 puts a 20 m wall halfway between a Gleisbremse
// and the receiver and computes the three ways — over the top (Gl. 19, D_z
// limited to 20 dB) and round either end (Gl. 18) — by hand, with C₂ = 20
// (Nr. 6.5, flächenhafte Bahnanlagen). C₂ = 40 gives another level.
func TestRangierBarrierUsesC2Of20(t *testing.T) {
	t.Parallel()

	source := RangierSource{
		ID: "b", Kind: RangierGleisbremse, Brake: RangierBrakeZulauf,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 50, EventsPerHourNight: 5,
	}
	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{X: 50}, HeightM: 3.5}
	barrier := BarrierSegment{A: geo.Point2D{X: 25, Y: -10}, B: geo.Point2D{X: 25, Y: 10}, TopHeightM: 3}

	levels := rangierLevels(t, receiver, NormativeScene{
		RangierSources: []RangierSource{source},
		Barriers:       []BarrierSegment{barrier},
	})

	hr := 3.5
	d := math.Sqrt(50*50 + hr*hr)
	hm := hr / 2
	aGr := max(4.8-(2*hm/d)*(17+300/d), 0)

	kmetOf := func(ds, dr, z float64) float64 { return math.Exp(-1.0 / 2000 * math.Sqrt(ds*dr*d/(2*z))) }

	// Over the top: one edge 25 m from either end, 3 m high.
	topDs, topDr := math.Hypot(25, 3), math.Hypot(25, hr-3)
	topZ := topDs + topDr - d

	// Round an end: 10 m aside, the way climbing evenly to 1.75 m there.
	planM := math.Hypot(25, 10)
	sideDs, sideDr := math.Hypot(planM, hr/2), math.Hypot(planM, hr/2)
	sideZ := sideDs + sideDr - d

	abarFor := func(c2 float64) BeiblattSpectrum {
		var abar BeiblattSpectrum

		for f, fm := range BeiblattOctaveBandFrequencies {
			lambda := 340 / fm
			top := min(10*math.Log10(3+c2/lambda*topZ*kmetOf(topDs, topDr, topZ)), 20)
			side := 10 * math.Log10(3+c2/lambda*sideZ*kmetOf(sideDs, sideDr, sideZ))
			passed := math.Pow(10, -0.1*max(top-aGr, 0)) + 2*math.Pow(10, -0.1*side)
			abar[f] = max(-10*math.Log10(passed), 0)
		}

		return abar
	}

	lw := gl3(110, BeiblattSpectrum{-56, -50, -42, -32, -24, -13, -1, -12}, 50, 6)
	want20 := rangierHand{dpM: 50, receiverHeightM: hr, abar: abarFor(20)}.level(lw)
	want40 := rangierHand{dpM: 50, receiverHeightM: hr, abar: abarFor(40)}.level(lw)

	assertNear(t, "C2 = 20", levels.LpAeqDayRangier, want20, 1e-9)

	if math.Abs(want20-want40) < 0.5 {
		t.Fatalf("the case does not tell C2 = 20 from 40: %v against %v", want20, want40)
	}
}

// TestRangierLineSourceHasNoDirectivity turns a 10 m yard line, one
// Teilstück, from broadside to the receiver to end-on. A Strecke loses
// D_I(90°) − D_I(0°) = 8.3 dB that way; a yard source loses nothing, because
// the midpoint and so every distance stays where it was.
func TestRangierLineSourceHasNoDirectivity(t *testing.T) {
	t.Parallel()

	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 30}, HeightM: 4}
	broadside := RangierSource{
		ID: "c", Kind: RangierKurvenfahrgeraeusch,
		Geometry: []geo.Point2D{{X: -5}, {X: 5}}, EventsPerHourDay: 100, EventsPerHourNight: 10,
	}
	endOn := broadside
	endOn.Geometry = []geo.Point2D{{Y: -5}, {Y: 5}}

	a := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{broadside}})
	b := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{endOn}})

	if a.LpAeqDayRangier != b.LpAeqDayRangier || a.LpAeqNightRangier != b.LpAeqNightRangier {
		t.Fatalf("turning the line moved the level: %v against %v", a.LpAeqDayRangier, b.LpAeqDayRangier)
	}

	// Gl. 4 and Gl. 6: one 10 m Teilstück is a point source of L_W' + 10·lg 10.
	lw := gl3(69+10, BeiblattSpectrum{-27, -19, -12, -10, -8, -5, -6, -8}, 100, 6)
	assertNear(t, "broadside", a.LpAeqDayRangier, rangierHand{dpM: 30, receiverHeightM: 4}.level(lw), 1e-9)
}

// TestRangierGl30SumsTheSources puts two sources in one scene: their yard share
// is the energetic sum of each alone.
func TestRangierGl30SumsTheSources(t *testing.T) {
	t.Parallel()

	first, receiver := retarderPoint()
	second := RangierSource{
		ID: "h", Kind: RangierHemmschuhauflauf,
		Geometry: []geo.Point2D{{X: 20, Y: 40}}, EventsPerHourDay: 30, EventsPerHourNight: 3,
	}

	one := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{first}})
	two := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{second}})
	both := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{first, second}})

	sum := func(a, b float64) float64 { return 10 * math.Log10(math.Pow(10, 0.1*a)+math.Pow(10, 0.1*b)) }

	assertNear(t, "day", both.LpAeqDayRangier, sum(one.LpAeqDayRangier, two.LpAeqDayRangier), 1e-9)
	assertNear(t, "night", both.LpAeqNightRangier, sum(one.LpAeqNightRangier, two.LpAeqNightRangier), 1e-9)
}

// TestRangierAndStreckeCombineByGl35 computes a track and a yard source
// together: each share is what it computes alone, the Strecke one to the bit,
// and the totals are Gl. 35 and Gl. 36 with K_S = 0.
func TestRangierAndStreckeCombineByGl35(t *testing.T) {
	t.Parallel()

	segment, receiver := testScene(t, 0)
	receiver.Point = geo.Point2D{X: 0, Y: 60}
	yard := RangierSource{
		ID: "a", Kind: RangierAuflaufstoss, Technik: RangierTechnikAelter,
		Geometry: []geo.Point2D{{X: 30, Y: 20}}, EventsPerHourDay: 60, EventsPerHourNight: 25,
	}

	strecke := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{segment}})
	rangier := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{yard}})
	both := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{segment}, RangierSources: []RangierSource{yard}})

	if both.LpAeqDayStrecke != strecke.LpAeqDay || both.LpAeqNightStrecke != strecke.LpAeqNight {
		t.Fatalf("the Strecke share moved: %+v against %+v", both, strecke)
	}

	if both.LpAeqDayRangier != rangier.LpAeqDay || both.LpAeqNightRangier != rangier.LpAeqNight {
		t.Fatalf("the yard share moved: %+v against %+v", both, rangier)
	}

	gl35 := func(lR, lS float64) float64 { return 10 * math.Log10(math.Pow(10, 0.1*lR)+math.Pow(10, 0.1*(lS+0))) }

	assertNear(t, "L_r,Tag", both.LrDay, gl35(rangier.LpAeqDay, strecke.LpAeqDay), 1e-12)
	assertNear(t, "L_r,Nacht", both.LrNight, gl35(rangier.LpAeqNight, strecke.LpAeqNight), 1e-12)
	assertNear(t, "L_pAeq,Tag", both.LpAeqDay, both.LrDay, 1e-12)

	// Both shares carry weight here, or the test proves nothing.
	if math.Abs(rangier.LpAeqDay-strecke.LpAeqDay) > 15 {
		t.Fatalf("one share swamps the other: yard %v, Strecke %v", rangier.LpAeqDay, strecke.LpAeqDay)
	}

	// The Strecke-only scene reports the same split, with a silent yard.
	if !math.IsInf(strecke.LpAeqDayRangier, -1) || strecke.LpAeqDayStrecke != strecke.LpAeqDay || strecke.LrDay != strecke.LpAeqDay {
		t.Fatalf("Strecke-only split %+v", strecke)
	}

	// The outputs carry the split too.
	outputs, err := ComputeNormativeReceiverOutputsForScene([]ReceiverInput{receiver},
		NormativeScene{Segments: []TrackSegment{segment}, RangierSources: []RangierSource{yard}})
	if err != nil {
		t.Fatal(err)
	}

	if got := outputs[0]; got.Normative == nil || *got.Normative != both || got.Indicators.LrDay != both.LrDay {
		t.Fatalf("output %+v, want the levels %+v", got, both)
	}
}

// TestRangierTerrainMovesHm puts a yard source over a valley. The ground term
// moves h_m exactly as it does for a track (resolvePathGroundOffset), and
// since A_gr,B is the same in every band, the level moves by the change in
// A_gr,B alone.
func TestRangierTerrainMovesHm(t *testing.T) {
	t.Parallel()

	valley := profileTerrain{
		bounds: [4]float64{-100, -100, 300, 300},
		z:      func(_, y float64) float64 { return -6 * math.Sin(math.Pi*y/200) },
	}

	source := RangierSource{
		ID: "h", Kind: RangierHemmschuhauflauf,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 30, EventsPerHourNight: 3,
	}
	receiver := ReceiverInput{ID: "r", Point: geo.Point2D{Y: 200}, HeightM: 3.5}

	flat := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{source}})
	hilly := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{source}, Terrain: valley})

	offset := resolvePathGroundOffset(valley, geo.Point2D{}, receiver)
	if !(offset < -1) {
		t.Fatalf("the valley does not lower the ground under the path: %v", offset)
	}

	d := math.Hypot(200, 3.5)
	agr := func(hm float64) float64 { return max(4.8-(2*hm/d)*(17+300/d), 0) }

	assertNear(t, "valley", hilly.LpAeqDayRangier-flat.LpAeqDayRangier, agr(3.5/2)-agr(3.5/2-offset), 1e-9)

	// A track at the same place moves by the same amount.
	segment, _ := testScene(t, 0)
	segment.TrackCenterline = []geo.Point2D{{X: -5}, {X: 5}}

	trackFlat := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{segment}})
	trackHilly := rangierLevels(t, receiver, NormativeScene{Segments: []TrackSegment{segment}, Terrain: valley})

	if math.Abs((trackHilly.LpAeqDay-trackFlat.LpAeqDay)-(hilly.LpAeqDayRangier-flat.LpAeqDayRangier)) > 0.01 {
		t.Fatalf("the valley moves the track by %v and the yard source by %v",
			trackHilly.LpAeqDay-trackFlat.LpAeqDay, hilly.LpAeqDayRangier-flat.LpAeqDayRangier)
	}
}

// TestRangierReflectionOffAWall adds a hard wall 20 m beside a yard source and
// its receiver: the yard share gains the mirror source's term of Gl. 28, along
// the unfolded path, with D_ρ and without D_Ir.
func TestRangierReflectionOffAWall(t *testing.T) {
	t.Parallel()

	source, receiver := retarderPoint()
	wall := ReflectingWall{A: geo.Point2D{X: -100, Y: 20}, B: geo.Point2D{X: 150, Y: 20}, HeightM: 30, Surface: WallSurfaceHard}

	levels := rangierLevels(t, receiver, NormativeScene{RangierSources: []RangierSource{source}, Walls: []ReflectingWall{wall}})

	lw := gl3(90, BeiblattSpectrum{-11, -15, -15, -16, -9, -5, -8, -15}, 200, 3)
	direct := rangierHand{dpM: 50, receiverHeightM: 3.5}.level(lw)
	mirrored := rangierHand{dpM: math.Hypot(50, 40), receiverHeightM: 3.5, dRho: Table18AbsorptionLoss(WallSurfaceHard)}.level(lw)

	assertNear(t, "direct + mirror", levels.LpAeqDayRangier,
		10*math.Log10(math.Pow(10, 0.1*direct)+math.Pow(10, 0.1*mirrored)), 1e-9)
}

// TestRangierUnitsAreTheWalk pins the estimate's kernel to the run for a scene
// with yard sources: its units, summed as the walk sums them, give the walk's
// Strecke and yard sums to the bit.
func TestRangierUnitsAreTheWalk(t *testing.T) {
	t.Parallel()

	segment, receiver := testScene(t, 0)
	yard, _ := retarderPoint()
	curve := RangierSource{
		ID: "c", Kind: RangierKurvenfahrgeraeusch,
		Geometry: []geo.Point2D{{X: -40, Y: 20}, {X: 40, Y: 20}}, EventsPerHourDay: 100, EventsPerHourNight: 0,
	}
	scene := NormativeScene{Segments: []TrackSegment{segment}, RangierSources: []RangierSource{yard, curve}}
	receivers := []ReceiverInput{receiver}

	parts, err := refuseNormative(receivers, scene)
	if err != nil {
		t.Fatal(err)
	}

	kernel := newNormativeKernel(receivers, scene, parts)
	if got := kernel.Units(0); got != 2*(1+2) {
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

	if !(want.rangier[periodDay].Sum() > 0) || !(want.rangier[periodNight].Sum() > 0) {
		t.Fatal("the yard collected no energy: the comparison proves nothing")
	}

	if got := kernel.estimateCounts()["rangier_sources"]; got != 2 {
		t.Fatalf("estimate counts %d yard sources, want 2", got)
	}
}

// A Strecke centerline of one vertex has no length: it stays silent, as it was
// before yard point sources shared the walk. Only a Beiblatt 3 point source is
// walked as a single step.
func TestOneVertexCenterlineStaysSilent(t *testing.T) {
	t.Parallel()

	emission := &StreckeEmissionResult{PerHeight: map[int]BeiblattSpectrum{1: {90, 90, 90, 90, 90, 90, 90, 90}}}
	receiver := ReceiverInput{Point: geo.Point2D{X: 25, Y: 0}, HeightM: 4}

	got := ComputeReflectedLineSourceLpAeq(emission, []geo.Point2D{{X: 0, Y: 0}}, 0, receiver, 0, nil)
	if !math.IsInf(got, -1) {
		t.Fatalf("one-vertex centerline: got %v dB, want -Inf", got)
	}

	if n := subsegmentCount([]geo.Point2D{{X: 0, Y: 0}}, false); n != 0 {
		t.Fatalf("one-vertex centerline: %d steps, want 0", n)
	}

	if n := subsegmentCount([]geo.Point2D{{X: 0, Y: 0}}, true); n != 1 {
		t.Fatalf("point source: %d steps, want 1", n)
	}
}
