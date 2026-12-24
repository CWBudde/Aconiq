package schall03

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/qa/golden"
	"github.com/aconiq/backend/internal/results"
)

func TestRailSourceValidate(t *testing.T) {
	t.Parallel()

	source := RailSource{
		ID: "track-1",
		TrackCenterline: []geo.Point2D{
			{X: 0, Y: 0},
			{X: 100, Y: 0},
		},
		ElevationM:      1.5,
		TrainClass:      TrainClassMixed,
		AverageSpeedKPH: 120,
		Infrastructure: RailInfrastructure{
			TractionType:        TractionElectric,
			TrackType:           TrackTypeBallasted,
			TrackForm:           TrackFormMainline,
			TrackRoughnessClass: RoughnessStandard,
			CurveRadiusM:        400,
		},
		TrafficDay:   TrafficPeriod{TrainsPerHour: 8},
		TrafficNight: TrafficPeriod{TrainsPerHour: 3},
	}

	err := source.Validate()
	if err != nil {
		t.Fatalf("validate source: %v", err)
	}
}

func TestRailSourceRejectsUnknownInfrastructureValue(t *testing.T) {
	t.Parallel()

	source := RailSource{
		ID: "track-1",
		TrackCenterline: []geo.Point2D{
			{X: 0, Y: 0},
			{X: 100, Y: 0},
		},
		TrainClass:      TrainClassMixed,
		AverageSpeedKPH: 120,
		Infrastructure: RailInfrastructure{
			TractionType:        "steam",
			TrackType:           TrackTypeBallasted,
			TrackForm:           TrackFormMainline,
			TrackRoughnessClass: RoughnessStandard,
		},
		TrafficDay:   TrafficPeriod{TrainsPerHour: 8},
		TrafficNight: TrafficPeriod{TrainsPerHour: 3},
	}

	err := source.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestReceiverInputValidate(t *testing.T) {
	t.Parallel()

	receiver := ReceiverInput{
		ID:      "r-1",
		Point:   geo.Point2D{X: 10, Y: 20},
		HeightM: 4,
	}

	err := receiver.Validate()
	if err != nil {
		t.Fatalf("validate receiver: %v", err)
	}
}

func TestEnergeticSumLevels(t *testing.T) {
	t.Parallel()

	got := EnergeticSumLevels(50, 50)

	want := 53.01029995663981
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("unexpected energetic sum: got %.12f want %.12f", got, want)
	}
}

func TestEnergeticSumLevelsNonFiniteTerms(t *testing.T) {
	t.Parallel()

	silent := math.Inf(-1)

	for name, levels := range map[string][]float64{
		"empty":    nil,
		"one -Inf": {silent},
		"all -Inf": {silent, silent, silent},
	} {
		if got := EnergeticSumLevels(levels...); !math.IsInf(got, -1) {
			t.Errorf("%s: got %v, want -Inf", name, got)
		}
	}

	for name, levels := range map[string][]float64{
		"+Inf":           {math.Inf(1)},
		"+Inf last":      {50, math.Inf(1)},
		"+Inf and -Inf":  {silent, math.Inf(1)},
		"NaN":            {math.NaN()},
		"NaN mid-series": {50, math.NaN(), 50},
	} {
		if got := EnergeticSumLevels(levels...); !math.IsNaN(got) {
			t.Errorf("%s: got %v, want NaN", name, got)
		}
	}

	if got, want := EnergeticSumLevels(silent, 50, silent), EnergeticSumLevels(50); got != want {
		t.Errorf("-Inf terms changed the sum: got %v, want %v", got, want)
	}
}

func TestSumSpectra(t *testing.T) {
	t.Parallel()

	got := SumSpectra([]OctaveSpectrum{
		{50, 40, 30, 20, 10, 0, -10, -20},
		{50, 40, 30, 20, 10, 0, -10, -20},
	})

	if math.Abs(got[0]-53.01029995663981) > 1e-9 {
		t.Fatalf("unexpected first band sum: %.12f", got[0])
	}

	if math.Abs(got[7]-(-16.989700043360187)) > 1e-9 {
		t.Fatalf("unexpected last band sum: %.12f", got[7])
	}
}

func TestDescriptorValidates(t *testing.T) {
	t.Parallel()

	err := Descriptor().Validate()
	if err != nil {
		t.Fatalf("validate descriptor: %v", err)
	}
}

// The profile lists every indicator a run of it can write: the totals, then
// the Strecke and Rangier shares a yard run writes beside them — in the order
// the receiver table carries them.
func TestDescriptorListsTheYardShares(t *testing.T) {
	t.Parallel()

	want := []string{
		IndicatorLrDay, IndicatorLrNight,
		IndicatorLpAeqDayStrecke, IndicatorLpAeqNightStrecke,
		IndicatorLpAeqDayRangier, IndicatorLpAeqNightRangier,
	}

	resolved, err := Descriptor().ResolveVersionProfile("", "")
	if err != nil {
		t.Fatalf("resolve default profile: %v", err)
	}

	if !slices.Equal(resolved.SupportedIndicators, want) {
		t.Fatalf("supported indicators %v, want %v", resolved.SupportedIndicators, want)
	}

	if !slices.Equal(resolved.SupportedIndicators, IndicatorOrder(true)) {
		t.Fatalf("supported indicators %v disagree with a yard run's order %v", resolved.SupportedIndicators, IndicatorOrder(true))
	}
}

func TestComputeReceiverOutputs(t *testing.T) {
	t.Parallel()

	outputs, err := ComputeReceiverOutputs([]geo.PointReceiver{
		{ID: "r-1", Point: geo.Point2D{X: 10, Y: 25}, HeightM: 4},
	}, []RailSource{
		{
			ID: "track-1",
			TrackCenterline: []geo.Point2D{
				{X: 0, Y: 0},
				{X: 100, Y: 0},
			},
			TrainClass:      TrainClassPassenger,
			AverageSpeedKPH: 100,
			Infrastructure: RailInfrastructure{
				TractionType:        TractionElectric,
				TrackType:           TrackTypeSlab,
				TrackForm:           TrackFormSwitches,
				TrackRoughnessClass: RoughnessStandard,
				OnBridge:            true,
				CurveRadiusM:        300,
			},
			TrafficDay:   TrafficPeriod{TrainsPerHour: 8},
			TrafficNight: TrafficPeriod{TrainsPerHour: 4},
		},
	}, DefaultPropagationConfig())
	if err != nil {
		t.Fatalf("compute receiver outputs: %v", err)
	}

	if len(outputs) != 1 {
		t.Fatalf("expected one output, got %d", len(outputs))
	}

	if outputs[0].Indicators.LrDay <= outputs[0].Indicators.LrNight {
		t.Fatalf("expected day > night, got %#v", outputs[0].Indicators)
	}
}

func TestComputeEmissionAndPropagation(t *testing.T) {
	t.Parallel()

	source := RailSource{
		ID: "track-1",
		TrackCenterline: []geo.Point2D{
			{X: -50, Y: 0},
			{X: 50, Y: 0},
		},
		TrainClass:      TrainClassFreight,
		AverageSpeedKPH: 100,
		Infrastructure: RailInfrastructure{
			TractionType:        TractionElectric,
			TrackType:           TrackTypeSlab,
			TrackForm:           TrackFormMainline,
			TrackRoughnessClass: RoughnessStandard,
			OnBridge:            false,
			CurveRadiusM:        400,
		},
		TrafficDay:   TrafficPeriod{TrainsPerHour: 12},
		TrafficNight: TrafficPeriod{TrainsPerHour: 5},
	}

	emission, err := ComputeEmission(source)
	if err != nil {
		t.Fatalf("compute emission: %v", err)
	}

	if emission.DaySpectrum.EnergeticTotal() <= emission.NightSpectrum.EnergeticTotal() {
		t.Fatal("expected day emission > night emission")
	}

	near, err := ComputeReceiverPeriodLevels(geo.Point2D{X: 0, Y: 10}, []RailSource{source}, DefaultPropagationConfig())
	if err != nil {
		t.Fatalf("compute near receiver: %v", err)
	}

	far, err := ComputeReceiverPeriodLevels(geo.Point2D{X: 0, Y: 200}, []RailSource{source}, DefaultPropagationConfig())
	if err != nil {
		t.Fatalf("compute far receiver: %v", err)
	}

	if near.LrDay <= far.LrDay {
		t.Fatalf("expected near level > far level: near=%f far=%f", near.LrDay, far.LrDay)
	}
}

func TestGoldenScenario(t *testing.T) {
	t.Parallel()

	var scenario struct {
		Sources    []RailSource        `json:"sources"`
		Receivers  []geo.PointReceiver `json:"receivers"`
		GridWidth  int                 `json:"grid_width"`
		GridHeight int                 `json:"grid_height"`
	}

	payload, err := os.ReadFile(testdataPath(t, "schall03_scenario.json"))
	if err != nil {
		t.Fatalf("read scenario: %v", err)
	}

	err = json.Unmarshal(payload, &scenario)
	if err != nil {
		t.Fatalf("decode scenario: %v", err)
	}

	outputs, err := ComputeReceiverOutputs(scenario.Receivers, scenario.Sources, DefaultPropagationConfig())
	if err != nil {
		t.Fatalf("compute outputs: %v", err)
	}

	snapshot := map[string]any{
		"receiver_count": len(outputs),
		"grid_width":     scenario.GridWidth,
		"grid_height":    scenario.GridHeight,
		"receivers":      roundedOutputs(outputs),
	}

	golden.AssertJSONSnapshot(t, testdataPath(t, "schall03_scenario.golden.json"), snapshot)
}

func TestExportResultBundle(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	exported, err := ExportResultBundle(baseDir, []ReceiverOutput{
		{
			Receiver: geo.PointReceiver{ID: "r-1", Point: geo.Point2D{X: 0, Y: 0}, HeightM: 4},
			Indicators: ReceiverIndicators{
				LrDay:   50,
				LrNight: 45,
			},
		},
	}, results.GridLayout{Width: 1, Height: 1})
	if err != nil {
		t.Fatalf("export result bundle: %v", err)
	}

	_, err = os.Stat(exported.ReceiverJSONPath)
	if err != nil {
		t.Fatalf("receiver json missing: %v", err)
	}

	payload, err := os.ReadFile(exported.ReceiverJSONPath)
	if err != nil {
		t.Fatalf("read receiver json: %v", err)
	}

	var table results.ReceiverTable

	err = json.Unmarshal(payload, &table)
	if err != nil {
		t.Fatalf("decode receiver table: %v", err)
	}

	if len(table.IndicatorOrder) != 2 || table.IndicatorOrder[0] != IndicatorLrDay {
		t.Fatalf("unexpected indicator order: %#v", table.IndicatorOrder)
	}

	if filepath.Base(exported.RasterMetaPath) != StandardID+".json" {
		t.Fatalf("unexpected raster meta path: %s", exported.RasterMetaPath)
	}
}

func TestExportGoldenSnapshot(t *testing.T) {
	t.Parallel()

	// Two receivers in a 2x1 grid, computed from an actual scenario.
	outputs, err := ComputeReceiverOutputs([]geo.PointReceiver{
		{ID: "r-near", Point: geo.Point2D{X: 0, Y: 25}, HeightM: 4},
		{ID: "r-far", Point: geo.Point2D{X: 0, Y: 100}, HeightM: 4},
	}, []RailSource{
		{
			ID: "track-1",
			TrackCenterline: []geo.Point2D{
				{X: -50, Y: 0},
				{X: 50, Y: 0},
			},
			TrainClass:      TrainClassPassenger,
			AverageSpeedKPH: 100,
			Infrastructure: RailInfrastructure{
				TractionType:        TractionElectric,
				TrackType:           TrackTypeBallasted,
				TrackForm:           TrackFormMainline,
				TrackRoughnessClass: RoughnessStandard,
			},
			TrafficDay:   TrafficPeriod{TrainsPerHour: 6},
			TrafficNight: TrafficPeriod{TrainsPerHour: 2},
		},
	}, DefaultPropagationConfig())
	if err != nil {
		t.Fatalf("compute receiver outputs: %v", err)
	}

	baseDir := t.TempDir()

	exported, err := ExportResultBundle(baseDir, outputs, results.GridLayout{Width: 2, Height: 1})
	if err != nil {
		t.Fatalf("export result bundle: %v", err)
	}

	// Golden-test the receiver JSON content.
	receiverPayload, err := os.ReadFile(exported.ReceiverJSONPath)
	if err != nil {
		t.Fatalf("read receiver json: %v", err)
	}

	var receiverTable results.ReceiverTable

	err = json.Unmarshal(receiverPayload, &receiverTable)
	if err != nil {
		t.Fatalf("decode receiver table: %v", err)
	}

	receiverSnapshot := map[string]any{
		"indicator_order": receiverTable.IndicatorOrder,
		"units":           receiverTable.Units,
		"records":         roundedRecords(receiverTable.Records),
	}

	golden.AssertJSONSnapshot(t, testdataPath(t, "export_receivers.golden.json"), receiverSnapshot)

	// Golden-test the raster metadata.
	rasterMetaPayload, err := os.ReadFile(exported.RasterMetaPath)
	if err != nil {
		t.Fatalf("read raster metadata: %v", err)
	}

	var rasterMeta map[string]any

	err = json.Unmarshal(rasterMetaPayload, &rasterMeta)
	if err != nil {
		t.Fatalf("decode raster metadata: %v", err)
	}

	// Remove non-deterministic timestamp before golden comparison.
	delete(rasterMeta, "created_at")

	golden.AssertJSONSnapshot(t, testdataPath(t, "export_raster_meta.golden.json"), rasterMeta)

	// Verify CSV has expected header and row count.
	csvPayload, err := os.ReadFile(exported.ReceiverCSVPath)
	if err != nil {
		t.Fatalf("read receiver csv: %v", err)
	}

	csvLines := splitNonEmpty(string(csvPayload))
	// 1 header + 2 data rows
	if len(csvLines) != 3 {
		t.Fatalf("expected 3 CSV lines (header + 2 rows), got %d", len(csvLines))
	}

	// Verify raster binary has expected size: width * height * bands * 8 bytes.
	rasterInfo, err := os.Stat(exported.RasterDataPath)
	if err != nil {
		t.Fatalf("stat raster data: %v", err)
	}

	expectedSize := int64(2 * 1 * 2 * 8) // 2 cells * 1 row * 2 bands * 8 bytes
	if rasterInfo.Size() != expectedSize {
		t.Fatalf("expected raster data size %d, got %d", expectedSize, rasterInfo.Size())
	}
}

func roundedRecords(records []results.ReceiverRecord) []map[string]any {
	out := make([]map[string]any, 0, len(records))
	for _, r := range records {
		values := make(map[string]any, len(r.Values))
		for k, v := range r.Values {
			values[k] = round6(v)
		}

		out = append(out, map[string]any{
			"id":       r.ID,
			"x":        round6(r.X),
			"y":        round6(r.Y),
			"height_m": round6(r.HeightM),
			"values":   values,
		})
	}

	return out
}

func splitNonEmpty(s string) []string {
	var lines []string

	for line := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}

	return lines
}

func TestBuiltinDataPackValidates(t *testing.T) {
	t.Parallel()

	err := BuiltinDataPack().Validate()
	if err != nil {
		t.Fatalf("validate builtin data pack: %v", err)
	}
}

func TestLoadDataPack(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "schall03-pack.json")

	payload, err := json.Marshal(BuiltinDataPack())
	if err != nil {
		t.Fatalf("marshal data pack: %v", err)
	}

	err = os.WriteFile(path, payload, 0o600)
	if err != nil {
		t.Fatalf("write data pack: %v", err)
	}

	pack, err := LoadDataPack(path)
	if err != nil {
		t.Fatalf("load data pack: %v", err)
	}

	if pack.Version != BuiltinDataPackVersion {
		t.Fatalf("unexpected data pack version: %q", pack.Version)
	}
}

func roundedOutputs(outputs []ReceiverOutput) []map[string]any {
	out := make([]map[string]any, 0, len(outputs))
	for _, output := range outputs {
		out = append(out, map[string]any{
			"id":       output.Receiver.ID,
			"x":        round6(output.Receiver.Point.X),
			"y":        round6(output.Receiver.Point.Y),
			"height_m": round6(output.Receiver.HeightM),
			"LrDay":    round6(output.Indicators.LrDay),
			"LrNight":  round6(output.Indicators.LrNight),
		})
	}

	return out
}

func round6(value float64) float64 {
	return math.Round(value*1e6) / 1e6
}

func testdataPath(t *testing.T, parts ...string) string {
	t.Helper()

	_, filePath, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve schall03 test file path")
	}

	base := filepath.Join(filepath.Dir(filePath), "testdata")
	all := append([]string{base}, parts...)

	return filepath.Join(all...)
}

// TestEmissionFlowCorrectionHasNoPlusOneShift pins Gl. 2's flow term to
// 10 lg(n) rather than the 10 lg(n + 1) shift the preview data-pack chain used
// to carry.  The shift added a spurious +3.0 dB at one train per hour, which is
// the same defect that was removed from cnossos/road, cnossos/rail and
// bub/road.
func TestEmissionFlowCorrectionHasNoPlusOneShift(t *testing.T) {
	t.Parallel()

	base := RailSource{
		ID: "track-1",
		TrackCenterline: []geo.Point2D{
			{X: -50, Y: 0},
			{X: 50, Y: 0},
		},
		TrainClass:      TrainClassMixed,
		AverageSpeedKPH: 100,
		Infrastructure: RailInfrastructure{
			TractionType:        TractionElectric,
			TrackType:           TrackTypeBallasted,
			TrackForm:           TrackFormMainline,
			TrackRoughnessClass: RoughnessStandard,
		},
	}

	one := base
	one.TrafficDay = TrafficPeriod{TrainsPerHour: 1}
	one.TrafficNight = TrafficPeriod{TrainsPerHour: 1}

	ten := base
	ten.TrafficDay = TrafficPeriod{TrainsPerHour: 10}
	ten.TrafficNight = TrafficPeriod{TrainsPerHour: 10}

	oneEmission, err := ComputeEmission(one)
	if err != nil {
		t.Fatalf("compute emission at 1 train/h: %v", err)
	}

	tenEmission, err := ComputeEmission(ten)
	if err != nil {
		t.Fatalf("compute emission at 10 trains/h: %v", err)
	}

	// Ten times the traffic is exactly +10 dB once the shift is gone.
	got := tenEmission.DaySpectrum[0] - oneEmission.DaySpectrum[0]
	if math.Abs(got-10) > 1e-9 {
		t.Errorf("level difference 1 → 10 trains/h = %f dB, want 10", got)
	}
}

// TestEmissionZeroFlowIsSilent pins the explicit zero-flow branch: a period
// without trains must emit nothing rather than collapsing the flow term to
// 10 lg(0 + 1) = 0 dB and reporting the bare base spectrum.
func TestEmissionZeroFlowIsSilent(t *testing.T) {
	t.Parallel()

	source := RailSource{
		ID: "track-1",
		TrackCenterline: []geo.Point2D{
			{X: -50, Y: 0},
			{X: 50, Y: 0},
		},
		TrainClass:      TrainClassMixed,
		AverageSpeedKPH: 100,
		Infrastructure: RailInfrastructure{
			TractionType:        TractionElectric,
			TrackType:           TrackTypeBallasted,
			TrackForm:           TrackFormMainline,
			TrackRoughnessClass: RoughnessStandard,
		},
		TrafficDay:   TrafficPeriod{TrainsPerHour: 8},
		TrafficNight: TrafficPeriod{TrainsPerHour: 0},
	}

	emission, err := ComputeEmission(source)
	if err != nil {
		t.Fatalf("compute emission: %v", err)
	}

	for band, level := range emission.NightSpectrum {
		if level > silenceThresholdDB {
			t.Errorf("night band %d = %f dB, want the silence sentinel", band, level)
		}
	}

	levels, err := ComputeReceiverPeriodLevels(
		geo.Point2D{X: 0, Y: 25}, []RailSource{source}, DefaultPropagationConfig(),
	)
	if err != nil {
		t.Fatalf("compute receiver levels: %v", err)
	}

	if levels.LrNight > silenceThresholdDB {
		t.Errorf("LrNight = %f dB with no night trains, want the silence sentinel", levels.LrNight)
	}
}
