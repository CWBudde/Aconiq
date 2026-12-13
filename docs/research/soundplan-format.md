# SoundPLAN Import Findings

Status: working note for Priority 6. This document records the currently verified file coverage, the remaining gaps, and the staging plan for `aconiq import --from-soundplan`.

## Sample project

The reference fixture is a third-party SoundPLAN rail project. It is **not** in
the repository and never will be: `interoperability/` is gitignored and holds
licensed third-party data. Tests locate it through
`internal/qa/fixtures.SoundPLANProjectDir`, which reads
`ACONIQ_SOUNDPLAN_FIXTURES` if it is set and otherwise looks for the single
directory under a repository-root `interoperability/` that contains a
`Project.sp`. Tests skip when it is absent.

Observed files in that fixture:

- `Project.sp`
- `*.res`
- `GeoRail.geo`
- `GeoObjs.geo`
- `GeoWand.geo`
- `GeoTmp.geo`
- `CalcArea.geo`
- `Höhen.txt`
- `TS03.abs`
- result subdirectories such as `RSPS0011/` and `RRLK0022/`
- auxiliary files such as `*.dgm`, `*.ntd`, `*.ets`, `*.esn`, `*.ess`

## Implemented parser coverage

`backend/internal/io/soundplanimport/` currently covers:

- `Project.sp`: Windows-1252 INI parsing, project metadata, enabled standards, time slices, selected road/rail/industry standards, geometry defaults, receiver/grid defaults.
- `*.res`: run metadata, statistics, geometry references, warnings, assessment windows.
- `GeoRail.geo`: rail centerlines, segment splitting on parameter changes, basic per-segment parameters.
- `GeoObjs.geo`: building footprints, building heights, nearest-building address anchors, and receiver points.
- `GeoWand.geo`: barrier geometry, per-point heights, and `:D!` acoustic/material properties.
- `GeoTmp.geo`: elevation points and contour/break lines, plus supplemental `.dgm` digital ground model vertex tables.
- `Höhen.txt`: text fallback parser for elevation points. A field that is not a finite number, a header line included, makes the file unusable.
- `CalcArea.geo`: calculation area polygon.
- `IOTable*.ntd`: immission-table column definitions, result-field bindings, and formulas.
- `TS03.abs`: train-type catalog.
- `RREC*`, `RGRP*`, `RMPA*`: receiver/group/partial results via `go-absolute-database`.
- `RRAI*`, `RRAD*`: per-track and per-train rail-emission tables used to derive imported rail speed, train-class and traction heuristics, bridge flags, dominant train names, and day/night trains-per-hour where available.
- `RRLK*.GM`: decoded layer descriptors, explicit raster origin/spacing/row-count header metadata, and the current fixture's 13-byte cell stream format (`float32` elevation/day/night + flag), including active row-span recovery, per-band value stats, and marker-cell stripping into row-wise raster values.

There is now also a staging loader:

- `LoadProjectBundle(projectDir)` parses the supported inputs in one call and returns a bundle suitable for later CLI import wiring.

## Terrain

`aconiq import --from-soundplan` makes the project's terrain from its elevations:

1. **Source.** The first that gives a surface is used, and only that one: `GeoTmp.geo`, `Höhen.txt`, the `.dgm`. A source is passed over, with a warning, when it is broken, has too few different positions, has them all on one line, or is so small that no cell has its centre in it. Several `.dgm` files without a better source give no terrain: nothing read from them so far says whether they are tiles of one terrain or versions of it. The files present decide, not those that can be read.
2. **Heights.** A height below -500 m or above 9000 m can be no ground. It is a placeholder such as -9999, or damage, and is left out. A line is cut where it loses a vertex, and a single vertex that remains counts as a point.
3. **Surface.** `internal/geo/tin` triangulates the points together with the vertices of the contour and break lines and keeps the lines as edges. Samples at the same position are merged, at different heights to their mean. Of two lines that cross, only one stays an edge; the end points of both count.
4. **Raster.** Cells of 2 m, coarser above 4 million cells. A cell whose centre lies outside the triangulated area has no elevation. A run reads the raster bilinearly from four cells, so up to one cell along that edge has none either.
5. **Receivers.** The raster is asked for the ground under each receiver of the imported model, as a run asks it. If it has none under any of them, it is not put to use. If it misses some, the import warns.
6. **Storage.** The raster becomes `.noise/model/terrain.tif`, unless the project has a terrain, which is kept, or step 5 speaks against it. Then it goes to `.noise/model/soundplan-terrain.tif`, and the import prints the command that puts it to use. `--terrain` in the same command replaces all of this.

The `terrain` block of `.noise/model/soundplan-import-report.json` records the outcome:

- `status`: `stored`, `kept`, `unchanged`, `not_activated` (no receiver on it), `not_created` (with a `reason`), `flag_given`, or `unfinished` after an import that failed before the terrain was settled.
- `counts`: `shared_position_samples` is no fault by itself, because a closed contour line gives its first point twice. `conflicting_heights` with a large `max_height_spread_m` is worth a look, and so is `unenforced_crossings`. `left_out_heights` counts the heights from step 2; they are in no other count.
- `receivers`: how many the model has, and how many of them the terrain has a height at.
- `source` and `source_file`, and `terrain_source` outside the block, name what the terrain was made from. They are absent when none was made, also under `flag_given`.
- `min_height_m` and `max_height_m` are those of the elevations used. The heights from step 2 are not among them, but a placeholder that could be a height, such as 0, shows there.

The block holds the site's extent and heights. It stays in the project folder; the log carries the status, the source and the counts without them, and the `--json` result the rest of the block without them.

This has been tested on synthetic projects only.

## Verified mapping of SoundPLAN standard IDs

Current Aconiq mappings:

- `20490` -> `schall03` `phase18-baseline-preview` / `rail-planning-preview`
- `10490` -> `rls19-road` `2019` / `default`
- `30000` -> `iso9613` `1996-octaveband` / `point-source`

Any other enabled SoundPLAN standard must remain non-fatal and produce an explicit warning in the importer/report.

## Remaining parser gaps

No confirmed file-format parser gaps remain in the current fixture set. Remaining raster work is reducing alignment uncertainty in `RRLK*.GM` compared against Aconiq outputs, especially around row orientation and optional anchor offsets when multiple valid origin interpretations are possible.

## Recommended implementation order

The lowest-risk path is:

1. Keep building a deterministic inspection/import-preparation layer in `soundplanimport`.
2. Convert supported SoundPLAN inputs into normalized model GeoJSON plus a separate import report artifact.
3. Only after that, wire `aconiq import --from-soundplan` to write those artifacts into `.noise/model/`.
4. Add `aconiq compare` once imported models can be run through the existing standards pipeline.

Current status:

- `aconiq compare` exists for the first Schall 03 receiver-level validation loop.
- It runs the imported normalized model with custom receivers and compares Aconiq `LrDay` / `LrNight` against aggregated SoundPLAN `RREC` receiver tables.
- It writes a JSON report artifact with per-receiver deltas and summary stats (mean, max, P95, tolerance exceedances).
- The compare report now synthesizes raster receivers using explicit GM metadata whenever available (`origin`, `spacing`, row count), runs them through the existing Schall 03 custom-receiver path, and writes per-cell day/night deltas plus summary stats into `.noise/artifacts/soundplan-raster-compare.json`.
- Those deltas are computed against **one** grid map, not against every `RRLK*` the bundle holds. A project carries the same site as several grid maps, and two signals tell them apart: the geometry file list in the run's `.res` (does it contain `GeoWand.geo`?) and the `GNM<spacing>:<height>` token in its `RunCommands`, matched against the project's `RLKHEIGHT`. Both are carried onto `GridMapMetadata` at import time, as `geometry_files` and `run_layout`. The selected run, its candidates and the grounds for the choice are reported as `soundplan_raster_run`, `soundplan_raster_run_candidates` and `soundplan_raster_run_selection`; `soundplan_runs` stays the full discovered list. `--soundplan-grid-run` overrides the choice. The synthetic receivers are placed at the **selected run's** `run_layout.height_m`, falling back to `RLKHEIGHT` only when the run declared no layout, so an explicitly selected run is compared at the height it was computed at; a disagreement between the two is warned about naming both. When every candidate declared its geometry and none of them agrees with the model, the height is not consulted at all — the choice is reported as `geometry_contradicted` with a warning, because a height match there would present a provably different scenario as a confident answer.
- Raster comparison is now metadata-first: explicit GM alignment is attempted first, then falls back to the heuristic `CalcArea.geo` scanline synthesis when metadata is missing or inconsistent.

## Concrete next slices

Recommended near-term tasks:

1. Add structured SoundPLAN import report JSON derived from `ProjectBundle`.
2. Decide the first CRS rule: explicit flag, sidecar metadata, or bounded auto-detection heuristics.
3. Implement the first model conversion path:
   - buildings -> `kind=building`
   - barriers -> `kind=barrier`
   - receivers -> `kind=receiver`
   - rail centerlines -> `kind=source`, `source_type=line`
   - rail operations -> derive speed, day/night trains per hour, dominant train names, and train-class heuristics from `RRAI`/`RRAD` where available
4. Encode all unresolved mappings as warnings instead of silently defaulting.
5. Add an integration test that asserts bundle counts and mapped standard selection for the sample project.
6. Finish GM-origin georeferencing edge cases (directionality assumptions and documented column anchoring) and persist acceptance-level test coverage for imported fixtures.

## Constraints to preserve

- Deterministic ordering of imported features and warnings.
- No silent fallback from unsupported standards to a different normative engine.
- Imported defaults must be explicit in output properties or provenance so cross-validation remains auditable.
