package modelcheck

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// textProperty is the first of keys that holds a string that is not blank,
// trimmed; "" when none does.
func textProperty(properties map[string]any, keys ...string) string {
	for _, key := range keys {
		text, ok := properties[key].(string)
		if !ok {
			continue
		}

		if trimmed := strings.TrimSpace(text); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

// numberProperty is the first of keys that holds a finite number, or a string
// that starts with one. It reads a source as browser mode's run does
// (getFeatureNumber in frontend/src/model/source-acoustics.ts), so a value the
// run would skip is not reported as out of range.
func numberProperty(properties map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		switch value := properties[key].(type) {
		case float64:
			if !math.IsNaN(value) && !math.IsInf(value, 0) {
				return value, true
			}
		case string:
			if number, ok := leadingNumber(value); ok {
				return number, true
			}
		}
	}

	return 0, false
}

var leadingNumberPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

// leadingNumber is JavaScript's parseFloat for a finite result: the longest
// decimal number the text starts with, whatever follows it.
func leadingNumber(text string) (float64, bool) {
	number, err := strconv.ParseFloat(leadingNumberPattern.FindString(strings.TrimSpace(text)), 64)

	return number, err == nil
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
