package cli

import (
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// writeEvidenceTier states the standard's tier to a person at a terminal. Under
// --json the tier is a field of the one document the command writes instead.
func writeEvidenceTier(w io.Writer, jsonMode bool, standard framework.ResolvedProfile) {
	if jsonMode {
		return
	}

	_, _ = fmt.Fprintf(w, "Evidence tier: %s\n", standard.EvidenceTier.Headline())
}

// logRunCompleted writes the completion event.
//
// output_hash belongs in it: it is how an operator ties a structured log line
// back to the results on disk, and determinism is only auditable if the hash
// travels with every record of a run.
func logRunCompleted(logger *slog.Logger, result run.Result) {
	logger.Info(
		"run completed",
		"run_id", result.RunID,
		"status", result.Status,
		"standard_id", result.Standard.ID,
		"provenance", result.ProvenancePath,
		"output_hash", result.OutputHash,
	)
}

// writeRunResult writes what the operator sees of a completed run, in
// whichever form they asked for.
func writeRunResult(w io.Writer, jsonMode bool, result run.Result) error {
	if jsonMode {
		return writeCommandOutput(w, true, map[string]any{
			"command":               runCommandName,
			"run_id":                result.RunID,
			"status":                result.Status,
			"scenario":              result.ScenarioID,
			"standard":              result.Standard.ID,
			"standard_version":      result.Standard.Version,
			"standard_profile":      result.Standard.Profile,
			modules.EvidenceTierKey: string(result.EvidenceTier),
			"provenance_path":       result.ProvenancePath,
			"results_path":          result.ResultsPath,
		})
	}

	_, _ = fmt.Fprintf(w, "Completed run %s (%s)\n", result.RunID, result.Status)
	_, _ = fmt.Fprintf(w, "Provenance: %s\n", result.ProvenancePath)
	_, _ = fmt.Fprintf(w, "Results: %s\n", result.ResultsPath)

	return nil
}

// writeRunEstimate writes what a run would cost, in whichever form the operator
// asked for.
func writeRunEstimate(w io.Writer, jsonMode bool, standard framework.ResolvedProfile, estimate runestimate.Estimate) error {
	if jsonMode {
		return writeCommandOutput(w, true, map[string]any{
			"command":               runCommandName,
			"mode":                  "estimate",
			"standard":              standard.StandardID,
			"standard_version":      standard.Version,
			"standard_profile":      standard.Profile,
			modules.EvidenceTierKey: string(standard.EvidenceTier),
			"estimate":              estimate,
		})
	}

	writeEstimateText(w, estimate)

	return nil
}

// writeEstimateText is the estimate for a person at a terminal.
func writeEstimateText(w io.Writer, estimate runestimate.Estimate) {
	if !estimate.Available {
		_, _ = fmt.Fprintf(w, "Estimate for %s: %s\n", estimate.StandardID, estimate.Reason)
		_, _ = fmt.Fprintln(w, "No run was created.")

		return
	}

	inputs, probe := estimate.Inputs, estimate.Probe

	_, _ = fmt.Fprintf(w, "Estimate for %s: %s on %d workers (CPU %s)\n",
		estimate.StandardID, runestimate.FormatBand(*estimate.WallSeconds), inputs.Workers,
		runestimate.FormatBand(*estimate.CPUSeconds))
	_, _ = fmt.Fprintf(w, "  receivers: %d, work units: %d (%.0f per receiver)\n",
		inputs.Receivers, inputs.Units, float64(inputs.Units)/float64(max(inputs.Receivers, 1)))

	if len(inputs.Counts) > 0 {
		_, _ = fmt.Fprintf(w, "  scene: %s\n", formatCounts(inputs.Counts))
	}

	_, _ = fmt.Fprintf(w, "  probe: %d of %d receivers measured, %d units timed in %.1f s; scene prepared in %.1f s\n",
		probe.MeasuredReceivers, probe.ProbeReceivers, probe.UnitsTimed, probe.ElapsedSeconds, probe.PrepareSeconds)

	for _, alt := range estimate.Alts {
		if !alt.Measured || alt.WallSeconds == nil {
			_, _ = fmt.Fprintf(w, "  with %s: not measured (the budget ran out first)\n", formatParams(alt.Params))

			continue
		}

		_, _ = fmt.Fprintf(w, "  with %s: %s (%d work units)\n",
			formatParams(alt.Params), runestimate.FormatBand(*alt.WallSeconds), alt.Units)
	}

	_, _ = fmt.Fprintln(w, "No run was created.")
}

func formatCounts(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", key, counts[key]))
	}

	return strings.Join(parts, " ")
}

func formatParams(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+params[key])
	}

	return strings.Join(parts, " ")
}
