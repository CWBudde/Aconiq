# Changelog

All notable changes to Aconiq are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html) as scoped in
[`docs/policies/releases.md`](docs/policies/releases.md) — which, for this project, treats a change
in a normative standards module's computed levels as a breaking change even when no signature moved.

**Aconiq has never been released.** There are no tagged versions and no published binaries yet, so
everything below sits under `Unreleased` and describes the state a first tag would capture. Nothing
here has been back-dated into an invented release.

Because there is no prior release, the `Fixed` entries below correct defects that were only ever
reachable from a source build. They are listed anyway: several of them move computed dB values, and
anyone who ran an earlier working tree holds results those changes invalidate.

## [Unreleased]

### Added

- **Browser mode computes over a terrain model.** The Import page's Terrain tab takes a GeoTIFF of up
  to 50 MB and the coordinate system it is in, stores it in the browser and says whether it lies under
  the model. Every later run and estimate stands its receivers on it, as `aconiq run` does, until it is
  replaced or removed; the run's log and summary name its file, CRS and SHA-256. A terrain that covers
  none of the receivers is refused, and one with no height at their centre is warned about in the log.
  Levels of earlier browser runs do not change; a rerun over a terrain gives others.
  The coordinate system is read from the file and selected when the file names one. Picking another
  one stays possible and shows a warning. A file over 50 MB is refused when it is chosen.
- The map draws a road's `rls19_directional_sources`, the lines an RLS-19 run computes instead of the
  road's own. They are dashed and thinner than the road, belong to the sources' layer toggle, and are
  highlighted with their road; a click on one opens it. Zooming to the model or to such a road takes
  them in, and so does the box the LGLN import takes from the model. They cannot be edited on the map:
  the road's editor says so, and warns after a change of the road's own line that they stayed where
  they were.
- The app checks the model with the Go validator that decides what a save accepts, run in the
  browser as the WASM kernel's `validateModel`, in API and browser mode. The editor and the import
  preview now also report what only a save or `aconiq validate` reported before, such as unclosed
  rings, windows that no longer fit their facade and coordinates that do not match the CRS. Findings
  arrive a moment after an edit; Start and the import wait for them. A model that could not be
  checked is shown as such: a browser-mode run is then blocked, a run on a server is not. What a
  save accepts is unchanged.
- Validation findings carry `params`, the values their message interpolates, beside the unchanged
  `code` and `message`: in the API's `ValidationIssue`, the facade elevation and the saved
  validation report. The save dialog and the facade view use them to show a finding in the
  interface's language, with the validator's own English reason below it where there is one.
- `aconiq serve --allowed-hosts` accepts further host names or IP addresses in the `Host` header, so
  `--listen 0.0.0.0:8080` can be reached from other machines. Repeat the flag per host; wildcards,
  URLs and ports are refused. Without it nothing changes. A listed host is not a CORS origin; use
  `--cors-origins` for that.
- `POST /api/v1/sources/review` answers which sources a run computes, which it leaves out and how
  many unconfirmed ones it would gate, from the same Go code as the WASM kernel's
  `reviewSources` (`sourcereview.Answer`). The run dialog asks it, in API and browser mode, so its
  opt-in gate, its proposed count and its grid preview cover only the sources the run computes; a
  leave-out refusal (road and rail on one source) blocks Start in the run's words. It reads no
  project and writes nothing.

- The map splits a two-way road into one line per direction group
  (`POST /api/v1/sources/split-road`, the WASM kernel's `splitRoad`), and the feature editor carries
  a road's `lane_count`.
- A run-time estimate before the run: `aconiq run --estimate` (`--json` for the structured form),
  `POST /api/v1/runs/estimate` and the WASM kernel's `estimate`, all three the same Go probe.
  It prepares the run's scene, times a deterministic, spatially stratified sample of at most 16
  receivers and, per receiver, a spread sample of its own (source, Teilstück) pairs counted by
  the walk's own ladder, and extrapolates through the run's chunk schedule to a wall-time band.
  A fixed-mode RLS-19 run also gets its distance-scaled variant probed. It creates no run row and
  computes no level. The run dialog shows the band while settings change and, above ten minutes,
  offers the coarser grid and the distance-scaled Teilstücke that would bring it towards a
  minute. Standards without a probe answer "no estimate available".
- RLS-19 road: a `segment_length_mode` run parameter, `fixed` (default) or `distance_scaled`.
  `distance_scaled` lets a distant source line be split more coarsely, up to the bound the
  Anmerkung to RLS-19 Nr. 3.2 publishes for exactly this — `l_i <= s_i / 2`, the Teilstück no
  longer than half its distance to the receiver — which Nr. 3.3 asks for in so many words when it
  requires source lines be divided "abhängig vom Immissionsort". It is not a cutoff: no
  contribution, mirror source or search is dropped.
  It is opt-in and stamped into `provenance.json`, because it changes the level. On the
  convergence fixture the worst deviation is +0.066 dB at 150 m and every sample is positive, so
  it over-predicts — the direction every other declared deviation in this module takes. That is
  under the 0.1 dB reporting resolution but not so far under that a receiver cannot cross a
  rounding boundary. The precondition the Faustregel states ("bei freier Schallausbreitung über
  ebenem Boden") is **not** checked, which is why the default is unchanged; see
  `docs/conformance/rls19-konformitaetserklaerung.md`.
  Measured on a 44 km OSM extract with 875 buildings over a 130-cell grid: 5 788 770
  Teilstück·receiver pairs down to 147 169.

- `aconiq` CLI with ten commands: `init`, `import`, `validate`, `run`, `compare`, `status`,
  `export`, `serve`, `openapi` and `bench`.
- Project format v1: a `.noise/` folder holding the manifest, per-run logs, `provenance.json`,
  result tables and rasters, export bundles and the engine cache.
- Model import from GeoJSON, GeoPackage, FlatGeobuf, CityGML, CSV attribute/traffic tables,
  OpenStreetMap via Overpass, SoundPLAN project bundles, and GeoTIFF terrain.
- Standards registry exposing thirteen standard IDs. Three carry real normative structure and
  coefficients (`rls19-road`, `schall03`, `iso9613`); the rest are preview or scaffold grade — see
  `Evidence tiers` below and `docs/conformance/`.
- German assessment layers: 16. BImSchV threshold assessment (emitted into export bundles) and
  TA Lärm Beurteilungspegel (library only, not yet wired to the CLI).
- Export formats: GeoTIFF, Cloud-Optimized GeoTIFF, GeoPackage, and contour GeoJSON/GeoPackage.
- Offline report generation: `report-context.json`, `report.md`, `report.html`, `report.typ` and an
  optional PDF.
- Local HTTP API (`aconiq serve`, default `127.0.0.1:8080`) with a hand-built OpenAPI v1 document,
  a standardized JSON error envelope, and an SSE event stream.
- `POST /api/v1/transform` projects a flat coordinate batch between two CRS, giving API mode a
  projector without loading the WebAssembly kernel. `target_crs: "auto"` makes the same zone
  decision `aconiq run` makes, because both go through the same `internal/geo/crstransform`.
- WebAssembly compute kernel (`backend/cmd/wasm`), letting the browser UI run without the HTTP API.
- React/TypeScript frontend (Vite, shadcn/ui, MapLibre) driving the local API or the WASM kernel.
- `aconiq --version`, plus real build identity — version, commit and build date — stamped at link
  time and recorded in every `provenance.json` instead of the previous hardcoded `"dev"`.
- `--json` output on every CLI command.
- Evidence tiers. Every standards module declares `normative`, `preview`, `scaffold` or
  `test-fixture`; a module that declares none cannot be registered. The tier is printed by `run` and
  `status`, stamped into `provenance.json` and `run-summary.json`, carried into generated reports and
  export bundles, and returned by `GET /api/v1/standards`.
- `aconiq run --experimental`. Scaffold-tier standards now refuse to run without it, rather than
  quietly emitting authoritative-looking dB(A) values. The API rejects the same case with
  `experimental_opt_in_required`. The frontend shows the tier as a badge and asks for a
  per-standard acknowledgement.
- Schall 03: the normative Anlage-2 chain is reachable from the CLI, selected by a new
  `schall03_engine` run parameter (`auto` by default, `preview` as an explicit opt-in that warns in
  `run.log`). Normative inputs arrive through a `schall03_*` GeoJSON vocabulary covering Zugart,
  Streckenhöchstgeschwindigkeit, Fahrbahnart, surface measure, bridge type, station and
  Langsamfahr flags, water fraction and wall surfaces.
- `aconiq compare --param`, so a comparison can select the same engine and options as the run it
  compares against.
- Schall 03, library only: the sources of Rangier- und Umschlagbahnhöfe compute on the propagation
  chain of the Strecken. A `NormativeScene` carries `RangierSources` — the Beiblatt 3 data sheets
  as point or line sources on the elevation of their SO/FO — and computes them with Tabelle 11's
  K_L (rows 4 to 13), over the scene's terrain, barriers and walls, with C₂ = 20 in D_z of every
  way past an obstacle and without D_I. K_LA is an explicit per-source input and is refused where
  Tabelle 11 gives none. Gl. 30 sums them, and `NormativeReceiverLevels` carries the Strecke share,
  the yard share and their total by Gl. 35 and Gl. 36; a scene of yard sources alone computes.
  - Two gaps are reported, not hidden (`NormativeScene.RangierNotes`): the Gummiwalkbremse has no
    Tabelle 11 row and is computed with K_L = 0 dB, and Anreißen und Abbremsen keeps Beiblatt 3's
    75 dB for a group of 20 wagons (400 m) unscaled.
  - `ComputeYardPointSourceImmission`, the flat-ground single-path function the chain replaces, is
    removed. Its retarder scenario, 200 events an hour 50 m away, reads 69.20 dB where it read
    66.20 dB: the 3 dB of Tabelle 11 row 9 it left out. `ComputeAbarYard` no longer limits D_z
    round the sides, as on a Strecke.
  - No run reached any of it then: there was no GeoJSON vocabulary for yard sources. Strecke levels
    compute bit for bit as before. The standard-data digest moves, because it now carries
    `anlage2/tabelle-11-rangier`.
- Schall 03, library only: Tabelle 10 rows 2, 3 and 5, the yard sources computed from Beiblatt 1.
  - A `TrackSegment` with `rangier` is a track of a Rangier- oder Umschlagbahnhof whose operations
    are the yard's own movements, each one event. It computes from Beiblatt 1 at 70 km/h whatever
    the vehicles allow, with the rolling noise of every vehicle and the aggregates and drive of the
    driven ones at Höhenbereich 1 and 2 — no aerodynamic Teilquellen, which add at most 0.006 dB at
    70 km/h — and the track's Fahrbahnart, surface and bridge corrections, without D_I and with
    C₂ = 20, into the Rangier share of Gl. 35 and Gl. 36. Such a track refuses a speed of its own,
    `strecke_max_kph`, `is_station`, a curve radius (yard curve noise is the Beiblatt 3
    Kurvenfahrgeräusch, Tabelle 11 row 4) and the Straßenbahn's Nr. 5.3.2 inputs.
  - A `RangierSource` of kind `abdruecken` is the loco pushing over the Ablaufberg: a line along the
    push path at 4 m, Beiblatt 1 Fz 7 or 8 at the speed it pushes at, aggregates and drive at
    Höhenbereich 2 only, one loco per pushing operation. The speed is required and refused when
    missing; `RangierNotes` names it and the loco.
  - Low noise walls (Nr. 6.5) are measured from a yard movement track as from a Strecke; a Beiblatt
    3 source or an Abdrücken path is no Gleisachse.
  - Strecke and Beiblatt 3 levels compute bit for bit as before. The standard-data digest moves,
    because it now carries `anlage2/tabelle-10-beiblatt1`.
- Schall 03: Rangier- und Umschlagbahnhöfe are reachable from `aconiq run` through a
  `schall03_yard_*` vocabulary on `source` features.
  - `schall03_yard_kind` makes a feature a Beiblatt 3 source or Abdrücken, a `Point` or a line as
    the kind requires, with its events per hour by day and night and the brake, brake elements,
    retarders per metre, Rangiertechnik, friction modifier, loco Fz and pushing speed where the kind
    takes them. `schall03_yard_movements: true` makes a track a yard movement track at 70 km/h: the
    Zugart's speed is dropped, and a `speed_kph` or `schall03_strecke_max_kph` on it is refused.
  - A user `K_L` or source height, an unknown `schall03_yard_*` key and a property the feature does
    not read are refused.
  - A normative run no longer drops a source it cannot compute. Of the sources that are neither a
    track nor a Rangier source, another standard's source — a road, industrial or aircraft source,
    recognised by the keys those modules read, with no rail marker — is left out and counted in
    `run.log` (`schall03_left_out_sources`). A rail line without `schall03_operations` (an OSM
    `railway`, a CNOSSOS `rail_*` line, a train count), and a source with no standard's data, are
    refused by name. A source with `review_status: rejected` is still left out.
  - A yard with no Strecke runs. The auto grid and `aconiq run --estimate` cover the yard's
    sources, and `run.log` records the notes on the Gummiwalkbremse, Anreißen und Abbremsen and
    the Abdrück speed. The schall03 profile lists `point` among its source types.
  - A run whose scene computes a yard is stamped `anlage2-2014-strecke-rangier-v1` /
    `anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn` in `provenance.json` and
    `run-summary.json`; a Strecke-only run keeps `anlage2-2014-strecke-v1` /
    `anlage2-2014-strecke-eisenbahn-strassenbahn`.
  - The receiver table carries the total L_r; the shares follow in the entry below. Strecke-only
    models compute bit for bit as before.
- Schall 03: a run over a Rangier- oder Umschlagbahnhof writes the shares its L_r is formed from,
  and states its yard.
  - Its receiver table carries `LpAeqDayStrecke`, `LpAeqNightStrecke` (Gl. 29),
    `LpAeqDayRangier` and `LpAeqNightRangier` (Gl. 30) after `LrDay` and `LrNight`, K_S being
    added to the Strecke share only (Gl. 35/36). A share with no contribution at a receiver is
    -999 dB, the totals' silence sentinel. The raster keeps the two totals; `provenance.json`
    names the six-column `indicator_order`, and the output hash covers the shares.
  - `run-summary.json` carries `schall03_rangier`: the Rangier sources by kind, the yard movement
    tracks, the other standards' sources left out, the Tabelle 11 row, K_L and K_LA per Rangier
    source (the Gummiwalkbremse and Abdrücken at K_L = 0), the `RangierNotes` (Anreißen und
    Abbremsen unscaled, the Abdrück speed), and that the yard chain is checked by hand
    calculation only. The report renders the shares beside L_r and all of it in a section of its
    own.
  - A Strecke-only run writes neither: its receiver table, raster, run summary, output hash and
    rendered report are byte for byte as before. `report.typ` carries one more (empty) value and
    the section's template for every run.
- A standard-data digest in `provenance.json` and in generated reports: a SHA-256 over every
  coefficient table a standards module carries, per table and overall, with the evidence tier as an
  input to the hash. Two runs whose digests agree used byte-identical coefficient data; re-tiering a
  module moves the digest, because it changes what the numbers mean. It is a dedicated field, not an
  `input_hashes` entry — that map is input-file path to SHA-256, and a non-file entry there renders
  as a bogus "Input files" row in every report.
- Determinism policy is now testable rather than aspirational: reductions whose term count scales
  with model size use Neumaier compensated summation, and fixed-length reductions are documented as
  exempt (`docs/policies/determinism.md`).

### Changed

- The road editor offers `building_height_m` and `street_width_m`, from which RLS-19 computes the
  Mehrfachreflexionszuschlag, instead of a surcharge in dB. That field wrote
  `reflection_surcharge_db`, which no run has read since the surcharge is computed from the two
  lengths (March 2026), so this changes no level of an existing model. A stored value stays in the
  model; the editor warns that it has no effect (`source.rls19.reflection_surcharge.unread`) and has
  a button that removes it. A rail line is offered neither field, but one it already carries is
  shown, so that it can be cleared.
- **breaking** `aconiq import --terrain` refuses a GeoTIFF that names another CRS than the
  project's, with exit code 2 and before anything is imported. It used to store any raster, and a
  mismatch only showed in a later run. Convert the file, for example with `gdalwarp -t_srs
EPSG:<project>`, or correct a wrong label with `gdal_edit.py -a_srs`. Codes with the same
  coordinates are one CRS here: ETRS89 and WGS84 (EPSG:25832 and 32632), and codes that differ in
  axis order only (EPSG:3044, EPSG:5677). A file that names no CRS is imported as before, with a
  note that it could not be checked. The import prints the terrain's CRS, and `--json` has it as
  `terrain_crs` and `terrain_crs_checked`. Terrains already stored load and compute as they did.
- **breaking** `POST /api/v1/import/terrain` and the MCP tool `import_terrain` refuse a GeoTIFF that
  names another CRS than the project's, by the rule of `aconiq import --terrain`. The answer is a 400
  with the code `terrain_crs_mismatch`, both CRS in `details` and the two ways out in `hint`, whatever
  `expected_hash` says, and nothing is written. The answer to a stored terrain has two more members:
  `terrain_crs`, null when the file names none, and `terrain_crs_checked`, false when the file names
  none or the project's CRS is no EPSG code. The server logs a warning for such a file.
- Browser mode stores each run as a record of its own instead of all runs in one document, so saving
  or deleting one no longer rewrites the others. Runs already stored are moved on the first start;
  if there is no room to move them, they stay readable where they are. A tab still running an older
  build can no longer store runs once a newer one has opened the project: reload it.
- **breaking** Failures exit and answer with the code that fits their cause. Exit code 2 means the
  request or its input is at fault, 1 means something else failed.
  - `aconiq run` exits 2, no longer 1, for a model value only the calculation refuses (a negative
    speed, a source below the ground, an unknown road class) under `iso9613`, `beb-exposure` and the
    `cnossos-*`, `bub-*` and `buf-aircraft` standards. For `iso9613`, the only one of them with an
    estimate, `POST /api/v1/runs/estimate` answers it with 400 `user_input_error` instead of 500
    `run_failed`.
  - An unknown command or flag, `import --from-soundplan` on a directory that is missing and
    `run --model` on a directory or on a path that leads through a file exit 2, no longer 1.
  - `import --from-osm` exits 1, no longer 2, when the Overpass server fails, as `--from-lgln` does.
    A box turned round or outside WGS84 and an `--overpass-endpoint` that is no URL, names no host or
    has a port out of range are refused with exit code 2 before anything is sent.
  - `POST /api/v1/runs` and `/runs/estimate` answer 404 instead of 400 when a file is missing:
    `model_not_found`, `model_file_not_found` (the request's `model_path`) or `terrain_not_found`.
  - A stored model that cannot be decoded is a 500 `model_damaged` on every route that reads it, and
    a damaged `.noise/project.json` a 500 `manifest_damaged` instead of a 400 `validation_error`;
    `/api/v1/events` uses the same code. A stored terrain that cannot be decoded is a 500
    `terrain_damaged` instead of a 400 `user_input_error` on `POST /api/v1/runs` and `/runs/estimate`.
    `aconiq run` still exits 2 for all three.
  - `aconiq export --format` with `geotiff`, `cog`, `contour-geojson` or `contour-gpkg` exits 2 for a
    run that has no raster, as one over custom or facade receivers. It used to exit 0 without the file.
    A raster without a place on the ground, as the totals of a `beb-exposure` run, and a damaged
    terrain under `soundplan-shp` exit 2, no longer 1; over a single building the totals used to be
    written as one map cell of invented size. A failed export removes its bundle folder, except when
    only the PDF failed, and a second export of a run in the same second gets a folder of its own.
  - `aconiq import --traffic` exits 2 for a table without a single row that has a `feature_id`, and for
    one that names no feature of the model; the other files of the same import are still imported in
    the second case. It used to exit 0 and merge nothing.
- ISO 9613, Schall 03 and the CNOSSOS, BUB, BUF and BEB modules compute on all CPU cores by default,
  as RLS-19 already did; `aconiq run --workers` sets the number for them too, and `--workers 1` keeps a
  run on one core. Results are the same to the last bit for any number. `run.log` names the workers of
  every run, and run-time estimates for ISO 9613 and Schall 03 account for them.
- **numeric**, **breaking** RLS-19, and the CNOSSOS, BUB, BUF and BEB modules: levels move in their
  last digits, by at most 1.4e-13 dB over some 195,000 measured levels, none of which changed at 0.1 dB
  or when rounded up to whole dB. The energetic sum (`acoustics.EnergySum`) no longer loses small terms
  on a long sum, and it converts levels faster: an open-field run takes about a quarter less CPU time.
  Result files and hashes differ from earlier runs. A level exactly on a boundary can fall on its
  other side: it may display 0.1 dB differently, and `beb-exposure`, which compares unrounded levels,
  may count a building's dwellings and persons in the next band or against a threshold differently.
  Neither happened in the measured scenes. ISO 9613 and Schall 03 are unaffected.
- **numeric**, **breaking** Browser mode, RLS-19: a run over a terrain whose CRS has the run's
  coordinates to within 0.1 mm under another code asks the terrain directly instead of transforming
  every sample. That is a terrain imported as EPSG:32632 or 32633 under a run in EPSG:25832 or 25833, or
  the other way round. Such a run is several times faster: on a small test scene, timed in Go outside
  the browser, 14 µs per receiver instead of 170. Its levels move by at most 6.2e-6 dB in the measured
  scenes, the largest beside a 1:1.5 embankment. Two kinds of point can move by more: one exactly on the
  edge of the raster (1.08 dB in one case), and one exactly on the line of cell centres beside a gap in
  it. The transform moved such a point off the terrain or into the gap, where it had no height; the new
  level is the right one. Runs over a terrain in any other CRS, and every `aconiq run`, compute the
  levels they did.
- `aconiq init --crs` refuses text that is no CRS (exit code 2, nothing is created) and warns about an
  EPSG code Aconiq has no transform for. `EPSG:<code>` and `WKT:<definition>` are accepted; existing
  projects are unaffected.
- `provenance.json` repeats every declared parameter as `key_parameter.*` for `rls19-road`,
  `cnossos-road`, `bub-rail` and `bub-industry`. Some were missing, and the two BUB standards had
  none. No level and no result file changes.
- In `16bimschv-assessment.json`, `combined` equals the road or rail entry exactly when there is only
  one. `day_raw` and `night_raw` could differ from it in the last digit.
- A run's `provenance.json` lists the project's terrain in `input_hashes`, with the SHA-256 of the
  bytes the run computed over, and reports show it under "Input files". Replacing the DTM used to
  change levels under unchanged input hashes. Runs without a terrain record what they did before; no
  level changes.
- A report opened in a new tab from the export page runs no scripts, so its content cannot reach the
  app's storage or API token. It still prints in full.
- **The run dialog names the proposed sources a run leaves out.** A run that leaves proposed
  sources out as another standard's (a normative Schall 03 run over a proposed road, say) said
  nothing about them; it now says how many, beside "This run computes N …" where the run computes
  others. `POST /api/v1/sources/review` and the WASM kernel's `reviewSources` answer the count as
  `left_out_proposed_count`, from `sourcereview.Answer`.
- **breaking** A Schall 03 yard run's `run-summary.json` carries its left-out count once, as the
  top-level `left_out_source_count`; the `schall03_rangier` block no longer repeats it. Reports
  state it once, beside the source count, and still read it from the block of a run written
  before.
- **A missing indicator reads as no level in the results table and cards.** A receiver row without
  an indicator (no `LrNight`, say) read, sorted and averaged as 0 dB; it now reads "–", sorts last
  and is left out of the cards' minimum, maximum, mean and count, as a silent receiver already was
  (`frontend/src/results/level.ts`).
- **The run dialog says whose proposed sources it counts.** "This run computes N sources traced
  from imagery that are still proposed" once the source review has answered, and "The model holds
  N …" until then; before, the run's count was worded as if it were the model's.
- **Reports state how many sources a run left out** (sources of another standard), in the input
  overview of `report.md`, `report.html` and `report.typ` and as `left_out_source_count` in
  `report-context.json`; shown only above 0. A Schall 03 run without a yard now writes the count to
  `run-summary.json` too; before, it was kept only inside the yard block.

- **`POST /api/v1/runs` answers `202 Accepted` as soon as the run has started, and the run no
  longer lives inside the request.** The server mints the run id, starts `aconiq run` under a
  context the request does not own, and answers once the run's row is in the manifest, with a
  `Location` header naming it. A browser reload no longer kills a run. `GET /api/v1/runs/{id}`
  answers one run, and while it computes its summary carries `progress` (`done`, `total`,
  `eta_seconds`) — as do the run list and the `last_run` of `GET /api/v1/project/status` and
  the SSE `project_status` event. `POST /api/v1/runs/{id}/cancel` interrupts a run this server
  started, and stopping the server interrupts its runs. A child that dies without closing its
  row has that row, and only that row, closed by the server. `run.log` is written as the run
  goes, and `rls19-road` and `iso9613` write a throttled `computed X of Y receivers` line and a
  `.noise/runs/<id>/progress.json` beside it. The UI shows the bar, the time left and a Cancel
  button on the run's panel, and picks a running run back up after a reload. Refusals the run
  command makes before it creates a run are still answered synchronously with `400`. RLS-19 now
  checks for a stop before every Teilstück rather than only between receivers, so Ctrl-C,
  SIGTERM and the API's cancel end a run on the Linden extract in about a second instead of
  after the receiver in flight — minutes of CPU, and over an hour on a loaded machine. No
  computed level moves.
- **Auto-grid rasters no longer publish a level inside a building.** A grid receiver standing
  strictly inside a building footprint is still computed and still listed in the receiver table,
  but its raster cell is now the `-9999` nodata value, for every standard and in both the CLI and
  browser mode. Contours, GeoTIFF/COG exports and the map therefore show footprints as holes,
  where they used to show whatever level the propagation code produced inside the walls — a value
  that is not an Immissionsort. Receivers on a facade or courtyard edge, and inside a courtyard,
  are not masked. The receiver table and `output_hash` are unchanged; `run-summary.json` gains
  `grid_masked_cells` when anything was masked, and `run.log` a matching line.

- The CLI was renamed from `noise` to `aconiq`.
- Scaffold-tier module descriptions state what they do **not** implement. `cnossos-*`, `bub-*` and
  `buf-aircraft` contain no coefficient from Directive (EU) 2015/996 Annex II and must not be
  described as implementations of CNOSSOS-EU or of the German mapping directives. Their scope
  statements live in `docs/conformance/cnossos-umfangserklaerung.md` and
  `beb-umfangserklaerung.md` — explicitly not conformance declarations.
- **Flag value change:** the Schall 03 standard version is renamed from `phase18-baseline-preview`
  to `2014-anlage2`. A script passing the old value to `aconiq run --version` must be updated. The
  bundled model versions of the preview and scaffold modules are likewise renamed from
  `phaseNN-preview-vN` to `baseline-preview-<subject>-vN`; those appear in `provenance.json` and
  `run-summary.json` rather than on the command line. Internal sprint numbers had been leaking into
  artifacts meant to be read by third parties, and no scaffold's model version now names a standard
  it does not implement.
- Run-summary provenance is unified on a single `model_version` key across every standard-backed
  persist path; RLS-19's `data_pack_version` was renamed to match.
- Schall 03 model versions are renamed away from internal sprint numbers:
  `phase20-normative-eisenbahn-strecke-v1` becomes `anlage2-2014-strecke-v1` on the normative path
  and `baseline-preview-datapack-v1` on the preview path. The data-pack version is recorded only on
  the path that opens one.
- **Input format break:** the Schall 03 `fahrbahn` and `s_fahrbahn` enums are renumbered so that
  Schwellengleis — the reference type carrying no `c1` correction — is the zero value. A model that
  omitted the property previously collected Feste Fahrbahn (up to +7 dB) or the straßenbündig row
  (up to +8 dB) by accident.
- `bub-rail` and `bub-industry` are wired into the run pipeline. They were registered but
  unreachable, and fell into the dispatch switch's default branch.

### Fixed

Entries marked **numeric** change computed levels. Results produced before them are not comparable
with results produced after them.

- On a server that takes a request and never answers it, a drag or a newly drawn shape in a model in a
  metric CRS no longer waits for ever to be converted. After 30 seconds it counts as one that could not
  be converted, and the notice on the map says "The server did not answer in time." Until now a save and
  a run waited for such a drag, and so did every later drag, and after a drawn shape the drawing tools
  stayed off. An answer that still comes is ignored. Browser mode has no such limit, because there the
  conversion may have to wait for a calculation.
- A calculation kernel that could not be loaded is named in the interface's language in the run dialog,
  on the project page and on the map, and where a road is split, contours are traced, a facade is opened,
  a window or a photo is placed in it, or a terrain is imported. These showed an English text for
  developers, and the run dialog's list of standards asked in browser mode whether the API server was
  running.
- "Retry" after a check of the model that failed is no longer answered by an attempt that began before
  the click. The run dialog loads the checking kernel for its preview of the grid too; while that
  attempt was still failing, the click was answered with its failure, and in browser mode the run stayed
  blocked until the next click.
- In a model in a metric CRS, a newly drawn shape is no longer lost when the map is left before its
  details are entered. Until now it was gone without a word, as was the notice about a shape that could
  not be converted. Now the dialog for the details opens when the map is open again, also for a shape
  whose dialog was open when the browser's back button was used, and in a model in WGS 84. The notice
  stays until it is closed, also while the next shape is drawn, and until then the header of every
  other page and the run dialog say "A newly drawn shape was not applied." A save and a run do not wait
  for a shape without details. Closing the tab warns of one.
- A drawn shape no longer enters a model or a CRS it was not drawn in. It did when another model in the
  same CRS was loaded while the shape was being converted, and when Ctrl+Z took back an import while the
  dialog for its details was open. Nor does a source that was being saved with its orthophoto evidence
  when that happened.
- The header no longer makes the page scroll sideways in a narrow window, with unsaved changes or after
  a failed save. What does not fit into its row now moves to further rows.
- Every page now says when a drag on the map could not be converted into the CRS of a metric model.
  Only the map said so; on any other page the header could say that the model was saved, and the
  run dialog started a run over the old shape without a word. Now the header says "A change on the map
  was not applied.", with a link to the map, and no longer "Saved to project" beside it, and the run
  dialog shows the same sentence. The run can still be started. Both go when the notice on the map is
  closed, or the shape is changed, deleted or replaced.
- The notice about a calculation kernel that could not be loaded says to try again before it says to
  reload the page, because the next attempt loads the kernel anew.
- In a model in a metric CRS, a save or a run no longer takes the model without the last drag on the
  map. Such a drag is converted before it is written; until then a save sent the old shape, a run
  computed it, and the header said that the model was saved. Now a save waits for the drag and shows
  that it is saving, and the run dialog says that a change on the map is still being applied and
  neither starts a run nor asks for an estimate until it is. If the drag cannot be converted, nothing
  is saved, the map names it, and the next save goes without it.
- In browser mode, a calculation kernel that could not be loaded after a cancelled run is loaded again
  when it is next needed. Until now every later calculation and every drag in a metric model failed
  until the page was reloaded.
- In a model in a metric CRS, a drag taken back with Ctrl+Z while it was still being converted no
  longer returns with the next one. It did when a later drag of the same feature had failed: the
  handles kept both, and the next drag wrote them into the model. Now the handles go back to the shape
  the model holds.
- The undo button takes back a drag that is still being converted, as Ctrl+Z does. It was greyed out
  until the first one had landed.
- The map's notices on a drag or a drawn shape that could not be converted say in the interface's
  language that the server cannot be reached, that a cancelled calculation ended the conversion, or
  that the calculation kernel could not be loaded. They showed English error texts made for developers.
  In browser mode, cancelling a calculation while its results are being saved no longer ends such a
  conversion.
- The map says when a drag could not be converted into the CRS of a metric model, because the server
  was gone or a cancelled run took the browser's kernel with it. Such a drag was lost without a word.
  A notice beside the drawing tools now names each feature concerned and the reason, until it is
  closed or the feature's shape changes. The editor moves down for the notices instead of lying over
  them, which it also did with the one about a drawn shape.
- Ctrl+Y with nothing to redo no longer drops the drags that are still being converted.
- In a model in a metric CRS, a drag on the map is no longer lost to the next one. Each is projected
  back before it is written, and one that ended before the answer to the last was in replaced that
  one: a feature dragged just before the next one stayed where it was. An answer that arrived during a
  drag broke that drag off, and could make two undo steps of it. Now each drag is one undo step, in
  the order they ended.
- The editor says when the outline of the selected area crosses or touches itself while it can be
  reshaped on the map. A corner then moves only to where the outline no longer does; until now it just
  stayed where it was. Deleting a corner with a right-click works all the same.
- Imported features and receivers can be moved and reshaped on the map, whatever their id. The drawing
  library took only the ids the app gives to what is drawn in it; any other feature was selected
  without handles. Where the map cannot edit one, because its geometry is a multi-part one or has a
  courtyard, the editor now says so. So it does for a window and for a receiver on a facade, which
  the map no longer moves: their facade would not follow, and validation would not notice. The
  vertices of a road that crosses itself can be dragged too.
- Dragging a vertex on the map leaves the others exactly where they were. Each drag moved all of them
  by up to a tenth of a millimetre, and could renumber a building's facades, so that validation
  reported its facade receivers and windows as no longer on their edge. In a model in a metric CRS, an
  undo right after a drag is no longer overwritten by that drag.
- The map highlights a selected feature, and opens it on a click, whatever its id is. Both worked only
  for an id that is a whole number, and the click also where the file repeats the id in
  `properties.id`; otherwise a click opened nothing and a feature picked from the list was not marked.
- Selecting a feature in the map's select mode is no longer an edit. It wrote an undo step in a WGS84
  model at once, and in a metric one when the selection was cleared, moving the feature by up to a
  tenth of a millimetre.
- **Browser mode counts the columns and rows of an automatic receiver grid as `aconiq run` does.** The
  CLI adds the spacing up again and again and keeps a position up to 1e-9 m past the edge; the browser
  divided the extent by the spacing, which comes out one apart now and then. A new browser run can
  therefore have a row or a column more than an older one, for any road, when the padded extent is a
  multiple of the spacing or a hair short of it: rarely at whole metres, more often at a spacing such
  as 0.1 m. At one such as 0.3 or 2.3 m it can also have one less. With another number of columns a
  receiver id names another place. The level at a given point does not change, and neither do stored
  runs or `aconiq run`. The run dialog previews the same count.
- **numeric** **Browser mode lays the automatic receiver grid where `aconiq run` lays it for roads with
  a `lane_count` of 2 or more.** An RLS-19 run moves such a road to the right of its drawn line; the
  CLI laid its grid around the moved line, browser mode around the drawn one. Both now use the moved
  line. **The receivers of new browser runs of such roads therefore move, and their levels with them:
  they cannot be compared point by point with those of older browser runs**, and a receiver id can
  name another place. Where such a road bounds the model, the edge of the grid moves by up to 1.75 m
  for 2 or 3 lanes, 3.5 m for 4 or 5, 5.25 m for 6, and 1.75 m more for each further lane, and the
  grid can have a row or a column more or less. Stored runs keep their receivers. Nothing changes for
  roads without a `lane_count` or with one lane, for a run over a calculation area or over placed or
  facade receivers, or for `aconiq run`. The run dialog previews the grid of the run, in API mode
  too, where its count could be off by a row or a column.
- **Browser mode computes roads with `rls19_directional_sources`.** It refused every model that held
  one, or a railway with `schall03_track_features`, in any CRS. Such a model now runs in a geographic
  and in a metric project CRS and gives the levels `aconiq run` gives; the railway is left out as
  before. The automatic receiver grid and its preview in the run dialog cover the directional lines,
  not the road's own, in API mode too when the standard is RLS-19. The facade view, placing a window
  and splitting another road refused such a model as well, in both modes, and work now. The map still
  draws only the road's own line.
- **numeric** A coordinate written as text (`"9.73"`) in `rls19_directional_sources` is projected like a
  number. In a project CRS in degrees `aconiq run` left it where it was, which put the line far from
  the model and made its levels wrong without a word.
- **numeric** Browser mode picks the UTM zone of a model in degrees from its geometries alone, as
  `aconiq run` does. The ends of the building edges that facade receivers and windows name counted
  towards the model's centre before. That changes the zone only where such an edge lies outside the
  rest of the model, its building moved or deleted, and the model is centred close to a zone boundary.
- **Browser mode no longer deletes the oldest run to store a large one that fits beside it.** In a
  private window of Chrome, storing a run took more than twice the free space it fills. Without that,
  the oldest run was deleted for it, or the new one was not kept, and sometimes both were lost. A run
  of more than about a thousand receivers now needs only the space it fills, which is about a quarter
  less than before. A smaller one is stored as before, so in a private window it can still cost the
  oldest run although it fits. A truly full disk still costs the oldest run, whatever the size. Stored
  runs stay readable. Reload any tab still open from before the update: it can no longer read or store
  runs or a terrain.
- **numeric** Browser mode reads a model into an RLS-19 scene with the code `aconiq run` uses, through
  the WASM kernel's `rls19RoadScene`, instead of a reader of its own. `aconiq run` computes what it
  did. A browser run changes where its reader differed:
  - A road's heights count: `z` values along the line, `centerline_elevations` and `elevation_m`.
    They were ignored, and the road lay at height 0.
  - `building_height_m` and `street_width_m` give their Mehrfachreflexionszuschlag. They were
    ignored.
  - An unknown `surface_type` or `junction_type` is refused. They computed as the run's default
    surface and as no junction.
  - A number written with anything after it, such as `"50 km/h"`, is refused, in a feature and in a
    run parameter. The leading digits were read.
  - A barrier without a height is refused. It was computed 2 m high.
  - A point source that is no rail source is refused. It was skipped.
  - Out-of-range values and run parameters are refused before the run starts, in the words of
    `aconiq run`.
  - The parts of a multi-part road or barrier are named `-01`, `-02`, no longer `-1`, `-2`.

  Without a terrain model the receivers stand at height 0. A model whose road heights are above sea
  level then computes too low; the run dialog and the run log warn of it, and so does the log of
  `aconiq run`. Import a terrain for such a model.

- The model editor reports a source's number that no RLS-19 run can read, such as `"50 km/h"`, a
  lane count, traffic share, building height or street width out of its range, and road heights that
  do not fit the line. On a road these are warnings. It no longer checks a rail source, which an
  RLS-19 run leaves out, for RLS-19 inputs.
- Reshaping a road on the map keeps its heights: a dragged vertex keeps its own, and an added one
  gets the height between its neighbours.
- A road with `z` values, and a feature of a model in a metric CRS, can be reshaped on the map. The
  drawing library refused their coordinates, and selecting one showed no handles.
- Browser mode on a full disk: storing a run now really makes room by removing the oldest one. The
  removal and the new run were one transaction, to which Chromium does not grant the space it frees,
  so it always failed there. The oldest run is only removed when it is large enough to help, and put
  back if the new one still does not fit.
- Browser mode: a run that was computed but could not be stored now shows up in the run list at once,
  as its error message says, and not only after the list is next loaded. Deleting another run no
  longer discards it.
- A browser draft from an earlier build that holds a `height_m` which is no number no longer makes
  the whole model unreadable to the validator. The height is dropped when the draft is loaded, as on
  import, so the feature that needs one gets its own finding.
- Contours: an interval too small for a raster's level range, or a damaged raster cell such as 1e300,
  kept the export, the API request or the browser kernel busy until its memory was gone. A band that
  would be traced at more than 1,000 levels is now refused on all three, with the range and the
  interval in the message; the API answers 400.
- An export that fails part-way no longer leaves a partial file or destroys the previous one. The
  report PDF, the receiver-table CSV, the files copied into a bundle and the GeoPackage exports are
  written to a temporary file that replaces the old one only once it is complete.
- The project manifest, the model and the terrain are flushed to disk when they are saved, so a power
  loss cannot leave them empty. Results, reports, exports and caches are not, because they can be
  produced again; that now includes downloaded LGLN tiles, and a cached tile that turns out damaged is
  downloaded once more.
- With `aconiq serve --api-token`, the export page's HTML report preview and "Open in browser" work.
  The report is fetched with the token and shown from a blob URL; the token never appears in a URL.

- **numeric**, **breaking** RLS-19: a receiver linked to its facade and standing up to 0.05 m
  behind it, as a hand-placed point or rounded coordinates leave one, was shielded from sound
  grazing along the facade: a ray that met the facade's plane only beyond its end crossed the flank
  or the neighbour across the party wall (−20.3 to −25.7 dB in a synthetic scene, −22.0 and
  −24.8 dB at a party wall). Such a point, between the facade's ends, is now computed on the facade,
  as Schall 03 does; a point past an end stays where it is, and the receiver table keeps the point
  as given. Facade-mode points (0.05 m in front), grid receivers and unlinked points are
  unaffected. The engine's shared chunk cache moves to `engine-chunk-v16`.
- A stored result raster (`.bin`) with NaN, +Inf or −Inf cells is read with those cells as nodata,
  in every band, by `aconiq export`, the contours API and the browser kernel. Only the contour
  tracer did so before; the GeoTIFF and COG writers saw the raw value.
- Contours: a raster cell holding NaN, +Inf or −Inf is nodata to `contour.FromRaster` and the
  contour exports. A NaN cell was traced through, giving segments with NaN coordinates, and a +Inf
  cell set the top of the level range, so tracing never ended.
- `just wasm-build` failed on its second run in a checkout: the copy of GOROOT's read-only
  `wasm_exec.js` could not be overwritten. It is installed with mode 644 now.
- **numeric**, **breaking** Schall 03: a receiver placed exactly on the corner where its facade
  ends and the neighbour's party wall begins could be shielded by that party wall (a ray almost
  along it was computed to cross it 1.5e-5 m from the receiver; up to −0.51 dB), and could hear the
  neighbour's facade and the flanks by reflections with a last leg of about 1e-15 m (up to
  +2.3 dB). A leg to the receiver no longer crosses a panel that touches the receiver and lies
  entirely beside it along the leg, and a last bounce within 1 µm of the receiver is no path, as
  between bounces. That also drops the reflection of a receiver within 1 µm of a reflecting wall
  off that wall, on every architecture alike (arm64 kept part of it). Facade-mode and grid
  receivers are unaffected. The engine's shared chunk cache moves to `engine-chunk-v15`.
- **numeric** Terrain: a DTM cell holding +Inf or −Inf was read as a height, so an elevation it
  weighed in came out ±Inf, or NaN from a +Inf and a −Inf neighbour. It is a gap now, like NaN
  and the nodata value.
- Contours: `contour.FromRaster` (the API's `/contours`, the WASM kernel's `contours` and
  `aconiq export --format contour-*`) interpolated between a level and a silent cell (−999) as if
  both were levels, so a contour next to a silent receiver landed in the wrong place. A silent
  cell is now nodata to the tracer, as a building-masked cell is.
- **numeric**, **breaking** Schall 03: an obstacle that ended just below the sight line was
  dropped, so D_z fell from 4.77 dB to 0 the moment an edge sank under the line. Nr. 6.5 gives z a
  negative sign there, and Gl. 21 now holds for z ≤ 0 with K_met = 1: 4.77 dB at the line, falling
  to 0 at z = −2λ/C₂. Where no edge breaks the line, an obstacle below it counts in a band while
  its D_z there is above 0, the single edge of least negative z carries the way over the top
  (C₃ = 1), and the ways round the sides are computed as above the line. Paths an edge obstructs
  keep their bits; where one edge breaks the line beside lower obstacles, those drop out at that
  moment (deviation 8). Levels only fall: the CI-safe barrier fixtures by 0.93 and 0.70 dB (a 5 m
  source sees 4 mm over a 4 m barrier); on a synthetic 3 km rail scene, 290 of 5,698 receivers by
  up to 0.21 dB, at a run-time cost of a few percent. The engine's shared chunk cache moves to
  `engine-chunk-v14`.
- **numeric**, **breaking** Schall 03: where an obstacle closes a side round the source or the
  receiver (a pocket: a U-shaped court, a wall coiling round an end), the way round it was one
  corner. It could be too long at a coiling wall, vanish when a free end lay exactly on the line,
  jump when a corner crossed it, and with two pockets depend on which end was the source. Pocket
  paths now take the exact shortest way per winding class over the obstacle's corners, the two
  shortest classes being the two sides; their corners give d_s, d_r, e, C₃ and the corner tops.
  On one obstacle the side ways equal a brute-force search in 5,000 seeded scenes, and 0 of
  200,000 random scenes with 2–3 obstacles depend on the direction (49 before). Ties go to the
  safe side. Self-crossing walls, split obstacles and single-class cases keep the one corner
  (deviation 8). Where several obstacles stand on a path, a side's way still goes round one at a
  time and can run through another (59 % of such sides with two obstacles, 89 % before), so it
  under-states D_z there; deviation 8 declares it. Each search has a fixed work budget (2^29
  steps, about 3 s); an obstacle that exceeds it, such as a 20,000-corner block, keeps the one
  corner, and `run.log` and the run summary count it (`schall03_pocket_budget_fallbacks`). Paths without a pocket keep their bits. The engine's shared chunk cache moves
  to `engine-chunk-v13`.
- **numeric**, **breaking** Schall 03: a receiver linked to its facade but standing a few
  centimetres behind it, as rounded coordinates leave one, was shielded from grazing sound by the
  house's flank or the neighbour, by up to about 20 dB on such a path. A receiver up to 0.05 m
  behind the wall its facade key names, with its foot more than 1e-6 m inside both ends, is now
  moved onto that wall before its paths are found, and takes the DTM height there; it computes
  bit for bit as a receiver placed on the facade. A point past an end, in front, further behind,
  unlinked, or linked to a building not in the scene keeps its bits. The engine's shared chunk
  cache moves to `engine-chunk-v12`.
- **numeric**, **breaking** RLS-19: a run computed every line source as a road, so a model with
  roads and rails gave the tracks road traffic defaults. A source with rail data (a `railway` tag or
  a `schall03_*` key) and no road data is now left out, in `aconiq run`, its estimate and browser
  mode alike; `run.log` names the ids (`rls19_left_out_sources=N`) and the run summary counts them
  (`left_out_source_count`, written only above 0). A source carrying both is refused, naming both
  keys. A plain line without either stays a road, and models without rail data keep their bits.
  The rule lives in one package, `internal/roadrail`, which the CLI and the kernel's
  `reviewSources` (new `left_out_ids`) share. A normative run (RLS-19, and Schall 03, which leaves
  roads out) no longer counts or gates an unconfirmed source it leaves out, so a traced rail line
  or a proposed road half from a direction split does not need `--allow-unconfirmed`; the
  road-and-rail refusal now comes before the run row exists. The engine's shared chunk cache moves to
  `engine-chunk-v11`.
- A silent level (no contribution, written as −999 dB) read as a level in the map, the results
  table and cards and the report: a −999 circle or a floor-green raster cell, a −999 minimum, a
  mean dragged down. The frontend now reads anything at or below −900 dB as "no level" (left off
  the map, transparent in the raster, "–" in the table, sorted last, left out of the cards), and
  the report's min/mean/max leave it out and say how many receivers were silent
  (`silent_count`, `indicator_silent_note`; `min`/`mean`/`max` are null when every receiver is
  silent). `receivers.csv` keeps the raw −999. The schall03 profile's supported indicators
  (`GET /api/v1/standards`, the kernel's `standards`) now list the four yard shares too.
- **numeric** Terrain: a NaN cell of a DTM without a GDAL_NODATA tag was read as a height
  wherever it carried interpolation weight, so a NaN could reach a level as a ground height.
  NaN is now no height whatever the tags say, and `ElevationAt` and `EachCell` share one rule for
  what a height is. Terrains without NaN keep their bits.
- `aconiq export --format geotiff` and `--format cog` panicked on a raster too large for classic
  TIFF (32-bit offsets). The export now computes the file's size before it writes or allocates
  anything and refuses such a raster with a user error (exit 2) naming the 4 GiB limit; BigTIFF
  is not written. Smaller exports keep their bytes.
- **numeric**, **breaking** RLS-19: a road run no longer stands its receivers at sea level where
  the terrain has no height at the centre of the receiver set (receivers beyond the DTM's edge, or
  a gap there). The centre's height is still used where it has one, so those runs keep their bits.
  Without it, the receivers stand on the mean of the receivers the terrain has a height at, and the
  run log says how many (`rls19_receiver_terrain_samples=N/M`, with a warning); a terrain that
  covers neither the centre nor any receiver is refused, as Schall 03 refuses it. The CLI, its
  estimate and the WASM kernel apply the same rule.
- **numeric** Terrain: a point at the centre of the last cell before a DTM gap, or on the line
  between two such centres, had no height, because `ElevationAt` read the gap's cell although its
  interpolation weight was zero. A neighbour of zero weight is no longer read; every other answer,
  and every answer on a terrain without gaps, keeps its bits. RLS-19 and Schall 03 terrain
  sampling, the Schall 03 source and wall-foot heights and the receiver ground heights see fewer
  misses next to a gap.
- `aconiq export --format cog` wrote an unreadable file for a raster that fits in one 256×256 tile,
  and an unreadable smallest overview for a larger one: TIFF stores a single tile's offset and byte
  count in the directory entry itself, and the export wrote a pointer there. Every level now reads
  back cell for cell; COGs whose levels all have several tiles keep their bytes.
- **numeric**, **breaking** Schall 03: a low noise wall near the track is computed lower than it is
  built, as Nr. 6.5 has it. A wall piece less than 2 m from the nearest track axis whose top stands
  more than 0.5 m and less than 1.0 m above that track's rail has that height reduced by 30 percent;
  it was computed at its full height, so levels behind such a wall came out too low. Both limits are
  excluded, as the text has them.
  - The height above the rail is the ground where the piece is nearest to the track, plus
    `height_m`, less the track's `elevation_m`: on level ground with the rail on it, `height_m`
    itself, and beside a rail 2 m up an embankment a wall 2.8 m high is a low wall. A piece
    parallel to the track is nearest along a stretch, and the ground is read at its middle,
    whichever way the piece and the track are drawn. Where the terrain has no height there, the
    wall keeps its height.
  - The reduced height shields and, on a reflective barrier, reflects. Buildings are never reduced;
    a panel is a building's by its `building_ref`, which every `building` feature's panels carry.
    A scene put together by hand, such as a JSON acceptance scenario, has to set it: the CI-safe
    `b6_building_footprint` now does, and computes as before.
  - Behind a wall 0.8 m high, 1.5 m from 600 m of track, a receiver 50 m from the track and 3.5 m
    up reads 57.54 dB by day, where it read 56.26 dB, with four ICE trains an hour; free field is
    62.44 dB. No wall in the CI-safe suite, the result digests or the facade pilot is low enough or
    near enough, and none of them moves.
  - The engine's shared chunk cache moves to `engine-chunk-v10`.
- **numeric**, **breaking** Schall 03: the sound goes over and round the obstacles on its way, and the
  energies of these ways add up (Nr. 6.5, Gl. 29). Only the way that let the most through counted, band
  by band. Schall 03 levels move behind almost every barrier and building, up and down; paths that
  nothing obstructs compute bit for bit as before.
  - The ways round the left and the right each go round all obstacles on the path together, like a
    string pulled tight, with as many corners as it touches (Gl. 22). Each obstacle used to have its own
    way round one corner, which ran through all the others: a shed of 3 m × 3 m behind a 1000 m wall
    took the wall's 18.7 dB at 1 kHz down to 10.6 dB. Now the shed changes nothing.
  - An obstacle counts in an octave band only if it is wider than the wavelength (Gl. 17), across the
    path and over all its panels: wider than 5.40 m at 63 Hz.
  - The limit of 20 and 25 dB holds for the way over the top only. This and other readings of the text
    are declared in the conformance document, deviation 8, with what is still missing.
  - A wall that ends exactly on the sight line no longer gives 20 dB. It gives a little less than
    4.77 dB, as one that ends a millimetre past it does.
  - A receiver without a facade link that stands exactly on a building's edge, with the track in front
    of it, reads 1.68 dB below free field. It read 19.08 dB below it, as if it stood behind the house.
  - Measured with a receiver 50 m from 600 m of track, unless a fixture is named:

    | Scene                                           | Before   | Now      |
    | ----------------------------------------------- | -------- | -------- |
    | Wall 2 km long, 4 m high                        | 53.56 dB | 53.57 dB |
    | House 10 m × 10 m, 6 m high                     | 60.15 dB | 60.20 dB |
    | House 50 m × 15 m, 10 m high                    | 52.22 dB | 52.16 dB |
    | The 2 km wall and the small house behind it     | 53.59 dB | 51.60 dB |
    | Closed row of houses 10 m × 10 m, 8 m high      | 52.40 dB | 44.77 dB |
    | Three walls in a row (`b4_three_edge_barriers`) | 47.41 dB | 45.69 dB |
    | Yard window of a closed block (facade pilot)    | 39.88 dB | 31.88 dB |

    The way over the roofs alone gives 30.96 dB at the yard window. The other CI-safe cases with a
    barrier or a building move by no more than 0.02 dB.

  - The engine's shared chunk cache moves to `engine-chunk-v9`.

- **numeric**, **breaking** A SoundPLAN import stores a terrain. It used to note which file holds the
  elevations and leave them there, so a run put the ground at 0 while the tracks kept their height
  above sea level. `aconiq import --from-soundplan` now triangulates the elevations, with contour and
  break lines as edges, and stores them as a 2 m raster, coarser above 4 million cells. A project
  imported from now on gets its ground from it, so its levels move for every standard that reads a
  terrain: RLS-19 road and the normative Schall 03 engine. Measured on a made-up site at 400 m with
  flat ground and a receiver 201 m from the track, a normative Schall 03 level is 3.1 dB higher than
  without the terrain, and the same as at sea level. The preview engine, which `aconiq compare` uses,
  reads no terrain and does not move. Projects already imported stay as they are until they are
  imported again. This was tested on made-up projects only.
  - The elevations come from one source, the first that gives a surface: `GeoTmp.geo`, then
    `Höhen.txt`, then the one `.dgm`. A better source that is there but cannot be used, because it is
    broken or holds too few points, is now a warning; it was passed over in silence. With several
    `.dgm` files and nothing better there is no terrain, because nothing says whether they are tiles
    or versions.
  - Heights below -500 m or above 9000 m are left out and counted, because they can be no ground, only
    placeholders such as -9999. A line is cut where it loses a vertex.
  - A field in `Höhen.txt` that is not a finite number, a header line included, makes the file
    unusable. It used to become 0. The same holds for a coordinate in `GeoTmp.geo` or a `.dgm` that is
    not finite.
  - A project that has a terrain keeps it. The new one is then written to
    `.noise/model/soundplan-terrain.tif`, and the command that puts it to use is printed. `--terrain`
    in the same command wins.
  - A terrain that has a height at none of the model's receivers is not put to use. It is written to
    the same file, with the command to use it all the same. If it misses only some of them, the import
    warns.
  - There is no elevation outside the surveyed area, and none for a project CRS in degrees. Without a
    usable terrain the import still succeeds and says why.
  - `soundplan-import-report.json` has a `terrain` block with the outcome, the counts, the extent and
    the lowest and highest elevation used; the `--json` result has the outcome and the counts as
    `soundplan_terrain`. Its `terrain_source` names what the terrain was made from and is absent when
    there is none; a `GeoTmp.geo` with points and no lines is no longer reported as `Höhen.txt`.
- **numeric**, **breaking** Schall 03: reflected paths are found and shielded as the sound runs. Of the
  paths with two and three bounces only the last bounce was checked, so some were counted that miss
  an earlier wall or pass it through the inside of a building, and others were missed because a
  shorter path over the same walls does not exist. Every bounce now has to lie on its wall, on the
  outer side of a building's, and every wall has to be large enough for Gl. 27; D_Ir looks along the
  real first leg. And a path is shielded along its real legs, track to bounce to receiver, by every
  barrier and building, the one it bounced off included, over the top and round the ends (Nr. 6.5).
  It was shielded along one straight ray from its image source with the obstacles where they are, so
  a screen between the track and a reflecting wall was missed and one behind the wall counted, and
  the reflecting building was left out. Levels move both ways where walls reflect: −4.64 dB at a
  receiver with a 4 m screen before it and a reflecting wall behind it (CI-safe
  `b2_barrier_with_wall`), +0.11 and −0.08 dB at the facade pilot's street windows, −0.07 dB in a
  canyon, and 5 cm before a reflecting house +2.52 dB over free field, where it read +3.24 dB. Scenes
  without reflecting walls compute bit for bit as before. The engine's shared chunk cache moves to
  `engine-chunk-v8`.
- **numeric**, **breaking** RLS-19 road and Schall 03: an imported terrain (`--terrain`) is no
  longer read half a cell off. A GeoTIFF's tie point names the upper-left corner of its pixel when
  the file is `PixelIsArea`, the GeoTIFF default and what Aconiq's own exports write, and the
  pixel's centre when it is `PixelIsPoint` (`GTRasterTypeGeoKey`). The loader took every tie point
  for a centre, so a `PixelIsArea` raster lay half a cell too far west and half a cell too far
  north: 0.5 m each way at 1 m cells, 5 m at 10 m cells. It now reads the key; a file without it is
  `PixelIsArea`. Every run over such a terrain moves, unless the ground is flat. The ground
  elevations change by half a cell times the slope along each axis, 5 cm at 1 m cells on a 10 %
  slope, and next to a step in the ground by up to half the step's height per axis. Measured end to
  end on a slope of 1:16 across the track, the ground was 0.19 m too low at 8 m cells and 0.94 m at
  40 m cells, and a Schall 03 receiver behind a wall read 0.46 dB and 1.39 dB too high; an RLS-19
  receiver moved by less than 0.01 dB. Archived runs with such a terrain do not reproduce, though
  the terrain file and its hash are the same. A terrain already imported is read the new way without
  a new import, unless it is one of the files refused below. The bounds that `aconiq import
--terrain`, `POST /api/v1/import/terrain` and the WASM kernel's `loadTerrain` report move by the
  same half cell, as do the points of a SoundPLAN export's `terrain.txt`. `PixelIsPoint` terrains,
  and runs without a terrain, compute bit for bit as before, except where a point lies exactly on
  the terrain's outer edge: it now counts as covered on every edge, where rounding used to decide. A
  file whose GeoKeyDirectory is malformed, or names an unknown raster type, is now refused.
- **breaking** A run whose imported terrain cannot be read is refused, and so is its estimate, with
  the file, the reason and the way out, `aconiq import --terrain`. It used to log a warning and
  compute as for a project that has no terrain, and the run read as completed. The refusal comes
  before the run exists, for every standard, and exits 2 when the file is missing or is not a
  GeoTIFF the loader accepts. Over the HTTP API it is the `400` of any other refused run. This also
  meets a terrain imported earlier whose GeoKeyDirectory is now refused. A project without a terrain
  computes as before.
- **numeric**, **breaking** RLS-19 road: an Immissionsort linked to a facade is no longer shielded by
  that facade when it lies slightly behind it, as a hand-placed point, or one from a model saved in
  degrees, may by a centimetre. The whole house then stood between the point and its street, and it
  read 27 dB too low in the measured scene. The other walls of the house shield as before, and a
  receiver without a link computes bit for bit as before. Schall 03 already did this. The engine's
  shared chunk cache moves to `engine-chunk-v7`.
- **numeric**, **breaking** RLS-19 road: a reflected path is shielded along its real legs, source to
  bounce to receiver, by every barrier and building, the one it bounced off included, as the
  Gummibandmethode over the unfolded path asks (Anmerkung to Nr. 3.5.5). It was shielded from its
  image source with the buildings it bounced off left out, so a path that ran back through such a
  building, or bounced off the inside of one of its walls, arrived unshielded; and an obstacle on
  an earlier leg was missed, while one behind the reflector was counted. Behind a building levels
  drop, and by much:
  the K2 acceptance case, a receiver behind a row of buildings, drops 21.2 dB, and the pilot block's
  yard window 18.4 dB. In front of a facade it is small: a receiver 5 cm before a lone building's
  wall now reads +2.75 dB over free field, where it read +3.29 dB. Among other buildings a level can
  also rise a little, where the image ray crossed a building behind the reflector that the path
  never meets: +0.017 dB at one receiver of the synthetic city. Scenes without reflectors compute
  bit for bit as before. The engine's shared chunk cache moves to `engine-chunk-v6`.
- **numeric**, **breaking** RLS-19 road and Schall 03: an Immissionsort linked to a facade no longer
  hears paths that reach it through a building: those whose last reflection is on the inner side of
  any building's wall, a neighbour's back wall in a row say, and those whose last leg runs through
  its own house. In a closed row the facade's middle now reads free field (RLS-19 was +0.41 dB over
  it), and the pilot block's windows drop by 0.6 to 3.2 dB (RLS-19) and 1.1 to 5.1 dB (Schall 03).
  A Schall 03 point exactly on a house corner is no longer shielded by the flank that touches it
  (−4.4 dB alone). Receivers without a facade link compute bit for bit as before. The engine's
  shared chunk cache moves to `engine-chunk-v5`, so no run is served the old levels.
- **numeric**, **breaking** RLS-19 road and Schall 03: the walls of a courtyard cut out of a
  building shield and reflect. Both read the outer outline only, and reflected the street into the
  yard through the house: an RLS-19 receiver there read 17 dB too high in the measured case.
  Sound now enters a yard over the roof alone. Behind such a building levels move slightly, because
  the yard's roof edges diffract too. Models without courtyards compute bit for bit as before.
- **numeric**, **breaking** RLS-19 road and Schall 03: an Immissionsort linked to a facade no longer
  counts that facade. RLS-19 leaves out the paths whose last reflection is on it, Schall 03 every
  path that touches it, and both the paths that end on the inside of the same building; a Schall 03
  point standing on its facade is no longer shielded by it. At a lone building RLS-19 read 3.3 dB
  too high, and Schall 03 19 dB too low. Receivers without a facade link, grids included, are
  unchanged.
- **numeric**, **breaking** RLS-19 road: a two-way OpenStreetMap road was computed 1.75 m off its
  axis. The OSM import copied OSM's `lanes=`, which counts the lanes of both directions, into
  `lanes`, and the run read `lanes` as `lane_count`, which is the lanes of one direction group and
  places the source line by Bild 6 — so a two-way `lanes=2` way had its source line moved 1.75 m to
  the right, as if it were a two-lane one-way carriageway. The run now reads `lane_count` alone and
  no longer reads `lanes`; both OSM imports (CLI and browser) write `lane_count` only for a one-way
  way (`oneway` = `yes`, `true`, `1` or `-1`), reverse a `oneway=-1` way so it runs with its
  traffic, and keep the raw tags as `osm_lanes`, `osm_lanes_forward`, `osm_lanes_backward` and
  `osm_oneway`. A source still carrying `lanes` without `lane_count` gets the validation warning
  `source.lanes.ignored`; set `lane_count` on it to keep an offset. Browser runs, which ignored
  `lane_count`, now apply it as the CLI does. `rls19-road` is a
  normative-tier module, so per `docs/policies/releases.md` this is a **breaking** change: levels
  near a previously imported two-way road move, and results from before it are not comparable with
  results from after it. No golden snapshot carries `lanes`, so none moves.
- Log records go to stderr, as the `--json` flag's help always said, and no longer to stdout.
  Under `--json` a command's stdout is now exactly one JSON document — its result — rather than
  that document interleaved with JSON log lines, so `aconiq --json status | jq` works without
  filtering; without `--json` the text records leave stdout the same way. `aconiq openapi` and
  `aconiq serve` were the two commands that printed text under `--json`; `openapi` now prints
  `{"command":"openapi","out":…}`, and `serve` announces itself in one JSON line
  (`command`, `url`, `health`) and prints nothing after it. Anything that read log
  records from an `aconiq` stdout must read stderr. `POST /api/v1/runs/estimate` now decodes the
  child's stdout as one document and refuses anything else, and a refused run or estimate is still
  answered in the run command's own words, read from the last ERROR record on stderr. A child
  that was killed is reported by how it exited (`signal: killed`) and one that panicked by its
  `panic:` line, rather than by whatever record it last logged; a panic, which also exits with
  status 2, is no longer answered as a user error.
- Two `aconiq run` processes on one project, or two runs started through `aconiq serve`, no
  longer lose each other's rows. Each loaded `.noise/project.json`, changed it and saved it, so
  the later save dropped the other's run — measured at 19 of 40 runs lost. Run creation and
  completion, run deletion, the server's closing of an interrupted run, the terrain and model
  routes, the model save behind `aconiq import` and `POST /api/v1/model`, and the artifact refs
  `validate`, `export` and `compare` record now take an advisory lock on
  `.noise/project.json.lock` (flock on Unix, `LockFileEx` on Windows) and re-read the manifest
  under it. An `aconiq import` that fetched for minutes no longer saves the copy it loaded at its
  start, which put a run completed meanwhile back to `running` without its results.

- Parallel compute no longer starves its own worker pool on a small receiver grid.
  `partition.Size` floored the chunk size at `MinChunk` (64) unconditionally, so it also decided
  the chunk _count_: a 130-receiver grid over twelve workers came out as three chunks, three
  goroutines ran, nine idled, and the wall clock was one goroutine walking 64 receivers in
  series. The floor is now clamped against `total/workers`, so every worker gets a chunk whenever
  there are receivers enough to give it one. Chunk sizes on large runs are unchanged, and no
  output moves — the partition never affected a value, only which goroutine computed it.
  Receiver count was never a proxy for receiver cost: the same 130 receivers are milliseconds
  over open ground and minutes inside a city extract.
- A run whose process dies no longer shows as running forever. The terminal status is written by
  the `aconiq run` subprocess and by nothing else, so a subprocess that was killed, ran out of
  memory, or was cancelled with its HTTP request — which is what a browser reload during a run
  does — left a manifest row saying `running` that nothing would ever close, and the UI drew a
  spinner for it indefinitely. `Store.FailInterruptedRuns` now closes such rows at `aconiq serve`
  startup and on the failed-executor path, where it closes only the rows that request created.
- `aconiq serve` no longer imposes a 30-second ceiling on how long a run may take. The server's
  `WriteTimeout` applied to `POST /api/v1/runs`, which computes the run inside the request, so
  any model needing more than half a minute exceeded it. `ReadTimeout` and `IdleTimeout` are
  unchanged. Making a run not hold a request open at all is tracked in `PLAN.md`.
- **numeric** ISO 9613-2: `A_atm` now evaluates the ISO 9613-1 absorption coefficient analytically
  at the stated air temperature and relative humidity, instead of snapping to the nearest of the six
  ISO 9613-2 Table 2 rows. The snap weighted temperature five times more heavily than humidity, so
  5 °C / 30 % RH selected the 10 °C / **70 %** row and took the 4 kHz coefficient as 32.8 dB/km where
  the formula gives 83.0 — 25 dB over 500 m, an order of magnitude outside the ±1 to ±3 dB that
  clause 9 claims for the method as a whole. Whole regions of input space were previously
  indistinguishable: 5 °C / 30 % RH and 10 °C / 70 % RH returned identical levels, as did
  20 °C / 60 % and 25 °C / 40 %. Levels move by up to 0.02 dB at the default 10 °C / 70 % RH and by
  −3.3 dB at 1000 m for a broadband source at 5 °C / 30 % RH. Table 2 is retained as the regression
  oracle: the formula reproduces all 48 tabulated values to ≤ 0.05 dB/km through 1 kHz and ≤ 1.4 %
  at 2–8 kHz, which is the table's own rounding.
- ISO 9613-2: `air_temperature_c` is bounded to [−60, 60] °C. It previously accepted −273 °C, where
  the absorption formula divides by an absolute temperature at or below zero.
- **numeric** ISO 9613-2: A-weighting was applied twice on the default import path (broadband
  `L_WA` replicated into all eight octave bands, then energy-summed with a second weighting), worth
  about +7 dB. Clause 1 NOTE 1 is now implemented as a single 500 Hz band. Golden levels drop 5.8
  to 6.6 dB.
- **numeric** ISO 9613-2: the 63 Hz `A_m` column of Table 3 had the wrong sign (`+3q` instead of
  `-3q`), and `C_met` was computed once from the farthest source instead of per path. With
  `C_0 = 5 dB` and sources at 100 m and 1000 m the near source was over-corrected by 2.5 dB.
- **numeric** ISO 9613-2: a non-screening obstacle no longer enters Eq. 12, where it could turn a
  negative ground effect into a positive screening attenuation.
- **numeric** RLS-19: line-source segments are weighted against `l0 = 1 m` rather than the total
  road length.
- **numeric** RLS-19: `h_m` was measured above sea level rather than above the ground, so on any
  project carrying elevations `D_gr` (Gl. 14) clamped to 0 and the Bodendämpfung disappeared —
  levels up to 4.8 dB high, measured at +4.39 dB through the CLI on a flat site 400 m up. The ground
  under a path is now resolved from declared slope edges, else from the imported DTM sampled along
  the path, else from the straight line between the ground elevations at the two ends; never from
  zero. Mirrored paths carried the same datum error and are corrected with it. Models whose ground
  sits at elevation 0 are bit-for-bit unchanged, which is why no existing fixture but two caught it;
  the CI-safe acceptance fixtures I8 (ascending road) and I9 (receding road) move by −0.57 dB on
  LrDay and LrNight.
- **numeric** Schall 03: ten normative defects, each verified against the 16. BImSchV Anlage 2
  text. `d0` in Gl. 14 was read as a path length instead of the 1 m reference length, which zeroed
  the only ground term at normal assessment distances; the Tabelle 6 Rollgeräusche speed-factor row
  was shifted one octave band (invisible at exactly 100 km/h, which is why the tests missed it);
  `c1` was double-counted on bridges against the Nr. 4.6 exclusion; `D_refl` was applied to every
  barrier instead of reflective walls within 5 m; reflected-path directivity used the mirror-image
  direction instead of the reflection point; lateral diffraction climbed over the barrier top
  instead of around a vertical edge; `e` was measured as a chord instead of a polyline; an
  energetic sum was computed in arithmetic dB; the Nr. 5.3.2 Straßenbahn substitute speed was
  applied to Eisenbahn segments; and the flow term computed `10 lg(n + 1)`, worth a spurious
  +3.0 dB at one train per hour and a full bare spectrum for a period with no trains at all.
- **numeric** Schall 03: the propagation geometry measured an absolute elevation against a height
  above ground. `elevation_m` is the absolute Z of the Schienenoberkante — the SoundPLAN import
  writes the rail's Z straight into it — while a receiver's `height_m` is measured from the ground
  it stands on, and the chain subtracted one from the other. At a site 400 m up, `h_m` (Gl. 15)
  read 203.75 m instead of 3.75 m, so Gl. 14's bracket went negative, the `≥ 0 dB` clamp fired and
  the Bodendämpfung disappeared (+4.1 dB); `d` (Gl. 11/12) grew from 200.0 m to 447.7 m (−7.0 dB);
  and a 4 m Schallschutzwand stopped screening a source that appeared to stand 404 m up, which put
  the level behind it **7.0 dB high**. Every height is now measured against a ground plane the
  receiver carries, filled per receiver from the imported DTM. A scene whose ground is at Z = 0 —
  which is every scene with no DTM, where `elevation_m` is itself a height above ground — is
  bit-identical. The correction reaches a project that carries a DTM; a run without one warns in
  `run.log` which of the two readings of `elevation_m` it took.
- **numeric**, **breaking** Schall 03: `h_m` (Gl. 15) ignored the terrain between source and
  receiver. Gl. 15 defines `h_m = S/d`, the area between the propagation path and the terrain
  profile; the chain evaluated the flat-ground special case `(h_g + h_r)/2` at every site, whatever
  lay in between. `h_m` carries a minus sign in Gl. 14, so a path the terrain falls away under was
  credited with ground attenuation the ground does not provide. A run that carries a DTM now samples
  it along every subsegment→receiver path and measures `h_m` against the mean ground beneath, using
  the same `terrain.MeanRiseAboveChord` composition RLS-19 uses. Measured end to end through the
  CLI: an unscreened receiver 60 m from the track whose path crosses a 3 m hollow read **1.16 dB
  low** (`L_r,Tag` 57.65 dB against 58.81 dB); a ridge moves it the other way. `schall03` is a
  normative-tier module, so per `docs/policies/releases.md` this counts as a **breaking** change
  even though it is a correction and no signature moved — results from before it are not comparable
  with results from after it. A run with no DTM, or a path whose ends fall outside the one it has,
  keeps the flat-ground value bit for bit and says so in `run.log`; every existing golden snapshot
  is unchanged. What stays flat is the reference plane for `D_Ω` (Gl. 9) and for the
  Abschirmprüfung (Nr. 6.5) — terrain still does not screen — and the Rangierbahnhof entry point,
  which no CLI command can reach.
- WebAssembly kernel: a terrain model is now queried in the CRS it was written in, not in the CRS
  the run computes in. `cmd/wasm/main.go` handed the DTM compute-CRS coordinates twice — once at
  the receiver centroid for `ReceiverTerrainZ`, and once as `PropagationConfig.TerrainModel`, which
  is the ground `h_m` is measured above on every path — while `loadTerrain` took no CRS at all and
  the GeoTIFF loader reads none from the file. Every lookup would have fallen outside the grid, and
  a miss reads as sea level. **No computed level moves:** nothing in `frontend/src` called
  `loadTerrain`, so the defect was latent on every reachable path and is closed before a call site
  existed to be wrong. `loadTerrain(data, crs)` now requires the DTM's own CRS, a compute request
  carries the `projection` the browser already resolved, and a run over a loaded terrain without
  one is refused rather than answered from a grid queried in the wrong CRS. The wrapper is
  `terrain.InComputeCRS`, shared with `aconiq run`; the kernel-side logic moved into
  `internal/wasmkernel`, where a host `go test` can reach it.
- Schall 03 refused to admit that a DTM covering no receiver at all left every receiver on the
  sea-level datum. A terrain model whose extent and the receivers' have nothing in common — almost
  always a CRS mismatch — now fails the run as a user error, quoting both extents, instead of
  computing against Z = 0.
- **numeric** `cnossos-road`, `cnossos-rail` and `bub-road` had the same `10 lg(Q + 1)` flow defect
  and now take an explicit zero-flow branch.
- **numeric** Schall 03 height summation iterated a map, so results could differ by roughly one ULP
  between runs — small, but a direct violation of the determinism policy. Pinned by a 500-run
  bit-identity test.
- `cnossos-road` run summaries carried `cnossos-industry` constants — both the model version and
  the reporting precision were wrong.
- The engine kept writing chunk files into the cache directory after a run had reported itself
  cancelled.
- Input hashing streams each file through SHA-256 instead of reading it whole, so a terrain raster
  larger than available memory hashes instead of exhausting it.
- The Schall 03 acceptance suite reported `passed` when every task had skipped, so a conformance
  claim could stop being checked without anyone noticing. An empty suite now always carries an
  explicit reason, and `ACONIQ_STRICT_ACCEPTANCE=1` escalates it to a failure.
- The frontend Run page: correctness defects behind the shipped page, 55 type errors and 49 lint
  findings that the previously non-checking gates had hidden.
- Dead links in `CONTRIBUTING.md` and `SECURITY.md` pointed at a repository that does not exist —
  including the security advisory URL, the one link a reporter needs.
- `just license-report` produced nothing usable: it misclassified the whole standard library
  whenever a `toolchain` directive moved `GOROOT` into the module cache, and only ever reported one
  `GOOS`, which is how three dependencies went missing from `NOTICE`.
- Exported GeoPackages declared the wrong SRS inside every receiver and contour geometry. The
  `gpkg_contents` and `gpkg_geometry_columns` rows carried the project's EPSG code, but the
  GeoPackageBinaryHeader of each geometry blob carried a hardcoded `0` — "Undefined geographic
  SRS". GDAL reads the metadata tables and so showed the right CRS anyway, which is why this went
  unnoticed; a reader that trusts the geometry header did not. No computed level changes, but the
  bytes of every `receivers.gpkg` and `contours.gpkg` do.

### Security

- Every allocation the untrusted-file parsers make is bounded before it happens — GeoTIFF,
  GeoPackage/WKB, FlatGeobuf, GeoJSON, CityGML and SoundPLAN — with a regression test per bound and
  five fuzz targets. The GeoTIFF out-of-memory condition was reachable from an **86-byte** input,
  and a deflate bomb found alongside it was closed at the same time.
- The local HTTP API is no longer reachable from a hostile web page. A `Host` allowlist closes DNS
  rebinding, which an origin check cannot see; every endpoint that reads a body requires a real
  media type, closing the CORS simple-request path that let a cross-origin `text/plain` `fetch`
  reach the run executor and its request-controlled argv; and every state-changing method must
  carry an `X-Aconiq-Client` header, which a simple request cannot set, forcing a preflight. An
  opt-in bearer token (`aconiq serve --api-token`, env `ACONIQ_API_TOKEN`) sits on top for machines
  where other local processes are not trusted.
- Every API request body is bounded, per endpoint. The terrain upload's `ParseMultipartForm` was
  being handed the 50 MB _body_ cap as its _maxMemory_ argument, so a 50 MB upload was buffered
  whole in RAM; it now gets a real memory share, with the body capped separately.
- Arbitrary file read over HTTP is closed. Two handlers built paths from manifest values without
  containment, so a shared project whose manifest set `log_path: "../../../../etc/passwd"` served
  that file. Both now go through `filepath.IsLocal` plus `os.OpenInRoot`, which also defeats
  symlinks planted inside the project.
- `overpass_endpoint` is allowlisted. Taken from a request body with no validation, it made the API
  a general-purpose HTTP client for anyone who could reach it — internal addresses and cloud
  metadata services included.
- Three unbounded allocations in FlatGeobuf import, all reachable from a small file and all
  originating in `gogama/flatgeobuf` sizing `make` from unvalidated header and length fields: a
  **65-byte** input requested 1 TiB through `DataRem`, a **116-byte** input reached 4.2 GB RSS
  through `readFeature`'s 32-bit length prefix — roughly 36-million-fold amplification — and a
  property length prefix inside a valid file asked for 4 GiB through `PropReader.ReadBinary`. The
  parser now bounds every length against the bytes actually left in the file, and the header's
  feature count is an integrity check after the fact rather than an allocation size. All three were
  found by the new `FuzzReadFGB`.
- FlatGeobuf import survives a corrupt flatbuffer vtable. The pinned flatbuffers release ships no
  verifier, so a per-element guard converts a library fault into a typed error naming the feature
  index; it re-panics untouched if the fault came from Aconiq's own code.
- CSV import is bounded on columns, records and total properties. A CSV row costs a few bytes on
  disk and becomes one map entry per column, so the cost follows columns times rows and no single
  one of those limits bounds it.
- CI refuses any tracked path under `interoperability/`. Roughly 4 GB of licensed third-party
  material was protected by a single `.gitignore` line, which does not cover a force-added file, a
  file already tracked when the rule landed, or a branch that predates it.
- Reachable vulnerabilities in dependencies were cleared, and `govulncheck` now runs as a CI gate.
- Dependency license scanning (`just license-check`) fails the build on restricted, forbidden or
  unknown licenses.

### Known limitations

- The local HTTP API is unauthenticated by default. The browser-borne vectors are closed (see
  `Security` above), but any process on the same machine can reach it unless you start it with
  `--api-token`. `--listen 0.0.0.0:8080` now serves loopback only, because a wildcard bind names no
  host to add to the allowlist — bind the address you mean instead, or list the hosts with
  `--allowed-hosts`.
- `cnossos-*`, `bub-*` and `buf-aircraft` are scaffolds: no directive coefficients, invented base
  levels, no octave bands. They require `--experimental` and their output carries no accuracy
  claim.
- `beb-exposure` is preview grade: the aggregation is sound, but it consumes preview-grade levels.
- The SoundPLAN cross-check currently disagrees by roughly 25 dB mean on the Schall 03 preview
  chain. It is asserted rather than hidden, and it is an open defect.
- A project imported from SoundPLAN has no terrain if it was imported before the import made one, if
  it holds no usable elevations, if it holds several `.dgm` files and nothing better, or if the terrain
  lies under none of its receivers. Its
  `elevation_m` is an absolute Z, so the levels are computed as though the track stood that far above
  its own ground. The normative Schall 03 run warns about it. Import the project again, or a DTM with
  `aconiq import --terrain`.

[Unreleased]: https://github.com/cwbudde/Aconiq/commits/main
