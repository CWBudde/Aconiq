package road

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/framework"
)

const (
	// StandardID identifies the RLS-19 road module in the standards registry.
	StandardID = "rls19-road"

	IndicatorLrDay   = "LrDay"
	IndicatorLrNight = "LrNight"
)

// The gradients a road source may state. GradientCorrection clamps to them.
const (
	MinGradientPercent = -12.0
	MaxGradientPercent = 12.0
)

// VehicleGroup identifies one of the four RLS-19 vehicle categories.
type VehicleGroup int

const (
	Pkw  VehicleGroup = iota // passenger cars
	Lkw1                     // light trucks (<=3.5 t)
	Lkw2                     // heavy trucks (>3.5 t) + buses
	Krad                     // motorcycles
)

var vehicleGroupNames = [...]string{"Pkw", "Lkw1", "Lkw2", "Krad"}

func (vg VehicleGroup) String() string {
	if int(vg) < len(vehicleGroupNames) {
		return vehicleGroupNames[vg]
	}

	return fmt.Sprintf("VehicleGroup(%d)", int(vg))
}

// AllVehicleGroups returns all four RLS-19 vehicle groups in canonical order.
func AllVehicleGroups() [4]VehicleGroup { return [4]VehicleGroup{Pkw, Lkw1, Lkw2, Krad} }

// JunctionType classifies the nearest relevant junction.
type JunctionType int

const (
	JunctionNone       JunctionType = iota // no relevant junction
	JunctionSignalized                     // lichtsignalgeregelt
	JunctionRoundabout                     // Kreisverkehr
	JunctionOther                          // sonstige plangleiche Knotenpunkte
)

var junctionTypeNames = map[string]JunctionType{
	"none":       JunctionNone,
	"signalized": JunctionSignalized,
	"roundabout": JunctionRoundabout,
	"other":      JunctionOther,
}

// JunctionTypeNames lists the junction type names in the order of their
// constants.
func JunctionTypeNames() []string {
	names := make([]string, 0, len(junctionTypeNames))
	for jt := JunctionNone; jt <= JunctionOther; jt++ {
		names = append(names, jt.String())
	}

	return names
}

func ParseJunctionType(s string) (JunctionType, error) {
	jt, ok := junctionTypeNames[strings.ToLower(strings.TrimSpace(s))]
	if !ok {
		return JunctionNone, fmt.Errorf("unknown junction type %q", s)
	}

	return jt, nil
}

func (jt JunctionType) String() string {
	for name, v := range junctionTypeNames {
		if v == jt {
			return name
		}
	}

	return "none"
}

// SurfaceType is an RLS-19 road surface (Straßendeckschicht) identifier.
// The correction value depends on vehicle group and speed range, looked up
// from the DStrO table in tables.go.
type SurfaceType string

const (
	// SurfaceNotSpecified indicates no surface type was specified.
	SurfaceNotSpecified        SurfaceType = ""
	SurfaceSMA                 SurfaceType = "SMA"                         // generic alias: SMA 5/8 at <=60, SMA 8/11 at >60
	SurfaceSMA5_8              SurfaceType = "SMA-5-8"                     // Splittmastixasphalt SMA 5/8
	SurfaceSMA8_11             SurfaceType = "SMA-8-11"                    // Splittmastixasphalt SMA 8/11
	SurfaceAB                  SurfaceType = "AB"                          // Asphaltbeton <= AC 11
	SurfaceOPA                 SurfaceType = "OPA"                         // generic alias: OPA PA 11
	SurfaceOPA11               SurfaceType = "OPA-11"                      // Offenporiger Asphalt PA 11
	SurfaceOPA8                SurfaceType = "OPA-8"                       // Offenporiger Asphalt PA 8
	SurfacePaving              SurfaceType = "Pflaster"                    // generic alias: sonstiges Pflaster
	SurfacePavingEven          SurfaceType = "Pflaster-eben"               // Pflaster mit ebener Oberfläche
	SurfacePavingOther         SurfaceType = "Pflaster-sonstig"            // sonstiges Pflaster / Kopfsteinpflaster
	SurfaceConcrete            SurfaceType = "Beton"                       // Waschbeton/Beton
	SurfaceLOA                 SurfaceType = "LOA"                         // AC D LOA
	SurfaceSMALA8              SurfaceType = "SMA-LA-8"                    // SMA LA 8
	SurfaceDSHV                SurfaceType = "DSH-V"                       // DSH-V 5
	SurfaceGussasphalt         SurfaceType = "Gussasphalt"                 // generic alias: lärmarmer Gussasphalt
	SurfaceGussasphaltStandard SurfaceType = "Gussasphalt-nicht-geriffelt" // nicht geriffelter Gussasphalt
	SurfaceUnpavedOrDamaged    SurfaceType = "beschaedigt"                 // unbefestigt/stark beschädigt (legacy fallback)
)

// surfaceTypes are the surfaces with a correction row, in the order of their
// constants.
var surfaceTypes = []SurfaceType{
	SurfaceSMA, SurfaceSMA5_8, SurfaceSMA8_11, SurfaceAB, SurfaceOPA, SurfaceOPA11, SurfaceOPA8,
	SurfacePaving, SurfacePavingEven, SurfacePavingOther, SurfaceConcrete, SurfaceLOA, SurfaceSMALA8,
	SurfaceDSHV, SurfaceGussasphalt, SurfaceGussasphaltStandard, SurfaceUnpavedOrDamaged,
}

// SurfaceTypeNames lists the surface type names a road source may state.
func SurfaceTypeNames() []string {
	names := make([]string, 0, len(surfaceTypes))
	for _, st := range surfaceTypes {
		names = append(names, string(st))
	}

	return names
}

func isAllowedSurface(st SurfaceType) bool {
	return slices.Contains(surfaceTypes, st)
}

// TrafficInput holds hourly traffic counts per vehicle group for one time period.
type TrafficInput struct {
	PkwPerHour  float64 `json:"pkw_per_hour"`
	Lkw1PerHour float64 `json:"lkw1_per_hour"`
	Lkw2PerHour float64 `json:"lkw2_per_hour"`
	KradPerHour float64 `json:"krad_per_hour"`
}

// CountForGroup returns the hourly count for a specific vehicle group.
func (t TrafficInput) CountForGroup(vg VehicleGroup) float64 {
	switch vg {
	case Pkw:
		return t.PkwPerHour
	case Lkw1:
		return t.Lkw1PerHour
	case Lkw2:
		return t.Lkw2PerHour
	case Krad:
		return t.KradPerHour
	default:
		return 0
	}
}

// TotalPerHour returns the total hourly vehicle count across all groups.
func (t TrafficInput) TotalPerHour() float64 {
	return t.PkwPerHour + t.Lkw1PerHour + t.Lkw2PerHour + t.KradPerHour
}

func validateTrafficInput(sourceID, period string, t TrafficInput) error {
	check := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return fmt.Errorf("road source %q traffic_%s %s must be finite and >= 0", sourceID, period, name)
		}

		return nil
	}

	err := check("pkw_per_hour", t.PkwPerHour)
	if err != nil {
		return err
	}

	err = check("lkw1_per_hour", t.Lkw1PerHour)
	if err != nil {
		return err
	}

	err = check("lkw2_per_hour", t.Lkw2PerHour)
	if err != nil {
		return err
	}

	err = check("krad_per_hour", t.KradPerHour)
	if err != nil {
		return err
	}

	return nil
}

// SpeedInput holds the permitted speed per vehicle group in km/h.
type SpeedInput struct {
	PkwKPH  float64 `json:"pkw_kph"`
	Lkw1KPH float64 `json:"lkw1_kph"`
	Lkw2KPH float64 `json:"lkw2_kph"`
	KradKPH float64 `json:"krad_kph"`
}

// SpeedForGroup returns the speed for a specific vehicle group.
func (s SpeedInput) SpeedForGroup(vg VehicleGroup) float64 {
	switch vg {
	case Pkw:
		return s.PkwKPH
	case Lkw1:
		return s.Lkw1KPH
	case Lkw2:
		return s.Lkw2KPH
	case Krad:
		return s.KradKPH
	default:
		return 0
	}
}

func validateSpeedInput(sourceID string, s SpeedInput) error {
	check := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("road source %q speed %s must be finite and > 0", sourceID, name)
		}

		return nil
	}

	err := check("pkw_kph", s.PkwKPH)
	if err != nil {
		return err
	}

	err = check("lkw1_kph", s.Lkw1KPH)
	if err != nil {
		return err
	}

	err = check("lkw2_kph", s.Lkw2KPH)
	if err != nil {
		return err
	}

	err = check("krad_kph", s.KradKPH)
	if err != nil {
		return err
	}

	return nil
}

// RoadSource describes one RLS-19 road source segment (one direction/lane group).
type RoadSource struct {
	ID string `json:"id"`

	// Geometry: source line for this direction/lane group (plan view, 2D).
	// If LaneCount is set, geometry consumers may derive the normative source line
	// from this reference line using the Bild 6 placement rules via EffectiveCenterline.
	// The automatic placement assumes right-hand traffic and a default 3.5 m lane width.
	Centerline []geo.Point2D `json:"centerline"`

	// ElevationM is the absolute Z of the road surface (uniform for flat roads).
	// Default 0. Used as fallback when CenterlineElevations is not provided.
	ElevationM float64 `json:"elevation_m,omitempty"`

	// CenterlineElevations gives per-vertex absolute Z for rising or descending
	// roads (Ansteigende/Wegführende Straße). Must have the same length as
	// Centerline if provided; overrides ElevationM at each vertex.
	CenterlineElevations []float64 `json:"centerline_elevations,omitempty"`

	// LaneCount enables automatic source-line placement from the reference line.
	// Bild 6 rules: 1 lane -> lane center, 2 lanes -> outer lane, 3-4 lanes ->
	// separating line, 5+ lanes -> second outermost lane.
	// Zero means the Centerline is already the final source line.
	LaneCount int `json:"lane_count,omitempty"`

	// Road attributes.
	SurfaceType       SurfaceType  `json:"surface_type"`
	Speeds            SpeedInput   `json:"speeds"`
	GradientPercent   float64      `json:"gradient_percent,omitempty"`
	JunctionType      JunctionType `json:"junction_type,omitempty"`
	JunctionDistanceM float64      `json:"junction_distance_m,omitempty"`

	// Multiple-reflection surcharge inputs (E5) for Mehrfachreflexionszuschlag
	// per RLS-19 Eq. 9: D_refl = min(2·BuildingHeightM/StreetWidthM, 1.6 dB).
	// Applies only when both walls are present (both values > 0).
	// Zero values mean no surcharge.
	BuildingHeightM float64 `json:"building_height_m,omitempty"`
	StreetWidthM    float64 `json:"street_width_m,omitempty"`

	// Traffic per time period (maßgebende stündliche Verkehrsstärke).
	TrafficDay   TrafficInput `json:"traffic_day"`
	TrafficNight TrafficInput `json:"traffic_night"`
}

// Validate validates a road source.
func (s RoadSource) Validate() error {
	if err := s.validateGeometry(); err != nil {
		return err
	}

	if err := s.validateRoadAttributes(); err != nil {
		return err
	}

	if err := s.validateTraffic(); err != nil {
		return err
	}

	// Last, because it reads speeds and traffic counts that the two steps above
	// have just established are finite and in range.
	return s.validateSurfaceApplicability()
}

// validateSurfaceApplicability refuses a surface/speed pairing for which
// Tabelle 4a grants no Straßendeckschichtkorrektur — OPA at or below 60 km/h,
// say, or Beton and lärmarmer Gussasphalt below 60 after the crossed cells were
// honoured. Such a pairing previously computed as D_StrO = 0, indistinguishable
// from a surface the table gives zero for and from the zero prescribed for
// Kräder, so a modeller who picked an inapplicable surface got a plausible
// number instead of a refusal.
//
// The decision comes from lookupSurfaceCorrection, the same function the
// emission path reads, at the same effective speed — so the cell checked here
// is the cell that would have been used.
func (s RoadSource) validateSurfaceApplicability() error {
	// No surface stated is the zero-correction reference case, not a pairing.
	if s.SurfaceType == SurfaceNotSpecified {
		return nil
	}

	for _, vg := range AllVehicleGroups() {
		// The Anmerkung to Section 3.3.3 gives Kräder D_SD = 0 whatever the
		// surface, so no cell is ever read for them.
		if vg == Krad {
			continue
		}

		// A group with no traffic in either period never reaches
		// SurfaceCorrection: emissionForPeriod skips it. Refusing on a cell it
		// would not read would reject models that are perfectly computable.
		if s.TrafficDay.CountForGroup(vg) <= 0 && s.TrafficNight.CountForGroup(vg) <= 0 {
			continue
		}

		effective := effectiveVehicleSpeed(s.Speeds, vg)
		if _, ok := lookupSurfaceCorrection(s.SurfaceType, vg, effective); ok {
			continue
		}

		return fmt.Errorf(
			"road source %q surface_type %q has no Tabelle 4a correction for %s at %s; that row is tabulated only %s",
			s.ID, s.SurfaceType, vg, s.speedClauseForGroup(vg, effective),
			surfaceCorrectionBandPhrase(s.SurfaceType, vg),
		)
	}

	return nil
}

// speedClauseForGroup names the speed field the modeller edits and its declared
// value, adding the clamped value only when the two differ. The band is decided
// on the clamped speed, but reporting only that would send a reader looking for
// a field holding a number they never typed.
func (s RoadSource) speedClauseForGroup(vg VehicleGroup, effective float64) string {
	declared := baseEmissionSpeed(s.Speeds, vg)

	if effective == declared {
		return fmt.Sprintf("%s %g km/h", speedFieldForGroup(vg), declared)
	}

	return fmt.Sprintf("%s %g km/h (clamped to %g km/h)", speedFieldForGroup(vg), declared, effective)
}

// speedFieldForGroup returns the SpeedInput JSON tag carrying a group's speed,
// so an error names the property a modeller can edit rather than a Go field.
func speedFieldForGroup(vg VehicleGroup) string {
	switch vg {
	case Pkw:
		return "pkw_kph"
	case Lkw1:
		return "lkw1_kph"
	case Lkw2:
		return "lkw2_kph"
	case Krad:
		return "krad_kph"
	default:
		return "speed"
	}
}

func (s RoadSource) validateGeometry() error {
	if strings.TrimSpace(s.ID) == "" {
		return errors.New("road source id is required")
	}

	if len(s.Centerline) < 2 {
		return fmt.Errorf("road source %q centerline must contain at least 2 points", s.ID)
	}

	for i, pt := range s.Centerline {
		if !pt.IsFinite() {
			return fmt.Errorf("road source %q centerline point[%d] is not finite", s.ID, i)
		}
	}

	return s.validateElevation()
}

func (s RoadSource) validateRoadAttributes() error {
	if s.SurfaceType != SurfaceNotSpecified && !isAllowedSurface(s.SurfaceType) {
		return fmt.Errorf("road source %q has unsupported surface_type %q", s.ID, s.SurfaceType)
	}

	if s.LaneCount < 0 {
		return fmt.Errorf("road source %q lane_count must be >= 0", s.ID)
	}

	err := validateSpeedInput(s.ID, s.Speeds)
	if err != nil {
		return err
	}

	if !isFinite(s.GradientPercent) {
		return fmt.Errorf("road source %q gradient_percent must be finite", s.ID)
	}

	if !isFinite(s.JunctionDistanceM) || s.JunctionDistanceM < 0 {
		return fmt.Errorf("road source %q junction_distance_m must be finite and >= 0", s.ID)
	}

	if !isFinite(s.BuildingHeightM) || s.BuildingHeightM < 0 {
		return fmt.Errorf("road source %q building_height_m must be finite and >= 0", s.ID)
	}

	if !isFinite(s.StreetWidthM) || s.StreetWidthM < 0 {
		return fmt.Errorf("road source %q street_width_m must be finite and >= 0", s.ID)
	}

	return nil
}

func (s RoadSource) validateTraffic() error {
	err := validateTrafficInput(s.ID, "day", s.TrafficDay)
	if err != nil {
		return err
	}

	return validateTrafficInput(s.ID, "night", s.TrafficNight)
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (s RoadSource) validateElevation() error {
	if !isFinite(s.ElevationM) {
		return fmt.Errorf("road source %q elevation_m must be finite", s.ID)
	}

	if len(s.CenterlineElevations) > 0 && len(s.CenterlineElevations) != len(s.Centerline) {
		return fmt.Errorf("road source %q centerline_elevations length %d must match centerline length %d",
			s.ID, len(s.CenterlineElevations), len(s.Centerline))
	}

	for i, z := range s.CenterlineElevations {
		if !isFinite(z) {
			return fmt.Errorf("road source %q centerline_elevations[%d] is not finite", s.ID, i)
		}
	}

	return nil
}

// Descriptor returns the standards-framework descriptor for RLS-19 road.
//
// Legal note: This module implements the calculation method described in
// RLS-19 (Richtlinien fuer den Laermschutz an Strassen, Ausgabe 2019).
// Normative coefficients are stored as data tables (see tables.go) and
// are structured so they can be replaced by an external data pack.
// No restricted normative text is embedded verbatim.
func Descriptor() framework.StandardDescriptor {
	minZero := 0.0
	minPositive := 0.001
	minGradient := MinGradientPercent
	maxGradient := MaxGradientPercent

	return framework.StandardDescriptor{
		Context:        framework.StandardContextPlanning,
		ID:             StandardID,
		Description:    "RLS-19 road noise (16. BImSchV planning track): Lr day/night with TEST-20 emission/propagation chain.",
		EvidenceTier:   framework.EvidenceTierNormative,
		DefaultVersion: "2019",
		Versions: []framework.Version{
			{
				Name:           "2019",
				DefaultProfile: "default",
				Profiles: []framework.Profile{
					{
						Name:                 "default",
						SupportedSourceTypes: []string{"line", "area"},
						SupportedIndicators:  []string{IndicatorLrDay, IndicatorLrNight},
						ParameterSchema: framework.ParameterSchema{
							Parameters: []framework.ParameterDefinition{
								{Name: "grid_resolution_m", Kind: framework.ParameterKindFloat, Unit: framework.UnitMeter, DefaultValue: "10", Min: &minPositive, Description: "Receiver grid spacing in meters"},
								{Name: "grid_padding_m", Kind: framework.ParameterKindFloat, Unit: framework.UnitMeter, DefaultValue: "20", Min: &minZero, Description: "Padding around source extent in meters"},
								{Name: "receiver_height_m", Kind: framework.ParameterKindFloat, Unit: framework.UnitMeter, DefaultValue: "4", Min: &minZero, Description: "Receiver height above ground in meters"},
								{
									Name:         "surface_type",
									Kind:         framework.ParameterKindString,
									DefaultValue: string(SurfaceSMA),
									Enum:         SurfaceTypeNames(),
									Description:  "Default surface type (DStrO) for road sources",
								},
								{Name: "speed_pkw_kph", Kind: framework.ParameterKindFloat, Unit: framework.UnitKilometersPerHour, DefaultValue: "100", Min: &minPositive, Description: "Default Pkw speed"},
								{Name: "speed_lkw1_kph", Kind: framework.ParameterKindFloat, Unit: framework.UnitKilometersPerHour, DefaultValue: "100", Min: &minPositive, Description: "Default Lkw1 speed"},
								{Name: "speed_lkw2_kph", Kind: framework.ParameterKindFloat, Unit: framework.UnitKilometersPerHour, DefaultValue: "80", Min: &minPositive, Description: "Default Lkw2 speed"},
								{Name: "speed_krad_kph", Kind: framework.ParameterKindFloat, Unit: framework.UnitKilometersPerHour, DefaultValue: "100", Min: &minPositive, Description: "Default Krad speed"},
								{Name: "gradient_percent", Kind: framework.ParameterKindFloat, Unit: framework.UnitPercent, DefaultValue: "0", Min: &minGradient, Max: &maxGradient, Description: "Default road gradient"},
								{Name: "traffic_day_pkw", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "900", Min: &minZero, Description: "Day Pkw per hour"},
								{Name: "traffic_day_lkw1", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "40", Min: &minZero, Description: "Day Lkw1 per hour"},
								{Name: "traffic_day_lkw2", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "60", Min: &minZero, Description: "Day Lkw2 per hour"},
								{Name: "traffic_day_krad", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "10", Min: &minZero, Description: "Day Krad per hour"},
								{Name: "traffic_night_pkw", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "200", Min: &minZero, Description: "Night Pkw per hour"},
								{Name: "traffic_night_lkw1", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "10", Min: &minZero, Description: "Night Lkw1 per hour"},
								{Name: "traffic_night_lkw2", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "20", Min: &minZero, Description: "Night Lkw2 per hour"},
								{Name: "traffic_night_krad", Kind: framework.ParameterKindFloat, Unit: framework.UnitPerHour, DefaultValue: "2", Min: &minZero, Description: "Night Krad per hour"},
								{Name: "segment_length_m", Kind: framework.ParameterKindFloat, Unit: framework.UnitMeter, DefaultValue: "1", Min: &minPositive, Description: "Sub-segment length for Teilstueckverfahren"},
								{
									Name:         "segment_length_mode",
									Kind:         framework.ParameterKindString,
									DefaultValue: string(SegmentLengthFixed),
									Enum: []string{
										string(SegmentLengthFixed),
										string(SegmentLengthDistanceScaled),
									},
									Description: "Whether segment_length_m applies everywhere (fixed) or only as close as the receiver requires, per the Anmerkung to RLS-19 Nr. 3.2 (distance_scaled)",
								},
								{Name: "min_distance_m", Kind: framework.ParameterKindFloat, Unit: framework.UnitMeter, DefaultValue: "3", Min: &minPositive, Description: "Minimum propagation distance"},
							},
						},
					},
				},
			},
		},
	}
}
