package acoustics

import (
	"math"

	"github.com/aconiq/backend/internal/numeric"
)

// SilenceThresholdDB is the cut-off at or below which an incoming level is read
// as the silence sentinel rather than as energy.
//
// It pairs with SilenceDB: SilenceThresholdDB is what recognises a silence
// sentinel arriving from a caller, SilenceDB is what is emitted when there is
// no energy to report. The gap between them exists so that a sentinel that has
// been attenuated on its way through a propagation path — -999 dB minus some
// shielding — is still recognised as silence rather than summed as a real, very
// quiet contribution.
const SilenceThresholdDB = -900.0

// EnergySum adds dB levels energetically, in the order given.
//
// The silence contract:
//
//   - A NaN or infinite term is skipped, as is any term at or below
//     SilenceThresholdDB. Note that the threshold is inclusive: exactly -900 dB
//     is treated as silence and dropped.
//   - If nothing is left to sum — an empty slice, an all-silent slice, or a
//     total that is not positive — the result is SilenceDB, because 10 lg is
//     undefined there.
//   - Otherwise the result is 10 lg of the summed energy.
//
// The result depends only on the order of the slice, so it is as deterministic
// as the caller's ordering.
//
// The energies are added with compensation (numeric.CompensatedSum), because the
// term count grows with the model: one term per source, reflection path and
// line-source subsegment.
func EnergySum(levels []float64) float64 {
	var sum EnergyAccumulator

	for _, level := range levels {
		sum.Add(level)
	}

	return sum.Level()
}

// EnergyAccumulator is EnergySum one term at a time, for a caller with more
// terms than it should hold at once. Adding a slice's terms in order and then
// reading Level gives exactly EnergySum of that slice, bit for bit: EnergySum is
// this accumulator run over the slice, so the two cannot drift apart.
//
// The zero value is an empty sum.
type EnergyAccumulator struct {
	total numeric.CompensatedSum
}

// Add adds one level, under EnergySum's silence contract.
func (a *EnergyAccumulator) Add(level float64) {
	if math.IsNaN(level) || math.IsInf(level, 0) || level <= SilenceThresholdDB {
		return
	}

	// 10^(level/10) as one Exp: math.Pow has no base-10 path and costs several
	// times as much. The two differ by about one ulp.
	a.total.Add(math.Exp(level * (math.Ln10 / 10)))
}

// Level returns the energetic sum of the levels added so far, or SilenceDB
// when there is no energy to report.
func (a *EnergyAccumulator) Level() float64 {
	total := a.total.Sum()
	if math.IsNaN(total) {
		// Every term is positive, so only an overflow gets here: the
		// compensation subtracts +Inf from itself.
		return math.Inf(1)
	}

	if total <= 0 {
		return SilenceDB
	}

	return 10 * math.Log10(total)
}
