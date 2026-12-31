package httpv1

import "net/http"

// apiFailures is what the API answers today, failure by failure. A row changes
// only together with a changelog entry that says so.
var apiFailures = []apiFailure{
	{
		name:     "project not initialised: status",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/project/status",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: runs",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/runs",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: run",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/runs/x",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: run log",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/runs/x/log",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: run provenance",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/runs/x/provenance",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: run contours",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/runs/x/contours",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: cancel",
		project:  uninitialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/runs/x/cancel",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: delete run",
		project:  uninitialisedStore,
		method:   http.MethodDelete,
		path:     "/api/v1/runs/x",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: artifact",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/artifacts/x/content",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: model",
		project:  uninitialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/model",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: save model",
		project:  uninitialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/model",
		body:     `{"model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}}`,
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: add windows",
		project:  uninitialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/facades/windows",
		body:     `{"transmission_basis": "basis-1", "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "windows": []}`,
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: start run",
		project:  uninitialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/runs",
		body:     `{"standard_id": "rls19-road"}`,
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:     "project not initialised: import terrain",
		project:  uninitialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/import/terrain",
		terrain:  "valid",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:    "manifest is not JSON: status",
		project: storeWithDamagedManifest,
		method:  http.MethodGet,
		path:    "/api/v1/project/status",
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest has no version: status",
		project: storeWithoutManifestVersion,
		method:  http.MethodGet,
		path:    "/api/v1/project/status",
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: manifest version must be set",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest cannot be read: status",
		project: storeWithUnreadableManifest,
		method:  http.MethodGet,
		path:    "/api/v1/project/status",
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read project manifest",
    "details": {
      "kind": "internal",
      "operation": "projectfs.Load"
    }
  }
}`,
	},
	{
		name:    "manifest is not JSON: import terrain",
		project: storeWithDamagedManifest,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: terrainInAnotherCRS,
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest has no version: import terrain",
		project: storeWithoutManifestVersion,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: terrainInAnotherCRS,
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: manifest version must be set",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest cannot be read: import terrain",
		project: storeWithUnreadableManifest,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: terrainInAnotherCRS,
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read project manifest",
    "details": {
      "kind": "internal",
      "operation": "projectfs.Load"
    }
  }
}`,
	},
	{
		name:    "not in the project: run",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/runs/x",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "not in the project: run log",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/runs/x/log",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "not in the project: run provenance",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/runs/x/provenance",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "not in the project: run contours",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/runs/x/contours",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "not in the project: cancel",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs/x/cancel",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "manifest is not JSON: delete run",
		project: storeWithDamagedManifest,
		method:  http.MethodDelete,
		path:    "/api/v1/runs/x",
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "not in the project: delete run",
		project: initialisedStore,
		method:  http.MethodDelete,
		path:    "/api/v1/runs/x",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "run \"x\" not found"
  }
}`,
	},
	{
		name:    "not in the project: artifact",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/artifacts/x/content",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "artifact \"x\" not found"
  }
}`,
	},
	{
		name:    "manifest is not JSON: model",
		project: storeWithDamagedManifest,
		method:  http.MethodGet,
		path:    "/api/v1/model",
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest cannot be read: model",
		project: storeWithUnreadableManifest,
		method:  http.MethodGet,
		path:    "/api/v1/model",
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read project manifest",
    "details": {
      "kind": "internal",
      "operation": "projectfs.Load"
    }
  }
}`,
	},
	{
		name:    "manifest is not JSON: save model",
		project: storeWithDamagedManifest,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}}`,
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:    "manifest is not JSON: start run",
		project: storeWithDamagedManifest,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road"}`,
		status:  500,
		response: `{
  "error": {
    "code": "manifest_damaged",
    "message": "the project manifest .noise/project.json is damaged: decode project manifest",
    "details": {
      "kind": "validation",
      "operation": "projectfs.Load"
    },
    "hint": "Restore .noise/project.json from a backup."
  }
}`,
	},
	{
		name:     "no model",
		project:  initialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/model",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"model_not_found\",\n    \"message\": \"the project has no model yet\",\n    \"hint\": \"Save one with POST /api/v1/model, or import one with `aconiq import`.\"\n  }\n}",
	},
	{
		name:     "no model in another CRS",
		project:  initialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/model?crs=EPSG:4326",
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"model_not_found\",\n    \"message\": \"the project has no model yet\",\n    \"hint\": \"Save one with POST /api/v1/model, or import one with `aconiq import`.\"\n  }\n}",
	},
	{
		name:     "no model to add windows to",
		project:  initialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/facades/windows",
		body:     `{"transmission_basis": "basis-1", "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "windows": []}`,
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"model_not_found\",\n    \"message\": \"the project has no model yet\",\n    \"hint\": \"Save one with POST /api/v1/model, or import one with `aconiq import`.\"\n  }\n}",
	},
	{
		name:    "no model, saved through another CRS over an expected hash",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"crs": "EPSG:4326", "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[9, 51], [9.001, 51]]}}]}}`,
		status:  409,
		response: `{
  "error": {
    "code": "hash_mismatch",
    "message": "the model changed since expected_hash was read; nothing was written",
    "details": {
      "current_hash": "none",
      "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    },
    "hint": "Read the current model again, reapply the change and send it with the new hash."
  }
}`,
	},
	{
		name:    "model cannot be read",
		project: storeWithUnreadableModel,
		method:  http.MethodGet,
		path:    "/api/v1/model",
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read normalized model",
    "details": {
      "kind": "internal",
      "operation": "projectfs.ReadModel"
    }
  }
}`,
	},
	{
		name:    "model cannot be read to add windows to",
		project: storeWithUnreadableModel,
		method:  http.MethodPost,
		path:    "/api/v1/facades/windows",
		body:    `{"transmission_basis": "basis-1", "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "windows": []}`,
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read normalized model",
    "details": {
      "kind": "internal",
      "operation": "projectfs.ReadModel"
    }
  }
}`,
	},
	{
		name:    "model cannot be read when saving through another CRS",
		project: storeWithUnreadableModel,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"crs": "EPSG:4326", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[9, 51], [9.001, 51]]}}]}}`,
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "read normalized model",
    "details": {
      "kind": "internal",
      "operation": "projectfs.ReadModel"
    }
  }
}`,
	},
	{
		name:     "model is damaged",
		project:  storeWithDamagedModel,
		method:   http.MethodGet,
		path:     "/api/v1/model",
		status:   500,
		response: "{\n  \"error\": {\n    \"code\": \"model_damaged\",\n    \"message\": \"the project's stored model is damaged: decode geojson: unexpected end of JSON input\",\n    \"details\": {\n      \"kind\": \"validation\",\n      \"operation\": \"httpv1.readStoredModel\"\n    },\n    \"hint\": \"Replace it with POST /api/v1/model or `aconiq import`.\"\n  }\n}",
	},
	{
		name:     "model is damaged, asked for in another CRS",
		project:  storeWithDamagedModel,
		method:   http.MethodGet,
		path:     "/api/v1/model?crs=EPSG:4326",
		status:   500,
		response: "{\n  \"error\": {\n    \"code\": \"model_damaged\",\n    \"message\": \"the project's stored model is damaged: decode geojson: unexpected end of JSON input\",\n    \"details\": {\n      \"kind\": \"validation\",\n      \"operation\": \"httpv1.readStoredModel\"\n    },\n    \"hint\": \"Replace it with POST /api/v1/model or `aconiq import`.\"\n  }\n}",
	},
	{
		name:     "model is damaged when adding windows",
		project:  storeWithDamagedModel,
		method:   http.MethodPost,
		path:     "/api/v1/facades/windows",
		body:     `{"transmission_basis": "basis-1", "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "windows": []}`,
		status:   500,
		response: "{\n  \"error\": {\n    \"code\": \"model_damaged\",\n    \"message\": \"the project's stored model is damaged: decode geojson: unexpected end of JSON input\",\n    \"details\": {\n      \"kind\": \"validation\",\n      \"operation\": \"httpv1.readStoredModel\"\n    },\n    \"hint\": \"Replace it with POST /api/v1/model or `aconiq import`.\"\n  }\n}",
	},
	{
		name:     "model save without a model",
		project:  initialisedStore,
		method:   http.MethodPost,
		path:     "/api/v1/model",
		body:     "{}",
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"bad_request\",\n    \"message\": \"model is required\",\n    \"hint\": \"Send a GeoJSON FeatureCollection as `model`; see docs/geojson-schema-v1.md for the feature schema.\"\n  }\n}",
	},
	{
		name:    "model save of no FeatureCollection",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"model": {"type": "Point"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "model is not a valid GeoJSON FeatureCollection: expected GeoJSON FeatureCollection, got \"Point\""
  }
}`,
	},
	{
		name:    "model save of a malformed geometry",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000]]}}]}}`,
		status:  400,
		response: `{
  "error": {
    "code": "model_invalid",
    "message": "model failed validation",
    "details": {
      "errors": [
        {
          "code": "geometry.linestring.invalid",
          "feature_id": "s1",
          "params": {
            "geometry": "LineString",
            "reason": "LineString must contain at least two points"
          },
          "message": "LineString must contain at least two points"
        },
        {
          "code": "crs.no_coordinates",
          "message": "no coordinates available for CRS plausibility check"
        }
      ]
    },
    "hint": "Fix the features listed in details.errors (each carries its feature_id) and send the model again. Nothing was written."
  }
}`,
	},
	{
		name:    "model save of no features",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"model": {"type": "FeatureCollection", "features": []}}`,
		status:  400,
		response: `{
  "error": {
    "code": "model_invalid",
    "message": "model failed validation",
    "details": {
      "errors": [
        {
          "code": "model.empty",
          "message": "feature collection contains no features"
        }
      ]
    },
    "hint": "Fix the features listed in details.errors (each carries its feature_id) and send the model again. Nothing was written."
  }
}`,
	},
	{
		name:    "model save from an unknown CRS",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"crs": "nope", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "model is not a valid GeoJSON FeatureCollection: parse import CRS \"nope\": unsupported CRS format \"nope\""
  }
}`,
	},
	{
		name:    "model save over an expected hash without a model",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}}`,
		status:  409,
		response: `{
  "error": {
    "code": "hash_mismatch",
    "message": "the model changed since expected_hash was read; nothing was written",
    "details": {
      "current_hash": "none",
      "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    },
    "hint": "Read the current model again, reapply the change and send it with the new hash."
  }
}`,
	},
	{
		name:    "model save over a malformed hash",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/model",
		body:    `{"expected_hash": "x", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "expected_hash must be a SHA-256 as 64 lowercase hex digits, or \"none\"",
    "hint": "Send the hash the server last issued (the save receipt or the project status), unchanged."
  }
}`,
	},
	{
		name:     "model in an unknown CRS",
		project:  initialisedStore,
		method:   http.MethodGet,
		path:     "/api/v1/model?crs=nope",
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"bad_request\",\n    \"message\": \"crs is not a recognised CRS identifier: unsupported CRS format \\\"nope\\\"\",\n    \"hint\": \"Use an EPSG identifier such as `EPSG:4326`, or omit crs to receive the model in the project CRS.\"\n  }\n}",
	},
	{
		name:    "terrain is no GeoTIFF",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: "damaged",
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "invalid GeoTIFF terrain file: terrain: parse: file too short for TIFF header"
  }
}`,
	},
	{
		name:    "terrain in another CRS than the project's",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: terrainInAnotherCRS,
		status:  400,
		response: `{
  "error": {
    "code": "terrain_crs_mismatch",
    "message": "the terrain is in EPSG:31467, but the project is in EPSG:25832; nothing was written",
    "details": {
      "project_crs": "EPSG:25832",
      "terrain_crs": "EPSG:31467"
    },
    "hint": "Convert the file first, for example with gdalwarp -t_srs EPSG:25832, or correct the CRS it names if that is wrong, with gdal_edit.py -a_srs EPSG:25832."
  }
}`,
	},
	{
		name:    "terrain over an expected hash without a terrain",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain?expected_hash=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		terrain: "valid",
		status:  409,
		response: `{
  "error": {
    "code": "hash_mismatch",
    "message": "the terrain changed since expected_hash was read; nothing was written",
    "details": {
      "current_hash": "none",
      "expected_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    },
    "hint": "Read the current terrain again, reapply the change and send it with the new hash."
  }
}`,
	},
	{
		name:    "terrain cannot be written",
		project: storeWithUnwritableTerrain,
		method:  http.MethodPost,
		path:    "/api/v1/import/terrain",
		terrain: "valid",
		status:  500,
		response: `{
  "error": {
    "code": "internal_error",
    "message": "replace terrain file",
    "details": {
      "kind": "internal",
      "operation": "projectfs.SaveTerrain"
    }
  }
}`,
	},
	{
		name:    "scaffold without experimental: cnossos-road",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "cnossos-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "experimental_opt_in_required",
    "message": "standard \"cnossos-road\" is evidence tier \"scaffold\": it carries no normative coefficients, its base levels are invented and it has no octave bands, so the levels it would emit are not an implementation of the standard it names and must not be used for assessment",
    "details": {
      "evidence_tier": "scaffold",
      "standard_id": "cnossos-road"
    },
    "hint": "Set \"experimental\": true in the request body to acknowledge that and run it anyway."
  }
}`,
	},
	{
		name:    "scaffold without experimental: buf-aircraft",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "buf-aircraft"}`,
		status:  400,
		response: `{
  "error": {
    "code": "experimental_opt_in_required",
    "message": "standard \"buf-aircraft\" is evidence tier \"scaffold\": it carries no normative coefficients, its base levels are invented and it has no octave bands, so the levels it would emit are not an implementation of the standard it names and must not be used for assessment",
    "details": {
      "evidence_tier": "scaffold",
      "standard_id": "buf-aircraft"
    },
    "hint": "Set \"experimental\": true in the request body to acknowledge that and run it anyway."
  }
}`,
	},
	{
		name:    "scaffold without experimental: estimate",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "cnossos-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "experimental_opt_in_required",
    "message": "standard \"cnossos-road\" is evidence tier \"scaffold\": it carries no normative coefficients, its base levels are invented and it has no octave bands, so the levels it would emit are not an implementation of the standard it names and must not be used for assessment",
    "details": {
      "evidence_tier": "scaffold",
      "standard_id": "cnossos-road"
    },
    "hint": "Set \"experimental\": true in the request body to acknowledge that and run it anyway."
  }
}`,
	},
	{
		name:    "run with a malformed receiver mode",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"receiver_mode": "-x"}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "receiver_mode must match ^[A-Za-z0-9][A-Za-z0-9._-]*$"
  }
}`,
	},
	{
		name:    "run with a malformed parameter name",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"params": {"X": "1"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "params key \"X\" must match ^[a-z][a-z0-9_]*$"
  }
}`,
	},
	{
		name:    "run over a model outside the project",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"model_path": "../x"}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "model_path must be a relative path inside the project"
  }
}`,
	},
	{
		name:    "source review of an unknown standard",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/sources/review",
		body:    `{"crs": "EPSG:25832", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}, "standard_id": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "unknown standard \"nope\""
  }
}`,
	},
	{
		name:    "source review of an empty standard",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/sources/review",
		body:    `{"crs": "EPSG:25832", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}, "standard_id": ""}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "standard id is required"
  }
}`,
	},
	{
		name:    "source review with an invalid parameter",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/sources/review",
		body:    `{"crs": "EPSG:25832", "model": {"type": "FeatureCollection", "features": [{"type": "Feature", "properties": {"id": "s1", "kind": "source", "source_type": "line"}, "geometry": {"type": "LineString", "coordinates": [[500000, 5700000], [500100, 5700000]]}}]}, "standard_id": "rls19-road", "params": {"grid_resolution_m": "abc"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "params: parameter \"grid_resolution_m\": expected finite float"
  }
}`,
	},
	{
		name:    "source review without a model",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/sources/review",
		body:    `{"crs": "EPSG:25832"}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "crs and model are required",
    "hint": "Send the model's sources as a FeatureCollection, the CRS their coordinates are in, and the standard the run computes."
  }
}`,
	},
	{
		name:    "OSM import of an empty box",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/import/osm",
		body:    `{"south": 2, "north": 1, "west": 1, "east": 2}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "south must be less than north"
  }
}`,
	},
	{
		name:    "transform to an unknown CRS",
		project: initialisedStore,
		method:  http.MethodPost,
		path:    "/api/v1/transform",
		body:    `{"source_crs": "EPSG:25832", "target_crs": "nope", "coordinates": [1, 2]}`,
		status:  400,
		response: `{
  "error": {
    "code": "bad_request",
    "message": "parse target CRS \"nope\": unsupported CRS format \"nope\"",
    "details": {
      "reason": "target_crs",
      "target_crs": "nope"
    }
  }
}`,
	},
	{
		name:    "unknown endpoint",
		project: initialisedStore,
		method:  http.MethodGet,
		path:    "/api/v1/nope",
		status:  404,
		response: `{
  "error": {
    "code": "not_found",
    "message": "endpoint not found",
    "details": {
      "method": "GET",
      "path": "/api/v1/nope"
    },
    "hint": "Use /api/v1/health, /api/v1/project/status, /api/v1/runs, /api/v1/runs/{id}, /api/v1/runs/{id}/log, /api/v1/runs/{id}/provenance, /api/v1/runs/{id}/cancel, /api/v1/artifacts/{id}/content, /api/v1/standards, /api/v1/events, /api/v1/openapi.json, /api/v1/import/osm, /api/v1/import/lgln, /api/v1/import/terrain, or /api/v1/model."
  }
}`,
	},
}
