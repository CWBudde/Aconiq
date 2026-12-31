# Project Format v1 (Local)

Status date: 2026-03-06

## Storage Strategy Decision

Chosen for v1: **Option B**

- JSON-only metadata initially
- File-based artifacts and run files
- SQLite deferred to a later migration

Rationale:

- Keeps Phase 3 simple and portable across Linux/macOS/Windows.
- Reduces schema/tooling complexity during CLI-first MVP phases.
- Preserves a clear migration path toward SQLite if query/performance needs increase.

## On-Disk Layout

`<project-root>/`

- `.noise/project.json` : project manifest (v1)
- `.noise/project.json.lock` : empty file every manifest read-modify-write takes an advisory lock on
  (flock on Unix, `LockFileEx` on Windows), so concurrent `aconiq run` processes and `aconiq serve`
  cannot drop each other's rows. Safe to delete while nothing is running
- `.noise/runs/<run-id>/run.log` : run-local log, written as the run goes rather than only at its end
- `.noise/runs/<run-id>/progress.json` : how far the receiver walk has got (`done`, `total`,
  `started_at`, `updated_at`, `eta_seconds`), rewritten at most once a second while the run computes.
  A report, not a result: nothing reads it back into the run, it is not an artifact, and only
  standards that count receivers as they go (`rls19-road`, `iso9613`) write it
- `.noise/runs/<run-id>/provenance.json` : run provenance manifest
- `.noise/model/terrain.tif` : the project's terrain (DTM), always read in the project's CRS. The
  imports (`aconiq import --terrain`, `POST /api/v1/import/terrain`, the MCP tool `import_terrain`)
  refuse a GeoTIFF that names another CRS. One that names none is stored and taken to be in the
  project's, and so is any file when the project's CRS is no EPSG code. The file is stored as given;
  the CRS it names decides nothing once it is stored
- `.noise/artifacts/` : generated artifacts (reserved)
- `.noise/logs/` : shared logs
  - `mcp-audit.jsonl` : one JSON object per state-changing `aconiq mcp` tool call (`time`, `tool`,
    `args_sha256`, `outcome`, `model_hash` after a successful `save_model` or `propose_windows`,
    `run_id` for `start_run`, `cancel_run` and `delete_run`, `terrain_hash` after a successful
    `import_terrain`, and `photo_transmission` for `propose_windows`);
    argument values are
    recorded only as the SHA-256 of their canonical JSON

## Manifest Schema (`.noise/project.json`)

Top-level fields:

- `manifest_version` (int)
- `project_id` (string)
- `name` (string)
- `crs` (string)
- `storage` (`kind`, `notes`)
- `scenarios[]` (scenario definitions)
- `runs[]` (run records with status/log/provenance pointers)
- `artifacts[]` (artifact references)
- `migrations` (current/supported version and migration history)
- `created_at`, `updated_at` (RFC3339 timestamps)

Core entities in v1:

- `Project`
- `Scenario`
- `Run`
- `StandardRef`
- `ArtifactRef`

## CLI Behavior (Phase 8 baseline)

- `aconiq init` creates `.noise` structure + v1 manifest. `--crs` takes `EPSG:<code>` or
  `WKT:<definition>` and is stored as given; anything else is refused and creates nothing. An EPSG
  code Aconiq has no transform for is accepted with a warning that lists the supported codes. The
  check is at `init` only: an existing project loads whatever CRS its manifest holds.
- `aconiq status` displays run list, last status, and latest run log tail.
- `aconiq run --standard dummy-freefield` executes an offline E2E run, persists results in `.noise/runs/<run-id>/results`, and records provenance.

## Provenance Manifest

`provenance.json` records:

- resolved standard identity (`context`, `id`, `version`, `profile`)
- normalized run parameters
- optional module-specific metadata (for example data-pack version or reporting precision), with
  the run parameters repeated as `key_parameter.<name>`: every parameter the standard's schema
  declares, except that `schall03` and `beb-exposure` stamp a selection and `dummy-freefield` none
- input file hashes (`input_hashes`): project-relative path to SHA-256, for the model, each
  `--input` file and, when the project has one, the terrain the run loaded
- the standard-data digest (`standard_data`)
- the CRS the run computed in (`project_crs`, `compute_crs`)
- generation timestamp and tool identity: `tool_name`, `tool_version`, and the build's
  `tool_commit` and `tool_build_date` (`unknown` when the binary was not stamped), because every
  unstamped development build reports the same version

### `project_crs` and `compute_crs`

Every standards module measures distance planar-metrically, so a model held in
a geographic CRS cannot be computed in the CRS it is stored in. `aconiq run`
projects a geographic project CRS into an ETRS89 / UTM zone chosen from the
model's own centre, and records both identifiers:

```json
"metadata": {
  "project_crs": "EPSG:4326",
  "compute_crs": "EPSG:25832"
}
```

**The run's results — the receiver table, the raster and anything derived from
them — are in `compute_crs`.** They are not transformed back, because the
inverse trip is lossy (see `PLAN.md` 1.6) and nothing computes from the
coordinates afterwards. When the project CRS is already projected the two keys
are equal and the model is not touched.

`aconiq export` reads `compute_crs` back to label the GIS formats it writes, so
a bundle from a reprojected run carries two CRS: the exported model GeoJSON is
in `project_crs`, and the GeoTIFF, GeoPackage and contours are in
`compute_crs`. A run recorded before these keys existed has no `compute_crs`,
and the export falls back to the project CRS.

### `standard_data`

`standard_data` identifies which module, at which evidence tier, with which
coefficient tables produced the run:

```json
"standard_data": {
  "algorithm": "sha256",
  "digest": "<hex>",
  "evidence_tier": "normative",
  "tables": [{ "name": "anlage2/tabelle-09-bruecken", "digest": "<hex>" }]
}
```

The top-level `digest` covers the standard ID, the evidence tier and every
table below it, so two runs whose digests agree used byte-identical coefficient
data. The per-table digests make a mismatch attributable to one table rather
than to the whole module. Table entries are sorted by name and every map is
hashed with its keys sorted, so the digest is independent of Go map iteration
order.

The field is omitted for a module that carries no coefficient data at all —
`dummy-freefield` computes from its run parameters alone.

Coefficient tables are deliberately **not** entries in `input_hashes`: that map
is defined as input-file path to SHA-256, and every entry in it is rendered as
an "Input files" row in generated reports. Only a coefficient artifact that
genuinely is a hashed file on disk belongs there.
