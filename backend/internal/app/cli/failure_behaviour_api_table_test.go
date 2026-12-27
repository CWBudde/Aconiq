package cli

import "net/http"

// apiChildFailures is what the API answers today when the run it starts
// refuses, failure by failure: the results that look wrong are in it too. A row
// changes only together with a changelog entry that says so.
var apiChildFailures = []apiChildFailure{
	{
		name:    "run: unknown standard",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: unknown standard \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: unknown standard version",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "standard_version": "1990"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: standard \"rls19-road\" does not provide version \"1990\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: unknown standard profile",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "standard_profile": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: standard \"rls19-road\" version \"2019\" does not provide profile \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: unknown parameter",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "params": {"nope": "1"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: unknown run parameter \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: invalid parameter",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "params": {"grid_resolution_m": "abc"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: parameter \"grid_resolution_m\": expected finite float",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: invalid receiver mode",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "receiver_mode": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: invalid receiver mode \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: no receivers",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "receiver_mode": "custom"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.extractExplicitReceivers: custom receiver mode requires at least one explicit receiver in the model",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: no model",
		project: emptyProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.loadValidatedModel: model file not found: <project>/.noise/model/model.normalized.geojson: open <project>/.noise/model/model.normalized.geojson: no such file or directory",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "run: missing model file",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "model_path": "missing.geojson"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.loadValidatedModel: model file not found: <project>/missing.geojson: open <project>/missing.geojson: no such file or directory",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:     "run: terrain file is gone",
		project:  roadProjectWithoutItsTerrain,
		method:   http.MethodPost,
		path:     "/api/v1/runs",
		body:     `{"standard_id": "rls19-road"}`,
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"user_input_error\",\n    \"message\": \"cli.loadRunTerrain: the project's terrain .noise/model/terrain.tif cannot be read; import it again with `aconiq import --terrain`: open <project>/.noise/model/terrain.tif: no such file or directory\",\n    \"details\": {\n      \"kind\": \"user_input\",\n      \"operation\": \"httpv1.runExecutor\"\n    }\n  }\n}",
	},
	{
		name:     "run: terrain file is damaged",
		project:  roadProjectWithDamagedTerrain,
		method:   http.MethodPost,
		path:     "/api/v1/runs",
		body:     `{"standard_id": "rls19-road"}`,
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"user_input_error\",\n    \"message\": \"cli.loadRunTerrain: the project's terrain .noise/model/terrain.tif cannot be read; import it again with `aconiq import --terrain`: terrain: parse: file too short for TIFF header\",\n    \"details\": {\n      \"kind\": \"user_input\",\n      \"operation\": \"httpv1.runExecutor\"\n    }\n  }\n}",
	},
	{
		name:    "run: facade mode without a rule",
		project: facadeModelProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "cnossos-road", "experimental": true, "receiver_mode": "facade", "facade_buildings": ["a"], "facade_spacing_m": 4}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "facade receivers: run.facade: standard \"cnossos-road\" has no facade placement rule, so receiver mode facade is not available for it; it is available for iso9613, rls19-road and schall03",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: unknown standard",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: unknown standard \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: unknown standard version",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "standard_version": "1990"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: standard \"rls19-road\" does not provide version \"1990\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: unknown standard profile",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "standard_profile": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: standard \"rls19-road\" version \"2019\" does not provide profile \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: unknown parameter",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "params": {"nope": "1"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: unknown run parameter \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: invalid parameter",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "params": {"grid_resolution_m": "abc"}}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: parameter \"grid_resolution_m\": expected finite float",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: invalid receiver mode",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "receiver_mode": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.run: invalid receiver mode \"nope\"",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: no receivers",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "receiver_mode": "custom"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.extractExplicitReceivers: custom receiver mode requires at least one explicit receiver in the model",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: no model",
		project: emptyProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.loadValidatedModel: model file not found: <project>/.noise/model/model.normalized.geojson: open <project>/.noise/model/model.normalized.geojson: no such file or directory",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: missing model file",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road", "model_path": "missing.geojson"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.loadValidatedModel: model file not found: <project>/missing.geojson: open <project>/missing.geojson: no such file or directory",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:     "estimate: terrain file is gone",
		project:  roadProjectWithoutItsTerrain,
		method:   http.MethodPost,
		path:     "/api/v1/runs/estimate",
		body:     `{"standard_id": "rls19-road"}`,
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"user_input_error\",\n    \"message\": \"cli.loadRunTerrain: the project's terrain .noise/model/terrain.tif cannot be read; import it again with `aconiq import --terrain`: open <project>/.noise/model/terrain.tif: no such file or directory\",\n    \"details\": {\n      \"kind\": \"user_input\",\n      \"operation\": \"httpv1.estimateExecutor\"\n    }\n  }\n}",
	},
	{
		name:     "estimate: terrain file is damaged",
		project:  roadProjectWithDamagedTerrain,
		method:   http.MethodPost,
		path:     "/api/v1/runs/estimate",
		body:     `{"standard_id": "rls19-road"}`,
		status:   400,
		response: "{\n  \"error\": {\n    \"code\": \"user_input_error\",\n    \"message\": \"cli.loadRunTerrain: the project's terrain .noise/model/terrain.tif cannot be read; import it again with `aconiq import --terrain`: terrain: parse: file too short for TIFF header\",\n    \"details\": {\n      \"kind\": \"user_input\",\n      \"operation\": \"httpv1.estimateExecutor\"\n    }\n  }\n}",
	},
	{
		name:    "estimate: facade mode without a rule",
		project: facadeModelProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "cnossos-road", "experimental": true, "receiver_mode": "facade", "facade_buildings": ["a"], "facade_spacing_m": 4}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "facade receivers: run.facade: standard \"cnossos-road\" has no facade placement rule, so receiver mode facade is not available for it; it is available for iso9613, rls19-road and schall03",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:     "estimate: project not initialised",
		project:  bareDirectory,
		method:   http.MethodPost,
		path:     "/api/v1/runs/estimate",
		body:     `{"standard_id": "rls19-road"}`,
		status:   404,
		response: "{\n  \"error\": {\n    \"code\": \"not_found\",\n    \"message\": \"project is not initialized (<project>/.noise/project.json missing)\",\n    \"details\": {\n      \"kind\": \"not_found\",\n      \"operation\": \"projectfs.Load\"\n    },\n    \"hint\": \"Initialize the project first with `aconiq init`.\"\n  }\n}",
	},
	{
		name:    "run: unknown scenario",
		project: roadProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs",
		body:    `{"standard_id": "rls19-road", "scenario_id": "nope"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "create run for scenario nope: projectfs.CreateRun: scenario \"nope\" does not exist",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.runExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: malformed line",
		project: unevenLineProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.extractRLS19RoadSources: feature \"s1\": line coordinates must use either 2D points only or 3D points for every vertex",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
	{
		name:    "estimate: value the kernel refuses",
		project: sunkenSourceProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "iso9613"}`,
		status:  500,
		response: `{
  "error": {
    "code": "run_failed",
    "message": "estimate run: estimate ISO 9613-2 run: receiver \"grid-000000\": iso9613 point source \"s1\" source_height_m must be finite and \u003e= 0"
  }
}`,
	},
	{
		name:    "estimate: no sources",
		project: sourcelessProject,
		method:  http.MethodPost,
		path:    "/api/v1/runs/estimate",
		body:    `{"standard_id": "rls19-road"}`,
		status:  400,
		response: `{
  "error": {
    "code": "user_input_error",
    "message": "cli.runRLS19RoadModule: model does not contain any rls19-road line source or parking area feature",
    "details": {
      "kind": "user_input",
      "operation": "httpv1.estimateExecutor"
    }
  }
}`,
	},
}
