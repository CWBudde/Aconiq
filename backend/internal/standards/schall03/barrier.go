package schall03

import "math"

// speedOfSound is the reference speed of sound in m/s used for wavelength
// calculation in the barrier diffraction formulas.
const speedOfSound = 340.0

// c2Strecke is the constant C₂ = 40 for Eisenbahn Strecke (Gl. 21).
const c2Strecke = 40.0

// c2Rangierbahnhof is C₂=20 for flächenhafte Bahnanlagen (Rangier- und
// Umschlagbahnhöfe) per Gl. 21 note.
const c2Rangierbahnhof = 20.0

// DzCapSingle is the maximum allowed D_z of the way over a single diffraction
// edge (dB).
const DzCapSingle = 20.0

// DzCapDouble is the maximum allowed D_z of the way over two edges or more (dB).
const DzCapDouble = 25.0

// BarrierGeometry holds the geometry parameters for one source–barrier–receiver
// propagation path, sufficient to compute Gl. 18-26.
type BarrierGeometry struct {
	// Ds is the source-to-barrier-top distance [m].
	Ds float64
	// Dr is the barrier-top-to-receiver distance [m].
	Dr float64
	// D is the direct (unobstructed) source–receiver distance [m].
	D float64
	// Z is the path length difference (ds+dr) - d [m].
	// Positive Z means the barrier adds path length.
	Z float64
	// E is the barrier thickness (distance between two edges for a wide
	// barrier / double barrier) [m].  0 for a thin single barrier.
	E float64
	// DPar is the component of path difference parallel to the track axis [m].
	// Used only for Gl. 25 (parallel barrier edges).
	DPar float64
	// Habs is the height of the absorbing surface at the barrier base [m].
	// Used for D_refl correction (Gl. 20).
	Habs float64
	// ReflectiveWall is true when the source-side diffraction edge belongs to a
	// reflective (i.e. non-absorbing) noise barrier.  D_refl (Gl. 20) models the
	// multiple reflection between a *reflektierende* Schallschutzwand and the
	// wagon body, so it must not be applied to absorbing walls.
	ReflectiveWall bool
	// IsDouble is true when two separate barrier edges are present.
	IsDouble bool
	// TopDiffraction is true when the path goes over the barrier top rather
	// than around its lateral edge.
	TopDiffraction bool
}

// wavelength returns the acoustic wavelength for an octave-band centre
// frequency in Hz.
func wavelength(fm float64) float64 {
	return speedOfSound / fm
}

// barrierDzWithC2 computes the screening attenuation per Gl. 21.
// Use c2=c2Strecke (40) for Eisenbahn/Strassenbahn Strecken or
// c2=c2Rangierbahnhof (20) for Rangier- und Umschlagbahnhöfe.
//
// z is negative where source and receiver see each other (Nr. 6.5), and K_met
// is 1 then (Gl. 24): D_z is 10·lg 3 = 4.77 dB on the sight line and falls to 0
// at z = −2λ/(C₂·C₃). Below that it is 0, as Anmerkung 4 replaces a negative
// value; the logarithm of a value under 1 is never taken.
func barrierDzWithC2(c2, lambda, c3, z, kmet float64) float64 {
	arg := 3.0 + c2/lambda*c3*z*kmet
	if arg <= 1 {
		return 0
	}

	return 10.0 * math.Log10(arg)
}

// mayCountBelowLine reports whether an edge at z ≤ 0 below the sight line has a
// D_z above 0 (C₃ = 1, K_met = 1) in any octave band. For z ≤ 0 the argument
// of Gl. 21 only falls with the wavelength, in floating point too, so the
// lowest band decides. Multiplying by C₃ = K_met = 1 is exact, so this is
// barrierDzWithC2(c2, λ, 1, z, 1) > 0 of that band to the bit.
func mayCountBelowLine(c2, z float64) bool {
	return 3.0+c2/wavelength(BeiblattOctaveBandFrequencies[0])*z > 1
}

// barrierDz computes the screening attenuation per Gl. 21 using C₂=40
// (Eisenbahn Strecke).
//
//	D_z = 10·lg(3 + C₂/λ · C₃ · z · K_met)
//
// lambda: acoustic wavelength [m]
// c3:   multiple-diffraction factor C₃ (1.0 for single barrier)
// z:    path length difference [m]
// kmet: meteorological correction factor
//
// Returns 0 where z is so far below the sight line that Gl. 21 drops under 0.
func barrierDz(lambda, c3, z, kmet float64) float64 {
	return barrierDzWithC2(c2Strecke, lambda, c3, z, kmet)
}

// kmet computes the meteorological correction factor per Gl. 23-24.
//
//	K_met = exp(-1/2000 · sqrt(ds·dr·d / (2·z)))  for z > 0
//	K_met = 1                                       for z ≤ 0
func kmet(ds, dr, d, z float64) float64 {
	if z <= 0 {
		return 1.0
	}

	return math.Exp(-1.0 / 2000.0 * math.Sqrt(ds*dr*d/(2.0*z)))
}

// pathDifferenceParallel computes z per Gl. 25 for parallel barrier edges.
//
//	z = sqrt((d_s + d_r + e)² + d_∥²) - d
//
// ds:   source-to-edge distance [m]
// dr:   edge-to-receiver distance [m]
// e:    barrier thickness [m]
// dPar: lateral (parallel-to-track) component of offset [m]
// d:    direct source–receiver distance [m]
func pathDifferenceParallel(ds, dr, e, dPar, d float64) float64 {
	total := ds + dr + e
	return math.Sqrt(total*total+dPar*dPar) - d
}

// pathDifferenceNonParallel computes z per Gl. 26 for non-parallel barrier
// edges (no lateral offset).
//
//	z = (d_s + d_r + e) - d
func pathDifferenceNonParallel(ds, dr, e, d float64) float64 {
	return ds + dr + e - d
}

// c3Multiple computes the additional screening factor C₃ for wide barriers
// with two diffraction edges per Gl. 22.
//
//	C₃ = (1 + (5λ/e)²) / (1/3 + (5λ/e)²)
func c3Multiple(lambda, e float64) float64 {
	if e <= 0 {
		return 1.0
	}

	ratio := 5.0 * lambda / e

	return (1.0 + ratio*ratio) / (1.0/3.0 + ratio*ratio)
}

// dReflMaxDsM is the maximum source-to-diffraction-edge distance d_s for which
// D_refl applies (Gl. 20: "reflektierende Schallschutzwände im Abstand
// d_s ≤ 5 m"; Anmerkung 5: "Bei Abständen > 5 m zwischen Schallquelle und
// reflektierender Schallschutzwand kann D_refl vernachlässigt werden").
const dReflMaxDsM = 5.0

// drefl computes the correction for reflective barriers with an absorbing base
// per Gl. 20.
//
//	D_refl = (3 - h_abs/1 m) dB ≥ 0 dB
//
// Gl. 20 restricts this to *reflektierende* Schallschutzwände at a distance
// d_s ≤ 5 m from the source that carry an absorbing base (Sockel) of height
// h_abs above the Schienenoberkante.  Both conditions are enforced here: an
// absorbing wall, or one further away than d_s = 5 m, gets D_refl = 0 dB and
// therefore keeps its full insertion loss.
func drefl(geom BarrierGeometry) float64 {
	if !geom.ReflectiveWall || geom.Ds > dReflMaxDsM {
		return 0.0
	}

	return math.Max(3.0-geom.Habs, 0.0)
}

// ComputeAbarYard is ComputeAbar for a path from a source of a Rangier- oder
// Umschlagbahnhof: D_z with C₂ = 20 (Gl. 21, "für flächenhafte Bahnanlagen
// mit Schallquellenarten nach Tabelle 10"). It is the formula the scene chain
// applies to such a source's ways (sourceClass), limit included: D_z is
// limited over the top only.
func ComputeAbarYard(geom BarrierGeometry, agrBandValues BeiblattSpectrum) BeiblattSpectrum {
	return computeAbarWithC2(c2Rangierbahnhof, geom, agrBandValues)
}

// ComputeAbar computes the barrier attenuation A_bar for a single propagation
// path per Gl. 18-19, returning frequency-dependent values across all 8
// Beiblatt octave bands.
//
// Gl. 18 (lateral diffraction):  A_bar = D_z              ≥ 0 dB
// Gl. 19 (top diffraction):      A_bar = D_z - D_refl - A_gr ≥ 0 dB
//
// agrBandValues supplies A_gr per octave band (for top diffraction paths).
// If geom.TopDiffraction is false, agrBandValues is ignored.
//
// D_z is limited to DzCapSingle or DzCapDouble for top diffraction only. Nr. 6.5
// gives the limit for "dünne" and "dicke Schallschirme", so Aconiq reads it as
// one of the way through the thickness of a screen. Limited, the way round the
// end of a wall several hundred metres long would let through as much as the way
// over it.
//
// C₂ is 40, that of a Strecke; ComputeAbarYard is the same with 20.
func ComputeAbar(geom BarrierGeometry, agrBandValues BeiblattSpectrum) BeiblattSpectrum {
	return computeAbarWithC2(c2Strecke, geom, agrBandValues)
}

// computeAbarWithC2 is A_bar of one way with D_z of Gl. 21 taking c2.
func computeAbarWithC2(c2 float64, geom BarrierGeometry, agrBandValues BeiblattSpectrum) BeiblattSpectrum {
	dzCap := DzCapSingle
	if geom.IsDouble {
		dzCap = DzCapDouble
	}

	if !geom.TopDiffraction {
		dzCap = math.Inf(1)
	}

	var result BeiblattSpectrum

	for f := range NumBeiblattOctaveBands {
		fm := BeiblattOctaveBandFrequencies[f]
		lam := wavelength(fm)

		c3 := 1.0
		if geom.IsDouble && geom.E > 0 {
			c3 = c3Multiple(lam, geom.E)
		}

		km := kmet(geom.Ds, geom.Dr, geom.D, geom.Z)
		dz := barrierDzWithC2(c2, lam, c3, geom.Z, km)

		if dz > dzCap {
			dz = dzCap
		}

		var abar float64

		if geom.TopDiffraction {
			// Gl. 19: A_bar = D_z - D_refl - A_gr ≥ 0
			dr := drefl(geom)
			abar = math.Max(dz-dr-agrBandValues[f], 0)
		} else {
			// Gl. 18: A_bar = D_z ≥ 0
			abar = math.Max(dz, 0)
		}

		result[f] = abar
	}

	return result
}
