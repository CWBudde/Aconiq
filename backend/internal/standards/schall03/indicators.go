package schall03

import (
	"math"
	"strings"

	"github.com/aconiq/backend/internal/standards/framework"
)

// ParamEngine is the run parameter selecting the computation chain.
const ParamEngine = "schall03_engine"

// Engine names select which computation chain a Schall 03 run uses.  They are
// distinct chains, not variants of one: only EngineNormative reaches the
// Anlage-2 tables, and only EnginePreview reads BuiltinDataPack.
const (
	// EngineAuto runs the normative chain when the model carries normative
	// track data, and fails otherwise rather than silently degrading.
	EngineAuto = "auto"
	// EngineNormative runs Gl. 1-2 (emission, Beiblatt 1/2) + Gl. 8-16
	// (propagation) + Gl. 33-34 (assessment).
	EngineNormative = "normative"
	// EnginePreview runs the placeholder data-pack chain.  Its coefficients are
	// invented and its output must not be presented as a Schall 03 result.
	EnginePreview = "preview"
)

const (
	// NormativeModelVersion identifies the Anlage-2 Strecke implementation:
	// Beiblatt 1/2 emission spectra, Tabelle 7/8/15/18 corrections, and the
	// Gl. 8-16 propagation chain.
	NormativeModelVersion = "anlage2-2014-strecke-v1"

	// NormativeRangierModelVersion identifies the same chain over a scene
	// that also computes a Rangier- oder Umschlagbahnhof: the Beiblatt 3
	// sources and Abdrücken (Tabelle 10 rows 4 to 13, Tabelle 11), the yard
	// movement tracks (Tabelle 10 rows 2 and 3), and Gl. 30 and Gl. 35-36.
	NormativeRangierModelVersion = "anlage2-2014-strecke-rangier-v1"

	// PreviewModelVersion identifies the placeholder data-pack chain.  It is
	// deliberately named for what it is; nothing about it is normative.
	PreviewModelVersion = "baseline-preview-datapack-v1"

	// ComplianceBoundaryNormative marks output produced from the Anlage-2
	// tables.  See docs/conformance/schall03-konformitaetserklaerung.md for the
	// scope this covers and the deviations it does not.
	ComplianceBoundaryNormative = "anlage2-2014-strecke-eisenbahn-strassenbahn"

	// ComplianceBoundaryNormativeRangier marks normative output whose scene
	// includes a Rangier- oder Umschlagbahnhof. The yard chain is checked by
	// hand calculation only; the conformance declaration says so.
	ComplianceBoundaryNormativeRangier = "anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn"

	// ComplianceBoundaryPreview marks output produced from invented spectra.
	ComplianceBoundaryPreview = "baseline-preview-no-normative-tables"

	// ReportingPrecisionDB documents the intended reporting boundary for this
	// module. Internal computation remains float64 without intermediate rounding.
	ReportingPrecisionDB = 0.1
)

// ModelVersionForEngine returns the model version stamped for one engine.
// rangier says the normative scene computes a Rangier- oder Umschlagbahnhof
// (NormativeScene.HasRangier); a Strecke-only scene keeps the Strecke stamp.
// The preview chain computes no yard.
func ModelVersionForEngine(engine string, rangier bool) string {
	switch {
	case engine != EngineNormative:
		return PreviewModelVersion
	case rangier:
		return NormativeRangierModelVersion
	default:
		return NormativeModelVersion
	}
}

// ComplianceBoundaryForEngine returns the compliance boundary for one engine,
// read as ModelVersionForEngine reads rangier.
func ComplianceBoundaryForEngine(engine string, rangier bool) string {
	switch {
	case engine != EngineNormative:
		return ComplianceBoundaryPreview
	case rangier:
		return ComplianceBoundaryNormativeRangier
	default:
		return ComplianceBoundaryNormative
	}
}

// HasRangier reports whether the scene computes a Rangier- oder
// Umschlagbahnhof: a RangierSource, or a yard movement track.
func (s NormativeScene) HasRangier() bool {
	if len(s.RangierSources) > 0 {
		return true
	}

	for _, segment := range s.Segments {
		if segment.Rangier {
			return true
		}
	}

	return false
}

// ResolvedProvenanceMetadata returns the metadata that only becomes knowable
// once the engine is resolved and the scene extracted, which happens after the
// model is loaded.  It is merged into the run provenance by the caller.
//
// The data-pack version is stamped only on the preview path: the normative
// chain never reads a data pack, and recording one there would reintroduce
// exactly the contradiction this split removes.
func ResolvedProvenanceMetadata(engine string, rangier bool) map[string]string {
	metadata := map[string]string{
		ParamEngine:           engine,
		"model_version":       ModelVersionForEngine(engine, rangier),
		"compliance_boundary": ComplianceBoundaryForEngine(engine, rangier),
	}

	if engine != EngineNormative {
		metadata["data_pack_version"] = BuiltinDataPackVersion
	}

	// ProvenanceMetadata stamps the Strecke order before the scene is known;
	// a run over a yard writes the shares too, and says so. A Strecke-only
	// run's metadata does not move.
	if engine == EngineNormative && rangier {
		metadata["indicator_order"] = strings.Join(IndicatorOrder(true), ",")
	}

	return metadata
}

// NormativeReceiverLevels holds the unrounded L_pAeq and L_r planning period
// levels computed via the normative chain: Gl. 1-2 (Strecke emission) and
// Gl. 3-4 (yard sources), Gl. 6, 8-16 (propagation), Gl. 29 and 30, and
// Gl. 33-36 (assessment).
//
// The totals are the receiver's levels. The shares are what the Strecken
// (Gl. 29) and the sources of Rangier- und Umschlagbahnhöfe (Gl. 30)
// contribute; a silent share is -Inf. Without yard sources the totals are the
// Strecke share, L_r = L_pAeq + K_S (Gl. 33-34); with them, Gl. 35-36.
type NormativeReceiverLevels struct {
	LpAeqDay   float64 // unrounded L_pAeq,Tag of both shares
	LpAeqNight float64 // unrounded L_pAeq,Nacht of both shares
	LrDay      float64 // L_r,Tag, Gl. 33 or Gl. 35 (K_S = 0 for Eisenbahnen)
	LrNight    float64 // L_r,Nacht, Gl. 34 or Gl. 36

	LpAeqDayStrecke   float64 // L_pAeq,Tag of the Strecken (Gl. 29)
	LpAeqNightStrecke float64 // L_pAeq,Nacht of the Strecken (Gl. 29)
	LpAeqDayRangier   float64 // L_pAeq,Tag,R of the yard sources (Gl. 30)
	LpAeqNightRangier float64 // L_pAeq,Nacht,R of the yard sources (Gl. 30)

	// PocketBudgetFallbacks is how many searches round a pocket on the
	// receiver's paths, one per obstacle and path, passed their work budget
	// and kept one corner of the obstacle (deviation 8).
	PocketBudgetFallbacks int
}

// beurteilungspegel computes the Beurteilungspegel per Gl. 33.
//
//	L_r = L_pAeq + K_S
//
// K_S is the Schienenbonus; abolished by 11. BImSchG-Änderungsgesetz
// (BGBl. 2013 I S. 1943): effective 2015-01-01 for Eisenbahnen,
// 2019-01-01 for Strassenbahnen.  K_S = 0 dB for both.
func beurteilungspegel(lpAeq, ks float64) float64 {
	return lpAeq + ks
}

// roundToWholeDB rounds a level to the nearest whole dB using round-half-away
// from zero (standard German engineering rounding for Schall 03 outputs).
func roundToWholeDB(l float64) float64 {
	return math.Round(l)
}

// kSStrecke is the Schienenbonus applied to Eisenbahn/Strassenbahn Strecken
// in Gl. 35-36.  Note: K_S does NOT apply to the Rangierbahnhof contribution.
//
// The Schienenbonus (formerly -5 dB) was abolished by the
// 11. BImSchG-Änderungsgesetz (BGBl. 2013 I S. 1943):
//   - Eisenbahnen: effective 2015-01-01
//   - Strassenbahnen: effective 2019-01-01
//
// Ref: BGBl 2014 p. 2275, Anlage 2 Nr. 2.2.18 Anmerkung 1.
const kSStrecke = 0.0

// ComputeCombinedBeurteilungspegel implements Gl. 35-36 for a location
// affected by both a Rangierbahnhof and passing trains (Strecke).
//
//	L_r,Tag   = 10·lg[ 10^(0.1·lpAeqTagR)   + 10^(0.1·(lpAeqTagStrecke   + K_S)) ]
//	L_r,Nacht = 10·lg[ 10^(0.1·lpAeqNachtR) + 10^(0.1·(lpAeqNachtStrecke + K_S)) ]
//
// lpAeqTagR and lpAeqNachtR are yard contributions from Gl. 30.
// lpAeqTagStrecke and lpAeqNachtStrecke are Strecken contributions from Gl. 29.
func ComputeCombinedBeurteilungspegel(
	lpAeqTagR, lpAeqNachtR float64,
	lpAeqTagStrecke, lpAeqNachtStrecke float64,
) (lrTag, lrNacht float64) {
	lrTag = 10 * math.Log10(
		math.Pow(10, 0.1*lpAeqTagR)+
			math.Pow(10, 0.1*(lpAeqTagStrecke+kSStrecke)),
	)
	lrNacht = 10 * math.Log10(
		math.Pow(10, 0.1*lpAeqNachtR)+
			math.Pow(10, 0.1*(lpAeqNachtStrecke+kSStrecke)),
	)

	return
}

// PeriodLevels stores receiver levels per Schall 03 planning period.
type PeriodLevels struct {
	LrDay   float64 `json:"lr_day"`
	LrNight float64 `json:"lr_night"`
}

// ReceiverIndicators stores exported indicators for one receiver.
//
// Shares is set only on a run whose scene computes a Rangier- oder
// Umschlagbahnhof (NormativeScene.HasRangier), and omitted otherwise, so a
// Strecke-only run's indicators — and the output hash over them — keep the
// bytes they had before the shares were written.
type ReceiverIndicators struct {
	LrDay   float64          `json:"lr_day"`
	LrNight float64          `json:"lr_night"`
	Shares  *ShareIndicators `json:"shares,omitempty"`
}

// ShareIndicators are the Strecke and Rangier L_pAeq of one receiver, the two
// terms Gl. 35 and Gl. 36 combine into L_r, K_S being added to the Strecke
// share only. A share with no contribution at the receiver is silenceDB, the
// sentinel the totals already use, because a receiver table carries finite
// values only.
type ShareIndicators struct {
	LpAeqDayStrecke   float64 `json:"lpaeq_day_strecke"`
	LpAeqNightStrecke float64 `json:"lpaeq_night_strecke"`
	LpAeqDayRangier   float64 `json:"lpaeq_day_rangier"`
	LpAeqNightRangier float64 `json:"lpaeq_night_rangier"`
}

// shareIndicators are the shares of levels as a receiver table carries them.
func shareIndicators(levels NormativeReceiverLevels) *ShareIndicators {
	return &ShareIndicators{
		LpAeqDayStrecke:   finiteOrSilence(levels.LpAeqDayStrecke),
		LpAeqNightStrecke: finiteOrSilence(levels.LpAeqNightStrecke),
		LpAeqDayRangier:   finiteOrSilence(levels.LpAeqDayRangier),
		LpAeqNightRangier: finiteOrSilence(levels.LpAeqNightRangier),
	}
}

// shareIndicatorOrder is the order the shares follow the totals in.
var shareIndicatorOrder = []string{
	IndicatorLpAeqDayStrecke, IndicatorLpAeqNightStrecke,
	IndicatorLpAeqDayRangier, IndicatorLpAeqNightRangier,
}

// IndicatorOrder is the indicator order of a run's receiver table: the
// totals, and on a run with a Rangier- oder Umschlagbahnhof the four shares
// after them.
func IndicatorOrder(rangier bool) []string {
	order := []string{IndicatorLrDay, IndicatorLrNight}
	if rangier {
		order = append(order, shareIndicatorOrder...)
	}

	return order
}

// Values are the receiver table values of the indicators, keyed as
// IndicatorOrder names them: the shares only where the indicators carry them.
func (i ReceiverIndicators) Values() map[string]float64 {
	values := map[string]float64{
		IndicatorLrDay:   i.LrDay,
		IndicatorLrNight: i.LrNight,
	}

	if i.Shares != nil {
		values[IndicatorLpAeqDayStrecke] = i.Shares.LpAeqDayStrecke
		values[IndicatorLpAeqNightStrecke] = i.Shares.LpAeqNightStrecke
		values[IndicatorLpAeqDayRangier] = i.Shares.LpAeqDayRangier
		values[IndicatorLpAeqNightRangier] = i.Shares.LpAeqNightRangier
	}

	return values
}

// ToReceiverIndicators builds the final indicator payload from period levels.
func (levels PeriodLevels) ToReceiverIndicators() ReceiverIndicators {
	return ReceiverIndicators{LrDay: levels.LrDay, LrNight: levels.LrNight}
}

// ProvenanceMetadata returns the Schall 03 run metadata that is knowable
// before the model is read.
//
// It deliberately stamps neither model_version nor compliance_boundary: both
// depend on which engine the run resolves to, and the previous version asserted
// a normative model version alongside a preview compliance boundary in the same
// manifest.  The caller merges ResolvedProvenanceMetadata once the engine is
// known.
func ProvenanceMetadata(params map[string]string) map[string]string {
	metadata := map[string]string{
		"reporting_precision_db": "0.1",
		"reporting_rounding":     "round-half-away-from-zero at report boundary",
		"indicator_order":        IndicatorLrDay + "," + IndicatorLrNight,
		"band_model":             "octave-63Hz-8000Hz",
	}

	return framework.StampKeyParameters(metadata, params, provenanceParameterNames())
}
