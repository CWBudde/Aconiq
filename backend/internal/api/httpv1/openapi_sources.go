package httpv1

// openapiSourcePathItems describes the source editing endpoints.
func openapiSourcePathItems() map[string]any {
	return map[string]any{
		"/api/v1/sources/split-road": map[string]any{
			"post": map[string]any{
				"summary":     "Split a road source into a feature per direction group",
				"operationId": "splitRoad",
				"description": "Splits one road source (`kind: source`, `source_type: line`, a LineString) into two " +
					"features, `<id>-forward` and `<id>-backward` (P18 E1). Each sits at the centre of its own " +
					"carriageway, the reference line RLS-19 offsets a source from by its `lane_count`: the forward " +
					"group to the right of the digitised direction by `forward_lanes` × 3.5 m / 2, the backward group " +
					"along the reversed line, to the right of its own travel by `backward_lanes` × 3.5 m / 2, with the " +
					"offset the run applies to a source line. z values and `centerline_elevations` follow their " +
					"vertices. Each half copies the road's properties without `lanes`, `lane_count` and `evidence`, " +
					"and sets `lane_count`, `split_from` and `review_status: proposed`; every `traffic_*` count is " +
					"divided by `forward_share` so the two sum back to the road's, and `inherited_traffic_share` gives " +
					"each half the same share of the counts the road leaves to the run's defaults. It reads no project and writes " +
					"nothing: the client replaces the road with the two features, attaches their evidence, and saves. " +
					"The browser's WebAssembly kernel answers from the same Go code (`aconiq.splitRoad`).",
				"requestBody": map[string]any{
					"required": true,
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": map[string]any{"$ref": "#/components/schemas/SplitRoadRequest"},
						},
					},
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "The two direction groups, forward first",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{"$ref": "#/components/schemas/SplitRoadResponse"},
							},
						},
					},
					"400": openapiErrorResponse(
						"Malformed body, a missing `crs` or `feature`, a geographic `crs`, a feature that is not a " +
							"LineString line source with an id, one that already carries `rls19_directional_sources`, " +
							"a lane count below 1, a `forward_share` outside (0, 1), a road with fewer than two distinct " +
							"vertices, or a `traffic_*` property that is not a number (`" + errorCodeBadRequest + "`).",
					),
					"405": methodNotAllowedResponse(),
					"500": openapiErrorResponse("Failed to encode the split"),
				},
			},
		},
	}
}

// openapiSourceSchemas describes the road split request and response.
func openapiSourceSchemas() map[string]any {
	lanes := func(direction string) map[string]any {
		return map[string]any{
			"type":        "integer",
			"minimum":     1,
			"description": "The lanes of the " + direction + " direction group; it becomes that half's `lane_count`.",
		}
	}

	return map[string]any{
		"SplitRoadRequest": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"crs", "feature", "forward_lanes", "backward_lanes"},
			"properties": map[string]any{
				"crs": map[string]any{
					"type": "string",
					"description": "The projected CRS the feature's coordinates are in: the compute CRS, where a lane " +
						"is metres wide. A geographic CRS is refused. The answer is in it too.",
				},
				"feature": map[string]any{
					"type": "object",
					"description": "One GeoJSON Feature in the v1 model schema: a `kind: source`, `source_type: line` " +
						"LineString road with an id, 2D or 3D coordinates.",
				},
				"forward_lanes":  lanes("forward (digitised)"),
				"backward_lanes": lanes("backward (reversed)"),
				"forward_share": map[string]any{
					"type":             "number",
					"exclusiveMinimum": 0,
					"exclusiveMaximum": 1,
					"default":          0.5,
					"description":      "The share of every `traffic_*` count the forward group carries; the backward group carries the rest.",
				},
			},
		},
		"SplitRoadResponse": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"features"},
			"properties": map[string]any{
				"features": map[string]any{
					"type":     "array",
					"minItems": 2,
					"maxItems": 2,
					"items": map[string]any{
						"type": "object",
						"description": "A road source feature as the model stores it, in the request's `crs`: " +
							"`<id>-forward` first, then `<id>-backward`, each `review_status: proposed`.",
					},
				},
			},
		},
	}
}
