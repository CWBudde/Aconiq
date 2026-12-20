package schall03

import (
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// The obstacles on a propagation path (Nr. 6.5), leg by leg.
//
// For a reflected path, Nr. 6.6 takes the attenuations "entsprechend dem
// Ausbreitungsweg des reflektierten Schalls". Unfolded, that way is the straight
// line from the source's last image to the receiver, and every obstacle that
// stands across one of its legs is mirrored over the walls the sound meets after
// that leg. Nothing has to be mirrored but the two ends of the line: seen from
// leg k, the source is its image after the walls before the leg, and the
// receiver is its image before the walls after it. Between these two the leg
// lies on one straight line among obstacles that stay where they are, and as
// long as the unfolded path, so crossings, their distance along the path and
// the ways round an obstacle's ends all come out in the unfolded frame.
//
// The sound takes up to three ways past the obstacles (Nr. 6.5, Anmerkung 2):
// over the top of all of them, round all of them on the left, and round all of
// them on the right; see side_ways.go. Each is one diffraction for the whole
// path, over or round the edges of all legs, and their energies add up (Gl. 29).
// A path without a reflection is the case of one leg.
//
// The walls a path bounces off are obstacles like any other here, as are the
// other walls of their building. A leg begins or ends on the wall of its
// bounce, and that touch is no crossing.

// bounceTouchM is how near a bounce a panel crossing is the bounce itself.
const bounceTouchM = 1e-6

// pathLeg is the stretch of a path between two bounces, or between a bounce and
// an end of the path.
type pathLeg struct {
	// start and end are where the leg runs, in the scene.
	start, end geo.Point2D
	// source and receiver are the ends of the whole path as the leg sees them,
	// on the line through start and end.
	source, receiver geo.Point2D
	// fromM and toM are the leg's start and end along the path. They are
	// infinite at the path's own ends, where there is no bounce to touch.
	fromM, toM float64
	// before and after are the walls the leg starts and ends on, nil at the
	// path's own ends.
	before, after *ReflectingWall
}

// endsPath reports whether the leg is the one that reaches the receiver.
func (l *pathLeg) endsPath() bool {
	return l.after == nil
}

// legCrossing is a panel that stands across a leg. Its DistFromSource is
// measured along the whole path.
type legCrossing struct {
	BarrierCrossing

	leg int
	// obstacle is the index of the panel's obstacle in pathShielding.obstacles,
	// once they are listed.
	obstacle int
}

// pathShielding is what stands on one propagation path. It does not depend on
// the height of the Teilquelle, so it is found once for the three of them. Its
// buffers are reused from path to path; it serves one goroutine.
type pathShielding struct {
	barriers []BarrierSegment
	// c2 is C₂ of Gl. 21 for the source class whose paths these are, in D_z
	// of every way past the obstacles.
	c2 float64
	// known is the obstacle of each panel, once it has been asked for.
	known []*obstacle

	legs      []pathLeg
	totalM    float64
	crossings []legCrossing

	// obstacles is listed when the first crossing obstructs the path.
	obstacles []legObstacle
	listed    bool

	// obstructs marks the crossings that obstruct the path at one height, or
	// below the line those that may count (findBelowLine), and stands the
	// obstacles they belong to.
	obstructs, stands []bool

	// belowLine reports that nothing breaks the sight line at this height, and
	// the obstacles that stand are those below it with a D_z above 0 in some
	// band (Nr. 6.5: z negative where source and receiver see each other).
	// belowZ is then z of each crossing, and of each standing obstacle that of
	// its crossing nearest the line, belowEdge, which carries the way over the
	// top.
	belowLine         bool
	belowZ, obstacleZ []float64
	belowEdge         []int

	// counting are the obstacles that count in an octave band, counted those
	// of the band the ways were last found for, and sides the ways round those
	// in pulledFor.
	counting, counted, pulledFor []int
	sides                        [2]sideWay
	pockets                      []pocketObstacle
	search                       pocketSearch

	// pocketFallbacks, where set, counts the searches round a pocket that
	// passed pocketBudget (searchPockets).
	pocketFallbacks *int
	// pocketBudget, where set, is the budget of the searches round a pocket in
	// place of the constant (budgetOr). Only tests set it.
	pocketBudget int
	// done, where set, stops the searches round a pocket once it is closed:
	// the walk the paths belong to is abandoned then (eachSubsegment), so what
	// they come to is never a level.
	done <-chan struct{}

	onLeg        []BarrierCrossing
	obstructing  []BarrierCrossing
	around, hull []stringCorner
	// byX are the corners of a way in order of x (raiseTops).
	byX []int
	// candidates are the ways goRoundPockets chooses from, and raised the
	// corners of one as raiseTops leaves them.
	candidates []pocketCandidate
	raised     []stringCorner
	// reach is what beats what among them (leastShielding).
	reach []bool
	part  []int
}

// newPathShielding is the shielding of a Strecke's paths.
func newPathShielding(barriers []BarrierSegment) *pathShielding {
	return newClassPathShielding(barriers, streckeClass)
}

// newClassPathShielding is the shielding of the paths of a source of class:
// D_z takes its C₂ over the top, round the sides and on reflected paths alike.
func newClassPathShielding(barriers []BarrierSegment, class sourceClass) *pathShielding {
	return &pathShielding{barriers: barriers, c2: class.c2}
}

// direct takes the straight path from source to receiver.
func (s *pathShielding) direct(source, receiver geo.Point2D) {
	s.legs = append(s.legs[:0], directLeg(source, receiver))
	s.totalM = geo.Distance(source, receiver)
	s.find()
}

func directLeg(source, receiver geo.Point2D) pathLeg {
	return pathLeg{
		start: source, end: receiver, source: source, receiver: receiver,
		fromM: math.Inf(-1), toM: math.Inf(1),
	}
}

// along takes a reflection path from source to receiver.
func (s *pathShielding) along(source, receiver geo.Point2D, p *ReflectionPath, walls []ReflectingWall) {
	s.legs = append(s.legs[:0], directLeg(source, receiver))
	s.totalM = geo.Distance(p.EffectiveSource(), receiver)

	for k := range p.Geometries {
		bounce, wall := &p.Geometries[k], &walls[p.Walls[k]]

		// The leg before ends here, and the next one starts with the source
		// mirrored over this wall too. How far the sound has come to the
		// bounce is d_so.
		last := &s.legs[len(s.legs)-1]
		last.end, last.toM, last.after = bounce.ReflectionPoint, bounce.DSO, wall

		next := directLeg(bounce.ReflectionPoint, receiver)
		next.source, next.fromM, next.before = bounce.ImageSource, bounce.DSO, wall
		s.legs = append(s.legs, next)
	}

	// Backwards, the receiver is mirrored over the walls after each leg.
	for k := len(s.legs) - 2; k >= 0; k-- {
		s.legs[k].receiver, _ = MirrorSource(s.legs[k+1].receiver, *s.legs[k].after)
	}

	s.find()
}

// find lists the crossings of every leg, in order along the path.
func (s *pathShielding) find() {
	s.crossings, s.obstacles, s.listed = s.crossings[:0], s.obstacles[:0], false
	s.pulledFor = s.pulledFor[:0]

	for k := range s.legs {
		s.onLeg = s.legs[k].appendCrossings(s.onLeg[:0], s.barriers)
		for _, c := range s.onLeg {
			s.crossings = append(s.crossings, legCrossing{BarrierCrossing: c, leg: k})
		}
	}
}

// attenuation is A_bar of the path per octave band, for one height of source and
// receiver above ground, and zero where nothing obstructs it.
//
// The ways over and round the obstacles add up (Gl. 29):
//
//	A_bar = -10·lg Σ_w 10^(-A_bar,w/10) ≥ 0 dB
//
// All other terms of Gl. 10 and D_I are those of the straight line for every
// way. An obstacle counts in a band only if it is wider than the wavelength
// (Gl. 17), and one that does not is not there in that band. Below the sight
// line, an obstacle counts in a band only while its D_z there is above 0.
func (s *pathShielding) attenuation(sourceHeightM, receiverHeightM float64, agrBandValues BeiblattSpectrum) BeiblattSpectrum {
	var (
		abar BeiblattSpectrum
		ways shieldedWays
	)

	if s.totalM <= 0 || !s.findStanding(sourceHeightM, receiverHeightM) {
		return abar
	}

	s.counted = s.counted[:0]

	for f, fm := range BeiblattOctaveBandFrequencies {
		// Above the line, obstacles are only added as the wavelength falls;
		// below it, one also drops out where its D_z reaches 0.
		if s.countIn(wavelength(fm)); !slices.Equal(s.counting, s.counted) {
			s.counted = append(s.counted[:0], s.counting...)
			ways = s.ways(sourceHeightM, receiverHeightM, agrBandValues)
		}

		abar[f] = ways.sum(f)
	}

	return abar
}

// shieldedWays is A_bar of each way past the obstacles.
type shieldedWays struct {
	abar  [3]BeiblattSpectrum
	count int
}

func (w *shieldedWays) add(abar BeiblattSpectrum) {
	w.abar[w.count] = abar
	w.count++
}

// sum is A_bar of all ways together in band f, 0 without a way. It is never
// negative: where A_gr is about as large as D_z, the way over the top alone lets
// all of the sound through (Gl. 19), and the ways round the sides add to that, but
// an obstacle makes no path louder than it is without one.
func (w *shieldedWays) sum(f int) float64 {
	if w.count == 0 {
		return 0
	}

	if w.count == 1 {
		return w.abar[0][f]
	}

	var passed float64
	for i := range w.count {
		passed += math.Pow(10, -0.1*w.abar[i][f])
	}

	return max(-10*math.Log10(passed), 0)
}

// ways is the ways past the counting obstacles: over the top of them, and round
// them on either side.
func (s *pathShielding) ways(sourceHeightM, receiverHeightM float64, agrBandValues BeiblattSpectrum) shieldedWays {
	var ways shieldedWays

	var wayRound, ok bool
	if s.belowLine {
		wayRound, ok = s.wayOverBelowLine(&ways, sourceHeightM, receiverHeightM, agrBandValues)
	} else {
		wayRound, ok = s.wayOverTheTop(&ways, sourceHeightM, receiverHeightM, agrBandValues)
	}

	if !ok || !wayRound {
		return ways
	}

	// The strings do not depend on the heights, only on what they go round. On
	// either side of the sight line they are the same.
	if !slices.Equal(s.pulledFor, s.counting) {
		s.pulledFor = append(s.pulledFor[:0], s.counting...)
		s.pullStrings()
	}

	for i := range s.sides {
		if side := &s.sides[i]; side.open {
			ways.add(computeAbarWithC2(s.c2, side.geometry(sourceHeightM, receiverHeightM, s.totalM), agrBandValues))
		}
	}

	return ways
}

// wayOverTheTop adds the way over the obstacles that break the sight line and
// count, over the edges the rubber band touches. It reports whether there is a
// way round them, and whether there is any way at all.
func (s *pathShielding) wayOverTheTop(ways *shieldedWays, sourceHeightM, receiverHeightM float64, agrBandValues BeiblattSpectrum) (wayRound, ok bool) {
	s.obstructing = s.obstructing[:0]
	wayRound = true

	for i := range s.crossings {
		if c := &s.crossings[i]; s.obstructs[i] && slices.Contains(s.counting, c.obstacle) {
			s.obstructing = append(s.obstructing, c.BarrierCrossing)
			wayRound = wayRound && !s.obstacles[c.obstacle].inYard
		}
	}

	edges := SelectDiffractionEdges(sourceHeightM, receiverHeightM, s.totalM, s.obstructing)
	if len(edges) == 0 {
		return false, false
	}

	ways.add(computeAbarWithC2(s.c2, ComputeBarrierGeometryFromEdges(edges, sourceHeightM, receiverHeightM, s.totalM), agrBandValues))

	return wayRound, true
}

// wayOverBelowLine adds the way over the counting obstacles where all of them
// stand below the sight line. A rubber band from source to receiver touches no
// edge then: the way goes over the one edge of least negative z, a single
// diffraction (C₃ = 1) with K_met = 1 (Gl. 24). Of two edges as near the line,
// the one nearer the source carries it. It reports what wayOverTheTop does.
func (s *pathShielding) wayOverBelowLine(ways *shieldedWays, sourceHeightM, receiverHeightM float64, agrBandValues BeiblattSpectrum) (wayRound, ok bool) {
	best := -1
	wayRound = true

	for _, i := range s.counting {
		if best < 0 || s.obstacleZ[i] > s.obstacleZ[best] {
			best = i
		}

		wayRound = wayRound && !s.obstacles[i].inYard
	}

	if best < 0 {
		return false, false
	}

	edge := s.crossings[s.belowEdge[best]].BarrierCrossing
	ways.add(computeAbarWithC2(s.c2, belowLineGeometry(edge, sourceHeightM, receiverHeightM, s.totalM), agrBandValues))

	return wayRound, true
}

// belowLineGeometry is the way over the edge of a crossing that does not break
// the sight line: that of singleEdgeGeometry, with z negative (Nr. 6.5).
func belowLineGeometry(c BarrierCrossing, sourceHeightM, receiverHeightM, totalM float64) BarrierGeometry {
	edges := [1]DiffractionEdge{{
		Point: c.Point, HeightM: c.Barrier.TopHeightM, DistFromSource: c.DistFromSource,
		BarrierIdx: c.BarrierIdx, Barrier: c.Barrier,
	}}

	g := ComputeBarrierGeometryFromEdges(edges[:], sourceHeightM, receiverHeightM, totalM)
	// ds + dr ≥ d for any edge; rounding must not turn the sign.
	g.Z = -max(g.Z, 0)

	return g
}

// findStanding finds the obstacles that stand on the path at this height and
// puts them into the unfolded frame. It reports whether there are any.
//
// Those are the obstacles that break the sight line. Where none does, they are
// those below it whose D_z is above 0 in some band (mayCountBelowLine); which
// of these count in a band is left to countIn.
func (s *pathShielding) findStanding(sourceHeightM, receiverHeightM float64) bool {
	s.obstructs = s.obstructs[:0]
	found := false

	for i := range s.crossings {
		obstructs := IsObstructing(s.crossings[i].BarrierCrossing, sourceHeightM, receiverHeightM, s.totalM)
		s.obstructs = append(s.obstructs, obstructs)
		found = found || obstructs
	}

	s.belowLine = !found
	if s.belowLine && !s.findBelowLine(sourceHeightM, receiverHeightM) {
		return false
	}

	if !s.listed {
		s.listObstacles()
	}

	s.stands = append(s.stands[:0], make([]bool, len(s.obstacles))...)
	if s.belowLine {
		s.obstacleZ = append(s.obstacleZ[:0], make([]float64, len(s.obstacles))...)
		s.belowEdge = append(s.belowEdge[:0], make([]int, len(s.obstacles))...)
	}

	for i, obstructs := range s.obstructs {
		if !obstructs {
			continue
		}

		k := s.crossings[i].obstacle

		o := &s.obstacles[k]
		if len(o.placed) == 0 {
			s.place(o)
		}

		// Of the crossings of one obstacle, the one nearest the line carries
		// the way over it, and of two as near the first along the path.
		if s.belowLine && (!s.stands[k] || s.belowZ[i] > s.obstacleZ[k]) {
			s.obstacleZ[k], s.belowEdge[k] = s.belowZ[i], i
		}

		s.stands[k] = true
	}

	return true
}

// findBelowLine finds z of every crossing where nothing breaks the sight line,
// and marks in obstructs those that may count in some band. It reports whether
// there are any.
//
// It is the pre-filter that keeps the cost of the rule down: most crossings are
// far enough below the line to count in no band, and their obstacles are
// neither listed nor placed.
func (s *pathShielding) findBelowLine(sourceHeightM, receiverHeightM float64) bool {
	s.belowZ = s.belowZ[:0]
	found := false

	for i := range s.crossings {
		z := belowLineGeometry(s.crossings[i].BarrierCrossing, sourceHeightM, receiverHeightM, s.totalM).Z
		s.belowZ = append(s.belowZ, z)

		counts := mayCountBelowLine(s.c2, z)
		s.obstructs[i] = counts
		found = found || counts
	}

	return found
}

// countIn makes the standing obstacles that count in the band of the
// wavelength the counting ones: those wider than it (Gl. 17), and below the
// sight line those whose D_z is above 0 there.
func (s *pathShielding) countIn(wavelengthM float64) {
	s.counting = s.counting[:0]

	for i, stands := range s.stands {
		if !stands || s.obstacles[i].widthM <= wavelengthM {
			continue
		}

		if s.belowLine && barrierDzWithC2(s.c2, wavelengthM, 1, s.obstacleZ[i], 1) <= 0 {
			continue
		}

		s.counting = append(s.counting, i)
	}
}

// listObstacles names the obstacle of every crossing.
func (s *pathShielding) listObstacles() {
	s.listed = true

	for i := range s.crossings {
		c := &s.crossings[i]
		known := s.obstacleAt(c.BarrierIdx)

		c.obstacle = slices.IndexFunc(s.obstacles, func(o legObstacle) bool { return o.leg == c.leg && o.obstacle == known })
		if c.obstacle >= 0 {
			continue
		}

		c.obstacle = len(s.obstacles)
		s.addObstacle(known, c.leg)
	}
}

// addObstacle lists an obstacle on a leg, in the memory of an earlier path.
func (s *pathShielding) addObstacle(known *obstacle, leg int) {
	var placed []placedVertex

	if n := len(s.obstacles); n < cap(s.obstacles) {
		placed = s.obstacles[:n+1][n].placed[:0]
	}

	s.obstacles = append(s.obstacles, legObstacle{obstacle: known, leg: leg, placed: placed})
}
