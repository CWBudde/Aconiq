package schall03

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/results"
)

// These tests pin what a run over a Rangier- oder Umschlagbahnhof writes
// beside the totals: the Strecke and Rangier L_pAeq of Gl. 35/36, and the
// summary of the yard. A Strecke-only run writes what it always wrote.

var shareOrder = []string{
	IndicatorLrDay, IndicatorLrNight,
	IndicatorLpAeqDayStrecke, IndicatorLpAeqNightStrecke,
	IndicatorLpAeqDayRangier, IndicatorLpAeqNightRangier,
}

func shareTestYard() RangierSource {
	return RangierSource{
		ID: "a", Kind: RangierAuflaufstoss, Technik: RangierTechnikAelter,
		Geometry: []geo.Point2D{{X: 30, Y: 20}}, EventsPerHourDay: 60, EventsPerHourNight: 25,
	}
}

func shareTestOutputs(t *testing.T, scene NormativeScene) []ReceiverOutput {
	t.Helper()

	_, receiver := testScene(t, 0)
	receiver.Point = geo.Point2D{X: 0, Y: 60}

	outputs, err := ComputeNormativeReceiverOutputsForScene([]ReceiverInput{receiver}, scene)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}

	return outputs
}

// A scene with a yard carries the shares on its indicators, as the levels
// computed them; a Strecke-only scene carries none, so its indicators — and
// the output hash over them — keep their bytes.
func TestNormativeOutputsCarryTheSharesOnlyWithAYard(t *testing.T) {
	t.Parallel()

	segment, _ := testScene(t, 0)

	streckeOnly := shareTestOutputs(t, NormativeScene{Segments: []TrackSegment{segment}})
	if streckeOnly[0].Indicators.Shares != nil {
		t.Fatalf("a Strecke-only output carries shares: %+v", streckeOnly[0].Indicators.Shares)
	}

	payload, err := json.Marshal(streckeOnly[0].Indicators)
	if err != nil {
		t.Fatal(err)
	}

	var keys map[string]any

	err = json.Unmarshal(payload, &keys)
	if err != nil {
		t.Fatal(err)
	}

	if len(keys) != 2 {
		t.Fatalf("a Strecke-only indicator block marshals as %s; it must keep lr_day and lr_night alone", payload)
	}

	both := shareTestOutputs(t, NormativeScene{Segments: []TrackSegment{segment}, RangierSources: []RangierSource{shareTestYard()}})

	shares := both[0].Indicators.Shares
	levels := both[0].Normative

	if shares == nil || levels == nil {
		t.Fatalf("a yard output carries no shares: %+v", both[0])
	}

	want := ShareIndicators{
		LpAeqDayStrecke:   levels.LpAeqDayStrecke,
		LpAeqNightStrecke: levels.LpAeqNightStrecke,
		LpAeqDayRangier:   levels.LpAeqDayRangier,
		LpAeqNightRangier: levels.LpAeqNightRangier,
	}
	if *shares != want {
		t.Fatalf("shares %+v, want the levels' %+v", *shares, want)
	}

	values := both[0].Indicators.Values()
	for _, indicator := range shareOrder {
		if _, ok := values[indicator]; !ok {
			t.Errorf("values carry no %s: %v", indicator, values)
		}
	}

	// Gl. 35 with K_S = 0, from the values a reader of the table sees.
	gl35 := 10 * math.Log10(math.Pow(10, 0.1*values[IndicatorLpAeqDayRangier])+math.Pow(10, 0.1*values[IndicatorLpAeqDayStrecke]))
	assertNear(t, "L_r,Tag from the shares", values[IndicatorLrDay], gl35, 1e-9)
}

// A share with no contribution is written as the silence sentinel the totals
// already use, because a receiver table carries finite values only.
func TestASilentShareIsTheSilenceSentinel(t *testing.T) {
	t.Parallel()

	outputs := shareTestOutputs(t, NormativeScene{RangierSources: []RangierSource{shareTestYard()}})

	shares := outputs[0].Indicators.Shares
	if shares == nil {
		t.Fatal("a yard-only output carries no shares")
	}

	if shares.LpAeqDayStrecke != silenceDB || shares.LpAeqNightStrecke != silenceDB {
		t.Fatalf("the silent Strecke share is %+v, want %v", *shares, silenceDB)
	}

	if !(shares.LpAeqDayRangier > 0) || shares.LpAeqDayRangier != outputs[0].Indicators.LrDay {
		t.Fatalf("the yard share %v is not the total %v", shares.LpAeqDayRangier, outputs[0].Indicators.LrDay)
	}
}

func TestIndicatorOrderFollowsTheScene(t *testing.T) {
	t.Parallel()

	if got := IndicatorOrder(false); !slices.Equal(got, []string{IndicatorLrDay, IndicatorLrNight}) {
		t.Errorf("Strecke-only order %v", got)
	}

	if got := IndicatorOrder(true); !slices.Equal(got, shareOrder) {
		t.Errorf("yard order %v, want %v", got, shareOrder)
	}
}

// The bundle's receiver table carries the shares beside the totals; the
// raster keeps its two bands.
func TestExportResultBundleWritesTheSharesOfAYard(t *testing.T) {
	t.Parallel()

	segment, _ := testScene(t, 0)

	for name, testCase := range map[string]struct {
		scene     NormativeScene
		wantOrder []string
	}{
		"Strecke only": {NormativeScene{Segments: []TrackSegment{segment}}, []string{IndicatorLrDay, IndicatorLrNight}},
		"with a yard":  {NormativeScene{Segments: []TrackSegment{segment}, RangierSources: []RangierSource{shareTestYard()}}, shareOrder},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			outputs := shareTestOutputs(t, testCase.scene)
			dir := t.TempDir()

			exported, err := ExportResultBundle(dir, outputs, results.GridLayout{Width: 1, Height: 1})
			if err != nil {
				t.Fatalf("export: %v", err)
			}

			table, err := results.LoadReceiverTableJSON(exported.ReceiverJSONPath)
			if err != nil {
				t.Fatalf("load table: %v", err)
			}

			if !slices.Equal(table.IndicatorOrder, testCase.wantOrder) {
				t.Errorf("indicator order %v, want %v", table.IndicatorOrder, testCase.wantOrder)
			}

			for _, indicator := range testCase.wantOrder {
				if table.Units[indicator] != results.UnitDecibel {
					t.Errorf("%s unit %q", indicator, table.Units[indicator])
				}
			}

			meta, err := os.ReadFile(exported.RasterMetaPath)
			if err != nil {
				t.Fatal(err)
			}

			var raster struct {
				BandNames []string `json:"band_names"`
			}

			err = json.Unmarshal(meta, &raster)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(raster.BandNames, []string{IndicatorLrDay, IndicatorLrNight}) {
				t.Errorf("raster bands %v; the raster keeps the totals", raster.BandNames)
			}

			if filepath.Dir(exported.RasterMetaPath) != dir {
				t.Errorf("raster written to %s", exported.RasterMetaPath)
			}
		})
	}
}

// A bundle mixing outputs with and without shares is refused: one table has
// one indicator order.
func TestExportResultBundleRefusesMixedShares(t *testing.T) {
	t.Parallel()

	shares := &ShareIndicators{}
	outputs := []ReceiverOutput{
		{Receiver: geo.PointReceiver{ID: "a", HeightM: 4}, Indicators: ReceiverIndicators{LrDay: 50, LrNight: 40, Shares: shares}},
		{Receiver: geo.PointReceiver{ID: "b", Point: geo.Point2D{X: 10}, HeightM: 4}, Indicators: ReceiverIndicators{LrDay: 50, LrNight: 40}},
	}

	_, err := ExportResultBundle(t.TempDir(), outputs, results.GridLayout{Width: 2, Height: 1})
	if err == nil {
		t.Fatal("expected a bundle mixing outputs with and without shares to be refused")
	}
}

// A yard run's provenance names the indicator order its table carries; a
// Strecke-only run's metadata does not move.
func TestResolvedProvenanceNamesTheYardIndicatorOrder(t *testing.T) {
	t.Parallel()

	if _, ok := ResolvedProvenanceMetadata(EngineNormative, false)["indicator_order"]; ok {
		t.Error("a Strecke-only run's resolved metadata overrides indicator_order")
	}

	got := ResolvedProvenanceMetadata(EngineNormative, true)["indicator_order"]
	if want := "LrDay,LrNight,LpAeqDayStrecke,LpAeqNightStrecke,LpAeqDayRangier,LpAeqNightRangier"; got != want {
		t.Errorf("indicator_order %q, want %q", got, want)
	}
}

// The summary counts the yard by kind, lists the K_L and K_LA each source is
// computed with — as SoundPower applies them — and carries the notes and the
// statement on how the chain is checked.
func TestRangierSummary(t *testing.T) {
	t.Parallel()

	curve := RangierSource{
		ID: "curve", Kind: RangierKurvenfahrgeraeusch, FrictionModifier: true,
		Geometry: []geo.Point2D{{}, {X: 100}}, EventsPerHourDay: 10, EventsPerHourNight: 5,
	}
	gummi := RangierSource{
		ID: "gummi", Kind: RangierGleisbremse, Brake: RangierBrakeGummiwalk,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 10, EventsPerHourNight: 5,
	}
	screw := RangierSource{
		ID: "screw", Kind: RangierGleisbremse, Brake: RangierBrakeSchraubenbremse, BrakeElements: 4,
		Geometry: []geo.Point2D{{}}, EventsPerHourDay: 10, EventsPerHourNight: 5,
	}
	anreissen := RangierSource{
		ID: "anreissen", Kind: RangierAnreissenAbbremsen,
		Geometry: []geo.Point2D{{}, {X: 100}}, EventsPerHourDay: 4, EventsPerHourNight: 4,
	}

	scene := NormativeScene{
		Segments:       []TrackSegment{{ID: "strecke"}, rangierTrack()},
		RangierSources: []RangierSource{curve, gummi, screw, anreissen, abdrueckenSource()},
	}

	summary := scene.RangierSummary()

	if RangierVerification != "checked by hand calculation only" || summary.Verification != RangierVerification {
		t.Errorf("verification %q", summary.Verification)
	}

	if summary.Combination == "" {
		t.Error("the summary does not say how L_r is formed")
	}

	if summary.SourceCount != 5 || summary.MovementTrackCount != 1 {
		t.Errorf("counts: %d sources, %d movement tracks", summary.SourceCount, summary.MovementTrackCount)
	}

	wantKinds := map[RangierSourceKind]int{
		RangierKurvenfahrgeraeusch: 1, RangierGleisbremse: 2, RangierAnreissenAbbremsen: 1, RangierAbdruecken: 1,
	}
	if len(summary.SourcesByKind) != len(wantKinds) {
		t.Errorf("sources by kind %v, want %v", summary.SourcesByKind, wantKinds)
	}

	for kind, want := range wantKinds {
		if summary.SourcesByKind[kind] != want {
			t.Errorf("sources by kind %v, want %v", summary.SourcesByKind, wantKinds)
		}
	}

	if !slices.Equal(summary.ShareIndicators, shareOrder[2:]) || summary.NoContributionDB != silenceDB {
		t.Errorf("share indicators %v, no contribution %v", summary.ShareIndicators, summary.NoContributionDB)
	}

	wantCorrections := []RangierCorrection{
		{SourceID: "curve", Kind: RangierKurvenfahrgeraeusch, Tabelle11Row: 4, KLDB: 6, KLADB: -3},
		{SourceID: "gummi", Kind: RangierGleisbremse},
		{SourceID: "screw", Kind: RangierGleisbremse, Tabelle11Row: 8, KLDB: 3},
		{SourceID: "anreissen", Kind: RangierAnreissenAbbremsen, Tabelle11Row: 13, KLDB: 6},
		{SourceID: "ab1", Kind: RangierAbdruecken},
	}
	if !slices.Equal(summary.Corrections, wantCorrections) {
		t.Errorf("corrections\n%+v, want\n%+v", summary.Corrections, wantCorrections)
	}

	// Each K_L and K_LA is the one SoundPower adds: a Beiblatt 3 source's
	// level moves by exactly their sum.
	for _, source := range []RangierSource{curve, screw, anreissen} {
		correction := source.AppliedCorrection()
		bare := source
		bare.FrictionModifier = false

		without := bare.beiblatt3()

		var got BeiblattSpectrum
		if source.Kind.isLine() {
			got = ComputeLineSourceLevel(without, 10, correction.KLDB+correction.KLADB)
		} else {
			got = ComputePointSourceLevel(without, 10, correction.KLDB+correction.KLADB)
		}

		if got != source.SoundPower(10) {
			t.Errorf("%s: SoundPower is not computed with K_L %v and K_LA %v", source.ID, correction.KLDB, correction.KLADB)
		}
	}

	if !slices.Equal(summary.Notes, scene.RangierNotes()) || len(summary.Notes) != 3 {
		t.Errorf("notes %+v, want the scene's %+v", summary.Notes, scene.RangierNotes())
	}

	payload, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any

	err = json.Unmarshal(payload, &decoded)
	if err != nil {
		t.Fatal(err)
	}

	notes, _ := decoded["notes"].([]any)
	if len(notes) != 3 {
		t.Fatalf("notes marshal as %v", decoded["notes"])
	}

	if first, _ := notes[0].(map[string]any); first["source_id"] != "gummi" || first["code"] != RangierNoteGummiwalkNoKL {
		t.Errorf("note marshals as %v", notes[0])
	}
}

// A yard with no notes still writes its lists, as empty ones.
func TestRangierSummaryWithoutNotesWritesEmptyLists(t *testing.T) {
	t.Parallel()

	summary := NormativeScene{Segments: []TrackSegment{rangierTrack()}}.RangierSummary()

	payload, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any

	err = json.Unmarshal(payload, &decoded)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"notes", "corrections"} {
		if list, ok := decoded[key].([]any); !ok || len(list) != 0 {
			t.Errorf("%s marshals as %v, want []", key, decoded[key])
		}
	}

	if kinds, ok := decoded["sources_by_kind"].(map[string]any); !ok || len(kinds) != 0 {
		t.Errorf("sources_by_kind marshals as %v, want {}", decoded["sources_by_kind"])
	}
}
