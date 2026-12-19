package schall03

import (
	"fmt"
	"math"
	"slices"
)

// Movements in Rangier- und Umschlagbahnhöfen (Tabelle 10 rows 2, 3 and 5).
//
// Rows 2 and 3 are the yard's own movements — in the Einfahr-, Richtungs-,
// Nachordnungs- and Ausfahrgruppe, and in Autoreisezuganlagen — and the
// Festlegungen zu Tabelle 10 compute them from Beiblatt 1:
//
//	Rollgeräusche von Lok und Güterwagen sowie Aggregat- und
//	Antriebsgeräusche der Lok (Höhenbereich 1 und 2) sind in allen Teilen der
//	Rangier- und Umschlagbahnhöfe mit 70 km/h anhand von Beiblatt 1 zu
//	ermitteln. Jede Fahrbewegung ist als ein Ereignis zu werten.
//
// Nr. 3.3 adds that "Fahrbewegungen ... von Rangierfahrten werden nach
// Nummer 3.2 berücksichtigt", so a movement is a line source of Gl. 1 and
// Gl. 2 along its track. Such a track is a TrackSegment with Rangier set: its
// operations are the movements, each movement one event of Gl. 2, and it is
// computed as a Strecke is with these differences:
//
//   - the speed is RangierMovementSpeedKPH, whatever the vehicles or the track
//     allow, and the track takes no speed, station or Nr. 5.3.2 input that
//     would say otherwise (validateRangier refuses them);
//   - only the Teilquellen the Festlegung names count: rolling noise
//     (m = 1 to 4) of every vehicle, and the aggregates (m = 8, 9) and the
//     drive (m = 10, 11) of a driven one, all at Höhenbereich 1 and 2. The
//     aerodynamic Teilquellen (m = 5 to 7) do not, nor the aggregates of a
//     vehicle Tabelle 3 does not drive (Fz 2, 9; Fz 10 has none);
//   - no curve correction of Tabelle 11 rows 1 to 3: a yard curve is the
//     Kurvenfahrgeräusch of row 4, a Beiblatt 3 RangierSource, so a curve
//     radius on a yard track is refused;
//   - it is a source of Tabelle 10, so it propagates without D_I and with
//     C₂ = 20, into the Rangier share of Gl. 35 and Gl. 36.
//
// The Fahrbahnart (c1), the Fahrflächenzustand (c2) and the bridges (K_Br,
// K_LM) are not about speed and apply as on a Strecke.
//
// What the Festlegung leaves out — the rolling noise of the wagons being
// pushed and of the pushing loco, and of the wagons running down from the
// Ablaufberg — is the user's to leave out of the movements; nothing here can
// tell those movements from others.
//
// Row 5, Abdrücken, is a RangierSource of kind RangierAbdruecken: the loco
// pushing over the Ablaufberg, a line along the push path. Its Festlegung
// reads "Die Zahl der Schallereignisse richtet sich nach der Anzahl der
// Vorgänge des Abdrückens durch die abdrückende Rangierlok. Die Berechnung der
// Geräusche der abdrückenden Lok erfolgt nach Beiblatt 1, Fz-Kategorie 7 oder
// 8." Tabelle 10 gives it Höhenbereich 2 and names "Aggregate und Antrieb der
// abdrückenden Lok", so it is Gl. 1 and Gl. 2 for one loco per pushing
// operation, at the speed it pushes at, over the aggregates and drives of
// Beiblatt 1 at Höhenbereich 2: m = 8 for an E-Lok, m = 8 and m = 10 for a
// V-Lok. Beiblatt 1 gives no speed for it and Anlage 2 none either, so the
// speed is required.

// RangierMovementSpeedKPH is the speed every yard movement is computed at
// (Festlegungen zu Tabelle 10, Zeilen 2 bis 4).
const RangierMovementSpeedKPH = 70.0

// abdrueckenHeightH is the Höhenbereich of Abdrücken, Tabelle 10 row 5.
const abdrueckenHeightH = 2

// Tabelle10Beiblatt1 is what the Festlegungen zu Tabelle 10 fix for the yard
// sources computed from Beiblatt 1. It is part of the standard data, so a
// change to it moves the digest.
//
// DrivenFz are the Fahrzeug-Kategorien of Tabelle 3 that drive themselves,
// whose aggregates and drive count as the Lok's: every one but the HGV
// Mittel-/Steuerwagen (Fz 2, "nicht angetrieben"), the Reisezugwagen (Fz 9)
// and the Güterwagen (Fz 10).
var Tabelle10Beiblatt1 = struct {
	MovementSpeedKPH float64
	MovementHeights  []int
	DrivenFz         []int
	AbdrueckenHeight int
	AbdrueckenFz     []int
}{
	MovementSpeedKPH: RangierMovementSpeedKPH,
	MovementHeights:  []int{1, 2},
	DrivenFz:         []int{1, 3, 4, 5, 6, 7, 8},
	AbdrueckenHeight: abdrueckenHeightH,
	AbdrueckenFz:     []int{7, 8},
}

// teilquelleScope is which Beiblatt 1 Teilquellen a computation counts.
type teilquelleScope int

const (
	// scopeStrecke counts every Teilquelle, as a Strecke does.
	scopeStrecke teilquelleScope = iota
	// scopeRangierMovement counts what Tabelle 10 rows 2 and 3 name: rolling
	// noise, and the aggregates and drive of a driven vehicle, at
	// Höhenbereich 1 and 2.
	scopeRangierMovement
	// scopeAbdruecken counts what row 5 names: the aggregates and drive at
	// Höhenbereich 2.
	scopeAbdruecken
)

// includes reports whether the scope counts Teilquelle tq of Fz-Kategorie fz.
func (sc teilquelleScope) includes(fz int, tq Teilquelle) bool {
	switch sc {
	case scopeRangierMovement:
		if !slices.Contains(Tabelle10Beiblatt1.MovementHeights, tq.HeightH) {
			return false
		}

		switch tq.SourceType {
		case SourceTypeRolling:
			return true
		case SourceTypeAggregate, SourceTypeDrive:
			return slices.Contains(Tabelle10Beiblatt1.DrivenFz, fz)
		default:
			return false
		}
	case scopeAbdruecken:
		return tq.HeightH == abdrueckenHeightH &&
			(tq.SourceType == SourceTypeAggregate || tq.SourceType == SourceTypeDrive)
	default:
		return true
	}
}

// validateRangier refuses on a yard movement track what would give it a speed,
// a curve correction or a Straßenbahn's speed zones: the Festlegungen zu
// Tabelle 10 fix the speed, and a yard curve is the Kurvenfahrgeräusch of
// Beiblatt 3. A Strecke passes.
func (seg TrackSegment) validateRangier() error {
	if !seg.Rangier {
		return nil
	}

	switch {
	case seg.StreckeMaxKPH != 0:
		return fmt.Errorf("TrackSegment %q: a yard movement track is computed at %g km/h (Festlegungen zu Tabelle 10); strecke_max_kph must not be set, got %v",
			seg.ID, RangierMovementSpeedKPH, seg.StreckeMaxKPH)
	case seg.IsStation:
		return fmt.Errorf("TrackSegment %q: is_station does not apply to a yard movement track, which is computed at %g km/h",
			seg.ID, RangierMovementSpeedKPH)
	case seg.CurveRadiusM != 0:
		return fmt.Errorf("TrackSegment %q: a yard movement track takes no curve_radius_m; curve noise in a Rangierbahnhof is the Beiblatt 3 Kurvenfahrgeräusch (Tabelle 11 Zeile 4)",
			seg.ID)
	case seg.PermanentlySlow || len(seg.Features) > 0:
		return fmt.Errorf("TrackSegment %q: permanently_slow and features are Straßenbahn speed rules (Nr. 5.3.2) and do not apply to a yard movement track",
			seg.ID)
	}

	return nil
}

// validateAbdruecken checks the loco and the speed: required on Abdrücken,
// refused on any other source.
func (s RangierSource) validateAbdruecken() error {
	if s.Kind != RangierAbdruecken {
		switch {
		case s.Fz != 0:
			return fmt.Errorf("RangierSource %q: fz applies to abdruecken only, not to %s", s.ID, s.Kind)
		case s.SpeedKPH != 0:
			return fmt.Errorf("RangierSource %q: speed_kph applies to abdruecken only, not to %s", s.ID, s.Kind)
		}

		return nil
	}

	if !slices.Contains(Tabelle10Beiblatt1.AbdrueckenFz, s.Fz) {
		return fmt.Errorf("RangierSource %q: abdruecken needs the pushing loco's fz, 7 (E-Lok) or 8 (V-Lok) per Tabelle 10 Zeile 5, got %d", s.ID, s.Fz)
	}

	if !(s.SpeedKPH > 0) || math.IsInf(s.SpeedKPH, 1) {
		return fmt.Errorf("RangierSource %q: abdruecken needs speed_kph, the finite speed > 0 the loco pushes at; Anlage 2 gives none, got %v", s.ID, s.SpeedKPH)
	}

	return nil
}

// abdrueckenSoundPower is L_W'A,f,h of Gl. 2 at Höhenbereich 2 for one
// pushing loco per operation, eventsPerHour operations an hour, at the speed
// it pushes at. Track corrections do not reach it: c1, c2 and K_Br of
// Tabellen 7 to 9 apply to none of the Teilquellen it counts (m = 8, 10).
//
// It is meant for a valid source with n > 0, on which the emission cannot
// fail; were it to, the source would be silent.
func (s RangierSource) abdrueckenSoundPower(eventsPerHour float64) BeiblattSpectrum {
	emission, err := ComputeStreckeEmission(StreckeEmissionInput{
		Vehicles: []VehicleInput{{Fz: s.Fz, NPerHour: eventsPerHour}},
		SpeedKPH: s.SpeedKPH,
		scope:    scopeAbdruecken,
	})
	if err != nil {
		return silentBeiblattSpectrum()
	}

	spectrum, ok := emission.PerHeight[abdrueckenHeightH]
	if !ok {
		return silentBeiblattSpectrum()
	}

	return spectrum
}

// silentBeiblattSpectrum is a spectrum without energy in any band.
func silentBeiblattSpectrum() BeiblattSpectrum {
	var out BeiblattSpectrum
	for f := range out {
		out[f] = math.Inf(-1)
	}

	return out
}
