package bimschv16

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/results"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

func TestThresholdsForCategory(t *testing.T) {
	t.Parallel()

	cases := []struct {
		category AreaCategory
		day      int
		night    int
	}{
		{AreaHospitalsSchoolsCareHomes, 57, 47},
		{AreaResidential, 59, 49},
		{AreaMixed, 64, 54},
		{AreaCommercial, 69, 59},
	}

	for _, tc := range cases {
		got, err := ThresholdsForCategory(tc.category)
		if err != nil {
			t.Fatalf("thresholds for %s: %v", tc.category, err)
		}

		if got.Day != tc.day || got.Night != tc.night {
			t.Fatalf("%s: got %d/%d want %d/%d", tc.category, got.Day, got.Night, tc.day, tc.night)
		}
	}
}

func TestParseAreaCategory(t *testing.T) {
	t.Parallel()

	cases := map[string]AreaCategory{
		"allgemeines Wohngebiet": AreaResidential,
		"Kleinsiedlungsgebiet":   AreaResidential,
		"Mischgebiet":            AreaMixed,
		"Gewerbegebiet":          AreaCommercial,
		"Krankenhaus":            AreaHospitalsSchoolsCareHomes,
	}

	for raw, want := range cases {
		got, err := ParseAreaCategory(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}

		if got != want {
			t.Fatalf("parse %q: got %q want %q", raw, got, want)
		}
	}
}

func TestRoundForThresholdComparison(t *testing.T) {
	t.Parallel()

	if got := RoundForThresholdComparison(59.01); got != 60 {
		t.Fatalf("got %d want 60", got)
	}

	if got := RoundForThresholdComparison(59.0); got != 59 {
		t.Fatalf("got %d want 59", got)
	}
}

func TestAssessReceiverRoadOnly(t *testing.T) {
	t.Parallel()

	result, err := AssessReceiver(ReceiverInput{
		ReceiverID:   "r1",
		AreaCategory: AreaResidential,
		Road:         &PeriodLevels{Day: 58.2, Night: 48.0},
	})
	if err != nil {
		t.Fatalf("assess receiver: %v", err)
	}

	if result.EligibleForNoiseProtectionMeasures {
		t.Fatal("did not expect exceedance")
	}

	if result.Road == nil || result.Combined == nil {
		t.Fatal("expected road and combined assessments")
	}

	if result.Road.DayRounded != 59 || result.Road.NightRounded != 48 {
		t.Fatalf("unexpected rounded values: %+v", result.Road)
	}

	if !strings.Contains(result.SummaryDE, "Beurteilungspegel Straße 59/48 dB") {
		t.Fatalf("unexpected summary: %s", result.SummaryDE)
	}
}

func TestAssessReceiverCombinedRoadAndRail(t *testing.T) {
	t.Parallel()

	result, err := AssessReceiver(ReceiverInput{
		ReceiverID:   "r2",
		AreaCategory: AreaMixed,
		Road:         &PeriodLevels{Day: 61.0, Night: 51.0},
		Rail:         &PeriodLevels{Day: 61.0, Night: 51.0},
	})
	if err != nil {
		t.Fatalf("assess receiver: %v", err)
	}

	if result.Combined == nil {
		t.Fatal("expected combined assessment")
	}

	if result.Combined.DayRounded <= result.Road.DayRounded {
		t.Fatalf("expected combined day > single-source day: combined=%d road=%d", result.Combined.DayRounded, result.Road.DayRounded)
	}

	if !result.EligibleForNoiseProtectionMeasures {
		t.Fatal("expected exceedance-based eligibility")
	}

	if !strings.Contains(result.SummaryDE, "kombinierter Beurteilungspegel Straße + Schiene") {
		t.Fatalf("unexpected summary: %s", result.SummaryDE)
	}
}

func TestBuildExportEnvelope(t *testing.T) {
	t.Parallel()

	model := modelgeojson.Model{
		Features: []modelgeojson.Feature{
			{ID: "rx-1", Kind: "receiver", Properties: map[string]any{"bimschv16_area_category": "allgemeines Wohngebiet"}},
			{ID: "rx-2", Kind: "receiver", Properties: map[string]any{}},
		},
	}
	indicators := []string{rls19road.IndicatorLrDay, rls19road.IndicatorLrNight}

	table := results.ReceiverTable{
		IndicatorOrder: indicators,
		Units:          results.UniformUnits(indicators, results.UnitDecibel),
		Records: []results.ReceiverRecord{
			{ID: "rx-1", Values: map[string]float64{rls19road.IndicatorLrDay: 60.1, rls19road.IndicatorLrNight: 49.2}},
		},
	}

	envelope, err := BuildExportEnvelope(model, table, rls19road.StandardID, time.Date(2026, 3, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("build envelope: %v", err)
	}

	if envelope.AssessedCount != 1 || envelope.ExceedingCount != 1 {
		t.Fatalf("unexpected counts: %+v", envelope)
	}

	if len(envelope.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(envelope.Results))
	}

	if len(envelope.Skipped) != 1 || envelope.Skipped[0].ReceiverID != "rx-2" {
		t.Fatalf("unexpected skipped list: %+v", envelope.Skipped)
	}
}

func TestAssessReceiverSingleSourceCombinedIsUnchanged(t *testing.T) {
	t.Parallel()

	check := func(t *testing.T, input ReceiverInput, levels PeriodLevels) {
		t.Helper()

		input.ReceiverID = "r"
		input.AreaCategory = AreaResidential

		result, err := AssessReceiver(input)
		if err != nil {
			t.Fatalf("assess %+v: %v", levels, err)
		}

		single := result.Road
		if single == nil {
			single = result.Rail
		}

		if result.Combined == nil || *result.Combined != *single {
			t.Errorf("levels %+v: combined %+v, want the single source %+v", levels, result.Combined, single)
		}

		if want := single.DayExceeds || single.NightExceeds; result.EligibleForNoiseProtectionMeasures != want {
			t.Errorf("levels %+v: eligible = %t, want %t", levels, result.EligibleForNoiseProtectionMeasures, want)
		}
	}

	for level := range 121 {
		levels := PeriodLevels{Day: float64(level), Night: float64(level) - 10}

		check(t, ReceiverInput{Road: &levels}, levels)
		check(t, ReceiverInput{Rail: &levels}, levels)
	}

	silent := PeriodLevels{Day: -999, Night: -999}
	check(t, ReceiverInput{Road: &silent}, silent)
}

func TestCombineLevelsSumsTwoSources(t *testing.T) {
	t.Parallel()

	got := combineLevels(&PeriodLevels{Day: 61, Night: 50}, &PeriodLevels{Day: 61, Night: 40})

	// 61 + 10 lg 2 and 50 + 10 lg 1.1.
	if math.Abs(got.Day-64.01029995663981) > 1e-12 || math.Abs(got.Night-50.41392685158225) > 1e-12 {
		t.Fatalf("combined = %v/%v, want 64.01029995663981/50.41392685158225", got.Day, got.Night)
	}

	if combineLevels(nil, nil) != nil {
		t.Fatal("combining no level set must yield none")
	}
}

func TestEnergySumDBContract(t *testing.T) {
	t.Parallel()

	if got := energySumDB(nil); !math.IsInf(got, -1) {
		t.Errorf("empty sum = %v, want -Inf", got)
	}

	// -999 is summed as energy, not dropped as silence.
	if got, want := energySumDB([]float64{-999, -999}), -999+10*math.Log10(2); math.Abs(got-want) > 1e-9 {
		t.Errorf("sum of two -999 terms = %v, want %v", got, want)
	}

	if got := energySumDB([]float64{50, math.NaN()}); !math.IsNaN(got) {
		t.Errorf("sum with a NaN term = %v, want NaN", got)
	}

	if got := energySumDB([]float64{50, math.Inf(1)}); !math.IsInf(got, 1) {
		t.Errorf("sum with a +Inf term = %v, want +Inf", got)
	}
}
