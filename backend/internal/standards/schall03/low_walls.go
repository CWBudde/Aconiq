package schall03

import (
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// Low noise walls (Nr. 6.5):
//
//	Für niedrige Schallschutzwände 1,0 m > h_LSW > 0,5 m mit einem Abstand von
//	d_s < 2 m zur nächstgelegenen Gleisachse ist die Höhe h_LSW über der
//	Schienenoberkante für die Schallausbreitungsberechnung um 30 Prozent zu
//	reduzieren.
//
// Both limits on each quantity are excluded, as the text has them: a wall whose
// top stands exactly 0.5 m or 1.0 m over the rail, or exactly 2 m from the
// axis, keeps its height.
const (
	lowWallMinAboveRailM = 0.5
	lowWallMaxAboveRailM = 1.0
	lowWallMaxDistanceM  = 2.0
	lowWallReduction     = 0.3
)

// withLowNoiseWalls is the scene with the low noise walls of Nr. 6.5 at the
// height the propagation is to compute them at.
//
// It reads each wall piece, one BarrierSegment, on its own:
//
//   - d_s is the distance from the piece's nearest point to the nearest track
//     axis, a TrackSegment's centerline. A piece that reaches into the 2 m zone
//     at one end only is a low wall all along. A Gleisachse is a track with
//     movements on it, so a yard movement track (TrackSegment.Rangier) is one
//     as a Strecke is; a RangierSource is not — neither a Beiblatt 3 source,
//     which stands on a track drawn as its own TrackSegment if it carries
//     movements, nor the push path of Abdrücken, whose rolling noise Tabelle 10
//     leaves out.
//   - h_LSW is the height of the piece's top over the Schienenoberkante of that
//     track: the ground under the piece where it is nearest to the track, plus
//     TopHeightM, less the track's ElevationM. A piece parallel to the track is
//     nearest along a stretch, and the ground is read at its middle
//     (nearestTrackAxis). The ground is the terrain's height there, or the
//     reference plane, 0, in a scene without a terrain. Where the terrain has
//     no height at that point, nothing says where the wall's foot is, and the
//     piece keeps its height.
//   - Where d_s < 2 m and 0.5 m < h_LSW < 1.0 m, the top is lowered by 30
//     percent of h_LSW. The foot stays where it is, so TopHeightM, a height
//     above the ground, becomes TopHeightM − 0.3·h_LSW. BaseHeightM, which only
//     D_refl reads, is not touched.
//
// A ReflectingWall that is not part of a building, the copy a reflective
// barrier carries for its reflection, is read the same way from its own A, B
// and HeightM. That is the piece it copies, so both come out at the same
// height. A building is no Schallschutzwand: its panels and walls keep their
// height. A building is told from a wall by its BuildingRef and nothing else,
// so a panel of a building that names none is computed as a wall.
//
// Of several tracks equally near a piece, the first in Segments decides; the
// way the piece and the tracks are drawn does not.
//
// A piece the rule lowers keeps its height as built (asBuiltTopM), and Validate
// checks that one: it is the input, and a top lowered under the base or under
// the ground is what the rule asks for. The rule is not idempotent on the
// heights, 0.95 m becoming 0.665 m and that 0.4655 m, so a piece that carries a
// height as built has been through it and is passed over. The scene's entry
// points apply it to the scene they are given; nothing below them does.
//
// It never writes to the caller's slices: receivers are computed over one
// scene concurrently.
func (s NormativeScene) withLowNoiseWalls() NormativeScene {
	var barriers []BarrierSegment

	for i, b := range s.Barriers {
		if b.BuildingRef != "" || b.asBuiltTopM != 0 || b.Validate() != nil {
			continue
		}

		top, ok := s.lowNoiseWallTop(b.A, b.B, b.TopHeightM)
		if !ok {
			continue
		}

		if barriers == nil {
			barriers = append([]BarrierSegment(nil), s.Barriers...)
		}

		barriers[i].asBuiltTopM, barriers[i].TopHeightM = b.TopHeightM, top
	}

	var walls []ReflectingWall

	for i, w := range s.Walls {
		if w.BuildingRef != "" || w.asBuiltHeightM != 0 || w.Validate() != nil {
			continue
		}

		height, ok := s.lowNoiseWallTop(w.A, w.B, w.HeightM)
		if !ok {
			continue
		}

		if walls == nil {
			walls = append([]ReflectingWall(nil), s.Walls...)
		}

		walls[i].asBuiltHeightM, walls[i].HeightM = w.HeightM, height
	}

	if barriers != nil {
		s.Barriers = barriers
	}

	if walls != nil {
		s.Walls = walls
	}

	return s
}

// lowNoiseWallTop is the top a wall piece from a to b, topM high above the
// ground, is computed at under the rule, and whether the rule lowers it.
func (s NormativeScene) lowNoiseWallTop(a, b geo.Point2D, topM float64) (float64, bool) {
	foot, distanceM, track, found := s.nearestTrackAxis(a, b)
	if !found || !(distanceM < lowWallMaxDistanceM) {
		return 0, false
	}

	groundZ := 0.0

	if s.Terrain != nil {
		z, ok := s.Terrain.ElevationAt(foot.X, foot.Y)
		if !ok {
			return 0, false
		}

		groundZ = z
	}

	aboveRailM := groundZ + topM - s.Segments[track].ElevationM
	if !(aboveRailM > lowWallMinAboveRailM && aboveRailM < lowWallMaxAboveRailM) {
		return 0, false
	}

	// The conversion keeps the product from being fused into the subtraction,
	// which some architectures would round differently.
	return topM - float64(lowWallReduction*aboveRailM), true
}

// nearTolerance is how much farther from a track than the nearest point of a
// piece another point of it may be and still count as nearest, and how much
// farther than the nearest track another one may be and still be as near. A
// piece parallel to a track is nearest to it along a whole stretch, and
// rounding must not pick one point of it, nor one of two tracks equally near:
// what geo.HullCollinearToleranceM says of the rubber band holds here too.
const nearTolerance = geo.HullCollinearToleranceM

// nearestTrackAxis is where the piece from a to b stands for the rule: the
// middle of the stretch of it nearest to the nearest track axis, its distance
// from that axis, and the index of that track in Segments. found is false when
// no track has an axis to measure from.
//
// The nearest track is the first in Segments whose axis comes within
// nearTolerance of the nearest any axis comes. The stretch is every point of
// the piece within nearTolerance of that track's distance from any leg of the
// track: one point where the piece and the track run apart, the overlap where
// they run side by side, and over several legs the whole extent of their
// stretches. Its middle is the same whichever way the piece and the track are
// drawn and however the track is cut into legs, because the piece and every leg
// are first put in one order (canonical) and the stretch is a minimum and a
// maximum.
func (s NormativeScene) nearestTrackAxis(a, b geo.Point2D) (geo.Point2D, float64, int, bool) {
	p0, p1 := canonical(a, b)

	distances := make([]float64, len(s.Segments))
	nearestM := math.Inf(1)

	for i, segment := range s.Segments {
		distances[i] = math.Inf(1)

		eachLegCandidate(p0, p1, segment.TrackCenterline, func(c nearCandidate) {
			if c.distanceM < distances[i] {
				distances[i] = c.distanceM
			}
		})

		if distances[i] < nearestM {
			nearestM = distances[i]
		}
	}

	track := slices.IndexFunc(distances, func(d float64) bool { return d <= nearestM+nearTolerance })
	if track < 0 || math.IsInf(nearestM, 1) {
		return geo.Point2D{}, 0, 0, false
	}

	distanceM := distances[track]
	lo, hi := math.Inf(1), math.Inf(-1)

	eachLegCandidate(p0, p1, s.Segments[track].TrackCenterline, func(c nearCandidate) {
		if c.distanceM <= distanceM+nearTolerance {
			lo, hi = min(lo, c.t), max(hi, c.t)
		}
	})

	return pointAt(p0, p1, float64(lo+hi)/2), distanceM, track, true
}

// nearCandidate is a point of a piece, by its parameter t from the piece's
// canonical first end, and its distance from one leg of a track.
type nearCandidate struct {
	t, distanceM float64
}

// eachLegCandidate calls visit with the points of the piece from p0 to p1 that
// can be nearest to a leg of line, for each leg in turn. A leg the piece
// crosses is nearest at the crossing. Two segments that do not cross are
// nearest at an end of one of them, so the candidates are then the piece's ends
// and the points of the piece opposite the leg's ends; side by side, the
// stretch they share lies between two of them. A candidate whose distance is
// not a number is left out.
func eachLegCandidate(p0, p1 geo.Point2D, line []geo.Point2D, visit func(nearCandidate)) {
	for k := range len(line) - 1 {
		q0, q1 := canonical(line[k], line[k+1])

		if _, t, crosses := geo.SegmentIntersection(p0, p1, q0, q1); crosses {
			visit(nearCandidate{t: t, distanceM: 0})

			continue
		}

		candidates := [4]nearCandidate{
			{t: 0, distanceM: planarDistance(p0, pointAt(q0, q1, closestParam(p0, q0, q1)))},
			{t: 1, distanceM: planarDistance(p1, pointAt(q0, q1, closestParam(p1, q0, q1)))},
		}

		for i, end := range [2]geo.Point2D{q0, q1} {
			t := closestParam(end, p0, p1)
			candidates[2+i] = nearCandidate{t: t, distanceM: planarDistance(end, pointAt(p0, p1, t))}
		}

		for _, c := range candidates {
			if !math.IsNaN(c.distanceM) && !math.IsNaN(c.t) {
				visit(c)
			}
		}
	}
}

// canonical is the two ends of a segment in one order, by x and then by y, so
// that a segment drawn either way is computed the same to the bit.
func canonical(a, b geo.Point2D) (geo.Point2D, geo.Point2D) {
	if b.X < a.X || (b.X == a.X && b.Y < a.Y) {
		return b, a
	}

	return a, b
}

// closestParam is the parameter t in [0, 1] of the point of the segment from a
// to b nearest to p, and 0 for a segment of no length.
//
// Each product here and in pointAt and planarDistance is rounded on its own,
// and no distance goes through math.Hypot, whose implementation differs
// between architectures: a wall exactly 2 m from the track must not be a low
// wall on one machine and not on another.
func closestParam(p, a, b geo.Point2D) float64 {
	abX, abY := b.X-a.X, b.Y-a.Y

	lengthSq := float64(abX*abX) + float64(abY*abY)
	if !(lengthSq > 0) {
		return 0
	}

	t := (float64((p.X-a.X)*abX) + float64((p.Y-a.Y)*abY)) / lengthSq

	return min(max(t, 0), 1)
}

// pointAt is the point at parameter t of the segment from a to b.
func pointAt(a, b geo.Point2D, t float64) geo.Point2D {
	return geo.Point2D{X: a.X + float64(t*(b.X-a.X)), Y: a.Y + float64(t*(b.Y-a.Y))}
}

// planarDistance is the distance between two points in plan view.
func planarDistance(p, q geo.Point2D) float64 {
	dX, dY := p.X-q.X, p.Y-q.Y

	return math.Sqrt(float64(dX*dX) + float64(dY*dY))
}
