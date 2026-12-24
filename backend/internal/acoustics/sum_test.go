package acoustics

import (
	"math"
	"testing"
)

func TestEnergySumFollowsTheSilenceContract(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		levels []float64
		want   float64
	}{
		{
			name:   "nothing to sum reports the silence sentinel",
			levels: nil,
			want:   SilenceDB,
		},
		{
			name:   "an all-silent slice reports the silence sentinel",
			levels: []float64{SilenceDB, SilenceDB, -1200},
			want:   SilenceDB,
		},
		{
			// The threshold is inclusive: exactly -900 dB is read as a silence
			// sentinel, not as 1e-90 of energy. This is the boundary the seven
			// module-local copies this helper replaced all used.
			name:   "the threshold itself is silence",
			levels: []float64{-900},
			want:   SilenceDB,
		},
		{
			// Just above the threshold is a real, absurdly quiet level and is
			// summed, so the single term passes through unchanged.
			name:   "just above the threshold is energy",
			levels: []float64{-899.9},
			want:   -899.9,
		},
		{
			name:   "a single level passes through",
			levels: []float64{55},
			want:   55,
		},
		{
			name:   "two equal levels gain 3 dB",
			levels: []float64{60, 60},
			want:   63.01029995663981,
		},
		{
			// NaN and both infinities are skipped, so what is left is the pair
			// above and the answer must be identical to it.
			name:   "non-finite terms are skipped",
			levels: []float64{60, math.NaN(), math.Inf(1), 60, math.Inf(-1)},
			want:   63.01029995663981,
		},
		{
			name:   "silence mixed into real levels does not shift them",
			levels: []float64{60, SilenceDB, 60, -1000},
			want:   63.01029995663981,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := EnergySum(testCase.levels)
			if math.Abs(got-testCase.want) > 1e-12 {
				t.Fatalf("EnergySum(%v) = %v, want %v", testCase.levels, got, testCase.want)
			}
		})
	}
}

// TestEnergySumKeepsTermsAPlainSumLoses holds EnergySum to the compensated
// reduction docs/policies/determinism.md §3 asks for, on the case the policy
// names: many small terms added to a total so large that each one falls off the
// bottom of the mantissa.
func TestEnergySumKeepsTermsAPlainSumLoses(t *testing.T) {
	t.Parallel()

	// 160 dB is 1e16 of energy, whose ulp is 2. Adding 1 to it rounds back to
	// 1e16 every time, so a plain sum returns exactly the loud level.
	levels := make([]float64, 0, 2001)
	levels = append(levels, 160)

	for range 2000 {
		levels = append(levels, 0)
	}

	got := EnergySum(levels)
	want := 10 * math.Log10(1e16+2000)

	if got <= 160 {
		t.Fatalf("EnergySum = %v: the quiet terms were lost", got)
	}

	// One ulp at 160 dB is 2.8e-14, and the terms are worth 8.7e-13 together.
	if math.Abs(got-want) > 6e-14 {
		t.Fatalf("EnergySum = %v, want %v", got, want)
	}
}

// Energies too large for a float64 are +Inf, not the NaN the compensation makes
// of Inf - Inf.
func TestEnergySumOverflowsToInfinity(t *testing.T) {
	t.Parallel()

	for _, levels := range [][]float64{
		{3100},           // the conversion overflows
		{3100, 60, 3100}, // and stays overflowed
		{3082, 3082},     // each energy is finite, their sum is not
	} {
		if got := EnergySum(levels); !math.IsInf(got, 1) {
			t.Errorf("EnergySum(%v) = %v, want +Inf", levels, got)
		}
	}
}

// A level that is summed alone must not be pushed above itself where a reader
// rounds up to whole dB against a limit.
func TestEnergySumOfOneWholeLevelDoesNotRoundUp(t *testing.T) {
	t.Parallel()

	for level := 30; level <= 100; level++ {
		got := EnergySum([]float64{float64(level)})
		if math.Ceil(got) != float64(level) {
			t.Errorf("EnergySum of %d dB alone = %v, which rounds up to %v", level, got, math.Ceil(got))
		}
	}
}

// TestEnergyAccumulatorIsEnergySumStreamed pins the property a streaming caller
// relies on: adding a slice's terms one by one gives EnergySum of the slice to
// the bit, silence and all.
func TestEnergyAccumulatorIsEnergySumStreamed(t *testing.T) {
	t.Parallel()

	long := make([]float64, 0, 10000)
	for i := range 10000 {
		long = append(long, 30+math.Mod(float64(i)*7.31, 55))
	}

	cases := [][]float64{
		nil,
		{SilenceDB, SilenceThresholdDB},
		{math.NaN(), math.Inf(1), 60},
		{70.1, 40.25, 63.333, -3, 99.99, 12.5, 81.7},
		long,
	}

	for i, levels := range cases {
		var sum EnergyAccumulator

		for _, level := range levels {
			sum.Add(level)
		}

		got, want := sum.Level(), EnergySum(levels)
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("case %d: streamed %v, EnergySum %v", i, got, want)
		}
	}
}
