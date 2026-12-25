package run

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/app/projectio"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/dummy/freefield"
)

func mergeInputPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))

	for _, rawPath := range paths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}

		normalized := filepath.ToSlash(trimmed)
		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}

	return out
}

func firstIndicator(indicators []string) string {
	for _, indicator := range indicators {
		trimmed := strings.TrimSpace(indicator)
		if trimmed != "" {
			return trimmed
		}
	}

	return freefield.IndicatorLdummy
}

func LoadValidatedModel(modelPath string, projectCRS string, sourcePath string) (modelgeojson.Model, error) {
	payload, err := os.ReadFile(modelPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return modelgeojson.Model{}, domainerrors.New(domainerrors.KindNotFound, "cli.loadValidatedModel", "model file not found: "+modelPath, err)
		}

		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindInternal, "cli.loadValidatedModel", "read model file "+modelPath, err)
	}

	model, err := modelgeojson.Normalize(payload, projectCRS, sourcePath)
	if err != nil {
		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindValidation, "cli.loadValidatedModel", "normalize model file", err)
	}

	report := modelgeojson.Validate(model)
	if report.ErrorCount() > 0 {
		messages := make([]string, 0, len(report.Errors))
		for _, issue := range report.Errors {
			messages = append(messages, fmt.Sprintf("%s: %s", issue.Code, issue.Message))
		}

		return modelgeojson.Model{}, domainerrors.New(domainerrors.KindValidation, "cli.loadValidatedModel", projectio.SummarizeValidationErrors(messages, 5), nil)
	}

	return model, nil
}

func extractExplicitReceivers(model modelgeojson.Model) ([]geo.PointReceiver, error) {
	receivers := make([]geo.PointReceiver, 0)
	seen := make(map[string]struct{})

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindReceiver {
			continue
		}

		if feature.GeometryType != modelgeojson.GeometryTypePoint {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.extractExplicitReceivers", fmt.Sprintf("receiver %q geometry must be Point", feature.ID), nil)
		}

		if feature.HeightM == nil || *feature.HeightM <= 0 || math.IsNaN(*feature.HeightM) || math.IsInf(*feature.HeightM, 0) {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.extractExplicitReceivers", fmt.Sprintf("receiver %q height_m must be finite and > 0", feature.ID), nil)
		}

		if _, exists := seen[feature.ID]; exists {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.extractExplicitReceivers", fmt.Sprintf("receiver %q is duplicated", feature.ID), nil)
		}

		point, err := ParsePointCoordinate(feature.Coordinates)
		if err != nil {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.extractExplicitReceivers", fmt.Sprintf("receiver %q: %v", feature.ID, err), nil)
		}

		receivers = append(receivers, geo.PointReceiver{
			ID:      feature.ID,
			Point:   point,
			HeightM: *feature.HeightM,
		})
		seen[feature.ID] = struct{}{}
	}

	if len(receivers) == 0 {
		return nil, domainerrors.New(domainerrors.KindUserInput, "cli.extractExplicitReceivers", "custom receiver mode requires at least one explicit receiver in the model", nil)
	}

	return receivers, nil
}

// calcAreaExtent returns the extent of the model's calculation area, if it has
// one. The area is a model feature rather than a run setting, so `aconiq run`
// and POST /api/v1/runs honour it through the same file.
//
// The resulting extent is deliberately not stamped into provenance metadata.
// The model file is already hashed into the run's InputPaths and therefore into
// provenance.json's input_hashes, so the recorded inputs pin the extent
// already; a metadata field would restate a derived value and churn the golden
// snapshots under internal/qa/golden/testdata/ for nothing.
//
// Validation has already established that a model carries at most one
// calculation area and that its geometry is a Polygon, so the errors below
// describe a model that reached here without being validated.
func calcAreaExtent(model modelgeojson.Model) (*geo.BBox, error) {
	var extent *geo.BBox

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindCalcArea {
			continue
		}

		rings, err := ParsePolygonCoordinates(feature.Coordinates)
		if err != nil {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.calcAreaExtent",
				fmt.Sprintf("calculation area %q: %v", feature.ID, err), nil)
		}

		bbox, ok := geo.BBoxFromPolygon(rings)
		if !ok {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.calcAreaExtent",
				fmt.Sprintf("calculation area %q has no finite extent", feature.ID), nil)
		}

		extent = &bbox

		break
	}

	return extent, nil
}

// resolveGridReceivers resolves a module's receiver set, reading the model's
// calculation area first so that an automatic grid is built over what the user
// drew rather than over whatever happens to emit. The extent is returned so the
// caller can record it in the run log.
//
// A listed receiver set — custom or facade — never reaches buildGrid, so a
// model carrying both a drawn area and explicit receivers uses the receivers
// and ignores the area.
func resolveGridReceivers(
	model modelgeojson.Model,
	set receiverSet,
	buildGrid func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error),
) ([]geo.PointReceiver, results.GridLayout, *geo.BBox, error) {
	calcArea, err := calcAreaExtent(model)
	if err != nil {
		return nil, results.GridLayout{}, nil, err
	}

	receivers, layout, err := resolveReceiverSet(set, func() ([]geo.PointReceiver, results.GridLayout, error) {
		return buildGrid(calcArea)
	})
	if err != nil || set.isListed() {
		return receivers, layout, calcArea, err
	}

	layout.NoDataCells, err = buildingNoDataCells(model, receivers)
	if err != nil {
		return nil, results.GridLayout{}, nil, err
	}

	return receivers, layout, calcArea, nil
}

// buildingNoDataCells marks the grid receivers standing inside a building
// footprint. They are computed like any other and stay in the receiver table;
// only the raster writes them as nodata, because a level inside a building is
// not an Immissionsort and a contour drawn through it describes nothing.
//
// It applies to every standard, whether or not the module models buildings
// acoustically: the question is where a level may be published, not how it
// was reached. It returns nil when nothing is masked, so a model without
// buildings produces the layout it always did.
func buildingNoDataCells(model modelgeojson.Model, receivers []geo.PointReceiver) ([]bool, error) {
	var footprints [][][]geo.Point2D

	for _, feature := range model.Features {
		if feature.Kind != modelgeojson.FeatureKindBuilding {
			continue
		}

		polygons, err := polygonsFromFeature(feature, modelgeojson.FeatureKindBuilding)
		if err != nil {
			return nil, domainerrors.New(domainerrors.KindValidation, "cli.buildingNoDataCells", fmt.Sprintf("feature %q", feature.ID), err)
		}

		footprints = append(footprints, polygons...)
	}

	if len(footprints) == 0 {
		return nil, nil
	}

	points := make([]geo.Point2D, len(receivers))
	for i, receiver := range receivers {
		points[i] = receiver.Point
	}

	masked := geo.MaskPointsInFootprints(points, footprints)
	if !slices.Contains(masked, true) {
		return nil, nil
	}

	return masked, nil
}

func resolveReceiverSet(
	set receiverSet,
	buildGrid func() ([]geo.PointReceiver, results.GridLayout, error),
) ([]geo.PointReceiver, results.GridLayout, error) {
	if set.isListed() {
		if len(set.listed) == 0 {
			return nil, results.GridLayout{}, domainerrors.New(domainerrors.KindInternal, "cli.resolveReceiverSet",
				set.mode+" receiver set reached the module unresolved", nil)
		}

		// Listed receivers are points, not a grid. The zero layout says
		// exactly that: no shape, and no georeference, because there is no
		// cell size that would describe where these sit.
		return set.listed, results.GridLayout{}, nil
	}

	return buildGrid()
}

func featurePropertyString(feature modelgeojson.Feature, keys ...string) (string, bool, error) {
	return propertyString(feature.Properties, keys...)
}

func propertyString(properties map[string]any, keys ...string) (string, bool, error) {
	for _, key := range keys {
		raw, ok := properties[key]
		if !ok || raw == nil {
			continue
		}

		switch value := raw.(type) {
		case string:
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				return "", false, nil
			}

			return trimmed, true, nil
		default:
			return "", false, fmt.Errorf("property %q must be a string", key)
		}
	}

	return "", false, nil
}

// FeaturePropertyFloat reads a number from the first of keys the feature carries.
// The second result is false when it carries none.
func FeaturePropertyFloat(feature modelgeojson.Feature, keys ...string) (float64, bool, error) {
	return propertyFloat(feature.Properties, keys...)
}

func propertyFloat(properties map[string]any, keys ...string) (float64, bool, error) {
	for _, key := range keys {
		raw, ok := properties[key]
		if !ok || raw == nil {
			continue
		}

		value, hasValue, err := readFeatureFloat(raw)
		if err != nil {
			return 0, false, fmt.Errorf("property %q: %w", key, err)
		}

		if !hasValue {
			return 0, false, nil
		}

		return value, true, nil
	}

	return 0, false, nil
}

func featurePropertyBool(feature modelgeojson.Feature, keys ...string) (bool, bool, error) {
	return propertyBool(feature.Properties, keys...)
}

func propertyBool(properties map[string]any, keys ...string) (bool, bool, error) {
	for _, key := range keys {
		raw, ok := properties[key]
		if !ok || raw == nil {
			continue
		}

		switch value := raw.(type) {
		case bool:
			return value, true, nil
		case string:
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				return false, false, nil
			}

			parsed, err := strconv.ParseBool(trimmed)
			if err != nil {
				return false, false, fmt.Errorf("property %q must be a bool", key)
			}

			return parsed, true, nil
		default:
			return false, false, fmt.Errorf("property %q must be a bool", key)
		}
	}

	return false, false, nil
}

func propertyFloatSlice(properties map[string]any, keys ...string) ([]float64, bool, error) {
	for _, key := range keys {
		raw, ok := properties[key]
		if !ok || raw == nil {
			continue
		}

		items, ok := raw.([]any)
		if !ok {
			return nil, false, fmt.Errorf("property %q must be an array of finite numbers", key)
		}

		values := make([]float64, 0, len(items))
		for idx, item := range items {
			value, hasValue, err := readFeatureFloat(item)
			if err != nil {
				return nil, false, fmt.Errorf("property %q[%d]: %w", key, idx, err)
			}

			if !hasValue {
				return nil, false, fmt.Errorf("property %q[%d] must not be empty", key, idx)
			}

			values = append(values, value)
		}

		return values, true, nil
	}

	return nil, false, nil
}

func mergedProperties(base map[string]any, override map[string]any) map[string]any {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}

	merged := make(map[string]any, len(base)+len(override))
	maps.Copy(merged, base)

	maps.Copy(merged, override)

	return merged
}

func readFeatureFloat(raw any) (float64, bool, error) {
	switch value := raw.(type) {
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, false, errors.New("must be finite")
		}

		return value, true, nil
	case string:
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return 0, false, nil
		}

		parsed, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, false, errors.New("must be a finite number")
		}

		return parsed, true, nil
	default:
		return 0, false, fmt.Errorf("unsupported type %T", raw)
	}
}
