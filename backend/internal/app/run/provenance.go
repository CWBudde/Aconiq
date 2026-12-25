package run

import (
	"maps"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// buildRunProvenanceMetadata assembles the provenance metadata for one run.
// The evidence tier is stamped centrally rather than by every module, so that
// the machine-readable tier and the free-text compliance_boundary a module may
// contribute stay independent of one another.
func buildRunProvenanceMetadata(resolved framework.ResolvedProfile, params map[string]string, receiverMode string) map[string]string {
	metadata := map[string]string{
		"receiver_mode":         receiverMode,
		modules.EvidenceTierKey: string(resolved.EvidenceTier),
	}

	module, ok := modules.For(resolved.StandardID)
	if !ok {
		return metadata
	}

	return mergeMetadata(metadata, module.Provenance(params))
}

// buildRunStandardData assembles the standard-data digest for one run.
//
// The digest answers a question the parameter and metadata maps cannot: which
// coefficient tables produced these numbers. It is recorded as its own
// provenance field rather than as an entry in input_hashes, which is defined as
// input-file path to SHA-256 and is rendered as an "Input files" table in
// reports; an embedded coefficient table is not a file the user supplied.
//
// A module that carries no coefficient data at all — dummy-freefield computes
// from its parameters alone — yields the zero value, and the field is omitted
// from the manifest rather than written empty.
func buildRunStandardData(resolved framework.ResolvedProfile) (project.StandardDataRef, error) {
	module, ok := modules.For(resolved.StandardID)
	if !ok {
		return project.StandardDataRef{}, nil
	}

	digest, err := module.StandardData().Digest(resolved.StandardID, resolved.EvidenceTier)
	if err != nil {
		return project.StandardDataRef{}, domainerrors.New(domainerrors.KindInternal, "cli.buildRunStandardData", "compute standard data digest", err)
	}

	if digest.IsZero() {
		return project.StandardDataRef{}, nil
	}

	tables := make([]project.StandardDataTableRef, 0, len(digest.Tables))
	for _, table := range digest.Tables {
		tables = append(tables, project.StandardDataTableRef{Name: table.Name, Digest: table.Digest})
	}

	return project.StandardDataRef{
		Algorithm:    digest.Algorithm,
		Digest:       digest.Digest,
		EvidenceTier: string(digest.EvidenceTier),
		Tables:       tables,
	}, nil
}

func mergeMetadata(base map[string]string, extra map[string]string) map[string]string {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}

	merged := make(map[string]string, len(base)+len(extra))
	maps.Copy(merged, base)

	maps.Copy(merged, extra)

	return merged
}
