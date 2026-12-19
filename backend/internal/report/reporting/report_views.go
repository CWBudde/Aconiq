package reporting

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/results"
)

// bandsWithUnits renders a raster's bands as "name (unit)", in band order.
//
// One column rather than a names column beside a unit column, because the
// units are per band: a single unit cell next to four names either repeats
// itself or summarises away the disagreement it exists to show. Iterating
// BandNames and not the map also keeps the order the raster declares.
func bandsWithUnits(meta rasterMetaEnvelope) string {
	if len(meta.BandNames) == 0 {
		return ""
	}

	parts := make([]string, 0, len(meta.BandNames))

	for _, name := range meta.BandNames {
		unit, ok := meta.Units[name]
		if !ok {
			unit = meta.LegacyUnit
		}

		if unit == "" {
			parts = append(parts, name)
			continue
		}

		parts = append(parts, fmt.Sprintf("%s (%s)", name, unit))
	}

	return strings.Join(parts, ", ")
}

func kvPairsFromMap(values map[string]string) []kvPairView {
	if len(values) == 0 {
		return []kvPairView{}
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	out := make([]kvPairView, 0, len(keys))
	for _, key := range keys {
		out = append(out, kvPairView{Key: key, Value: values[key]})
	}

	return out
}

func kindCountsFromMap(values map[string]int) []kindCountView {
	if len(values) == 0 {
		return []kindCountView{}
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	out := make([]kindCountView, 0, len(keys))
	for _, key := range keys {
		out = append(out, kindCountView{Kind: key, Count: values[key]})
	}

	return out
}

// isSilent reports whether a receiver table value is the silence sentinel
// rather than a level. The rule is the one the energetic sum reads a sentinel
// by (acoustics.SilenceThresholdDB, inclusive), so a sentinel any standard
// writes — acoustics.SilenceDB and the module-local copies of it, all -999 dB
// — is recognised, and a non-finite value with it.
func isSilent(value float64) bool {
	return math.IsNaN(value) || math.IsInf(value, 0) || value <= acoustics.SilenceThresholdDB
}

// buildIndicatorStats takes min, mean and max of each indicator over the
// receivers with a level, and counts the silent ones apart. A sentinel is not
// a level: counted, -999 dB would be every such table's minimum and would
// drag its mean down by hundreds of decibels.
func buildIndicatorStats(table results.ReceiverTable) []indicatorView {
	if len(table.Records) == 0 {
		return make([]indicatorView, 0)
	}

	stats := make([]indicatorView, 0, len(table.IndicatorOrder))
	for _, indicator := range table.IndicatorOrder {
		minValue := math.Inf(1)
		maxValue := math.Inf(-1)
		sum := 0.0
		count := 0
		silent := 0

		for _, record := range table.Records {
			value := record.Values[indicator]
			if isSilent(value) {
				silent++

				continue
			}

			if value < minValue {
				minValue = value
			}

			if value > maxValue {
				maxValue = value
			}

			sum += value
			count++
		}

		view := indicatorView{
			Indicator:   indicator,
			Unit:        table.Units[indicator],
			SilentCount: silent,
		}

		if count > 0 {
			mean := sum / float64(count)
			view.Min = &minValue
			view.Mean = &mean
			view.Max = &maxValue
		}

		stats = append(stats, view)
	}

	return stats
}

// indicatorSilentNote names each indicator with silent receivers and how
// many of the table's receivers they were, or "" when there were none.
func indicatorSilentNote(stats []indicatorView, receiverCount int) string {
	parts := make([]string, 0, len(stats))
	for _, stat := range stats {
		if stat.SilentCount == 0 {
			continue
		}

		parts = append(parts, fmt.Sprintf("%s %d of %d", stat.Indicator, stat.SilentCount, receiverCount))
	}

	if len(parts) == 0 {
		return ""
	}

	return fmt.Sprintf("Silent receivers (no contribution, written as %s dB) are left out of Min, Mean and Max: %s.",
		formatDB(acoustics.SilenceDB), strings.Join(parts, ", "))
}

// formatStat renders one of min, mean and max for the markdown and HTML
// tables: three decimals, or a dash where the indicator has no level.
func formatStat(value *float64) string {
	if value == nil {
		return "–"
	}

	return strconv.FormatFloat(*value, 'f', 3, 64)
}

func optionalInt(value any) *int {
	switch typed := value.(type) {
	case float64:
		v := int(math.Round(typed))
		return &v
	case int:
		v := typed
		return &v
	case int64:
		v := int(typed)
		return &v
	default:
		return nil
	}
}

func optionalIntString(value *int) string {
	if value == nil {
		return ""
	}

	return strconv.Itoa(*value)
}
