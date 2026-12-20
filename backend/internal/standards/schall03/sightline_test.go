package schall03

import (
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Obstacles below the sight line (Nr. 6.5): where source and receiver see each
// other, z carries a negative sign, K_met is 1 (Gl. 24), and D_z of Gl. 21 falls
// from 10·lg 3 = 4.77 dB at the line to 0 at z = −2λ/(C₂·C₃).

// dzByHand is Gl. 21 with C₃ = 1 and K_met = 1, negative values replaced by 0
// (Nr. 6.5, Anmerkung 4).
func dzByHand(c2, lambdaM, z float64) float64 {
	arg := 3 + c2*z/lambdaM
	if arg <= 1 {
		return 0
	}

	return 10 * math.Log10(arg)
}

func TestBarrierDzAtAndBelowTheSightLine(t *testing.T) {
	t.Parallel()

	for _, c2 := range []float64{c2Strecke, c2Rangierbahnhof} {
		for _, fm := range []float64{63, 1000} {
			lam := wavelength(fm)
			// d_s, d_r and d are those of an edge on or under the line; K_met
			// must not read them for z ≤ 0.
			at := func(z float64) float64 { return barrierDzWithC2(c2, lam, 1, z, kmet(40, 60, 100, z)) }

			almostEqualBarrier(t, at(0), 10*math.Log10(3), 1e-12, "D_z(z=0)")
			almostEqualBarrier(t, at(-lam/c2), 10*math.Log10(2), 1e-12, "D_z(z=-λ/C₂)")
			almostEqualBarrier(t, at(-2*lam/c2), 0, 1e-12, "D_z(z=-2λ/C₂)")
			almostEqualBarrier(t, at(-3*lam/c2), 0, 0, "D_z(z=-3λ/C₂)")
		}
	}
}

// sightLineScene is a straight wall across the path from (0,0) to (100,0), at
// x = 40, reaching halfY to either side, with the line of sight 2 m high.
func sightLineScene(topM, halfY float64) []BarrierSegment {
	return []BarrierSegment{{
		A: geo.Point2D{X: 40, Y: -halfY}, B: geo.Point2D{X: 40, Y: halfY},
		TopHeightM: topM, ObstacleID: "wall",
	}}
}

const sightLineHeightM = 2.0

// zBelow is z of the top of the wall at x = 40 when it lies under the line,
// with the sign Nr. 6.5 gives it.
func zBelow(topM float64) float64 {
	dh := sightLineHeightM - topM
	return -(math.Hypot(40, dh) + math.Hypot(60, dh) - 100)
}

// A wall 4 km long has ways round its ends some 3.9 km longer than the line.
// Their D_z is above 44 dB in every band, against at most 4.77 dB over the top,
// so the two together change A_bar by less than 10·lg(1 + 2·10^(−(44−4.77)/10))
// ≈ 0.001 dB.
const farSidesToleranceDB = 0.002

func TestWallBelowTheSightLineShieldsWhileDzIsPositive(t *testing.T) {
	t.Parallel()

	// 0.69 m under the line, z ≈ −0.01 m: with C₂ = 40 the wall counts from 63
	// Hz to 1 kHz (−2λ/C₂ = −0.017 m there) and not from 2 kHz (−0.0085 m).
	const topM = 1.31

	z := zBelow(topM)

	for _, tc := range []struct {
		name  string
		class sourceClass
	}{{"strecke", streckeClass}, {"rangier", rangierClass}} {
		s := newClassPathShielding(sightLineScene(topM, 2000), tc.class)
		s.direct(geo.Point2D{}, geo.Point2D{X: 100})
		got := s.attenuation(sightLineHeightM, sightLineHeightM, BeiblattSpectrum{})

		for f, fm := range BeiblattOctaveBandFrequencies {
			want := dzByHand(tc.class.c2, wavelength(fm), z)
			if math.Abs(got[f]-want) > farSidesToleranceDB {
				t.Errorf("%s %g Hz: A_bar = %.6f dB, want %.6f (z = %.6f m)", tc.name, fm, got[f], want, z)
			}

			if want == 0 && got[f] != 0 {
				t.Errorf("%s %g Hz: the wall does not count, A_bar = %g", tc.name, fm, got[f])
			}
		}
	}

	// The two classes part at 2 kHz: C₂ = 20 halves the slope, and the wall
	// still counts there for a yard source only.
	strecke := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, sightLineScene(topM, 2000), BeiblattSpectrum{})

	yard := newClassPathShielding(sightLineScene(topM, 2000), rangierClass)
	yard.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if got := yard.attenuation(sightLineHeightM, sightLineHeightM, BeiblattSpectrum{}); strecke[5] != 0 || got[5] <= 0 {
		t.Errorf("2 kHz: Strecke %g dB, yard %g dB; want 0 and above 0", strecke[5], got[5])
	}
}

// The ways round the ends of a short wall below the line are those of a wall
// above it: a corner at each end, as high as the wall (Gl. 18, 26), and z the
// detour in plan.
func TestWallBelowTheSightLineHasItsSideWays(t *testing.T) {
	t.Parallel()

	const (
		topM  = 1.9
		halfY = 5.0
	)

	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, sightLineScene(topM, halfY), BeiblattSpectrum{})

	dh := sightLineHeightM - topM
	ds := math.Hypot(math.Hypot(40, halfY), dh)
	dr := math.Hypot(math.Hypot(60, halfY), dh)
	zSide := ds + dr - 100
	kmSide := math.Exp(-math.Sqrt(ds*dr*100/(2*zSide)) / 2000)

	for f, fm := range BeiblattOctaveBandFrequencies {
		lam := wavelength(fm)
		top := dzByHand(c2Strecke, lam, zBelow(topM))
		side := 10 * math.Log10(3+c2Strecke/lam*zSide*kmSide)
		want := max(-10*math.Log10(math.Pow(10, -top/10)+2*math.Pow(10, -side/10)), 0)

		almostEqualBarrier(t, got[f], want, 1e-9, "A_bar with both ways round the ends")
	}
}

// Of two walls below the line, the one of least negative z carries the way
// over the top, alone and with C₃ = 1.
func TestLeastNegativeEdgeCarriesTheWayOverTheTop(t *testing.T) {
	t.Parallel()

	walls := []BarrierSegment{
		{A: geo.Point2D{X: 30, Y: -2000}, B: geo.Point2D{X: 30, Y: 2000}, TopHeightM: 1.7, ObstacleID: "near"},
		{A: geo.Point2D{X: 70, Y: -2000}, B: geo.Point2D{X: 70, Y: 2000}, TopHeightM: 1.8, ObstacleID: "far"},
	}

	zOf := func(xM, topM float64) float64 {
		dh := sightLineHeightM - topM
		return -(math.Hypot(xM, dh) + math.Hypot(100-xM, dh) - 100)
	}
	zNear, zFar := zOf(30, 1.7), zOf(70, 1.8)

	if zFar <= zNear {
		t.Fatalf("the scene must have the far wall nearer the line: z %g, %g", zNear, zFar)
	}

	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, walls, BeiblattSpectrum{})

	for f, fm := range BeiblattOctaveBandFrequencies {
		want := dzByHand(c2Strecke, wavelength(fm), zFar)
		if math.Abs(got[f]-want) > farSidesToleranceDB {
			t.Errorf("%g Hz: A_bar = %.6f dB, want %.6f over the far wall alone", fm, got[f], want)
		}
	}
}

// The level does not jump as the top of a wall rises through the line. With
// 1 mm steps from 0.5 m under the line to 0.5 m over it, D_z changes by at most
// some 0.06 dB a step: its steepest slope in this sweep is under 60 dB/m, at
// 8 kHz where it reaches 0 under the line. Before Aconiq took the sign of z,
// A_bar jumped by up to 4.77 dB at the line.
func TestRisingEdgeKeepsTheLevelContinuous(t *testing.T) {
	t.Parallel()

	const (
		stepM       = 0.001
		toleranceDB = 0.1
	)

	for _, agr := range []float64{0, 2} {
		var agrBands BeiblattSpectrum
		for f := range agrBands {
			agrBands[f] = agr
		}

		var last BeiblattSpectrum

		for i := range 1001 {
			topM := sightLineHeightM - 0.5 + float64(i)*stepM
			got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, sightLineScene(topM, 2000), agrBands)

			if i > 0 {
				for f := range got {
					if jump := math.Abs(got[f] - last[f]); jump > toleranceDB {
						t.Fatalf("A_gr %g dB, %g Hz: A_bar jumps by %.4f dB as the top rises to %.3f m", agr, BeiblattOctaveBandFrequencies[f], jump, topM)
					}
				}
			}

			last = got
		}
	}
}

// A wall under the line changes nothing on a path another obstacle obstructs:
// that path keeps its bits.
func TestObstructedPathIgnoresWallsBelowTheLine(t *testing.T) {
	t.Parallel()

	high := BarrierSegment{A: geo.Point2D{X: 40, Y: -8}, B: geo.Point2D{X: 40, Y: 8}, TopHeightM: 4, ObstacleID: "high"}
	low := BarrierSegment{A: geo.Point2D{X: 70, Y: -3}, B: geo.Point2D{X: 70, Y: 3}, TopHeightM: 1.95, ObstacleID: "low"}
	agr := BeiblattSpectrum{1, 1, 1, 1, 1, 1, 1, 1}

	alone := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, []BarrierSegment{high}, agr)
	both := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, sightLineHeightM, sightLineHeightM, []BarrierSegment{high, low}, agr)

	if alone != both {
		t.Errorf("A_bar %v with the low wall, %v without", both, alone)
	}
}

// The pre-filter lets through every z that counts in some band, and no other.
func TestBelowLinePrefilterMatchesTheBands(t *testing.T) {
	t.Parallel()

	for _, c2 := range []float64{c2Strecke, c2Rangierbahnhof} {
		edge := -2 * wavelength(BeiblattOctaveBandFrequencies[0]) / c2

		for _, z := range []float64{
			0, -1e-12, -0.01, edge / 2,
			math.Nextafter(edge, 0), edge, math.Nextafter(edge, math.Inf(-1)), 2 * edge, -100,
		} {
			counts := false

			for _, fm := range BeiblattOctaveBandFrequencies {
				counts = counts || barrierDzWithC2(c2, wavelength(fm), 1, z, 1) > 0
			}

			if got := mayCountBelowLine(c2, z); got != counts {
				t.Errorf("C₂ = %g, z = %g: pre-filter %v, bands %v", c2, z, got, counts)
			}
		}
	}
}
