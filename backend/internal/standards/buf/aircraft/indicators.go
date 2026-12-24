package aircraft

import "github.com/aconiq/backend/internal/standards/framework"

const (
	// BuiltinModelVersion identifies the current bundled preview coefficient set.
	BuiltinModelVersion = "baseline-preview-aircraft-mapping-v2"

	// ReportingPrecisionDB documents the intended reporting boundary for exported
	// indicators. Internal computation remains float64 without intermediate rounding.
	ReportingPrecisionDB = 0.1
)

// ProvenanceMetadata returns BUF aircraft baseline metadata for run provenance.
func ProvenanceMetadata(params map[string]string) map[string]string {
	metadata := map[string]string{
		"model_version":          BuiltinModelVersion,
		"reporting_precision_db": "0.1",
		"indicator_order":        IndicatorLday + "," + IndicatorLevening + "," + IndicatorLnight + "," + IndicatorLden,
		"compliance_boundary":    "baseline-preview-expanded-buf-aircraft-contract",
		"emission_model":         "class-operation-procedure-thrust-components",
	}

	return framework.StampKeyParameters(metadata, params, framework.ParameterNames(Descriptor()))
}
