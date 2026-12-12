package road

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// ReflectorType classifies the acoustic absorption of a reflector surface
// per RLS-19 Tabelle 8. When set on a Reflector, the corresponding loss value
// takes precedence over the explicit ReflectionLossDB field.
type ReflectorType int

const (
	// ReflectorTypeUnspecified means no typed surface class is set; the
	// Reflector falls back to ReflectionLossDB, or — if that is unset too — to
	// the Tabelle 8 facade row, 0.5 dB.
	ReflectorTypeUnspecified ReflectorType = iota

	// ReflectorTypeFacadeOrReflecting is a schallharte Fassade oder Wand
	// (hard/reflective facade or wall): D_RV = 0.5 dB (Tabelle 8).
	ReflectorTypeFacadeOrReflecting

	// ReflectorTypeReflectionReducing is a schallabsorbierende Wand
	// (sound-absorbing wall): D_RV = 3.0 dB (Tabelle 8).
	ReflectorTypeReflectionReducing

	// ReflectorTypeStronglyReflectionReducing is a stark schallabsorbierende
	// Wand (strongly sound-absorbing wall): D_RV = 5.0 dB (Tabelle 8).
	ReflectorTypeStronglyReflectionReducing
)

// Reflector is a building facade or other planar vertical surface that can
// reflect sound from a source to a receiver via the image-source method.
//
// RLS-19 allows up to two reflections (3rd-order reflections are ignored per
// the standard). Each reflection adds energy via an additional propagation
// path; the reflection loss (D_RV per Tabelle 8) is subtracted from that
// path's level. A Reflector is distinct from a Barrier: barriers attenuate
// the direct path, reflectors add new indirect paths.
//
// A reflector only participates when the RLS-19 Tabelle 8 height condition is
// satisfied at the reflection point P:
//
//	h_R ≥ 1.0 m  AND  h_R ≥ 0.3·√(a_R)
//
// where a_R is the smaller of the source-to-P and P-to-receiver plan distances.
//
// Future building/courtyard scenarios (Phase 17) will compose buildings from
// multiple Reflector facades.
type Reflector struct {
	ID       string        `json:"id"`
	Geometry []geo.Point2D `json:"geometry"` // facade polyline in plan view
	HeightM  float64       `json:"height_m"` // facade height above ground [m]

	// Type classifies the surface absorption per RLS-19 Tabelle 8.
	// When non-zero, the typed loss value takes precedence over ReflectionLossDB.
	Type ReflectorType `json:"type,omitempty"`

	// ReflectionLossDB is a deliberate override of the Tabelle 8 value, in dB
	// per reflection. It applies only when Type is ReflectorTypeUnspecified.
	// When it is zero or unset the loss falls back to the Tabelle 8 facade row
	// (0.5 dB) — see effectiveLoss.
	ReflectionLossDB float64 `json:"reflection_loss_db,omitempty"`

	// buildingRef and interior are set on the walls of a Building: the model
	// feature they belong to (Building.featureRef), and the side of each wall,
	// walked in Geometry's order, that its interior is on. A reflector given
	// as such belongs to no building, whatever its ID.
	buildingRef string
	interior    geo.LineSide

	// yards are the courtyards of the Building the walls belong to, nil when
	// it has none, and yardWall marks the walls of one of them.
	yards    *yardRings
	yardWall bool
}

// Validate checks a reflector definition.
func (r Reflector) Validate() error {
	if r.ID == "" {
		return errors.New("reflector id is required")
	}

	if len(r.Geometry) < 2 {
		return fmt.Errorf("reflector %q geometry must contain at least 2 points", r.ID)
	}

	for i, pt := range r.Geometry {
		if !pt.IsFinite() {
			return fmt.Errorf("reflector %q geometry point[%d] is not finite", r.ID, i)
		}
	}

	if !isFinite(r.HeightM) || r.HeightM <= 0 {
		return fmt.Errorf("reflector %q height_m must be finite and > 0", r.ID)
	}

	if !isFinite(r.ReflectionLossDB) || r.ReflectionLossDB < 0 {
		return fmt.Errorf("reflector %q reflection_loss_db must be finite and >= 0", r.ID)
	}

	return nil
}

// effectiveLoss returns the per-reflection loss D_RV [dB].
//
// Priority: typed surface class (Tabelle 8) > explicit ReflectionLossDB >
// the Tabelle 8 default.
//
// The default is the "Gebäudefassaden und reflektierende Lärmschutzwände" row,
// 0.5 dB. RLS-19 Tabelle 8 has only three rows — 0.5, 3.0 and 5.0 dB — so an
// untyped reflector has to land on one of them, and the facade row is both the
// commonest untyped case and the conservative one: it is the smallest loss in
// the table, hence the highest resulting level.
func (r Reflector) effectiveLoss() float64 {
	switch r.Type {
	case ReflectorTypeFacadeOrReflecting:
		return 0.5
	case ReflectorTypeReflectionReducing:
		return 3.0
	case ReflectorTypeStronglyReflectionReducing:
		return 5.0
	}

	if r.ReflectionLossDB <= 0 {
		return 0.5
	}

	return r.ReflectionLossDB
}

// reflectedPath holds one reflected sound path from source to receiver.
//
// imagePoint and reflectorClasses exist so the path can be attenuated like any
// other path. RLS-19 Nr. 3.5 states that the source of a propagation
// calculation may itself be a Spiegelschallquelle, so the mirrored path takes
// the same Eq. 11 chain the direct one does — and the shielding calculation
// needs the image position to run from, plus the identity of the surfaces it
// bounced off, because a reflected ray crosses its own reflector by
// construction. See dropExcludedBarriers.
type reflectedPath struct {
	planDistM  float64 // plan-view distance of the full reflected path [m]
	slantDistM float64 // 3D slant distance [m]
	lossDB     float64 // total reflection loss (sum over all bounces) [dB]

	imagePoint geo.Point2D // final image source position (1st or 2nd order)

	// reflectorClasses are the reflectors this path bounced off, in bounce
	// order, as the wall owners' classes (wallSeg.ownerClass); the first
	// bounces of them are set. An array rather than a slice, so that a path —
	// of which a building-dense model produces thousands per Teilstück — costs
	// no allocation of its own.
	reflectorClasses [2]int32
	bounces          int

	// walls are the walls of the bounces, by their index in the field; like
	// reflectorClasses, the first bounces of them are set.
	walls [2]int32
}

// wallSeg is an internal view of one wall segment from a Reflector.
type wallSeg struct {
	a, b    geo.Point2D
	ownerID string  // ID of the Reflector this segment came from
	loss    float64 // per-reflection loss for this wall
	heightM float64 // wall top height above ground [m]

	// ownerClass is ownerID as a small integer: walls share a class exactly
	// when they share an owner ID. It is what a mirrored path carries to name
	// its reflectors, so that dropping them from its shielding compares
	// integers rather than strings — see reflectorField.bindBarriers.
	ownerClass int32

	// buildingRef and interior are the Reflector's; buildingClass is
	// buildingRef as a small integer, or noBuildingClass for a wall of no
	// building. It differs from ownerClass where one building is several
	// reflectors, or where an explicit reflector shares a building's ID.
	buildingRef   string
	interior      geo.LineSide
	buildingClass int32

	// yards and yardWall are the Reflector's.
	yards    *yardRings
	yardWall bool

	// bbox is the segment's own bounding box, kept so that a prune can reject
	// the wall without touching its endpoints again.
	bbox geo.BBox

	// maxRangeM is the largest a_R at which RLS-19 Tabelle 8's height
	// condition can still hold for this wall: h_R ≥ 0.3·√(a_R) rearranges to
	// a_R ≤ (h_R/0.3)². It is negative when the wall is below the 1.0 m the
	// same condition demands outright, so that no distance is ever in range
	// and the reflection search skips the wall exactly as the condition does.
	maxRangeM   float64
	maxRangeSqM float64

	// tangent is the unit vector from a to b and lengthM the distance between
	// them: the wall's own frame, which the receiver-side search measures
	// lights and sources in. A zero-length wall has a zero tangent.
	tangent geo.Point2D
	lengthM float64
}

// reflectorWalls flattens all reflectors into individual wall segments.
func reflectorWalls(reflectors []Reflector) []wallSeg {
	var walls []wallSeg

	for _, r := range reflectors {
		loss := r.effectiveLoss()
		for i := range len(r.Geometry) - 1 {
			wall := newWallSeg(r.Geometry[i], r.Geometry[i+1], r.ID, loss, r.HeightM)
			wall.buildingRef, wall.interior = r.buildingRef, r.interior
			wall.yards, wall.yardWall = r.yards, r.yardWall
			walls = append(walls, wall)
		}
	}

	return walls
}

// newWallSeg derives the cached geometry and Tabelle 8 range of one wall.
func newWallSeg(a, b geo.Point2D, ownerID string, loss, heightM float64) wallSeg {
	maxRange := -1.0
	if heightM >= 1.0 {
		// The margin is one part in a billion plus a millimetre, so that a
		// wall sitting exactly at its own limit is kept rather than pruned:
		// the search compares 0.3·√(a_R) against h_R, and squaring that
		// comparison here must not be able to flip it.
		maxRange = (heightM/0.3)*(heightM/0.3)*(1+1e-9) + queryMarginM
	}

	length := math.Hypot(b.X-a.X, b.Y-a.Y)

	tangent := geo.Point2D{}
	if length > 0 {
		tangent = geo.Point2D{X: (b.X - a.X) / length, Y: (b.Y - a.Y) / length}
	}

	return wallSeg{
		a:           a,
		b:           b,
		ownerID:     ownerID,
		loss:        loss,
		heightM:     heightM,
		bbox:        segmentBBox(a, b),
		maxRangeM:   maxRange,
		maxRangeSqM: maxRange * maxRange,
		tangent:     tangent,
		lengthM:     length,
	}
}

// reflectorField is the receiver-independent half of the reflector set: the
// reflector polylines already flattened into wall segments, and the spatial
// index over them.
//
// Flattening used to happen inside computeReflectedPaths, which runs once per
// Teilstück and receiver — a 200-building model rebuilt the same 800 walls
// for every pair. The index is what turns the second-order search from a walk
// over every pair of walls into a walk over the pairs that can exist.
type reflectorField struct {
	walls []wallSeg
	grid  *geo.BBoxGrid

	// classOf maps every owner ID to its class, and barrierClass gives, per
	// barrier of the set the field was bound to, the class of the owner that
	// shares the barrier's ID — or noReflectorClass when no wall's owner
	// does. A building is barrier and reflector at once under one ID, so this
	// is how a mirrored path recognises its own reflector among the barriers.
	classOf      map[string]int32
	barrierClass []int32

	// buildingOf maps every building the walls belong to, by the feature a
	// receiver's facade link names it by, to its class.
	buildingOf map[string]int32

	// buildingWalls lists, per building class, the walls of that building.
	buildingWalls map[int32][]int32

	// hasYards says that some wall belongs to a building with a courtyard.
	hasYards bool

	// all is 0..len(walls)-1, the candidate list that narrows nothing. It is
	// held rather than built so that the unindexed path allocates nothing per
	// call either.
	all []int

	// bounds encloses every wall, when boundsOK; receiverShadowMargin sizes
	// its margin from it.
	bounds   geo.BBox
	boundsOK bool
}

// newReflectorField flattens the reflectors and indexes the result.
func newReflectorField(reflectors []Reflector) reflectorField {
	walls := reflectorWalls(reflectors)

	// An owner's class is the index of its first wall, so the same reflectors
	// always get the same numbers.
	classOf := make(map[string]int32)
	buildingOf := make(map[string]int32)
	buildingWalls := make(map[int32][]int32)

	for i := range walls {
		class, ok := classOf[walls[i].ownerID]
		if !ok {
			class = int32(i)
			classOf[walls[i].ownerID] = class
		}

		walls[i].ownerClass = class
		walls[i].buildingClass = noBuildingClass

		ref := walls[i].buildingRef
		if ref == "" {
			continue
		}

		building, ok := buildingOf[ref]
		if !ok {
			building = int32(i)
			buildingOf[ref] = building
		}

		walls[i].buildingClass = building
		buildingWalls[building] = append(buildingWalls[building], int32(i))
	}

	field := reflectorField{
		walls: walls,
		grid: buildBBoxGrid(len(walls), func(i int) (geo.BBox, bool) {
			return walls[i].bbox, walls[i].bbox.IsFinite() && walls[i].bbox.IsValid()
		}),
		classOf:       classOf,
		barrierClass:  nil,
		buildingOf:    buildingOf,
		buildingWalls: buildingWalls,
		hasYards:      slices.ContainsFunc(walls, func(w wallSeg) bool { return w.yards != nil }),
		all:           appendAllIndices(nil, len(walls)),
		bounds:        geo.BBox{},
		boundsOK:      false,
	}

	if len(walls) > 0 {
		bounds := walls[0].bbox
		for i := range walls {
			bounds = bounds.ExpandToIncludeBBox(walls[i].bbox)
		}

		field.bounds = bounds
		field.boundsOK = bounds.IsFinite() && bounds.IsValid()
	}

	return field
}

// noReflectorClass is the class of a barrier no wall's owner shares an ID
// with. Owner classes are wall indices and never negative, so it matches no
// mirrored path's reflector.
const noReflectorClass int32 = -1

// noBuildingClass is the class of a wall that is not a building's. Building
// classes are wall indices, like owner classes.
const noBuildingClass int32 = -1

// bindBarriers records, per barrier, the class of the reflector that shares
// its ID. The field's mirrored paths can only be shielded against the barrier
// set it was bound to: their exclusion indexes barrierClass by barrier index.
func (f *reflectorField) bindBarriers(barriers []Barrier) {
	f.barrierClass = make([]int32, len(barriers))

	for i := range barriers {
		class, ok := f.classOf[barriers[i].ID]
		if !ok {
			class = noReflectorClass
		}

		f.barrierClass[i] = class
	}
}

// exclusion names the barriers rp's shielding must leave out: those that
// share an ID with a reflector the path bounced off.
func (f *reflectorField) exclusion(rp *reflectedPath) reflectorExclusion {
	return reflectorExclusion{
		barrierClass: f.barrierClass,
		classes:      rp.reflectorClasses,
		count:        rp.bounces,
	}
}

// ownFacade is a receiver's facade link, resolved against one field. The zero
// value is a receiver without a link, or with one to a building that has no
// wall in the field.
type ownFacade struct {
	key      *geo.FacadeKey
	building int32
}

// ownFacade resolves a receiver's facade link, which may be nil.
func (f *reflectorField) ownFacade(key *geo.FacadeKey) ownFacade {
	if key == nil {
		return ownFacade{}
	}

	building, ok := f.buildingOf[key.BuildingRef]
	if !ok {
		return ownFacade{}
	}

	return ownFacade{key: key, building: building}
}

// leftOutAtFacade reports whether rp is a path a receiver linked to a facade
// does not count. A receiver without a link counts every path, as before.
//
//   - Its last bounce is on the receiver's own facade, meaning every wall of
//     that building in the facade's plane. RLS-19 Section 1, Immissionsort,
//     Anmerkung, leaves these out, whatever the path did before: opposite →
//     own goes, own → opposite stays.
//   - Its last bounce is on the inner side of any building's wall: the back or
//     side wall of a neighbour in a row, or of the own building.
//   - Its last leg, from that bounce to the receiver, runs through the own
//     building: off a party wall seen from the neighbour's side, say.
//
// The last two reach the receiver through a building, and only count anywhere
// because the shielding exclusion is per building (see
// reflectedPathShielding). They are left out only at a linked receiver, so
// that every other receiver computes as it did (PLAN.md §1.9).
//
// What is left is a wall the receiver sees from outside over open ground, the
// wing of its own L-shaped building included, which reflects like any other.
func (f *reflectorField) leftOutAtFacade(rp *reflectedPath, receiver geo.Point2D, own ownFacade) bool {
	if own.key == nil {
		return false
	}

	wall := &f.walls[rp.walls[rp.bounces-1]]

	if wall.interior != geo.LineSideNone && geo.SideOfLine(wall.a, wall.b, receiver) == wall.interior {
		return true
	}

	if wall.buildingClass == own.building && own.key.Coplanar(wall.a, wall.b) {
		return true
	}

	// The image ray crosses the last wall at the last bounce: that is what the
	// search accepted the path for.
	bounce, ok := wall.crossing(rp.imagePoint, receiver)
	if !ok {
		return false
	}

	return f.runsThroughBuilding(bounce, receiver, own.building)
}

// runsThroughBuilding reports whether the segment from → to passes through
// the inside of a building, by its walls in the field. The segment is cut where
// it meets those walls, and the middle of each piece is tested, so a segment
// that only touches a corner or starts on a wall is not inside for that.
func (f *reflectorField) runsThroughBuilding(from, to geo.Point2D, building int32) bool {
	walls := f.buildingWalls[building]

	cuts := make([]float64, 0, 8)
	cuts = append(cuts, 0, 1)

	for _, index := range walls {
		w := &f.walls[index]
		if _, t, ok := geo.SegmentIntersection(from, to, w.a, w.b); ok {
			cuts = append(cuts, t)
		}
	}

	slices.Sort(cuts)

	for k := 1; k < len(cuts); k++ {
		if cuts[k]-cuts[k-1] <= 1e-12 {
			continue
		}

		mid := (cuts[k-1] + cuts[k]) / 2
		p := geo.Point2D{X: from.X + float64(mid*(to.X-from.X)), Y: from.Y + float64(mid*(to.Y-from.Y))}

		if f.insideBuilding(p, walls) {
			return true
		}
	}

	return false
}

// insideBuilding reports whether p is inside one of the reflectors walls
// belong to: a footprint with its courtyards, or one part of a MultiPolygon,
// each its own set of rings. It counts the crossings of a ray from p towards
// +x, per reflector.
func (f *reflectorField) insideBuilding(p geo.Point2D, walls []int32) bool {
	for i, first := range walls {
		owner := f.walls[first].ownerClass
		if slices.ContainsFunc(walls[:i], func(j int32) bool { return f.walls[j].ownerClass == owner }) {
			continue
		}

		inside := false

		for _, index := range walls[i:] {
			w := &f.walls[index]
			if w.ownerClass != owner || (w.a.Y > p.Y) == (w.b.Y > p.Y) {
				continue
			}

			x := w.a.X + float64((p.Y-w.a.Y)*(w.b.X-w.a.X))/(w.b.Y-w.a.Y)
			if p.X < x {
				inside = !inside
			}
		}

		if inside {
			return true
		}
	}

	return false
}

// reflectionEndToleranceM is how far past either end of a wall a specular
// point may land and still be a reflection off that wall.
//
// A specular point exactly on a wall's end is not a rare coincidence: a
// symmetric scene on whole metres, with 1 m Teilstücke, puts it on a building
// corner for the Teilstück whose midpoint is a half metre (CI-safe K3 and K4).
// Whether the exact test then accepts the path depends on which way the last
// rounding of the midpoint, the image or the crossing fell — an arm64 build,
// which fuses multiply-adds, dropped those paths and moved K3 by 0.3 dB. A
// tenth of a micrometre settles every such rounding at UTM magnitudes, where a
// coordinate's last place is a nanometre, and moves no acoustic result.
//
// The receiver-side wedges still admit every path this accepts (see "Why it is
// exact" in reflections_receiver.go). Lengthening a wall by δ moves the ray
// through its end by at most δ at the wall, so the error the wedge margins
// must cover grows from ε to ε + δ; they were sized for ε = 1e-7 m with a
// factor of five to spare, and with δ = 1e-7 m a factor of 2.5 remains.
const reflectionEndToleranceM = 1e-7

// crossing is the reflection search's acceptance test: where the ray
// from → to crosses w, counting a point within reflectionEndToleranceM past
// either end as on it, and whether it does.
func (w *wallSeg) crossing(from, to geo.Point2D) (geo.Point2D, bool) {
	return geo.SegmentCrossingWithin(w.a, w.b, from, to, reflectionEndToleranceM)
}

// mirrorPoint mirrors p across the infinite line defined by segment a→b.
func mirrorPoint(p, a, b geo.Point2D) geo.Point2D {
	dx := b.X - a.X
	dy := b.Y - a.Y
	len2 := dx*dx + dy*dy

	if len2 < 1e-12 {
		return p // degenerate segment — return p unchanged
	}

	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / len2
	fx := a.X + t*dx
	fy := a.Y + t*dy

	return geo.Point2D{X: 2*fx - p.X, Y: 2*fy - p.Y}
}

// computeReflectedPaths returns all valid 1st- and 2nd-order reflected paths
// from source to receiver via the given reflectors, using the image-source
// method. The returned slice may be empty when no valid geometry exists.
//
// For a 1st-order reflection off wall W:
//   - S' = mirror of S across W
//   - Valid if segment S'→R crosses W
//   - Plan dist = dist2D(S', R)
//
// For a 2nd-order reflection off wall W1 then W2:
//   - S'  = mirror of S  across W1
//   - S” = mirror of S' across W2
//   - Valid if segment S”→R crosses W2 (gives P2) AND segment P2→S' crosses W1
//   - Plan dist = dist2D(S”, R)
func computeReflectedPaths(
	source geo.Point2D, sourceZ float64,
	receiver geo.Point2D, receiverZ float64,
	reflectors []Reflector,
) []reflectedPath {
	if len(reflectors) == 0 {
		return nil
	}

	field := newReflectorField(reflectors)

	return field.appendPaths(nil, source, sourceZ, receiver, receiverZ, nil)
}

// appendPaths appends every valid 1st- and 2nd-order path to dst, first order
// first and each order in wall order.
//
// The order is load-bearing: acoustics.EnergySum adds the contributions in
// slice order, so reordering the paths moves the result in the last bits.
// Every prune below therefore keeps the surviving paths in the order the
// unpruned search would have produced them.
//
// The search runs from the receiver's side: see reflections_receiver.go for
// what is precomputed per receiver and why the paths that come out are exactly
// the ones the source-side search found.
func (f *reflectorField) appendPaths(
	dst []reflectedPath,
	source geo.Point2D, sourceZ float64,
	receiver geo.Point2D, receiverZ float64,
	scratch *pathScratch,
) []reflectedPath {
	if len(f.walls) == 0 {
		return dst
	}

	dz := receiverZ - sourceZ
	mirrors := f.mirrorsFor(receiver, scratch)

	dst = f.appendFirstOrder(dst, mirrors, source, receiver, sourceZ, dz)

	return f.appendSecondOrder(dst, mirrors, source, receiver, sourceZ, dz)
}

// appendFirstOrder walks every wall, because a single bounce admits no exact
// spatial prune: the specular point of a distant wall can be anywhere, and
// RLS-19 sets no distance beyond which a reflection stops counting.
//
// What it does skip is a wall the source cannot see the receiver in: one whose
// shadow, cast from the receiver's image, the source does not stand in. And
// the wall whose own Tabelle 8 range cannot reach either end of the path —
// the same condition the loop tests below, in the only form that can be
// checked before the mirror is computed. For a tall facade that range is
// hundreds of metres and the prune barely bites; for a low screen it removes
// the wall outright.
func (f *reflectorField) appendFirstOrder(
	dst []reflectedPath,
	mirrors *receiverMirrors,
	source, receiver geo.Point2D,
	sourceZ, dz float64,
) []reflectedPath {
	paths := dst

	for i := range f.walls {
		wedge := &mirrors.first[i]
		if wedge.flags&wedgeInadmissible != 0 {
			continue
		}

		w := &f.walls[i]
		if wedge.flags&wedgeNeedsSourceRange != 0 && w.bbox.SquaredDistanceToPoint(source) > w.maxRangeSqM {
			continue
		}

		if !wedge.admits(w.a, w.b, source, sideOf(w.a, w.b, source)) {
			continue
		}

		img := mirrorPoint(source, w.a, w.b)
		p, ok := w.crossing(img, receiver)

		if !ok {
			continue
		}

		// RLS-19 Tabelle 8 normative height condition at reflection point P:
		//   h_R ≥ 1.0 m  AND  h_R ≥ 0.3·√(a_R)
		// a_R is the smaller of the source-to-P and P-to-receiver plan distances.
		aR := math.Min(dist2D(source, p), dist2D(p, receiver))
		if w.heightM < 1.0 || w.heightM < 0.3*math.Sqrt(aR) {
			continue
		}

		// Geometric height condition: the wall must be tall enough at P so
		// the ray does not pass over it.
		// Height at P = sourceZ + dz · dist(img, P) / dist(img, receiver).
		planDist := dist2D(img, receiver)
		if planDist > 0 {
			t := dist2D(img, p) / planDist

			heightAtP := sourceZ + dz*t
			if w.heightM < heightAtP {
				continue // ray passes over the wall
			}
		}

		slantDist := math.Sqrt(planDist*planDist + dz*dz)
		paths = append(paths, reflectedPath{
			planDistM:        planDist,
			slantDistM:       slantDist,
			lossDB:           w.loss, // D_RV1 for this 1st-order path (RLS-19 Eq. 2)
			imagePoint:       img,
			reflectorClasses: [2]int32{w.ownerClass, 0},
			bounces:          1,
			walls:            [2]int32{int32(i), 0},
		})
	}

	return paths
}

// appendSecondOrder walks the wall pairs the receiver admits, first wall by
// first wall, and runs the two-bounce geometry on those the source stands in
// the wedge of.
//
// Every pair it skips is one the exact test below would have rejected: the
// receiver-side entries already exclude the pairs whose second bounce cannot
// be reached or whose second wall Tabelle 8 rules out, admittedPairs drops
// the ones whose wedge the source is not in, and the source-side half of
// Tabelle 8's range prune is the one the source-side search applied.
func (f *reflectorField) appendSecondOrder(
	dst []reflectedPath,
	mirrors *receiverMirrors,
	source, receiver geo.Point2D,
	sourceZ, dz float64,
) []reflectedPath {
	paths := dst

	for i := range f.walls {
		if mirrors.start[i] == mirrors.start[i+1] {
			continue
		}

		w1 := &f.walls[i]

		admitted := mirrors.admittedPairs(i, w1, source)
		if len(admitted) == 0 {
			continue
		}

		img1 := mirrorPoint(source, w1.a, w1.b) // image after 1st bounce

		for _, k := range admitted {
			last := mirrors.pairs[k].other
			w2 := &f.walls[last]

			path, ok := secondOrderPath(w1, w2, img1, source, receiver, sourceZ, dz)
			if ok {
				path.walls = [2]int32{int32(i), last}
				paths = append(paths, path)
			}
		}
	}

	return paths
}

// secondOrderPath is the unchanged two-bounce geometry: mirror the image
// source across the second wall, confirm both bounce points lie on their own
// wall, and apply RLS-19's height conditions at each of them.
func secondOrderPath(
	w1, w2 *wallSeg,
	img1 geo.Point2D,
	source, receiver geo.Point2D,
	sourceZ, dz float64,
) (reflectedPath, bool) {
	img2 := mirrorPoint(img1, w2.a, w2.b) // image after 2nd bounce

	// Check: S''→R crosses wall 2 (gives 2nd reflection point P2).
	p2, ok2 := w2.crossing(img2, receiver)
	if !ok2 {
		return reflectedPath{}, false
	}

	// Check: P2→S' crosses wall 1 (gives 1st reflection point P1 and
	// confirms the 1st leg is geometrically valid).
	p1, ok1 := w1.crossing(p2, img1)
	if !ok1 {
		return reflectedPath{}, false
	}

	// Two bounces at one point are not a double reflection. A ray through the
	// corner two walls share passes both tests above, in either wall order,
	// with P1 and P2 both on the corner — at a building's outer corner, where
	// no two-bounce path exists at all. Whether each order passed hung on the
	// last rounding of the corner's crossing parameters, so the same scene
	// counted none, one or both (CI-safe K3, a Teilstück at x = 7.5). Within
	// the end tolerance of each other the bounces are one point, and the path
	// is refused in both orders.
	if dist2D(p1, p2) <= reflectionEndToleranceM {
		return reflectedPath{}, false
	}

	// RLS-19 Tabelle 8 normative height condition at each bounce point.
	// At P1 (1st bounce on W1): a_R = min(dist(S,P1), dist(P1,P2)).
	// At P2 (2nd bounce on W2): a_R = min(dist(P1,P2), dist(P2,R)).
	aR1 := math.Min(dist2D(source, p1), dist2D(p1, p2))
	if w1.heightM < 1.0 || w1.heightM < 0.3*math.Sqrt(aR1) {
		return reflectedPath{}, false
	}

	aR2 := math.Min(dist2D(p1, p2), dist2D(p2, receiver))
	if w2.heightM < 1.0 || w2.heightM < 0.3*math.Sqrt(aR2) {
		return reflectedPath{}, false
	}

	// Geometric height condition at P2: wall 2 must be tall enough so
	// the ray does not pass over it.
	// Height at P2 = sourceZ + dz · dist(img2, P2) / dist(img2, receiver).
	planDist := dist2D(img2, receiver)
	if planDist > 0 {
		t2 := dist2D(img2, p2) / planDist

		heightAtP2 := sourceZ + dz*t2
		if w2.heightM < heightAtP2 {
			return reflectedPath{}, false // ray passes over wall 2 at P2
		}
	}

	return reflectedPath{
		planDistM:        planDist,
		slantDistM:       math.Sqrt(planDist*planDist + dz*dz),
		lossDB:           w1.loss + w2.loss, // D_RV1 + D_RV2 (RLS-19 Eq. 3)
		imagePoint:       img2,
		reflectorClasses: [2]int32{w1.ownerClass, w2.ownerClass},
		bounces:          2,
	}, true
}

// inTabelle8Range reports whether a bounce on this wall can satisfy RLS-19
// Tabelle 8's height condition, given lower bounds on the squared lengths of
// the two path legs meeting at that bounce.
//
// a_R is the smaller of the two legs, so the condition can only hold when at
// least one of them is within the wall's range; if both lower bounds exceed
// it, a_R does too and 0.3·√(a_R) is above the wall.
func (w *wallSeg) inTabelle8Range(firstLegSqM, secondLegSqM float64) bool {
	if w.maxRangeM < 0 {
		return false // below 1.0 m, which the condition rejects outright
	}

	return firstLegSqM <= w.maxRangeSqM || secondLegSqM <= w.maxRangeSqM
}
