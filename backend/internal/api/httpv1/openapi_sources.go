package httpv1

import "maps"

// openapiSourcePathItems describes the source endpoints: the road split and
// the review of a run's sources.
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
		"/api/v1/sources/review": map[string]any{
			"post": map[string]any{
				"summary":     "Settle which of a run's sources it would compute",
				"operationId": "reviewSources",
				"description": "Answers which of the model's sources a run of `standard_id` with `params` computes, " +
					"as `aconiq run` settles it on the model it loads (P18 E2): the `rejected` sources it leaves out " +
					"(`excluded_ids`), the sources it leaves out as another standard's (`left_out_ids` — under " +
					"`rls19-road` the rail sources, under a `schall03` run whose `schall03_engine` resolves to the " +
					"normative chain the roads, plants and flight tracks), and how many `proposed` sources it " +
					"computes (`proposed_count`); a proposed source it leaves out is neither counted there nor " +
					"gated, and is counted apart (`left_out_proposed_count`), since the model still holds it. " +
					"A normative run over a proposed source it computes is refused unless `allow_unconfirmed` is " +
					"set, and a source the run can neither compute nor leave out — one marked as both road and rail " +
					"under `rls19-road` — is refused ahead of that, in the run's words. The run dialog asks it with " +
					"`allow_unconfirmed` set, so it gates the run on the count. It reads the standard from the " +
					"server's registry and nothing from the project, and writes nothing. The browser's WebAssembly " +
					"kernel answers from the same Go code (`aconiq.reviewSources`).",
				"requestBody": map[string]any{
					"required": true,
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": map[string]any{"$ref": "#/components/schemas/ReviewSourcesRequest"},
						},
					},
				},
				"responses": map[string]any{
					"200": map[string]any{
						"description": "Which sources the run leaves out, and how many proposed ones it computes",
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{"$ref": "#/components/schemas/ReviewSourcesResponse"},
							},
						},
					},
					"400": openapiErrorResponse(
						"Malformed body, a missing `crs` or `model`, a model that does not normalize, a source whose " +
							"`review_status` or evidence the run refuses, an unknown standard, a source the run refuses " +
							"(marked as both road and rail), or a normative run over proposed sources without " +
							"`allow_unconfirmed` (`" + errorCodeBadRequest + "`). The message is the run's.",
					),
					"405": methodNotAllowedResponse(),
					"503": openapiErrorResponse("The server has no standards registry (`standards_unavailable`)"),
				},
			},
		},
	}
}

// openapiSourceSchemas describes the road split and source review requests
// and responses.
func openapiSourceSchemas() map[string]any {
	schemas := openapiSplitRoadSchemas()
	maps.Copy(schemas, openapiReviewSourcesSchemas())

	return schemas
}

// openapiSplitRoadSchemas describes the road split request and response.
func openapiSplitRoadSchemas() map[string]any {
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

// openapiReviewSourcesSchemas describes the source review request and
// response.
func openapiReviewSourcesSchemas() map[string]any {
	ids := func(description string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
	}

	return map[string]any{
		"ReviewSourcesRequest": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"crs", "model", "standard_id"},
			"properties": map[string]any{
				"crs": map[string]any{
					"type":        "string",
					"description": "The CRS the model's coordinates are in. Only the sources' properties are read.",
				},
				"model": map[string]any{
					"type": "object",
					"description": "A GeoJSON FeatureCollection in the v1 model schema; only its `kind: source` " +
						"features are reviewed.",
				},
				"standard_id": map[string]any{
					"type":        "string",
					"description": "The standard the run computes, as `GET /api/v1/standards` lists it.",
				},
				"params": map[string]any{
					"type":                 "object",
					"additionalProperties": map[string]any{"type": "string"},
					"description": "The run's parameters, read as `aconiq run` reads them: trimmed, an empty or " +
						"unset one as its default, an invalid one refused. Only those that decide which sources the " +
						"run leaves out change the answer — `schall03_engine` — and one the standard does not know is " +
						"set aside.",
				},
				"allow_unconfirmed": map[string]any{
					"type":        "boolean",
					"default":     false,
					"description": "`--allow-unconfirmed`: answer a normative run over proposed sources rather than refuse it.",
				},
			},
		},
		"ReviewSourcesResponse": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"excluded_ids", "left_out_ids", "proposed_count", "left_out_proposed_count", "rejected_count", "metadata"},
			"properties": map[string]any{
				"excluded_ids": ids("The `rejected` sources the run leaves out, in model order."),
				"left_out_ids": ids("The sources the run leaves out as another standard's, apart from the rejected ones."),
				"proposed_count": map[string]any{
					"type":        "integer",
					"minimum":     0,
					"description": "The `proposed` sources the run computes; one it leaves out is not counted.",
				},
				"left_out_proposed_count": map[string]any{
					"type":    "integer",
					"minimum": 0,
					"description": "The `proposed` sources among `left_out_ids`: the run neither computes nor gates " +
						"them, and records them nowhere, but the model still holds them.",
				},
				"rejected_count": map[string]any{
					"type":        "integer",
					"minimum":     0,
					"description": "How many sources are `rejected`: the length of `excluded_ids`.",
				},
				"metadata": map[string]any{
					"type":                 "object",
					"additionalProperties": map[string]any{"type": "string"},
					"description":          "The `source_*_count` and `allow_unconfirmed` keys the run records.",
				},
			},
		},
	}
}
