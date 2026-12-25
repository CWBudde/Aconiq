package run

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/qa/golden"
	"github.com/aconiq/backend/internal/standards"
	bebexposure "github.com/aconiq/backend/internal/standards/beb/exposure"
	dummyfreefield "github.com/aconiq/backend/internal/standards/dummy/freefield"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// unstampedParameters names, per standard, the parameters its schema declares
// and its provenance metadata deliberately does not carry as key_parameter.*.
// They are recorded under "parameters" in provenance.json all the same.
//
// The lists are exact in both directions: a parameter that is stamped after all
// fails the test as much as one that is missing.
func unstampedParameters() map[string][]string {
	return map[string][]string{
		// The test fixture stamps no module metadata at all.
		dummyfreefield.StandardID: {
			"grid_resolution_m",
			"grid_padding_m",
			"receiver_height_m",
			"source_emission_db",
			"chunk_size",
			"workers",
			"disable_cache",
		},
		// The module selects the parameters it stamps in its own table.
		schall03.StandardID: {
			"grid_resolution_m",
			"grid_padding_m",
			"rail_curve_radius_m",
			"rail_on_bridge",
		},
		// The parameters of the upstream mapping standards.
		bebexposure.StandardID: {
			"air_absorption_db_per_km",
			"aircraft_class",
			"aircraft_operation_type",
			"aircraft_procedure_type",
			"aircraft_thrust_mode",
			"airport_id",
			"approach_correction_db",
			"bank_angle_deg",
			"climb_correction_db",
			"engine_state_factor",
			"ground_attenuation_db",
			"intersection_density_per_km",
			"lateral_directivity_db",
			"lateral_offset_m",
			"min_distance_m",
			"min_slant_distance_m",
			"movement_day_per_hour",
			"movement_evening_per_hour",
			"movement_night_per_hour",
			"reference_power_level_db",
			"road_function_class",
			"road_gradient_percent",
			"road_junction_distance_m",
			"road_junction_type",
			"road_speed_kph",
			"road_studded_tyre_share",
			"road_surface_type",
			"road_temperature_c",
			"runway_id",
			"track_end_height_m",
			"track_start_height_m",
			"traffic_day_heavy_vph",
			"traffic_day_light_vph",
			"traffic_day_medium_vph",
			"traffic_day_ptw_vph",
			"traffic_evening_heavy_vph",
			"traffic_evening_light_vph",
			"traffic_evening_medium_vph",
			"traffic_evening_ptw_vph",
			"traffic_night_heavy_vph",
			"traffic_night_light_vph",
			"traffic_night_medium_vph",
			"traffic_night_ptw_vph",
			"urban_canyon_db",
		},
	}
}

func stampedKeyParameters(metadata map[string]string) []string {
	var names []string

	for key := range metadata {
		if name, ok := strings.CutPrefix(key, framework.KeyParameterPrefix); ok {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

func TestProvenanceStampsEveryDeclaredParameter(t *testing.T) {
	t.Parallel()

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("new standards registry: %v", err)
	}

	for _, descriptor := range registry.List() {
		t.Run(descriptor.ID, func(t *testing.T) {
			t.Parallel()

			declared := framework.ParameterNames(descriptor)

			params := make(map[string]string, len(declared))
			for _, name := range declared {
				params[name] = "value of " + name
			}

			metadata := buildRunProvenanceMetadata(framework.ResolvedProfile{
				StandardID:   descriptor.ID,
				EvidenceTier: descriptor.EvidenceTier,
			}, params, ReceiverModeAutoGrid)

			unstamped := unstampedParameters()[descriptor.ID]

			for _, name := range unstamped {
				if !slices.Contains(declared, name) {
					t.Errorf("exception %q is no parameter of the schema", name)
				}
			}

			want := slices.DeleteFunc(slices.Clone(declared), func(name string) bool {
				return slices.Contains(unstamped, name)
			})
			slices.Sort(want)

			got := stampedKeyParameters(metadata)
			if !slices.Equal(got, want) {
				t.Errorf("stamped key parameters differ from the schema\n got %q\nwant %q", got, want)
			}

			for _, name := range got {
				if metadata[framework.KeyParameterPrefix+name] != params[name] {
					t.Errorf("%s = %q, want %q", name, metadata[framework.KeyParameterPrefix+name], params[name])
				}
			}
		})
	}
}

// The digest goldens hold amd64 floating-point bits, so on another architecture
// TestRunResultsDigestsAreStable compares none of them. Their provenance
// metadata depends on no floating-point result, so it is held to the code here
// on every architecture: what the parameters each golden records stamp must be
// what the golden carries.
func TestDigestGoldensCarryTheStampedMetadata(t *testing.T) {
	t.Parallel()

	// TestRunResultsDigestsAreStable rewrites the files while this would read
	// them.
	if golden.UpdateEnabled() {
		t.Skip("the digest goldens are being updated")
	}

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("new standards registry: %v", err)
	}

	for _, descriptor := range registry.List() {
		t.Run(descriptor.ID, func(t *testing.T) {
			t.Parallel()

			raw, err := os.ReadFile(cliTestdataPath(t, "digest", descriptor.ID+".golden.json"))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}

			var snapshot struct {
				Provenance struct {
					Metadata     map[string]string `json:"metadata"`
					Parameters   map[string]string `json:"parameters"`
					ReceiverMode string            `json:"receiver_mode"`
				} `json:"provenance"`
			}

			err = json.Unmarshal(raw, &snapshot)
			if err != nil {
				t.Fatalf("decode golden: %v", err)
			}

			recorded := snapshot.Provenance

			stamped := buildRunProvenanceMetadata(framework.ResolvedProfile{
				StandardID:   descriptor.ID,
				EvidenceTier: descriptor.EvidenceTier,
			}, recorded.Parameters, recorded.ReceiverMode)

			// The run adds entries of its own once it has read the model, so
			// the golden may carry more than this, but no other key parameter.
			if got, want := stampedKeyParameters(recorded.Metadata), stampedKeyParameters(stamped); !slices.Equal(got, want) {
				t.Errorf("golden key parameters\n got %q\nwant %q", got, want)
			}

			for _, key := range slices.Sorted(maps.Keys(stamped)) {
				if recorded.Metadata[key] != stamped[key] {
					t.Errorf("golden metadata %s = %q, want %q", key, recorded.Metadata[key], stamped[key])
				}
			}
		})
	}
}
