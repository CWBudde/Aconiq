package schall03

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/aconiq/backend/internal/geo"
)

// Sources in Rangier- und Umschlagbahnhöfen (Nr. 3.3, 4.8 and 4.9).
//
// A RangierSource is one Beiblatt 3 source placed in the scene, as Nr. 3.1
// asks: "als Punkt- oder Linienschallquelle mit der dazugehörigen Quellhöhe
// nach Tabelle 10 in kartesischen Koordinaten". Its emission is Gl. 3 (a
// point) or Gl. 4 (a line) with the Tabelle 11 correction of its kind, and it
// propagates along the same chain as a track (compute.go) with the two
// differences Anlage 2 makes for it: no directivity (Nr. 3.5.1, "Für Quellen
// in Rangier- und Umschlagbahnhöfen wird ... keine Richtwirkung
// berücksichtigt") and C₂ = 20 in D_z (Gl. 21, "für flächenhafte
// Bahnanlagen mit Schallquellenarten nach Tabelle 10"). Their contributions
// add up to L_pAeq,R (Gl. 30), kept apart from the Strecke share for Gl. 35
// and Gl. 36.
//
// One kind is not a Beiblatt 3 data sheet: Abdrücken, Tabelle 10 row 5, whose
// pushing loco is computed from Beiblatt 1 (rangier_movement.go). The yard's
// own movements, rows 2 and 3, are tracks (TrackSegment.Rangier), and row 4 is
// the Beiblatt 3 Kurvenfahrgeräusch. Gl. 5's areas are not modelled.
//
// The word "yard" is avoided in new names here: in this package it is a
// building's courtyard (yard.go).

// RangierSourceKind is a Beiblatt 3 data sheet.
type RangierSourceKind string

// The Beiblatt 3 data sheets. Beiblatt 3 fixes whether each is a point or a
// line source, and its height above SO/FO.
const (
	// RangierKurvenfahrgeraeusch is the curve noise of Beiblatt 3
	// (Linienschallquelle j = 1), along a curve of r ≤ 300 m; Tabelle 10
	// Zeile 4 counts every vehicle as one event.
	RangierKurvenfahrgeraeusch RangierSourceKind = "kurvenfahrgeraeusch"
	// RangierGleisbremse is a Gleisbremse (Punktschallquelle i = 2 to 10);
	// RangierSource.Brake says which.
	RangierGleisbremse RangierSourceKind = "gleisbremse"
	// RangierRetarderVerzoegerung is the Retardergeräusch of a
	// Verzögerungsstrecke (Punktschallquelle i = 11).
	RangierRetarderVerzoegerung RangierSourceKind = "retarder_verzoegerungsstrecke"
	// RangierRetarderBeharrung is the Retardergeräusch of a Beharrungsstrecke
	// (Linienschallquelle j = 2, L_W'A = 62 + 10·lg n_ret).
	RangierRetarderBeharrung RangierSourceKind = "retarder_beharrungsstrecke"
	// RangierRetarderRangieren is the Retardergeräusch of Rangieren on the
	// Beharrungsstrecke (Linienschallquelle j = 3, L_W'A = 72 + 10·lg n_ret).
	RangierRetarderRangieren RangierSourceKind = "retarder_rangieren"
	// RangierHemmschuhauflauf is the Hemmschuhauflaufgeräusch
	// (Punktschallquelle i = 12).
	RangierHemmschuhauflauf RangierSourceKind = "hemmschuhauflauf"
	// RangierAuflaufstoss is the Auflaufstoßgeräusch (Punktschallquelle
	// i = 13 or 14, 1.5 m); RangierSource.Technik says which.
	RangierAuflaufstoss RangierSourceKind = "auflaufstoss"
	// RangierAnreissenAbbremsen is the Geräusch beim Anreißen und Abbremsen
	// lose gekuppelter Wagen (Linienschallquelle j = 4, 1.5 m).
	RangierAnreissenAbbremsen RangierSourceKind = "anreissen_abbremsen"
	// RangierAbdruecken is the Abdrückgeräusch of Tabelle 10 row 5: the
	// aggregates and the drive of the loco pushing the wagons over the
	// Ablaufberg, along the push path (a line), at Höhenbereich 2 (4 m),
	// computed from Beiblatt 1 with RangierSource.Fz (7 or 8) at
	// RangierSource.SpeedKPH, both required.
	RangierAbdruecken RangierSourceKind = "abdruecken"
)

// rangierKinds lists the kinds in a fixed order, for error messages.
var rangierKinds = []RangierSourceKind{
	RangierKurvenfahrgeraeusch, RangierGleisbremse, RangierRetarderVerzoegerung, RangierRetarderBeharrung,
	RangierRetarderRangieren, RangierHemmschuhauflauf, RangierAuflaufstoss, RangierAnreissenAbbremsen,
	RangierAbdruecken,
}

// RangierBrake is a Gleisbremse of Beiblatt 3.
type RangierBrake string

// The Gleisbremsen of Beiblatt 3, i = 2 to 10.
const (
	RangierBrakeZulauf                RangierBrake = "zulaufbremse"                      // i = 2
	RangierBrakeTalbremseOhneSegmente RangierBrake = "talbremse_tw_ohne_segmente"        // i = 3
	RangierBrakeTalbremseGGSegmente   RangierBrake = "talbremse_tw_gg_segmente"          // i = 4
	RangierBrakeSchalloptimiert       RangierBrake = "schalloptimiert"                   // i = 5
	RangierBrakeTalbremseSegmente     RangierBrake = "talbremse_tw_segmente"             // i = 6
	RangierBrakeRichtungsgleisbremse  RangierBrake = "richtungsgleisbremse_twe_segmente" // i = 7
	RangierBrakeGummiwalk             RangierBrake = "gummiwalkbremse"                   // i = 8
	RangierBrakeFEWTalbremse          RangierBrake = "few_talbremse"                     // i = 9
	RangierBrakeSchraubenbremse       RangierBrake = "schraubenbremse"                   // i = 10
)

// rangierBrakes maps each brake to its Beiblatt 3 row, in Beiblatt 3's order.
var rangierBrakes = []struct {
	brake RangierBrake
	data  GleisbremseType
}{
	{RangierBrakeZulauf, GleisbremsZulaufOhneSegmente},
	{RangierBrakeTalbremseOhneSegmente, GleisbremsTalbremseOhneSegmente},
	{RangierBrakeTalbremseGGSegmente, GleisbremsTalbremseMitGG},
	{RangierBrakeSchalloptimiert, GleisbremseSchalloptimiert},
	{RangierBrakeTalbremseSegmente, GleisbremsTalbremsMitSegmenten},
	{RangierBrakeRichtungsgleisbremse, GleisbremsRichtungEinseitigSegmente},
	{RangierBrakeGummiwalk, GleisbremsGummiwalk},
	{RangierBrakeFEWTalbremse, GleisbremsFEWTalbremse},
	{RangierBrakeSchraubenbremse, GleisbremsSchraubenbremse},
}

// RangierTechnik is the Rangiertechnik of the yard an Auflaufstoß happens in
// (Beiblatt 3, Tabelle 11 Zeilen 11 and 12).
type RangierTechnik string

const (
	// RangierTechnikModern is a Rangierbahnhof mit moderner Rangiertechnik
	// (vollautomatische Anlage): i = 13, L_WA = 78 dB, K_L = 3 dB.
	RangierTechnikModern RangierTechnik = "modern"
	// RangierTechnikAelter is a Rangierbahnhof ohne moderne Rangiertechnik:
	// i = 14, L_WA = 91 dB, K_L = 6 dB.
	RangierTechnikAelter RangierTechnik = "aelter"
)

// RangierSource is one Beiblatt 3 source in a Rangier- oder Umschlagbahnhof,
// or its Abdrücken.
//
// The counts are the user's. In particular no share of the Hemmschuh or
// Auflaufstoß events is moved along the Gleisharfe (Tabelle 10, Zeilen 8 und
// 9: 15, 25 and 60 percent per third): whoever places the points places them
// with the counts they carry.
type RangierSource struct {
	ID   string            `json:"id"`
	Kind RangierSourceKind `json:"kind"`
	// Geometry is where the source lies in plan: one point for a
	// Punktschallquelle, a line of at least two for a Linienschallquelle.
	// Beiblatt 3 says which a kind is.
	Geometry []geo.Point2D `json:"geometry"`
	// ElevationM is the absolute Z of SO/FO under the source, as
	// TrackSegment.ElevationM is for a track. Beiblatt 3's source height h_s
	// is added to it.
	ElevationM float64 `json:"elevation_m"`
	// EventsPerHourDay and EventsPerHourNight are n of Gl. 3 and Gl. 4,
	// "Anzahl der Ereignisse bzw. Einheiten pro Stunde", averaged over each
	// planning period. Zero is a silent period. For Abdrücken they are the
	// pushing operations per hour, n_Fz of Gl. 2 (Festlegung zu Tabelle 10,
	// Zeile 5).
	EventsPerHourDay   float64 `json:"events_per_hour_day"`
	EventsPerHourNight float64 `json:"events_per_hour_night"`
	// Brake is the Gleisbremse, for RangierGleisbremse only.
	Brake RangierBrake `json:"brake,omitempty"`
	// BrakeElements is how many elements of about 1.2 m a Schraubenbremse
	// has. Beiblatt 3's L_WA is for one element; the elements add up.
	BrakeElements int `json:"brake_elements,omitempty"`
	// RetardersPerM is n_ret of Beiblatt 3, retarders per metre of track, for
	// RangierRetarderBeharrung and RangierRetarderRangieren only.
	RetardersPerM float64 `json:"retarders_per_m,omitempty"`
	// Technik is the yard's Rangiertechnik, for RangierAuflaufstoss only.
	Technik RangierTechnik `json:"technik,omitempty"`
	// FrictionModifier says that Reibmodifikatoren permanently prevent
	// squealing here (Festlegungen zu Tabelle 11, Spalte D), which earns the
	// K_LA of Tabelle 11. Only rows 4 to 6 give one, so it is refused on any
	// other source.
	FrictionModifier bool `json:"friction_modifier,omitempty"`
	// WaterBodyFractionW is the share of the path over water (Gl. 16), as on
	// TrackSegment.
	WaterBodyFractionW float64 `json:"water_body_fraction_w,omitempty"`
	// Fz is the Beiblatt 1 Fahrzeug-Kategorie of the pushing loco, 7 (E-Lok)
	// or 8 (V-Lok), for RangierAbdruecken only.
	Fz int `json:"fz,omitempty"`
	// SpeedKPH is the speed the loco pushes at, v_Fz of Gl. 1, for
	// RangierAbdruecken only. It is the user's: nothing in Anlage 2 gives one,
	// and the source is refused without it.
	SpeedKPH float64 `json:"speed_kph,omitempty"`
}

// RangierCorrectionEntry is one Tabelle 11 row for Rangier- und
// Umschlagbahnhöfe.
type RangierCorrectionEntry struct {
	Row              int     // Zeile of Tabelle 11
	Schallquellenart string  // Spalte A
	Geraeuschquelle  string  // Spalte B
	KL               float64 // K_L in dB (Spalte C)
	KLA              float64 // K_LA in dB (Spalte D), where HasKLA
	HasKLA           bool    // whether Spalte D gives a K_LA
	Bemerkung        string  // Spalte E
}

// The Schallquellenarten of Tabelle 11 that span several rows.
const (
	tabelle11Gleisbremse = "Gleisbremsengeräusch"
	tabelle11Sonstige    = "Sonstige Geräusche"
)

// RangierCorrectionTable holds Tabelle 11's rows 4 to 13, the ones for
// Rangier- und Umschlagbahnhöfe. Rows 1 to 3, for Eisenbahnstrecken, are
// CurveNoiseCorrectionTable.
var RangierCorrectionTable = [10]RangierCorrectionEntry{
	{Row: 4, Schallquellenart: "Kurvenfahrgeräusch in Rangier- und Umschlagbahnhöfen", Geraeuschquelle: "alle Radien ≤ 300 m", KL: 6, KLA: -3, HasKLA: true},
	{Row: 5, Schallquellenart: tabelle11Gleisbremse, Geraeuschquelle: "Zulaufbremse", KL: 6, KLA: -3, HasKLA: true},
	{Row: 6, Schallquellenart: tabelle11Gleisbremse, Geraeuschquelle: "Talbremse TW ohne oder mit Segmenten, Richtungsgleisbremse TWE einseitig mit Segmenten, Talbremse FEW Leipzig", KL: 6, KLA: -3, HasKLA: true},
	{Row: 7, Schallquellenart: tabelle11Gleisbremse, Geraeuschquelle: "Talbremse TW beidseitig mit GG-Segmenten, TW schalloptimiert", KL: 3},
	{Row: 8, Schallquellenart: tabelle11Gleisbremse, Geraeuschquelle: "Schraubenbremse", KL: 3},
	{Row: 9, Schallquellenart: tabelle11Gleisbremse, Geraeuschquelle: "Retarder", KL: 3, Bemerkung: "gilt auch für Rangierfahrten über Retarderstrecken"},
	{Row: 10, Schallquellenart: tabelle11Sonstige, Geraeuschquelle: "Hemmschuhaufläufe", KL: 6, Bemerkung: "Geräusche treten nur in Rangierbahnhöfen ohne moderne Rangiertechnik auf"},
	{Row: 11, Schallquellenart: tabelle11Sonstige, Geraeuschquelle: "Auflaufstöße", KL: 3, Bemerkung: "in Rangierbahnhöfen mit moderner Technik"},
	{Row: 12, Schallquellenart: tabelle11Sonstige, Geraeuschquelle: "Auflaufstöße", KL: 6, Bemerkung: "in Rangierbahnhöfen mit älterer Technik"},
	{Row: 13, Schallquellenart: tabelle11Sonstige, Geraeuschquelle: "Anreißen und Abbremsen von lose gekuppelten Güterwagen", KL: 6, Bemerkung: "Geräusche vermeidbar durch festes Kuppeln der Wagen untereinander"},
}

// RangierNote is something a caller should tell the user about a source whose
// computation rests on a reading of Anlage 2 rather than on its text.
type RangierNote struct {
	SourceID string `json:"source_id"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// The codes of a RangierNote.
const (
	// RangierNoteGummiwalkNoKL: Tabelle 11 has no row for the
	// Gummiwalkbremse of Beiblatt 3, and it is computed with K_L = 0.
	RangierNoteGummiwalkNoKL = "gummiwalkbremse_no_tabelle11_row"
	// RangierNoteAnreissenUnscaled: Beiblatt 3's 75 dB for Anreißen und
	// Abbremsen refers to a Rangiergruppe of 20 Wagen (400 m), and is used as
	// it stands, whatever the group or the line.
	RangierNoteAnreissenUnscaled = "anreissen_abbremsen_reference_group_unscaled"
	// RangierNoteAbdrueckenSpeed: Abdrücken is computed at the speed the user
	// gave, which Anlage 2 does not fix; the note names it and the loco.
	RangierNoteAbdrueckenSpeed = "abdruecken_speed"
)

// isLine reports whether Beiblatt 3 makes the kind a Linienschallquelle.
func (k RangierSourceKind) isLine() bool {
	switch k {
	case RangierKurvenfahrgeraeusch, RangierRetarderBeharrung, RangierRetarderRangieren, RangierAnreissenAbbremsen,
		RangierAbdruecken:
		return true
	default:
		return false
	}
}

// Validate checks a RangierSource for consistency: a known kind on the
// geometry Beiblatt 3 gives it, the parameters it needs and none it cannot
// use, and counts that are numbers.
func (s RangierSource) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return errors.New("RangierSource: ID is required")
	}

	if !containsKind(s.Kind) {
		return fmt.Errorf("RangierSource %q: unknown kind %q (want one of %v)", s.ID, s.Kind, rangierKinds)
	}

	err := s.validateGeometry()
	if err != nil {
		return err
	}

	err = s.validateParameters()
	if err != nil {
		return err
	}

	for _, n := range [2]struct {
		name  string
		value float64
	}{{"events_per_hour_day", s.EventsPerHourDay}, {"events_per_hour_night", s.EventsPerHourNight}} {
		if math.IsNaN(n.value) || math.IsInf(n.value, 0) || n.value < 0 {
			return fmt.Errorf("RangierSource %q: %s must be a finite number >= 0, got %v", s.ID, n.name, n.value)
		}
	}

	if math.IsNaN(s.WaterBodyFractionW) || s.WaterBodyFractionW < 0 || s.WaterBodyFractionW > 1 {
		return fmt.Errorf("RangierSource %q: water_body_fraction_w must be in [0, 1], got %v", s.ID, s.WaterBodyFractionW)
	}

	if s.FrictionModifier && !s.Tabelle11().HasKLA {
		return fmt.Errorf("RangierSource %q: Tabelle 11 gives no K_LA for %s; a friction modifier applies only to its rows 4 to 6", s.ID, s.describe())
	}

	return nil
}

// SoundPower is L_WA,f,h,i of Gl. 3 for a point source, or L_W'A,f,h,j of
// Gl. 4 per metre for a line, at eventsPerHour events:
//
//	L_W,f = L_WA + ΔL_W,f + 10·lg n + K_L + K_LA
//
// with K_L from Tabelle 11 (K_k of Gl. 3/4) and K_LA where the source has a
// friction modifier. For Abdrücken it is L_W'A,f,h of Gl. 2 at Höhenbereich 2
// instead (abdrueckenSoundPower). It is meant for a valid source with n > 0.
func (s RangierSource) SoundPower(eventsPerHour float64) BeiblattSpectrum {
	if s.Kind == RangierAbdruecken {
		return s.abdrueckenSoundPower(eventsPerHour)
	}

	correction := s.AppliedCorrection()

	kK := correction.KLDB
	if s.FrictionModifier {
		kK += correction.KLADB
	}

	data := s.beiblatt3()
	if s.Kind.isLine() {
		return ComputeLineSourceLevel(data, eventsPerHour, kK)
	}

	return ComputePointSourceLevel(data, eventsPerHour, kK)
}

// Tabelle11 is the Tabelle 11 row of the source, and the zero entry (Row 0,
// K_L = 0) for the one Beiblatt 3 source Tabelle 11 has no row for, the
// Gummiwalkbremse, or for an invalid source. Notes says so. Abdrücken has
// none either: Tabelle 11 has no row for it, and Nr. 4.9 puts K_L on the
// Teilquellen 1 and 2 of Beiblatt 1, rolling noise Abdrücken does not count.
func (s RangierSource) Tabelle11() RangierCorrectionEntry {
	row := 0

	switch s.Kind {
	case RangierKurvenfahrgeraeusch:
		row = 4
	case RangierGleisbremse:
		row = gleisbremseTabelle11Row(s.Brake)
	case RangierRetarderVerzoegerung, RangierRetarderBeharrung, RangierRetarderRangieren:
		row = 9
	case RangierHemmschuhauflauf:
		row = 10
	case RangierAuflaufstoss:
		switch s.Technik {
		case RangierTechnikModern:
			row = 11
		case RangierTechnikAelter:
			row = 12
		}
	case RangierAnreissenAbbremsen:
		row = 13
	}

	for _, entry := range RangierCorrectionTable {
		if entry.Row == row {
			return entry
		}
	}

	return RangierCorrectionEntry{}
}

// Notes are the notes on this source, none for most.
func (s RangierSource) Notes() []RangierNote {
	switch {
	case s.Kind == RangierGleisbremse && s.Brake == RangierBrakeGummiwalk:
		return []RangierNote{{
			SourceID: s.ID, Code: RangierNoteGummiwalkNoKL,
			Message: "Tabelle 11 gives no K_L for the Gummiwalkbremse of Beiblatt 3; it is computed with K_L = 0 dB",
		}}
	case s.Kind == RangierAnreissenAbbremsen:
		return []RangierNote{{
			SourceID: s.ID, Code: RangierNoteAnreissenUnscaled,
			Message: "Beiblatt 3's L_W'A = 75 dB for Anreißen und Abbremsen refers to a Rangiergruppe of 20 Wagen (400 m); it is used unscaled",
		}}
	case s.Kind == RangierAbdruecken:
		return []RangierNote{{
			SourceID: s.ID, Code: RangierNoteAbdrueckenSpeed,
			Message: fmt.Sprintf("Abdrücken is computed from Beiblatt 1, Fz %d, at the given %g km/h, aggregates and drive at Höhenbereich 2 only",
				s.Fz, s.SpeedKPH),
		}}
	default:
		return nil
	}
}

func (s RangierSource) validateGeometry() error {
	for i, p := range s.Geometry {
		if !p.IsFinite() {
			return fmt.Errorf("RangierSource %q: geometry point[%d] is not finite", s.ID, i)
		}
	}

	if math.IsNaN(s.ElevationM) || math.IsInf(s.ElevationM, 0) {
		return fmt.Errorf("RangierSource %q: elevation_m is not finite", s.ID)
	}

	if !s.Kind.isLine() {
		if len(s.Geometry) != 1 {
			return fmt.Errorf("RangierSource %q: %s is a Punktschallquelle and needs exactly one point, got %d", s.ID, s.Kind, len(s.Geometry))
		}

		return nil
	}

	if len(s.Geometry) < 2 {
		return fmt.Errorf("RangierSource %q: %s is a Linienschallquelle and needs at least two points, got %d", s.ID, s.Kind, len(s.Geometry))
	}

	lengthM := 0.0
	for i := 1; i < len(s.Geometry); i++ {
		lengthM += geo.Distance(s.Geometry[i-1], s.Geometry[i])
	}

	if !(lengthM > 0) {
		return fmt.Errorf("RangierSource %q: the line has no length", s.ID)
	}

	return nil
}

func (s RangierSource) validateParameters() error {
	err := s.validateBrake()
	if err != nil {
		return err
	}

	err = s.validateAbdruecken()
	if err != nil {
		return err
	}

	isRetarderLine := s.Kind == RangierRetarderBeharrung || s.Kind == RangierRetarderRangieren

	switch {
	case isRetarderLine && !(s.RetardersPerM > 0 && !math.IsInf(s.RetardersPerM, 1)):
		return fmt.Errorf("RangierSource %q: %s needs retarders_per_m > 0", s.ID, s.Kind)
	case !isRetarderLine && s.RetardersPerM != 0:
		return fmt.Errorf("RangierSource %q: retarders_per_m applies to a Beharrungsstrecke only, not to %s", s.ID, s.Kind)
	case s.Kind == RangierAuflaufstoss && s.Technik != RangierTechnikModern && s.Technik != RangierTechnikAelter:
		return fmt.Errorf("RangierSource %q: an auflaufstoss needs technik %q or %q, got %q", s.ID, RangierTechnikModern, RangierTechnikAelter, s.Technik)
	case s.Kind != RangierAuflaufstoss && s.Technik != "":
		return fmt.Errorf("RangierSource %q: technik applies to an auflaufstoss only, not to %s", s.ID, s.Kind)
	}

	return nil
}

// validateBrake checks the brake and the Schraubenbremse's elements.
func (s RangierSource) validateBrake() error {
	isBrake := s.Kind == RangierGleisbremse
	isScrew := isBrake && s.Brake == RangierBrakeSchraubenbremse

	switch {
	case isBrake && s.Brake == "":
		return fmt.Errorf("RangierSource %q: a gleisbremse needs its brake", s.ID)
	case isBrake && !s.hasKnownBrake():
		return fmt.Errorf("RangierSource %q: unknown brake %q", s.ID, s.Brake)
	case !isBrake && s.Brake != "":
		return fmt.Errorf("RangierSource %q: brake applies to a gleisbremse only, not to %s", s.ID, s.Kind)
	case isScrew && s.BrakeElements < 1:
		return fmt.Errorf("RangierSource %q: a Schraubenbremse needs its number of brake elements (>= 1)", s.ID)
	case !isScrew && s.BrakeElements != 0:
		return fmt.Errorf("RangierSource %q: brake_elements applies to a Schraubenbremse only", s.ID)
	}

	return nil
}

func (s RangierSource) hasKnownBrake() bool {
	_, ok := s.brakeData()
	return ok
}

func (s RangierSource) brakeData() (GleisbremseType, bool) {
	for _, b := range rangierBrakes {
		if b.brake == s.Brake {
			return b.data, true
		}
	}

	return 0, false
}

// describe names the source's kind, and its brake or Technik, for a message.
func (s RangierSource) describe() string {
	switch s.Kind {
	case RangierGleisbremse:
		return string(s.Kind) + " " + string(s.Brake)
	case RangierAuflaufstoss:
		return string(s.Kind) + " " + string(s.Technik)
	default:
		return string(s.Kind)
	}
}

// beiblatt3 is the Beiblatt 3 row of a valid source: L_WA (or L_W'A) with
// the retarders per metre and the Schraubenbremse's elements already in it,
// the octave spectrum, and h_s.
func (s RangierSource) beiblatt3() YardSourceData {
	switch s.Kind {
	case RangierKurvenfahrgeraeusch:
		return Beiblatt3Kurvenfahrgeraeusch
	case RangierGleisbremse:
		brake, _ := s.brakeData()
		data, _ := Beiblatt3GleisbremsenByType(brake)

		if s.Brake == RangierBrakeSchraubenbremse {
			// "Der angegebene L_WA gilt für ein Bremselement mit der Länge von
			// ca. 1,2 m."
			data.LWA += 10 * math.Log10(float64(s.BrakeElements))
		}

		return data
	case RangierRetarderVerzoegerung:
		return Beiblatt3RetarderVerzoegerungsstrecke
	case RangierRetarderBeharrung:
		data := Beiblatt3RetarderBeharrungsstreckeBase
		data.LWA = Beiblatt3RetarderBeharrungsstreckeLevel(s.RetardersPerM)

		return data
	case RangierRetarderRangieren:
		data := Beiblatt3RetarderRangierenBase
		data.LWA = Beiblatt3RetarderRangierenLevel(s.RetardersPerM)

		return data
	case RangierHemmschuhauflauf:
		return Beiblatt3HemmschuhauflaufgeraeuschData
	case RangierAuflaufstoss:
		return Beiblatt3AuflaufstossByTech(s.Technik == RangierTechnikModern)
	default:
		return Beiblatt3AnreissenAbbremsenBase
	}
}

// containsKind reports whether kind is a Beiblatt 3 data sheet.
func containsKind(kind RangierSourceKind) bool {
	return slices.Contains(rangierKinds, kind)
}

func gleisbremseTabelle11Row(brake RangierBrake) int {
	switch brake {
	case RangierBrakeZulauf:
		return 5
	case RangierBrakeTalbremseOhneSegmente, RangierBrakeTalbremseSegmente, RangierBrakeRichtungsgleisbremse, RangierBrakeFEWTalbremse:
		return 6
	case RangierBrakeTalbremseGGSegmente, RangierBrakeSchalloptimiert:
		return 7
	case RangierBrakeSchraubenbremse:
		return 8
	default:
		// The Gummiwalkbremse, and anything Validate refuses.
		return 0
	}
}

// RangierNotes are the notes on every RangierSource of the scene, in source
// order.
func (s NormativeScene) RangierNotes() []RangierNote {
	var notes []RangierNote
	for _, source := range s.RangierSources {
		notes = append(notes, source.Notes()...)
	}

	return notes
}

// rangierPeriodSoundPower is the source's Gl. 3/4 spectrum for one period,
// and false for a period without events, which contributes nothing.
func rangierPeriodSoundPower(s *RangierSource, period normativePeriod) (BeiblattSpectrum, bool) {
	n := s.EventsPerHourDay
	if period == periodNight {
		n = s.EventsPerHourNight
	}

	if n == 0 {
		return BeiblattSpectrum{}, false
	}

	return s.SoundPower(n), true
}

// rangierWalked is the source as the propagation walk takes it: one height,
// h_s of Tabelle 10 and Beiblatt 3, no directivity and C₂ = 20.
func rangierWalked(s *RangierSource, spectrum BeiblattSpectrum) walkedSource {
	src := walkedSource{
		class:          rangierClass,
		geometry:       s.Geometry,
		elevationM:     s.ElevationM,
		waterFractionW: s.WaterBodyFractionW,
		point:          s.isPoint(),
	}
	src.terms.add(s.heightM(), spectrum)

	return src
}

// heightM is h_s of the source above SO/FO: Beiblatt 3's, or for Abdrücken
// the 4 m of Höhenbereich 2 (Tabelle 10, Zeile 5).
func (s RangierSource) heightM() float64 {
	if s.Kind == RangierAbdruecken {
		return heightAboveSO[abdrueckenHeightH]
	}

	return s.beiblatt3().HeightM
}

// isPoint reports whether the source is a Beiblatt 3 Einzelschallquelle.
// Abdrücken is a line, the push path.
func (s RangierSource) isPoint() bool {
	if s.Kind == RangierAbdruecken {
		return false
	}

	return s.beiblatt3().SourceShape == YardSourcePoint
}
