package framework

import "slices"

// KeyParameterPrefix is the namespace a run parameter is recorded under in a
// module's provenance metadata, so that a reader can tell the parameters that
// went into a run from the module's own descriptive fields.
const KeyParameterPrefix = "key_parameter."

// StampKeyParameters records the named run parameters in metadata under
// KeyParameterPrefix and returns metadata, so that it can close a
// ProvenanceMetadata function.
//
// A key that params does not carry is skipped rather than stamped empty: the
// absence of a parameter and a parameter set to "" are different facts, and the
// provenance record must not conflate them. keys is walked in order, but the
// result is a map, so only the set of entries is observable.
//
// Every standards module builds its provenance the same way — a base map of
// module-level facts, then this loop over the parameters it stamps, which
// ParameterNames reads off its descriptor unless the module selects a subset.
func StampKeyParameters(metadata map[string]string, params map[string]string, keys []string) map[string]string {
	for _, key := range keys {
		if value, ok := params[key]; ok {
			metadata[KeyParameterPrefix+key] = value
		}
	}

	return metadata
}

// ParameterNames lists every parameter name the descriptor's profiles declare,
// each once, in schema order. A module passes it to StampKeyParameters so that a
// parameter added to the schema is stamped without a second list to maintain.
//
// It is the union over all versions and profiles: a parameter the resolved
// profile does not declare is absent from the run's params, and so not stamped.
func ParameterNames(descriptor StandardDescriptor) []string {
	var names []string

	for _, version := range descriptor.Versions {
		for _, profile := range version.Profiles {
			for _, parameter := range profile.ParameterSchema.Parameters {
				if !slices.Contains(names, parameter.Name) {
					names = append(names, parameter.Name)
				}
			}
		}
	}

	return names
}
