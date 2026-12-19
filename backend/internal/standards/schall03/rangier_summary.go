package schall03

// What a run over a Rangier- oder Umschlagbahnhof states about its yard, so a
// reader of its results can audit the chain without the model: how many
// sources of which kind it computed, the Tabelle 11 correction each one was
// computed with, the notes on the readings of Anlage 2 the run rests on, and
// how the chain is checked.

// RangierVerification is how the yard chain is checked. No reference
// calculation exists for it, so the run says so beside its levels.
const RangierVerification = "checked by hand calculation only"

// RangierCombination says how a yard run's L_r is formed from its shares.
const RangierCombination = "L_r per Gl. 35/36: 10·lg(10^(0.1·L_pAeq,R) + 10^(0.1·(L_pAeq,Strecke + K_S))), " +
	"K_S = 0 dB on the Strecke share only"

// RangierCorrection is the Tabelle 11 correction one RangierSource is computed
// with, K_k of Gl. 3/4: K_L, and K_LA where a friction modifier earns it (0
// otherwise). Tabelle11Row is 0 where Tabelle 11 has no row for the source —
// the Gummiwalkbremse, and Abdrücken — and K_L is then 0; the source's note
// says why.
type RangierCorrection struct {
	SourceID     string            `json:"source_id"`
	Kind         RangierSourceKind `json:"kind"`
	Tabelle11Row int               `json:"tabelle11_row,omitempty"`
	KLDB         float64           `json:"k_l_db"`
	KLADB        float64           `json:"k_la_db"`
}

// AppliedCorrection is the correction SoundPower computes the source with.
func (s RangierSource) AppliedCorrection() RangierCorrection {
	entry := s.Tabelle11()

	correction := RangierCorrection{
		SourceID:     s.ID,
		Kind:         s.Kind,
		Tabelle11Row: entry.Row,
		KLDB:         entry.KL,
	}

	if s.FrictionModifier {
		correction.KLADB = entry.KLA
	}

	return correction
}

// RangierSummary is what a run over a Rangier- oder Umschlagbahnhof writes
// about its yard into its run summary and report.
//
// LeftOutSourceCount is the caller's: the sources of other standards the run
// left out of the model before the scene was built, which the scene cannot
// know.
type RangierSummary struct {
	Verification string `json:"verification"`
	Combination  string `json:"combination"`

	// ShareIndicators are the receiver table's shares beside the totals, and
	// NoContributionDB the value a share with no contribution is written as.
	ShareIndicators  []string `json:"share_indicators"`
	NoContributionDB float64  `json:"no_contribution_db"`

	SourceCount        int                       `json:"source_count"`
	SourcesByKind      map[RangierSourceKind]int `json:"sources_by_kind"`
	MovementTrackCount int                       `json:"movement_track_count"`
	LeftOutSourceCount int                       `json:"left_out_source_count"`

	// Corrections are per source, in source order: the correction depends on
	// the brake and the Rangiertechnik, not on the kind alone.
	Corrections []RangierCorrection `json:"corrections"`
	Notes       []RangierNote       `json:"notes"`
}

// RangierSummary summarises the scene's yard. Its lists are empty, not nil,
// so they are written as [] rather than null.
func (s NormativeScene) RangierSummary() RangierSummary {
	summary := RangierSummary{
		Verification:     RangierVerification,
		Combination:      RangierCombination,
		ShareIndicators:  append([]string(nil), shareIndicatorOrder...),
		NoContributionDB: silenceDB,
		SourceCount:      len(s.RangierSources),
		SourcesByKind:    make(map[RangierSourceKind]int),
		Corrections:      make([]RangierCorrection, 0, len(s.RangierSources)),
		Notes:            make([]RangierNote, 0),
	}

	for _, segment := range s.Segments {
		if segment.Rangier {
			summary.MovementTrackCount++
		}
	}

	for _, source := range s.RangierSources {
		summary.SourcesByKind[source.Kind]++
		summary.Corrections = append(summary.Corrections, source.AppliedCorrection())
	}

	summary.Notes = append(summary.Notes, s.RangierNotes()...)

	return summary
}
