package modelcheck

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

// stated is the first of keys the properties hold a value for, which is the one
// the RLS-19 extraction reads (propertyString and propertyFloat in
// internal/standards/modules): a blank text there means unset, and no later key
// is asked.
func stated(properties map[string]any, keys ...string) (string, any) {
	for _, key := range keys {
		if value := properties[key]; value != nil {
			return key, value
		}
	}

	return "", nil
}

// textProperty is the text the run reads, trimmed; "" when it reads none. A
// value that is no text, which the run refuses, is spelled out, so that it is
// found on no list.
func textProperty(properties map[string]any, keys ...string) string {
	_, value := stated(properties, keys...)

	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	default:
		return fmt.Sprint(value)
	}
}

// numberProperty is the number the run reads, or false for a value that is
// unset or that the run refuses; refusedNumber tells the two apart.
func numberProperty(properties map[string]any, keys ...string) (float64, bool) {
	_, value := stated(properties, keys...)

	return readNumber(value)
}

// refusedNumber names the key whose value is stated and no finite number, "50
// km/h" for one, for which the run refuses the feature.
func refusedNumber(properties map[string]any, keys ...string) (string, bool) {
	key, value := stated(properties, keys...)
	if value == nil {
		return "", false
	}

	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return "", false
	}

	_, ok := readNumber(value)

	return key, !ok
}

func readNumber(value any) (float64, bool) {
	number, ok := value.(float64)

	if text, isText := value.(string); isText {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		number, ok = parsed, err == nil
	}

	return number, ok && !math.IsNaN(number) && !math.IsInf(number, 0)
}

// polygonParts counts the polygons of a Polygon or MultiPolygon, or answers
// false for another geometry and for coordinates that are no polygons, which
// Validate reports.
func polygonParts(geometryType string, coordinates any) (int, bool) {
	list, ok := coordinates.([]any)
	if !ok || len(list) == 0 {
		return 0, false
	}

	switch geometryType {
	case "Polygon":
		return 1, isPolygon(coordinates)
	case "MultiPolygon":
		return len(list), !slices.ContainsFunc(list, func(part any) bool { return !isPolygon(part) })
	default:
		return 0, false
	}
}

func isPolygon(coordinates any) bool {
	rings, ok := coordinates.([]any)
	if !ok || len(rings) == 0 {
		return false
	}

	for _, ring := range rings {
		positions, ok := ring.([]any)
		if !ok || slices.ContainsFunc(positions, func(position any) bool { return !isPosition(position) }) {
			return false
		}
	}

	return true
}

func isPosition(value any) bool {
	position, ok := value.([]any)
	if !ok || len(position) < 2 {
		return false
	}

	_, xOK := position[0].(float64)
	_, yOK := position[1].(float64)

	return xOK && yOK
}

// lineStrings are the lines of a LineString or MultiLineString; none for
// another geometry or for coordinates that are no lines, which Validate reports.
func lineStrings(geometryType string, coordinates any) [][]any {
	list, ok := coordinates.([]any)
	if !ok {
		return nil
	}

	switch geometryType {
	case modelgeojson.GeometryTypeLineString:
		return [][]any{list}
	case modelgeojson.GeometryTypeMultiLineString:
		lines := make([][]any, 0, len(list))

		for _, item := range list {
			if line, ok := item.([]any); ok {
				lines = append(lines, line)
			}
		}

		return lines
	default:
		return nil
	}
}
