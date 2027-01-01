# AGENTS.md

This file provides guidance to AI agents (Claude Code, Codex etc.) when working with code in this repository. It describes **structure, commands and policies** — the things that stay true between sessions.

## Where status lives

`PLAN.md` is the single source of truth for project status and open work. It is forward-only: it records what is still ahead, not what is done. Completed work is recorded in git history, in `docs/conformance/`, and in the per-module baseline notes under `docs/`.

The one exception is a priority's **`### Landed`** checklist. Where the completed items are load-bearing for everything after them — the build and the CI gates, above all — they stay as a short `- [x]` list, because a reader has to know which gates already hold before trusting the open items underneath. Those entries are checklist lines, not retrospectives: name the change, cite the pull request that landed it (`#NN` — `main` is squash-merged, so branch commit hashes do not survive), and add only what changes future behaviour, such as a constraint that is still live or a belief the work proved wrong. The detail belongs in the commit message. An entry that reads like a delivery report has outgrown this file.

Do not restate status here, and do not infer it from this file. Read `PLAN.md`.

## Project Overview

Aconiq is an environmental noise modeling system: CLI-first, offline-first, deterministic, with auditable runs. Two build targets exist:

- `backend/` — Go. The CLI (`cmd/aconiq`), a local HTTP API, the compute engine, the standards modules and the reporting/export stack. This is the primary artifact.
- `frontend/` — React 19 + TypeScript + Vite + Bun + shadcn/ui + MapLibre. It is built, linted, type-checked and tested by `just fe-ci` and by `.github/workflows/frontend-ci.yml`. It talks to the local API, and can alternatively run against a WebAssembly kernel built from `backend/cmd/wasm`. In both modes that kernel is what checks the model, so every build and dev server needs it.

## Commands

All common tasks are orchestrated via [`just`](https://github.com/casey/just) from the repo root. Run `just` to list every recipe; the table below covers the ones you will normally need.

### Go

| Command                 | What it does                                                                                     |
| ----------------------- | ------------------------------------------------------------------------------------------------ |
| `just build`            | Build the CLI → `bin/aconiq`                                                                     |
| `just test`             | Run all Go tests                                                                                 |
| `just test-race`        | Run tests with the race detector                                                                 |
| `just test-arm64`       | All tests minus the amd64-bit golden comparisons — the arm64 gate (CI job `go-arm64`)            |
| `just test-coverage`    | Run tests with a coverage report (`backend/coverage.html`)                                       |
| `just coverage-report`  | Render the coverage Markdown CI publishes                                                        |
| `just coverage-check`   | Check the coverage floor (`COVERAGE_FLOOR` to enforce)                                           |
| `just update-golden`    | Update golden snapshots (`UPDATE_GOLDEN=1 go test ./...`)                                        |
| `just lint`             | Run golangci-lint v2 over `backend/`                                                             |
| `just lint-fix`         | Same, with `--fix`                                                                               |
| `just vet`              | `go vet` (compiler-adjacent checks golangci-lint does not cover)                                 |
| `just check-tidy`       | Verify `go.mod`/`go.sum` are tidy                                                                |
| `just govulncheck`      | Scan dependencies and the stdlib for known CVEs                                                  |
| `just license-check`    | Fail on restricted/forbidden/unknown dependency licenses                                         |
| `just license-report`   | CSV report of all dependency licenses                                                            |
| `just wasm-build`       | Build the WASM kernel → `frontend/public/aconiq.wasm`                                            |
| `just repro-linden DIR` | Rerun the Hannover-Linden RLS-19 scene headlessly with a CPU profile (`scripts/repro-linden.sh`) |

### Formatting

| Command                | What it does                                                        |
| ---------------------- | ------------------------------------------------------------------- |
| `just fmt`             | Format everything via treefmt (Go, shell, markdown, YAML, JSON, TS) |
| `just check-formatted` | The CI formatting gate — read-only                                  |
| `just check-tools`     | Verify the installed toolchain against `tools.versions`             |
| `just install-tools`   | Install the toolchain at exactly those versions                     |

> `just check-formatted` does not touch your tree: it mirrors the files a commit could contain into
> a temporary directory, formats the copy, and diffs. `treefmt --fail-on-change` — which formats in
> place and _then_ reports — is deliberately not used as a check.
>
> Both recipes refuse to run when the formatters do not match `tools.versions`, because treefmt runs
> whatever is on `PATH`: a different prettier or gofumpt rewrites files the pinned one considers
> correct, and a missing one is skipped without a word. `just install-tools` installs the pins.

### Frontend

`just fe-install`, `fe-dev`, `fe-build`, `fe-typecheck`, `fe-lint`, `fe-lint-fix`, `fe-test`, `fe-test-coverage`, `fe-coverage-report`, `fe-e2e`, `fe-bundle-check`, `fe-api` / `fe-api-check`, and `fe-ci` (api contract + typecheck + lint + test + build + bundle-check). `just fe-build-wasm` builds the frontend in WASM-only mode. Every recipe that builds, serves or tests the app builds the kernel first, which takes the Go toolchain; `vite build` refuses to run without it.

`just fe-bundle-check` holds a build to gzipped size limits per page (startup chunks plus the page's static imports), for the WASM kernel and, as a backstop, for all JavaScript. The limits and the rule for raising one are in `frontend/scripts/bundle-budgets.mjs`; a new page needs an entry there.

`just fe-e2e` always starts its own dev server and fails if its port, 5174, is taken; `E2E_PORT=5188 just fe-e2e` moves it.

`frontend/src/api/schema.ts` is generated from the API's OpenAPI document by `frontend/scripts/generate-api-client.mjs`, which exports the spec with `go run ./cmd/aconiq openapi` and never stores it. `just fe-api` rewrites the file; `just fe-api-check` regenerates into a temp file and fails on the diff, which is the gate in `fe-ci`. Do not hand-edit that file — put the change in the `backend/internal/api/httpv1/openapi_<area>.go` file for that route area (shared pieces live in `openapi.go`) and regenerate. The hand-written half of the contract lives in `frontend/src/api/client.ts`.

### Aggregates

| Command      | What it does                                                                    |
| ------------ | ------------------------------------------------------------------------------- |
| `just go-ci` | The full Go gate; mirrors `.github/workflows/go-ci.yml` recipe for recipe       |
| `just ci`    | `go-ci` + `fe-ci`                                                               |
| `just dev`   | Build, then run `aconiq serve` (:8080) and the Vite dev server (:5173) together |
| `just fix`   | `lint-fix` then `fmt`                                                           |
| `just clean` | Remove build artifacts                                                          |

**Run a single test:**

```bash
cd backend && go test ./internal/geo/... -run TestFunctionName
```

**Fuzz tests:**

```bash
cd backend && go test ./internal/geo/... -fuzz FuzzFunctionName
```

## Architecture

### Monorepo Layout

```
backend/          Go application: CLI, local API, engine, standards, reporting
frontend/         React/TypeScript UI (Vite + Bun), plus the WASM kernel client
docs/             Specs, policies, ADRs, conformance declarations, research notes
interoperability/ Reference material per standard (GTA, ISO 9613-2, RLS-19, Schall 03, TA Lärm)
examples/         Reserved for license-safe sample projects — currently empty
scripts/          Shell behind the justfile: toolchain install/check, the read-only format gate
justfile          Task runner (just) — primary entry point for dev commands
.golangci.yml     golangci-lint v2 config (defaults plus tuned disables and exclusions)
treefmt.toml      Multi-language formatter config (gofumpt, gci, shfmt, prettier)
tools.versions    Pinned tool versions — read by the justfile and by every CI workflow
PLAN.md           Roadmap and the single status source
```

### Binaries (`backend/cmd/`)

| Binary    | Purpose                                                                             |
| --------- | ----------------------------------------------------------------------------------- |
| `aconiq/` | The CLI                                                                             |
| `wasm/`   | `js/wasm` entry point exposing the compute kernel to the browser as `window.aconiq` |

`window.aconiq` exposes `rls19Road`, `rls19RoadShard`, `rls19RoadGrid`, `estimate`, `transform`,
`maskFootprints`, `facadeReceivers`, `customReceivers`, `rls19RoadScene`, `rls19SourceExtent`, `receiverGround`, `reviewSources`,
`facadeElevation`, `placeWindow`, `rectifyFacade`, `splitRoad`, `validateModel`, `standards`, `contours`, `loadTerrain`,
`clearTerrain`, `terrainCRS`, `defaultConfig`, `health` and `projectStatus`. Nineteen of those carry contracts
worth knowing before writing browser-mode code:

- **`rls19RoadGrid`** is the export an automatic-grid run uses. The request names its receivers as
  `grid: {origin_x, origin_y, resolution_m, width, height, height_m}` instead of a `receivers`
  list — a request carries one or the other — and the answer is `[{chunk, start, outputs}]` with
  indicators only, never an echo of the receivers. The kernel expands the grid once, before the
  terrain is applied (`wasmkernel.PrepareComputeRequest`), and `@/model/receiver-grid` names the
  same receivers for the run's table and hash; the two must agree to the bit, so both compute
  `origin + index * resolution_m` with each operation rounded on its own (Go's `float64(...)`
  conversion stops FMA fusion) and spell ids `R0001`…`R10000`. `rls19Road`, `estimate` and
  `maskFootprints` take the same `grid`, and `rls19Road` with a receiver list stays the
  reference path the tests hold the descriptor to.

- **`estimate`** takes an `rls19Road` request plus `workers` (the pool the run would be sharded
  over) and `budget_ms`, and answers what that run would cost in time — the JSON
  `aconiq run --estimate --json` prints and `POST /api/v1/runs/estimate` answers, because all three
  are `road.Estimate` timing a stratified sample of the run's own (source, Teilstück) pairs. It
  computes no level. It occupies the Worker for the scene preparation plus its budget (1.5 s by
  default), and can overrun that by counting the units and by one receiver's setup.
- **`transform`** is the frontend's only map projection. It takes a batch of flat, interleaved
  coordinates and a `target_crs` of `"auto"`, and makes the CRS decision `aconiq run` makes — so
  browser mode and the CLI resolve the same UTM zone, and refuse the same site in the same words.
  The zone is that of the batch's centre, and the CLI's that of the model's geometries: so
  `compute-crs.ts` sends those alone, and the coordinates out of properties after them.
  The frontend must not grow a second transverse-Mercator implementation.
- **`standards`** publishes what the kernel can actually run, in the same JSON shape
  `GET /api/v1/standards` answers with. Both go through `internal/standards/descriptorjson`, so
  the evidence tier, the parameter defaults and the enums are declared once, by the Go module.
- **`contours(bytes, request)`** traces a run's result raster, and is the frontend's only source
  of a contour line. It takes the `.bin` payload as a `Uint8Array` with the sidecar metadata
  beside it, and answers from `contour.FromRaster` — the same call behind
  `GET /api/v1/runs/{id}/contours`, so the two modes cannot place a 55 dB line differently. The
  frontend must not grow a marching squares of its own, for the reason it must not grow a second
  projection. It is a Promise, unlike `transform`: tracing a 500×500 grid is not work to hand back
  synchronously.
- **`maskFootprints`** answers which grid receivers stand strictly inside a building, through
  `geo.MaskPointsInFootprints` — the call `aconiq run` makes for the same question. Their raster
  cells are written as nodata on both targets; the receivers stay in the table. The frontend must
  not grow a point-in-polygon of its own for this: the rule on a facade (not masked) is the one
  place two implementations would disagree.
- **`facadeReceivers`** places a facade run's receivers through `internal/facadeset`, the package
  `aconiq run --receiver-mode facade` calls: the same building selection by id or address, the same
  stations, storeys and party-wall mask, and the same refusals, the unconfirmed-point gate included.
  It takes the buildings as a GeoJSON FeatureCollection already in the compute CRS, so the facade
  keys it answers with are canonical in the CRS validation reads them in, and each receiver comes
  back with the `placement_rule` / `facade` / `storey` of its receiver table row. The frontend must
  not place a facade point of its own.
- **`customReceivers`** settles a custom run's receivers through `facadeset.Custom` and
  `facadeset.Gate`, the calls `aconiq run --receiver-mode custom` makes: a `rejected` point is
  dropped and counted, and a normative run over unconfirmed points, a broken facade link or another
  standard's `placement_rule` is refused in the run's words. It takes the buildings and receivers,
  with their properties, already in the compute CRS, and `compute-crs.ts` moves a receiver's
  `facade.from` / `to` there with it, as `modelgeojson.Reproject` does. The frontend must not
  decide which hand-placed point a run may assess.
- **`rls19RoadScene`** reads a run's model into the scene it computes through
  `modules.ExtractRLS19RoadScene`, the call `aconiq run` and its estimate make: the road sources and
  Parkplätze with the run's defaults and the features' own values, the barriers, the buildings and
  the propagation parameters, or the run's refusal in its words. It takes the model in the compute
  CRS without the sources `reviewSources` left out, and the run's `version`, `profile` and `params`,
  normalized by the standard's schema. The answer goes into the compute request unread, but for
  its `source_extent`, which an automatic-grid run lays its grid around. The frontend
  must not read an acoustic property for a run, nor default one.
- **`rls19SourceExtent`** answers that `source_extent` by itself, as `{extent}`, for the run dialog's
  preview of the grid: the roads where their lanes put them (`RoadSource.EffectiveCenterline`),
  directional lines with their own lane counts, and the Parkplätze. Both come from
  `modules.rls19GridPoints`, where `aconiq run` collects its grid's points too, so neither target and
  no preview can lay a grid over the lines as drawn. It takes the sources the run computes, in the
  compute CRS, and refuses none for being half filled: a dialog previews a grid before the model is
  ready to run (`modules.RLS19DraftSourceExtent`; for a model the run accepts it is the run's extent,
  to the bit). `useGridExtent` asks it in both modes, of the validation Worker
  (`@/wasm/validation-kernel`), and only for `rls19-road`: no other standard moves a line. Without an
  answer the preview has failed. The frontend must not offset a road, and `getFeatureBBox` of one is
  not where its grid lies.
- **`reviewSources`** settles which of a run's sources it computes through `sourcereview.Answer`
  — the code `POST /api/v1/sources/review` answers from, over `sourcereview.Review`, the call
  `aconiq run` and its estimate make on the model they load (P18 E2): it names the
  `rejected` sources for the caller to leave out (`excluded_ids`), and refuses a normative run over
  a `proposed` one it computes unless `allow_unconfirmed` is set, in the run's words. It names the
  sources the run leaves out as another standard's apart, in `left_out_ids` — a proposed one among
  them is neither refused nor counted in `proposed_count`, but in `left_out_proposed_count`, which
  the run dialog names — through `roadrail.RunLeaveOut`, the rule `aconiq run`
  passes too: for `rls19-road` the rail sources, refusing a source marked as both road and rail
  ahead of the gate; for `schall03`, which it answers for although it does not run it, the roads,
  plants and flight tracks when the request's `params` resolve `schall03_engine` to the normative
  chain (`roadrail.ResolveSchall03Engine`, over params normalised through the standard's schema as
  the run normalises them). Every browser run asks it
  before it builds a single source, leaves out both lists, writes the `source_*_count` keys it
  answers into the run summary, and counts `left_out_ids` as the CLI does
  (`left_out_source_count`, `rls19_left_out_sources=N ids=…`). The run dialog asks it in both
  modes, through `backend.reviewSources`, with `allow_unconfirmed` set and only the parameters
  `roadrail.LeaveOutParams` names: it holds a normative run on the `proposed_count` that answers,
  and on the run's refusal, shown in its words; while the answer is out it counts every proposed
  source. The frontend must not decide which traced source a run may
  compute, nor which line is a rail line.
- **`facadeElevation`** unfolds one building for the facade elevation view through
  `facadeset.Elevation`, which `POST /api/v1/facades/elevation` answers from too: each canonical
  edge with its length and the bearing it faces, the storeys' slab heights facade mode places at,
  the stretches of each edge another building stands against (`geo.PartyWallSpans`, the probe
  facade mode drops a point by), and the windows keyed to each edge with their validation findings
  and whether their centre stands on such a party wall, the ones whose key names no edge of it
  listed apart. A window whose `building_ref` names no building of the model is in no building's
  elevation; the validation report lists it. The frontend sends the model in the compute CRS a
  facade run would use (`resolveComputeModel`), so the edges are numbered as the run's keys are.
  It must not grow a facade frame of its own: which edge, how long and which way `u` runs are the
  Go code's.
- **`placeWindow`** turns a window drawn or moved in that view into the feature the model stores,
  through `facadeset.PlaceWindow` — the placer `aconiq import --windows` uses, and the code
  `POST /api/v1/facades/window` answers from: the key with `from` / `to`, the Point at the
  centre, and the same refusals. It takes the building in the CRS the elevation was asked in and
  answers in it; `@/facade/place-window` moves the feature back into the store's CRS. The
  frontend keys no window of its own.
- **`splitRoad`** splits one line road into its forward and backward direction groups through
  `roadsplit.Split` — the code `POST /api/v1/sources/split-road` answers from: each half moved
  onto its carriageway and carrying its `lane_count`, `split_from`, `review_status: proposed` and
  its share of the traffic counts, the backward half with its gradient turned round, and the same
  refusals. It refuses a geographic CRS, so
  `@/model/split-road` sends the road in the compute CRS and moves the answer back into the
  store's, as `@/facade/place-window` does. The frontend must not offset a road of its own.
- **`validateModel(model, crs)`** is where every finding of the model editor comes from, in both
  modes; there is no HTTP route for it. `model` is the payload a save sends (`modelToGeoJSON`, the
  calculation area included) and `crs` the store's CRS. It answers `{report}`, or `{unreadable}`
  in the save's words for a model no save could read; a rejection means the kernel gave no answer.
  The report is `modelcheck.Report`: `modelgeojson.Validate`, which alone decides what a save, the
  API and `aconiq validate` accept, followed by the `source.rls19.*` input checks, which only the
  editor shows. Keep them apart: a half-filled Parkplatz is a finding and still a model a project
  may hold. The frontend asks it of a Worker of its own (`@/wasm/validation-kernel`), because the
  compute Worker is busy for a whole run and terminated when one is cancelled, and reads it through
  `useModelValidation`. An answer is about one model: until it is in, the state is `checking` with
  the findings from before the change, and a check that failed is `unchecked`; neither is ever
  shown as valid. Starting a run waits for the answer. Without one a server run may still start,
  because `aconiq run` validates what it loads, and a browser run may not. The frontend must not
  grow a validation rule of its own.
- **`rectifyFacade`** solves the homography that draws a facade photo onto that view, from the
  four corners clicked in it and where they are in the facade's frame, through
  `facadeset.Rectify` — the code `POST /api/v1/facades/rectify` answers from, and the solve
  validation checks a window's photo evidence `transform` with (`geo.FacadeHomography`). Only the
  point pairs cross: a site photo is personal data, and it stays an object URL in the open view
  (`@/facade/photo`), never in the model, the store or a request. The frontend must not solve a
  homography of its own; it only composes the answer with the drawing's scale into a CSS
  `matrix3d`.
- **`receiverGround`** takes a compute request and answers the one height its receivers stand on over
  the loaded terrain, with the lines a run's log owes about it (`modules.RLS19ReceiverGround`, the
  rule `aconiq run` applies). The compute answers levels only, so a browser run asks this first; it
  refuses a terrain that covers no receiver.
- **`terrainCRS(data)`** answers which CRS a GeoTIFF names, through `terrain.NamedEPSG`, as
  `{named, choices}`: `named` is `""` when the file names none, and `choices` are the CRS
  `loadTerrain` can be told for such a file, the best one first and none when the kernel can transform
  none of them. The import form selects the workspace's CRS if it is among them, else the first, and
  warns when the user picks one that is not among them. It reads the tags only, loads nothing and
  refuses nothing: a CRS key never decides whether a raster loads. The frontend asks it of the
  validation Worker (`@/wasm/validation-kernel`), which answers while a run computes. Which codes name
  the same coordinates (EPSG:25832, 32632 and 3044) is `geo.SameCoordinates`'s to say, for
  `aconiq import --terrain` and `POST /api/v1/import/terrain` too, which refuse a raster that names
  another CRS than the project's (`terrain.CheckCRS`). The frontend must neither parse a GeoTIFF nor
  hold such a table.
- **`loadTerrain(data, crs)`** takes the DTM's own CRS as a second argument, and requires it. The
  file may name none, or be labelled wrongly, so the user decides (`terrainCRS` answers what it names);
  and the browser projects the model itself, through `transform`, so a compute request reaches the
  kernel as bare numbers that name no CRS either. A request computing over a loaded
  terrain must therefore also carry `projection` (`project_crs`, `compute_crs`, `applied`) — the
  same pair `modules.Projection` records — and is refused without it rather than answered from
  a grid queried in the wrong CRS. `terrain.InComputeCRS` is the wrapper both targets use;
  it queries a terrain directly when `geo.SameCoordinates` holds for the two codes.
  In browser mode the imported terrain lives in IndexedDB and `browser-backend.ts` hands it to the
  kernel before a run or an estimate (`syncTerrain`). It may change the kernel's terrain only under
  the store lock, which a run holds while it computes: the Workers of one run must share one ground.

The logic behind them lives in `internal/wasmkernel`, which carries **no build tag** so that a
host `go test` can reach it; `cmd/wasm/main.go` is `//go:build js && wasm` and has no tests.

### Go Package Structure (`backend/internal/`)

| Package                     | Responsibility                                                                                                       |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `api/httpv1/`               | Local HTTP API: handler/mux, CORS, and the hand-built OpenAPI document                                               |
| `app/cli/`                  | Cobra commands: flags, output, and everything that is not a run (import, export, compare, serve, bench)              |
| `app/config/`               | Config resolution (project path, cache dir, log level, JSON output)                                                  |
| `app/logging/`              | Structured logging baseline and per-command run logging                                                              |
| `app/projectio/`            | What commands and runs share about project files: paths, whole-file JSON writes, artifact refs                       |
| `app/run/`                  | The run pipeline: request, inputs, receivers, run record, log, progress; names no standard and imports no cobra      |
| `assessment/bimschv16/`     | 16. BImSchV threshold tables and receiver assessment; emitted into export bundles                                    |
| `assessment/talaerm/`       | TA Lärm Beurteilungspegel, area categories, periods and export envelope (library only; no CLI wiring yet)            |
| `buildinfo/`                | Release identity (version, commit, build date), stamped at link time, used by `--version` and provenance             |
| `domain/errors/`            | Error taxonomy (user input vs. internal), drives CLI exit codes                                                      |
| `domain/project/`           | Core entities: `Project`, `Scenario`, `Run`, `StandardRef`, `ArtifactRef`, provenance                                |
| `engine/`                   | Compute engine: chunked worker pool, progress events, cancellation, run/shared disk cache, deterministic reduction   |
| `facadeset/`                | Facade receivers of a run: building selection by id or address, generation per rule, the unconfirmed gate            |
| `geo/`                      | CRS model and transforms, geometry primitives, spatial index, receiver sets                                          |
| `geo/modelgeojson/`         | GeoJSON model normalization and validation                                                                           |
| `geo/terrain/`              | Terrain model interface, GeoTIFF DTM loading, elevation queries, the CRS a file names                                |
| `geo/tin/`                  | Terrain surface from elevation points and lines: constrained Delaunay triangulation, sampled to a raster             |
| `io/citygmlimport/`         | CityGML building import                                                                                              |
| `io/csvimport/`             | CSV attribute/traffic tables merged into model features                                                              |
| `io/fgbimport/`             | FlatGeobuf (`.fgb`) import                                                                                           |
| `io/lglnimport/`            | LGLN Niedersachsen LoD2 tiles: STAC search, cached download, buildings clipped to a box by centroid                  |
| `io/gpkgimport/`            | GeoPackage (`.gpkg`) import, including WKB decoding                                                                  |
| `io/osmimport/`             | OpenStreetMap import via the Overpass API                                                                            |
| `io/projectfs/`             | Project folder store (JSON manifest in `.noise/project.json`)                                                        |
| `io/soundplanimport/`       | SoundPLAN project bundle import (geometry, terrain, rail ops, grids, absolute results)                               |
| `mcpserver/`                | MCP tools as thin adapters over the `httpv1` handler, in process; the write gate, `confirm` and the audit log        |
| `modelcheck/`               | What the model editor reports: `modelgeojson.Validate`, then the RLS-19 input checks a save does not make            |
| `qa/acceptance/`            | Acceptance fixture catalog and hook registry, with per-standard runners (`rls19_test20/`, `schall03/`)               |
| `qa/golden/`                | Golden snapshot helper                                                                                               |
| `qa/issuecodes/`            | Scans a package's source for the finding codes it can report, for the fixtures the frontend's sentences are held to  |
| `report/contour/`           | Marching squares and contour reprojection — below the CLI, the kernel and `httpv1`, which all call it                |
| `report/export/`            | Export formats: GeoTIFF, COG, GeoPackage, contour GeoJSON/GPKG, and the format matrix                                |
| `report/reporting/`         | Offline report generation: `report-context.json`, `report.md`, `report.html`, `report.typ`, optional PDF             |
| `results/`                  | Result containers: raster API + binary/JSON persistence, receiver table API + CSV/JSON                               |
| `roadrail/`                 | Road versus rail data on a source; which sources an RLS-19 or a normative Schall 03 run leaves out, and why          |
| `roadsplit/`                | A line road split into its two direction groups, offset by their lanes, traffic divided by the forward share         |
| `runestimate/`              | Run-time estimate: stratified kernel probe, extrapolation, chunk-schedule replay; standards opt in via `Kernel`      |
| `sourcereview/`             | Which sources a run computes: rejected ones left out, a normative run over proposed ones refused without opt-in      |
| `standards/`                | The registry of descriptors, built from `standards/modules`                                                          |
| `standards/descriptorjson/` | The one JSON encoding of a standards descriptor, shared by the HTTP API and the WASM kernel                          |
| `standards/framework/`      | Standard descriptors, parameter schemas, version/profile resolution, registry type                                   |
| `standards/modules/`        | One registration per standard: its parameters, extraction, compute, estimate, provenance and result files            |
| `standards/<module>/`       | Individual standards modules — see the evidence-tier warning below                                                   |
| `wasmkernel/`               | What the WASM kernel can run and what its JS entry points do, build-tag-free so host tests can reach it              |
| `workpool/`                 | The one worker pool the standards walk their receivers on: ordered results, the serial error, `--workers` resolution |

### CLI Surface

`backend/internal/app/cli/root.go` registers exactly thirteen commands:

| Command                   | Purpose                                                                                                                 |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `aconiq init`             | Create a project (`.noise/`)                                                                                            |
| `aconiq import`           | Import GeoJSON, GeoPackage, FlatGeobuf, CityGML, SoundPLAN, OSM/Overpass, LGLN LoD2, CSV, window lists, GeoTIFF terrain |
| `aconiq compare`          | Compare a run against imported SoundPLAN receiver results with a dB tolerance                                           |
| `aconiq validate`         | Validate the normalized model and emit a validation report                                                              |
| `aconiq run`              | Run one scenario against one standard/version/profile; `--cpuprofile`/`--memprofile` write pprof profiles               |
| `aconiq delete-run`       | Remove a run, its artifact refs and `.noise/runs/<id>/`; export bundles are kept                                        |
| `aconiq reattach-facades` | Re-key facade receivers whose building changed under them; a dry run unless `--apply`, which marks them `proposed`      |
| `aconiq status`           | Report project, scenario and run state                                                                                  |
| `aconiq export`           | Export a run bundle, generate reports, and emit GIS formats (`--format`)                                                |
| `aconiq serve`            | Start the local HTTP API (default `127.0.0.1:8080`)                                                                     |
| `aconiq mcp`              | Serve the project to an AI agent over MCP (stdio); writes only with `--allow-writes`, audited                           |
| `aconiq openapi`          | Export the OpenAPI contract (default `.noise/api/openapi.v1.json`)                                                      |
| `aconiq bench`            | Run synthetic benchmark scenarios (runtime, memory, cache IO, numeric drift)                                            |

**Streams:** stdout is a command's result and nothing else; log records (`internal/app/logging`)
go to stderr, text by default and JSON under `--json`. Under `--json` stdout is exactly one JSON
document; only `--help` and `--version` print text regardless. The `httpv1` handlers that spawn a run or an estimate depend on this: they start
`aconiq run --child` (hidden), send it one `run.ChildRequest` on stdin and decode one
`run.ChildResponse` from stdout, a failure included. stderr is only read when the child died without
an answer. Never log to stdout.
`aconiq mcp` makes the rule load-bearing: its stdout is the MCP JSON-RPC stream, and one stray line
corrupts the protocol.

### Local HTTP API (`internal/api/httpv1`)

```
GET  /api/v1/health
GET  /api/v1/project/status
GET  /api/v1/standards
GET  /api/v1/runs                      list runs (an open run carries `progress`)
POST /api/v1/runs                      start a run: 202 once its row exists; it computes in the background
POST /api/v1/runs/estimate             what that run would cost in time (`aconiq run --estimate`); creates no run
GET  /api/v1/runs/{id}                 one run, with `progress` while it computes
POST /api/v1/runs/{id}/cancel          interrupt a run this server started (202; 409 if ended or not ours)
DELETE /api/v1/runs/{id}               delete a run
GET  /api/v1/runs/{id}/log
GET  /api/v1/runs/{id}/provenance      the run's provenance.json, byte for byte
GET  /api/v1/runs/{id}/contours        contour lines from the run's result raster (`?interval=` dB step, `?crs=`)
GET  /api/v1/artifacts/{id}/content
GET  /api/v1/events                    SSE: heartbeat + project status snapshots
POST /api/v1/import/osm
POST /api/v1/import/lgln               LGLN LoD2 buildings for a WGS84 box (tiles cached in `.noise/cache/lgln/`)
POST /api/v1/import/terrain            replace the DTM (`expected_hash` makes it a compare-and-write; 409 on mismatch); 400 for one that names another CRS than the project's
GET  /api/v1/model                     the saved model, optionally reprojected (`?crs=`)
POST /api/v1/model                     replace the project model (the `aconiq import` GeoJSON contract; `expected_hash` as above)
POST /api/v1/transform                 project a coordinate batch between two CRS (`target_crs: "auto"` picks the zone `aconiq run` would)
POST /api/v1/facades/elevation         one building of the model in the body, unfolded into facades, storeys and windows
POST /api/v1/facades/window            a window drawn in a facade's frame, keyed and centred as the model stores it
POST /api/v1/facades/windows           add windows proposed from an image to the saved model (`expected_hash` required; only new ids)
POST /api/v1/facades/rectify           a facade photo's four corners, solved into the homography that draws it onto the facade
POST /api/v1/sources/split-road        one line road split into its direction groups (`roadsplit`); reads no project, writes nothing
POST /api/v1/sources/review            which of a run's sources it computes (`sourcereview.Answer`); reads no project, writes nothing
GET  /api/v1/openapi.json
```

Responses use a standardized JSON error envelope (`code`, `message`, `details`, `hint`). Keep the route handlers and their `openapi_<area>.go` sections in sync — the spec is hand-built, not generated from the mux.

### Project Format v1

A project is a folder with `.noise/` containing:

- `.noise/project.json` — manifest (scenarios, runs, artifacts, migrations)
- `.noise/runs/<run-id>/run.log` — run log
- `.noise/runs/<run-id>/provenance.json` — standard ID, version, parameters, input hashes
- `.noise/runs/<run-id>/results/` — receiver tables, rasters, run summary
- `.noise/model/` — import debug exports (normalized GeoJSON, dump, validation report), the DTM
  `terrain.tif`, and after a SoundPLAN import `soundplan-import-report.json` and, if its
  surface did not become the DTM, the unused `soundplan-terrain.tif`
- `.noise/artifacts/`, `.noise/logs/` — generated artifacts and logs
- `.noise/exports/` — export bundles
- `.noise/cache/` — engine cache: per-run chunk caches, `shared-chunks/`, `bench/`

See `docs/project-format-v1.md` and `docs/project-migrations.md`.

### GeoJSON Input Schema (v1)

`aconiq import` accepts a `FeatureCollection` whose features carry `kind` = `source`, `building`, `barrier`, `receiver`, `calc-area`, `ground-zone`, or `window`.

- `source` requires `source_type` (`point`|`line`|`area`), and the geometry must match it: `Point`/`MultiPoint`, `LineString`/`MultiLineString`, `Polygon`/`MultiPolygon`.
- `building` requires `height_m > 0` and `Polygon`/`MultiPolygon`.
- `barrier` requires `height_m > 0` and `LineString`/`MultiLineString`.
- `receiver` requires `height_m > 0` and `Point`.
- `calc-area` requires `Polygon`, carries no `height_m`, and may appear at most once. It replaces
  the source extent for the auto receiver grid; `grid_padding_m` still applies to it.
- `ground-zone` requires `Polygon` and a `ground_factor` in [0,1]; only `iso9613` reads it.
- `window` requires `Point` (the window centre on its facade), a `facade` key and a `window`
  rectangle in the facade frame. No standard computes over it; `--receiver-mode facade` places
  a point at each `sensitive` one that is not rejected, and `aconiq import --windows` writes them,
  as does a CityGML import from a LoD3 `bldg:Window` in a `WallSurface`.

See `docs/geojson-schema-v1.md`.

### Result Containers v1

- **Raster:** custom binary (`float64` little-endian) + JSON metadata sidecar, in `internal/results`.
  In an auto grid, a receiver strictly inside a building footprint is computed and kept in the
  receiver table, but its cell is nodata (`GridLayout.NoDataCells`, written through
  `Raster.SetReceiver`)
- **Receiver table:** CSV + JSON, with ordered indicators and validation

See `docs/result-containers-v1.md`.

### Standards Architecture

Standards are plug-in modules under `internal/standards/`, described through `internal/standards/framework` (descriptor, parameter schema, version/profile) and registered once, in `internal/standards/modules/registry.go`. That registration is a `modules.Module`: the descriptor plus everything a run needs of the standard. `standards.NewRegistry` publishes the descriptors of exactly those modules and refuses one that leaves a part out, and `internal/app/run` names no standard. Each module is independently testable. `internal/assessment/` holds German assessment logic (16. BImSchV, TA Lärm) that consumes computed levels rather than producing them.

**A module's name does not tell you how much its output can be trusted.** The registry currently exposes 13 standard IDs as peers — `dummy-freefield`, `cnossos-road`, `cnossos-rail`, `cnossos-industry`, `cnossos-aircraft`, `bub-road`, `bub-rail`, `bub-industry`, `buf-aircraft`, `beb-exposure`, `iso9613`, `rls19-road`, `schall03` — but they sit at very different evidence tiers:

- `rls19-road`, `schall03`, `iso9613` carry real normative structure, coefficients and tables (with open defects tracked in `PLAN.md`); `talaerm` and `bimschv16` carry real threshold tables.
- `beb-exposure` is **preview**: the aggregation logic is reasonable, but it consumes preview-grade levels.
- The `cnossos-*` modules, `bub-*` and `buf-aircraft` are **scaffolds**: no directive coefficients, invented base levels, no octave bands. `bub-rail`/`bub-industry` are aliases over `cnossos/*` and `buf-aircraft` is a near-copy of `cnossos/aircraft`. Do not describe them as implementations of CNOSSOS-EU or of the German mapping directives.
- `dummy-freefield` is an intentional test fixture and explicitly non-normative.

The tier is not a documentation convention — it is a field the code carries and enforces:

- `framework.StandardDescriptor` has an `EvidenceTier` field (`internal/standards/framework`), with the values `normative`, `preview`, `scaffold` and `test-fixture`. `StandardDescriptor.Validate()` **requires** it, so a module that declares no tier cannot be registered. Adding a standards module means choosing a tier and defending it.
- Scaffold-tier standards require an explicit `--experimental` opt-in on `aconiq run`. Without it the run is refused rather than quietly emitting authoritative-looking dB(A) values.
- The tier travels with the result: it is stamped into `provenance.json` and `run-summary.json`, printed by `aconiq run` and `aconiq status`, carried into generated reports and export bundles, and exposed on `GET /api/v1/standards`. A consumer that never reads the docs still sees it.
- The tier is the machine-readable form of the `compliance_boundary` string each module already returns in its `ProvenanceMetadata` — derive the free text from the tier, do not maintain a second, parallel signal.

`PLAN.md`'s "Standards evidence tiers" table is authoritative and current; read it before writing anything that characterises a module. Published boundaries live in `docs/conformance/`: `*-konformitaetserklaerung.md` for the normative modules, and `cnossos-umfangserklaerung.md` (the `cnossos-*`, `bub-*` and `buf-aircraft` scaffolds) plus `beb-umfangserklaerung.md` (`beb-exposure`) — scope statements, explicitly not conformance declarations. The `docs/phase*-baseline.md` files are historical delivery notes; where they disagree with a conformance or scope document, the document in `docs/conformance/` wins.

**Normative outputs must only come from normative modules** — DSP/FFT-based tools are non-normative post-processing only.

## Key Policies

**Never let a module's name assert more than its evidence supports.** This applies to code, docs, CLI help, and API responses alike.

**Determinism:** Same inputs + standard/profile → identical outputs regardless of worker count. Map iteration must never influence numeric results. Partial results merge in fixed order (no "first finished wins"). See `docs/policies/determinism.md`.

**Data handling:** Licensed third-party material — standards texts, customer project bundles — lives under `interoperability/` and is never tracked. `just check-no-third-party-data` refuses a commit that tracks a path there, but it is a tracked-path check, not a content scanner: a licensed table pasted into a Go file passes it. What may be held, by whom, how a licensed fixture reaches a test run, and what to do if it leaks are in `docs/policies/data-handling.md`.

**Formatting:** Enforced via `just fmt` (treefmt: gofumpt + gci + shfmt + shellcheck + prettier), at the versions `tools.versions` pins. `just check-formatted` is the CI gate and is read-only; see the note above.

**Linting:** `just lint` runs golangci-lint v2 with `default: all` **minus a tuned disable list**, plus path- and text-scoped exclusion rules. It is not "all linters enabled". Every disable and exclusion is justified in `.golangci.yml` itself and in `docs/lint-triage.md` — keep the two in sync. `issues.uniq-by-line` is deliberately off so a finding cannot hide behind another on the same line. Leave the tree with no findings; fix issues before committing rather than adding suppressions.

**Golden tests:** Snapshots live in `testdata/` next to the owning test package, named `<scenario>.golden.<ext>`. Update only intentionally via `just update-golden`; review diffs before committing. See `docs/testing/golden-tests.md`.

**Coverage:** Measured on both targets, reported on every pull request as a job summary and a sticky comment, and held to a floor that is **advisory** — the `go-coverage` and `frontend-coverage` jobs are deliberately not required checks, so a coverage regression never blocks a merge. Backend floors live in `go-ci.yml` (`COVERAGE_FLOOR`), frontend floors in `frontend/vitest.config.ts`. Ratchet them up in `docs/testing/coverage.md`, which carries the ledger and the reasoning; never lower one to make a check green.

**Floating-point:** Keep calculations at `float64`. Apply rounding only at defined output boundaries. Document rounding rules per standards module. Use stable (pairwise/compensated) summation for sensitive reductions.

**Language:** Technical content — commit messages, PR titles and bodies, code comments, documentation — is written in English. German appears only where it is the subject matter: the conformance declarations and scope statements in `docs/conformance/`, and the German-language summary strings the assessment modules emit.

## Module Name

`github.com/aconiq/backend`
