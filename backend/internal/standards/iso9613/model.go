package iso9613

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/aconiq/backend/internal/acoustics"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/standards/framework"
)

const (
	// StandardID identifies the ISO 9613-2 planning-track scaffold.
	StandardID = "iso9613"

	IndicatorLpAeq   = "LpAeq"    // backward compat alias
	IndicatorLpAeqDW = "LpAeq_DW" // downwind (favorable propagation)
	IndicatorLpAeqLT = "LpAeq_LT" // long-term (with meteorological correction)
)

const (
	SourceTypePoint = "point"
)

const (
	MeteorologyDownwind = "downwind-or-moderate-inversion"
)

// PointSource describes the narrow first-scope ISO 9613-2 source contract.
// The initial scaffold intentionally limits the first delivery target to point sources.
type PointSource struct {
	ID                      string      `json:"id"`
	Point                   geo.Point2D `json:"point"`
	SourceHeightM           float64     `json:"source_height_m"`
	SoundPowerLevelDB       float64     `json:"sound_power_level_db"`
	OctaveBandLevels        *BandLevels `json:"octave_band_levels,omitempty"`
	DirectivityCorrectionDB float64     `json:"directivity_correction_db,omitempty"`
	TonalityCorrectionDB    float64     `json:"tonality_correction_db,omitempty"`
	ImpulsivityCorrectionDB float64     `json:"impulsivity_correction_db,omitempty"`
}

// Validate checks one point-source payload.
func (s PointSource) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return errors.New("iso9613 point source id is required")
	}

	if !s.Point.IsFinite() {
		return fmt.Errorf("iso9613 point source %q point is not finite", s.ID)
	}

	if math.IsNaN(s.SourceHeightM) || math.IsInf(s.SourceHeightM, 0) || s.SourceHeightM < 0 {
		return fmt.Errorf("iso9613 point source %q source_height_m must be finite and >= 0", s.ID)
	}

	if math.IsNaN(s.SoundPowerLevelDB) || math.IsInf(s.SoundPowerLevelDB, 0) {
		return fmt.Errorf("iso9613 point source %q sound_power_level_db must be finite", s.ID)
	}

	for name, value := range map[string]float64{
		"directivity_correction_db": s.DirectivityCorrectionDB,
		"tonality_correction_db":    s.TonalityCorrectionDB,
		"impulsivity_correction_db": s.ImpulsivityCorrectionDB,
	} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("iso9613 point source %q %s must be finite", s.ID, name)
		}
	}

	return nil
}

// Receiver describes one ISO 9613-2 receiver input.
type Receiver struct {
	ID      string      `json:"id"`
	Point   geo.Point2D `json:"point"`
	HeightM float64     `json:"height_m"`
}

// Validate checks one receiver payload.
func (r Receiver) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("iso9613 %w", acoustics.ErrReceiverIDRequired)
	}

	if !r.Point.IsFinite() {
		return domainerrors.Mark(fmt.Errorf("iso9613 receiver %q point is not finite", r.ID), acoustics.ErrReceiverNotFinite)
	}

	if math.IsNaN(r.HeightM) || math.IsInf(r.HeightM, 0) || r.HeightM < 0 {
		return fmt.Errorf("iso9613 receiver %q height_m must be finite and >= 0", r.ID)
	}

	return nil
}

// Barrier is one screening obstacle in plan view: a polyline of uniform top
// height, the same shape `aconiq import` already accepts as a `kind: barrier`
// feature and the same shape RLS-19 consumes.
//
// It is the scene-level input. The per-path BarrierGeometry that Gl. 12-18
// read is derived from it for each source/receiver pair, because five
// distances and a line-of-sight flag describe one path and not one obstacle.
type Barrier struct {
	ID       string        `json:"id"`
	Geometry []geo.Point2D `json:"geometry"` // polyline in plan view
	HeightM  float64       `json:"height_m"` // top-of-barrier height, on the source and receiver datum
}

// Validate checks one barrier payload.
func (b Barrier) Validate() error {
	if strings.TrimSpace(b.ID) == "" {
		return errors.New("iso9613 barrier id is required")
	}

	if len(b.Geometry) < 2 {
		return fmt.Errorf("iso9613 barrier %q geometry must contain at least 2 points", b.ID)
	}

	for pointIndex, point := range b.Geometry {
		if !point.IsFinite() {
			return fmt.Errorf("iso9613 barrier %q geometry point[%d] is not finite", b.ID, pointIndex)
		}
	}

	if math.IsNaN(b.HeightM) || math.IsInf(b.HeightM, 0) || b.HeightM <= 0 {
		return fmt.Errorf("iso9613 barrier %q height_m must be finite and > 0", b.ID)
	}

	return nil
}

// GroundZone records a future ISO 9613-2 ground-category area using a normalized ground factor.
type GroundZone struct {
	ID           string          `json:"id"`
	Polygon      [][]geo.Point2D `json:"polygon"`
	GroundFactor float64         `json:"ground_factor"`
}

// Validate checks one ground-zone payload.
func (g GroundZone) Validate() error {
	if strings.TrimSpace(g.ID) == "" {
		return errors.New("iso9613 ground zone id is required")
	}

	if len(g.Polygon) == 0 {
		return fmt.Errorf("iso9613 ground zone %q polygon must contain at least one ring", g.ID)
	}

	for ringIndex, ring := range g.Polygon {
		if len(ring) < 4 {
			return fmt.Errorf("iso9613 ground zone %q polygon ring[%d] must contain at least 4 points", g.ID, ringIndex)
		}

		for pointIndex, point := range ring {
			if !point.IsFinite() {
				return fmt.Errorf("iso9613 ground zone %q polygon ring[%d] point[%d] is not finite", g.ID, ringIndex, pointIndex)
			}
		}
	}

	if math.IsNaN(g.GroundFactor) || math.IsInf(g.GroundFactor, 0) || g.GroundFactor < 0 || g.GroundFactor > 1 {
		return fmt.Errorf("iso9613 ground zone %q ground_factor must be finite and within [0,1]", g.ID)
	}

	return nil
}

// Meteorology captures the narrow favorable-propagation assumption used by ISO 9613-2.
type Meteorology struct {
	Assumption              string  `json:"assumption"`
	TemperatureC            float64 `json:"temperature_c"`
	RelativeHumidityPercent float64 `json:"relative_humidity_percent"`
}

// Validate checks the meteorological assumptions payload.
func (m Meteorology) Validate() error {
	if strings.TrimSpace(m.Assumption) != MeteorologyDownwind {
		return fmt.Errorf("iso9613 meteorology assumption must be %q", MeteorologyDownwind)
	}

	// Same bounds as the air_temperature_c parameter: this is the same quantity,
	// and the ISO 9613-1 absorption coefficient it feeds divides by the absolute
	// temperature.
	if math.IsNaN(m.TemperatureC) || math.IsInf(m.TemperatureC, 0) ||
		m.TemperatureC < minAirTemperatureC || m.TemperatureC > maxAirTemperatureC {
		return fmt.Errorf("iso9613 meteorology temperature_c must be finite and within [%g,%g]", minAirTemperatureC, maxAirTemperatureC)
	}

	if math.IsNaN(m.RelativeHumidityPercent) || math.IsInf(m.RelativeHumidityPercent, 0) || m.RelativeHumidityPercent < 0 || m.RelativeHumidityPercent > 100 {
		return errors.New("iso9613 meteorology relative_humidity_percent must be finite and within [0,100]")
	}

	return nil
}

// Descriptor returns the standards-framework descriptor for the initial ISO 9613-2 scaffold.
func Descriptor() framework.StandardDescriptor {
	return framework.StandardDescriptor{
		Context:        framework.StandardContextPlanning,
		ID:             StandardID,
		Description:    "ISO 9613-2 octave-band engineering method for point-source industrial noise calculations.",
		EvidenceTier:   framework.EvidenceTierNormative,
		DefaultVersion: "1996-octaveband",
		Versions: []framework.Version{
			{
				Name:           "1996-octaveband",
				DefaultProfile: "point-source",
				Profiles: []framework.Profile{
					{
						Name:                 "point-source",
						SupportedSourceTypes: []string{SourceTypePoint},
						SupportedIndicators:  []string{IndicatorLpAeqDW, IndicatorLpAeqLT},
						ParameterSchema:      parameterSchema(),
					},
				},
			},
		},
	}
}
