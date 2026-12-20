# PLAN.md — Aconiq Roadmap

Status: 27 September 2026

This file tracks **what is still ahead**. Completed work is recorded in git history, in
`docs/conformance/`, and in the per-module baseline notes under `docs/`. Nothing here is a
status report.

Cite a merged change by its pull request (`#NN`), not by a branch commit hash: `main` is built by
squash merge, so branch commits never reach it and their hashes resolve nowhere else.

Ordering principle: correctness and evidence come before features. A calculation that is wrong
by 23 dB is not improved by a nicer report template.

The "Phase QR" (quality remediation) block added in `9ec398d` has been absorbed here. Its
sub-phases map onto the new numbering as: QR-1 → Priority 0, QR-2 → Priorities 2 and 4,
QR-3 → Priority 1 (determinism), QR-4 → Priority 3, QR-5 → Priority 7, QR-6 → Priorities 5
and 9. Commit messages referencing `QR-N` remain resolvable through this table.

## Strategic positioning

Aconiq is an auditable, deterministic noise calculation and automation platform, not a GUI clone
of CadnaA, SoundPLAN, or IMMI. Core differentiators:

- Deterministic, reproducible runs with artifact provenance and golden-test regression.
- CLI-first plus local API for automation, CI/CD integration, and batch workflows.
- Open standards modules as plug-ins with explicit compliance boundaries per norm.
- Offline-first project format with full traceability from inputs to standard/profile to outputs.

The path to DACH adoption runs through four gates, in order:

1. **Numbers that are right, and demonstrably so.** Currently the weakest link.
2. Legal clarity and compliance boundaries.
3. Real-world CRS and interoperability support.
4. DACH-specific assessment and reporting workflows.

## Clarifications

- Offline-only is acceptable for the near-term MVP. The CLI is primary; the local API and
  browser GUI are secondary.
- Input data support covers GeoJSON, GeoPackage, FlatGeobuf, CSV, CityGML, OSM/Overpass, and
  GeoTIFF terrain.
- All named standards remain long-term targets, but they do not all carry the same delivery
  priority — and, per the tier table below, they do not all carry the same evidence.
- The frontend stack remains React + TypeScript + Vite + Bun + shadcn/ui. Frontend _polish_ is
  not on the critical path; frontend _correctness_ is, because the shipped Run page throws.

## Guiding principles

- Separate generic acoustics/geometry/compute core from standards modules.
- Treat quality assurance as a product feature, not a cleanup task.
- Publish conformance boundaries, tolerances, known deviations, and evidence per normative module.
- Keep the project format local-first; multiuser/server remains optional future work.
- **Never let a module's name assert more than its evidence supports.**

## Working definitions

- **Project**: folder with manifest, inputs, and artifacts.
- **Scenario**: input model plus standard selection plus parameters.
- **Run**: one calculation of one scenario against one receiver set with a fixed standard
  version/profile.
- **Standards module**: implementation of emission, propagation, indicators, and tables for a
  specific standard and version/profile.
- **Evidence tier**: how much a module's output may be relied upon. A required descriptor field
  since Priority 4; see the tier table above.

## Standards evidence tiers

The registry exposes 13 standards. They are not peers, and since Priority 4 the code says so:
`EvidenceTier` is a required field on `framework.StandardDescriptor`, enforced by `Validate()`, so
an unlabelled module cannot be registered at all. This table is the declared state, and
`internal/standards/standards_test.go` pins it value by value.

| Module                                | Target tier            | Reality today                                                                |
| ------------------------------------- | ---------------------- | ---------------------------------------------------------------------------- |
| `rls19-road`                          | normative              | Real Eq. 4/6 structure and coefficients; length weighting fixed (`4142444`)  |
| `schall03`                            | normative              | Anlage-2 tables correct, and `aconiq run` now calls them (`schall03_engine`) |
| `iso9613`                             | normative              | Table 2/3 correct; three defects fixed (`775c7f5`); A_bar now reachable      |
| `talaerm`, `bimschv16`                | normative (assessment) | Threshold tables and logic sound                                             |
| `beb-exposure`                        | preview                | Aggregation logic reasonable; consumes preview levels                        |
| `cnossos-road/rail/industry/aircraft` | **scaffold**           | No directive coefficients. Invented base levels, no octave bands             |
| `bub-road`                            | **scaffold**           | Re-parameterised clone of the CNOSSOS scaffold                               |
| `bub-rail`, `bub-industry`            | **scaffold**           | Pure aliases over `cnossos/*`                                                |
| `buf-aircraft`                        | **scaffold**           | Same compute path as `cnossos/aircraft`; seven descriptor defaults differ    |
| `dummy-freefield`                     | test fixture           | Intentional                                                                  |

Two claims in this table were overstated and are corrected above. `bub-rail`/`bub-industry` are
aliases for all _acoustic_ purposes but carry their own descriptor and `ExportResultBundle`, and
`buf-aircraft` is an alias package over `cnossos/aircraft` since #73, so the acoustics are
one implementation — but it is not acoustically identical: seven descriptor default parameter
values differ, and so does `LateralDirectivityDB`, and both move numbers for imported sources.
Scaffold-tier modules now require an explicit `--experimental` opt-in on `aconiq run`; the
boundaries are published in `docs/conformance/cnossos-umfangserklaerung.md` and
`docs/conformance/beb-umfangserklaerung.md`.

## Open decisions

Items below are waiting on a decision, not on code. Each is described in full where it is filed;
this list only collects them, so that a reader can see what an agent must not settle on its own.
Remove a line when its entry closes.

A **live constraint** in the entries further down is something else: an invariant already in force
that later work must keep. It is not open work and waits on nothing.

**Release and versioning** — Priority 5's rule makes any change to a normative module's computed
levels breaking, so these belong together, ideally before or with the first tag:

- Cut the first release (P5). A maintainer decision by design.
- Compensate `EnergySum` and take `math.Exp` with it; re-cuts five goldens by 1–2 ulps (P7).
- Derive the eight hand-maintained provenance key lists from the descriptor; moves digests (P7).
- Converge or declare the two energy-sum outliers, `bimschv16` and `schall03` (P7).
- Whether arm64 release binaries keep fusing multiply-adds: unfused costs up to 5 % and does not
  reach amd64's bits either (P8, Phase F).

**Scope and conformance claims**

- ISO 9613-2 line and area sources: widens the declared point-source-only scope (P10).
- ISO 9613-2 image-source reflections: wait for SoundPLAN buildings (P13), or re-scope onto the
  GeoJSON import (P10).
- The 16. BImSchV scope: sections, annexes, and whether to go beyond explicit receivers (P11).
- Whether real CNOSSOS / BUB / BUF implementations are on the roadmap at all (research backlog).
- Validate the project CRS at `init`: would refuse projects that run today (P7).
- NTv2 (BeTA2007) datum shifts: only if cadastral interoperability is ever claimed (research).

**Editorial and domain choices**

- The `FzComposition` lookup table for SoundPLAN 1990 `TS03` train types (P13). Together with the
  licensed fixture, this is what makes Priority 3's comparison measure the normative chain.
- LGLN LoD2 building height for screening: ridge, eaves or mean roof height (deferred tracks).
- Whether further OSM-derived per-source defaults are deterministic enough to enable (deferred).
- Localise the `Headline()` report row, and against which message source (P4).
- DOCX or Typst/PDF only, the Gutachten template requirements, and a template versioning policy
  (P12).
- The 16. BImSchV combined assessment rules for road plus rail (research).
- Whether CC BY-SA share-alike reaches a feature derived from street-level imagery (Mapillary,
  Panoramax); until it is answered, look only, nothing recorded (P18, A1). Needs legal review.

**Behaviour and API**

- Whether a deleted run's export bundle keeps addressable artifact refs (P8, Phase D).
- An uncovered DTM query reads 0 m in RLS-19 on both targets; keep it or refuse like Schall 03
  (P2). Either way both targets move in one commit.
- The exit-code kind of an Overpass upstream failure, today `KindUserInput` (P8, Phase D).
- Validation from the Go kernel plus `POST /api/v1/validate`, and whether to run it per keystroke
  over the network (P8, Phase F).
- The shape of a run-log event on `/api/v1/events` — a cursor over the lines, or none (P8,
  Phase F).
- `--allowed-hosts` for a real-interface bind, and a token escape hatch for SSE (P6).
- A glyph source for contour labels that `OFFLINE_STYLE` can live with (deferred tracks).

**Inside the code**

- Whether `atomicfile` and the streaming writers' temp-and-rename should fsync (P7).
- Whether the three remaining persist/hash special cases stay bespoke (P7).
- Making `distance_scaled` the default: only once its Faustregel precondition is checked (Phase F).

**Research-backlog policies** — each needs a decision before code can follow it:

- Numeric tolerances per standard and test suite, kept apart from 1e-6 dB determinism checks.
- The long-term dependency strategy for GeoTIFF writing.
- The preferred contour algorithm and its quality requirements.
- The DTO-generation strategy and backward-compatibility policy.
- Which exports are must-have and which are deferred.
- Map-layer performance thresholds and tile-fallback triggers.
- The accessibility baseline for map-heavy interactions.

**External, not ours to decide:** the licence question for getting the SoundPLAN reference project
into CI (P3), a Schall 03 _2014_ reference project, and enabling Issues on the repository (P5).

---

# Gate 1 — Trustworthy build and numbers

## Priority 0 — Restore the build and the safety net

Nothing else on this roadmap is verifiable until this is done. Every automated gate the project
owns was blind for months: one unresolvable module poisons whole-graph resolution, and
`golangci-lint` aborts an entire run on a single typecheck error.

### Landed

Kept as a checklist only because these are the gates everything else depends on. Detail is in the
commit messages; the consequences each one exposed are open items below.

- [x] **Module-path mismatch fixed** (`622a8ce`). `go.mod` required `cwbudde/go-overpass` at a
      pseudo-version whose own `go.mod` declared the path as `MeKo-Christian/go-overpass`.
      Upstream moved _back_ to `cwbudde`, so the fix was `require` → `v0.1.0` plus a matching
      import, not the reverse. `go build` and `go vet` are green; `internal/app/cli`,
      `internal/api/httpv1`, `cmd/aconiq` and `internal/io/osmimport` compile and test again.
- [x] **The one test the restored build exposed** (`804ec3d`). The heuristic raster receiver test
      in `internal/app/cli` asserted a geometrically unreachable `x = 0` — the zero value returned
      alongside `ok=false`. The test was wrong, not the code, so raster comparison output is
      unchanged. The boundary weakness it revealed is tracked under Priority 13.
- [x] **CI tooling breakers** (`b96e319`, Phase QR-1): `bin/noise` → `bin/aconiq` in `go-ci.yml`
      and `CONTRIBUTING.md`, `mkdir -p docs/api` before the OpenAPI export, the `treefmt` install,
      `golangci-lint-action` v6 → v7 (v6 pins the v1 line, which refuses a `go 1.25.0` target and
      cannot read the v2 `.golangci.yml`), and the Go 1.24+ → 1.25+ correction.
- [x] **Formatting** (`0a234e2`). Five files were unformatted on `main`, so `check-formatted` went
      red before any other gate could run. `just check-formatted` now exits 0.
- [x] **Frontend typecheck no-op fixed** (`f2b60f7`). See the open item below for the 55 errors it
      turned out to be hiding.
- [x] **Lint triage** (`0a13e80`). 542 → 112, audited in `docs/lint-triage.md`. The reduction was
      configuration, not fixes.
- [x] **Lint resolution pass.** 112 → 54, and this time by changing code: 26 mechanical, 26 real
      defects, 8 security. Two of the security findings were real fixes rather than suppressions —
      `createRunRequest` reached `exec.CommandContext` with **no validation at all**, so an
      unauthenticated caller could choose arbitrary `--input`/`--model` paths, and the terrain
      upload's request body was unbounded. See `docs/lint-triage.md` for the per-finding record,
      including two verdicts the pass disproved.
- [x] **Lint gate hardened.** `issues.uniq-by-line` is now off, so a finding can no longer hide
      behind another on the same line — the default that made the complexity backlog look smaller
      than it was. Dropped the justfile's `--timeout=2m`, which silently overrode
      `.golangci.yml`'s `timeout: 5m`: a cold CI run must fail on findings, not on a timeout only
      the justfile knew about. Verified the gate actually trips by planting a deliberate finding
      (`just lint` exits 1). Both changes are free today — the tree is at 0 either way.
- [x] **Lint complexity pass.** 54 → **0**. The triage's own verdict ("do not restructure these
      individually — they dissolve once Priority 7 lands") turned out to be wrong: these were long
      _procedural_ functions, not structurally coupled ones, and extracting named helpers resolved
      every one without the P7 refactor. Verified against a pristine worktree — 69 golden
      snapshots byte-identical, the 843-test inventory unchanged, and the two normative lookup
      tables re-checked value by value. This also lands P7's "split the god files" for
      `run_extract.go` (3 087 → 89 lines) and `run_options.go`.
- [x] **Lint audit pass** (#6). `exclusions.presets` is gone; the 41 `errcheck` findings it
      hid are fixed in code, so `errcheck` is enforced at 0 with no exclusion. gosec G304 keeps its
      exclusion as one explicit named rule. The gate's composition is now what
      `docs/lint-triage.md` says it is — nothing is suppressed by a set nobody enumerated. Two
      beliefs it disproved: `wsl_v5` has been enforced since `4b0566c`, not disabled, and a
      preset's contents count as debt even when no table names them.
- [x] **Unguarded fixture tests** (`bda9767`). Eight tests in `io/soundplanimport` hard-failed on a
      clean checkout over a gitignored fixture; they now skip with the resolved path and reason.
- [x] **CI tool versions pinned** (`e183c68`), matched to the local toolbox so `just go-ci` and CI
      agree on what "passing" means.
- [x] **`-race` and `govulncheck` wired into CI** (`e183c68`, `73f06c7`), as separate parallel jobs
      since both are slow and independent.
- [x] **`just ci` reconciled with `go-ci.yml`** (`e183c68`). Every gate now invokes a `just`
      recipe; the two remaining non-recipe steps produce artifacts rather than gate, and say so in
      both places.
- [x] **Repository hygiene** (`91ffcc1`): the committed `tsbuildinfo`, the empty
      `backend/cmd/noise/` and root `.codex`, plus gitignores for `.trunk/`, `playwright-report/`
      and `test-results/`.
      **This entry's first claim was wrong and is corrected here: `backend/wasm` is still tracked.**
      `91ffcc1` never touched it; `f614faa` (#19) is the last commit that did, and the file is
      neither deleted nor gitignored. It is now 4.0 MB. Worse, it is a live footgun rather than dead
      weight: `go build ./cmd/wasm` run from inside `backend/` writes its output straight over it,
      so any contributor who builds the kernel the obvious way silently stages a 4 MB binary diff.
      Deleting it and gitignoring the path is the fix, and it is a decision about a tracked artifact
      rather than a cleanup, so it is named here rather than done in passing.
- [x] **The 55 frontend type errors the honest typecheck exposed** (`be19871`). All fixed; the
      project type-checks clean. Four were the shipped crashes predicted in Priority 8
      (`run.tsx:969`, `run.tsx:890`, `map-view.tsx:88-89`, `new-feature-dialog.tsx:136`), and the
      rest were `noUncheckedIndexedAccess` / `exactOptionalPropertyTypes` fallout plus a missing
      `window.Go` ambient declaration. No `!`, `as`, or `@ts-ignore` was used to close any of
      them. Two latent defects fell out of the work and are recorded below.
- [x] **The 49 `eslint .` findings** (`e55e366`). `bun run lint` passes, so **`frontend-ci.yml`
      is green** — it runs typecheck, lint, test and build, and not `bundle-check`, which still
      fails on the chunk budget in Priority 8. Most of the 29 `restrict-template-expressions`
      findings were `String(...)` wraps, but three groups were fixed by hoisting a duplicated
      expression instead (the Overpass bbox appeared four times in one query, the OSM feature id
      four times in one function, `Date.now()` three times in one export). Two
      `no-unnecessary-condition` findings were pointing at type lies rather than dead guards, and
      the guard was the correct half in both: `readState` cast untrusted `localStorage` JSON to a
      complete `BrowserBackendState`, and `sanitizeOverpassGeometry` declared a non-nullable
      element type while filtering an untrusted Overpass response. `no-misused-spread` was a real
      bug — in `api/client.ts`, `...init` came after the header merge and replaced `headers`
      wholesale, dropping `Accept: application/json` from every request that set headers of its
      own. `require-await` is disabled file-wide in `browser-backend.ts` with a reason: those
      methods must stay `async` so a synchronous `throw` reaches callers as a rejected promise.
      `scripts/check-bundle-size.mjs` had never been linted at all — it sits outside every
      tsconfig, so the project service failed to parse it.
- [x] **Frontend package-manager consolidation finished.** The repo had a second, npm-managed
      island at the root — `package.json`/`package-lock.json` pinning `@axe-core/playwright`, an
      untracked `node_modules/`, `playwright.config.ts` starting the dev server with
      `cd frontend && npx vite`, and `just fe-e2e` running `npx playwright test` — while every
      workflow and every `fe-*` recipe uses Bun. `just fe-e2e` worked on one machine only because
      that root `node_modules/` happened to exist and `npx` fell back to an unpinned npm download.
      `@axe-core/playwright` moved into `frontend/package.json`, `playwright.config.ts` and `e2e/`
      moved under `frontend/`, `fe-e2e` became `cd frontend && bun run test:e2e`, and both root
      files are gone. Two claims in the item as written were already stale: `@playwright/test`
      **was** declared in `frontend/package.json` and pinned in `bun.lock`, and a
      `"test:e2e": "playwright test"` script already existed — `@axe-core/playwright` was the sole
      genuinely root-only dependency.
      Moving the suite under `frontend/` put it inside `eslint .`'s reach for the first time, so
      rather than adding an ignore, a `tsconfig.e2e.json` now covers `e2e/` and
      `playwright.config.ts`: the suite is type-checked and type-aware-linted, where previously it
      was checked by **nothing** (no tsconfig included it, and no eslint config exists at the
      root). That immediately caught one real `exactOptionalPropertyTypes` violation —
      `workers: process.env.CI ? 1 : undefined` is now a conditional spread. The move also pulled
      `e2e/*.spec.ts` into vitest's default include, so `vitest.config.ts` now pins
      `include: ["src/**/*.{test,spec}.{ts,tsx}"]`; the unit-test count is unchanged at 112.

- [x] **Lint debt pass** (`4b0566c`). The three exclusions that switched a linter off across the
      whole backend are gone and the 293 findings they hid are fixed rather than re-suppressed:
      `wrapcheck` (190 sites wrapped, zero `//nolint` escapes), gosec **G301** (54 `MkdirAll`
      sites `0o755` → `0o750`; it sat inside the `legacy` preset's EXC0009 bundled with G302/G307
      and was not separable, so `legacy` was replayed as four explicit rules), and `goconst`
      (509 → 0, of which 49 by fixing code). **No linter is switched off across the entire backend
      any more.** The remaining hidden counts are named and bounded in the open item below.

- [x] **The tree builds without private-repo credentials** (`1cbda38`).
      `github.com/cwbudde/go-absolute-database` was private, not missing — which is why gating
      `.abs` reading behind a build tag would not have helped, since an unresolvable `require`
      poisons whole-graph resolution regardless. The repository is public now and `go.mod`
      requires `v0.1.2`. Cold-cache `go mod download` against the public proxy succeeds without
      credentials; all three first-party dependencies are public.

- [x] **Branch protection is on for `main`.** Enabled as a repository **ruleset**
      (`default-branch`, id `21682143`), not through the classic branch-protection API. That
      matters for anyone checking it: `gh api .../branches/main/protection` still answers
      **404**, which means "no classic protection", not "unprotected" — read
      `gh api repos/CWBudde/Aconiq/rules/branches/main` instead. It requires all four checks and
      a pull request, blocks deletion and force-pushes, and has no bypass actors, so it binds the
      owner too. `strict_required_status_checks_policy` is deliberately off.

- [x] **The merge gate is green again** (#5). Both checks that failed the moment the
      ruleset went live were infrastructure, not debt. Two traps worth not rediscovering:
      `actions/setup-go` resolves `go-version-file` to go.mod's `go` directive and **ignores
      `toolchain`**, which bites only binaries built by `go install tool@version` (everything run
      inside `backend/` re-execs under `GOTOOLCHAIN=auto`); and `frontend/src/i18n/` is gitignored
      Paraglide output that only the Vite plugin generated, so `tsc` in CI saw nothing until a
      `compile:i18n` CLI step was added. That step's project, outdir and strategy must stay in
      sync with `paraglideVitePlugin` in `vite.config.ts`. The frontend carries **no** residual
      type debt — the old "55 TypeScript errors" framing was wrong, and Priority 8 inherits none.

- [x] **`frontend-ci` no longer deadlocks on path filtering** (#5). A required
      check that is skipped by path filtering never reports, so a docs-only pull request would
      have waited forever; its `pull_request` trigger is now unfiltered. `push` was narrowed to
      `[main]` in `go-ci.yml`, `frontend-ci.yml` and `repo-hygiene.yml`, which also ended every
      workflow running twice per pull request. The deadlock fix is **not yet exercised**: PR #5
      touches `frontend/`, so it would have run under the old filter too — the first genuinely
      docs-only pull request is the real test.

- [x] **The formatting gate is read-only** (#13). `just check-formatted` mirrors the files a
      commit could contain into a temporary directory, formats the copy and diffs it back;
      `treefmt --fail-on-change` formats in place and is no longer used as a check. Anything that
      grows a formatting step inherits the same obligation — treefmt writes wherever it is pointed.
- [x] **One pinned toolchain** (#13). `tools.versions` is the only place a tool version is
      written. Every workflow reads it through `.github/actions/toolchain`, and
      `just install-tools` installs exactly those versions, including the two awkward cases:
      treefmt, which no `go install` will accept (a fixture path in its module zip contains an
      emoji), and govulncheck, which has to be built with the toolchain `backend/go.mod` names.
      `just fmt` and `just check-formatted` refuse to run on a formatter mismatch and treefmt no
      longer gets `--allow-missing-formatter`, so neither a wrong nor a missing formatter can pass
      silently — which is what had let prettier 3.9.6 rewrite files the pinned 3.8.0 calls correct.
      Live constraints: bump a version in `tools.versions` and nowhere else, and keep `TOOLS_BIN`
      ahead of other copies on `PATH`, because the runner image ships its own shellcheck.
      This also closed the `golangci-lint` skew item, on a false premise: `.trunk/` is gitignored
      and was never tracked, so its 2.11.4 pin is one developer's local tooling and never was a
      third pin in the repository. The scanners configured there are still unused — Priority 9.
- [x] **`govulncheck` blocks, and a daily scan finds advisories before they block** (#13).
      The decision, the rejected alternative and the red-button procedure are in
      `docs/policies/vulnerability-scanning.md`: it reports reachable calls rather than mere
      presence, so it gates merges, and the job now also runs daily on `main` and files an issue on
      failure. Live constraint: govulncheck has no ignore file and none is to be added — an
      advisory with no fixed version has to be handled by not reaching the symbol, written up in
      that policy.

- [x] **The lint debt is down to what is declared** (`8884ea3`, and the run-module dispatch).
      **244** findings are still suppressed, every one named and defended in
      `docs/lint-triage.md`: `goconst` 62 (39 permanent, 23 owned by Priority 7's typed response
      payloads), `noinlineerr` 104 and `gocyclo` 4 (both declined in writing), gosec G304 47
      non-test, and 27 `//nolint` directives — 18 named `gosec`, 8 genuine `dupl` coefficient
      tables in `schall03/beiblatt1.go`, one `tagliatelle`. From 557 when this item opened, and the
      reduction was code rather than configuration: no linter is disabled tree-wide and no
      exclusion rule was added to close it.
      **`internal/app/cli` no longer carries a single complexity or duplication suppression.** Its
      four remaining directives are `gosec`, each naming its rule and its reason.
      Live constraint: `.golangci.yml`'s disable list holds 19 linters, and the per-rule table in
      `docs/lint-triage.md` is the only place a count belongs — neither `AGENTS.md` nor
      `docs/policies/formatting.md` quotes one, on purpose.

### Open

Nothing. Every gate this priority set out to restore is green, required, and reproducible from
a `just` recipe, and the debt each one exposed is either fixed or named and defended in
`docs/lint-triage.md`. New work belongs under the priority it serves.

## Priority 1 — Fix known numeric defects

The twelve defects found by review against normative sources are fixed (`4142444`, `775c7f5`,
`bbc2350`), and so are the four items their review left open: the Eisenbahn substitute speed, the
Fahrbahnart zero value, the `+1` flow guard, and the compensated-summation policy gap. Each was
re-verified against the source text before the change, every affected golden was regenerated, and
the per-item magnitudes are recorded in those commit messages and in the conformance declarations.
What remains here is what those fixes did not settle.

The `+1` flow guard is gone: `schall03/emission.go` computed `10 lg(n + 1)`, the same spurious
+3.0 dB at 1 train/h that `ac33895` removed from `cnossos/road`, `cnossos/rail` and `bub/road`. It
now uses `10 lg(n)` with an explicit zero-flow branch returning the `-999` silence sentinel. This
sits on the data-pack path, which is the path the CLI actually runs (Priority 2), so it moves real
output: the preview goldens dropped 0.4–1.0 dB.

### 1.1 Schall 03: the Nr. 5.3.2 substitute speed — closed

The Eisenbahn half was closed first: `resolveEffectiveSpeed` applied `max(v, 50)` unconditionally,
which Nr. 4.3 does not prescribe. The Straßenbahn half is now closed too — a `TrackSegment` can
declare the Weichen, Kreuzungen und Haltestellen the substitution is scoped to, and the compute path
splits it at their ±25 m zone boundaries.

One live constraint follows from that and governs anything built on top: the split is **opt-in**. A
segment declaring no features keeps the substitution over its whole length, because reading silence
as "no substitution" would lower levels for every existing model without the modeller having said
so. Declaring features is what buys the normative extent. `permanently_slow` and declared features
are mutually exclusive. See `docs/conformance/schall03-konformitaetserklaerung.md` deviation 6.

### 1.2 Schall 03 wire format: ordinals are refused — closed

`FahrbahnartType`, `SFahrbahnartType`, `SurfaceCondType` and `WallSurfaceType` are renumbered so the
reference row carrying no correction is the zero value. The hazard that created — a file written
against the old numbering being silently misread — is closed by refusing ordinals on the wire
entirely: all four are read and written as names from `schall03/vocabulary.go`, and a bare JSON
number is an error naming the accepted values.

The live constraint: **these enums are ordinals of Anlage 2 tables and move when a reference row
moves, so no wire format may carry them.** That is why no schema-version field or migration entry
was needed here, and why a new table-backed enum must join the vocabulary rather than being
serialised as an int.

### 1.3 Compensated summation — decided: implement, and say where

`docs/policies/determinism.md` §3 asked for "a stable strategy (for example pairwise or compensated
summation)" without saying which reductions it meant, and every reduction in `standards/` was a
plain `sum +=`. Resolved by narrowing the policy to a testable rule and then satisfying it:
`internal/numeric.CompensatedSum` (Neumaier) is now used wherever the term count scales with model
size — the Schall 03 subsegment integrators and their reflected-path twins, `EnergeticSumLevels`,
`sourceSegmentLengthM`, RLS-19's `polylineLength` — and wherever terms alternate in sign
(`cnossos/industry`'s shoelace area). Fixed-length reductions (eight octave bands, the vehicle
classes of a train, a correction-table row) are exempt and the policy now says so. Every golden
stayed byte-identical, which is the expected result: the change buys accuracy headroom, not a
different answer.

### 1.4 Fixture blind spots — closed

Seven fixtures were added for the cases the suite could not see. Each was verified to reach the path
it claims: `TestLateralDiffractionCanDominate`, `TestThreeDiffractionEdgesAreSelected` and
`TestReflectiveBarrierReachesDrefl` pin the three barrier geometries.

| fixture                     | closes                                                     |
| --------------------------- | ---------------------------------------------------------- |
| `b3_lateral_diffraction`    | ways round the ends let more through than the top (Gl. 18) |
| `b4_three_edge_barriers`    | three diffraction edges survive the rubber band (Bild 6)   |
| `b5_reflective_barrier`     | reflective source-side edge at d_s ≤ 5 m — Gl. 20 D_refl   |
| `e4_bruecke_feste_fahrbahn` | bridge combined with Feste Fahrbahn (Nr. 4.6 suppression)  |
| `e3_langsame_strecke`       | 40 km/h Eisenbahn line — non-`v₀`, no substitute speed     |
| `s3_langsamfahrstelle`      | Nr. 5.3.2 `permanently_slow` exception, end to end         |
| `iso9613/point_cmet`        | non-zero `c0_met` across the 10(h_s + h_r) threshold       |

The ISO 9613-2 fixture places two sources (5 m and 30 m) over four receivers from 60 m to 1000 m,
so C_met is exactly zero at the near receiver, active for one source only at 150 m, and active for
both further out. `LpAeq_LT` and `LpAeq_DW` now differ in the golden, which they did not in any
previous fixture.

This entry previously asked for an _intermediate_ reflective barrier, which would have produced a
byte-identical golden: `multiEdgeGeometry` reads `first.Barrier` alone, so only the
nearest-to-source surviving diffraction edge can carry D_refl. `b5_reflective_barrier` therefore
puts the reflective wall 2 m from the track (d_s = 3.61 m, inside Gl. 20's 5 m limit) and leaves the
walls behind it absorbing. Two further traps are load-bearing for any future D_refl fixture: D_refl
is read only on the way over the top, and the ways round the sides add their energy to it — so behind
a short wall, or one much higher than this one, they hide the correction.

### 1.5 RLS-19 — closed

The premise this section used to carry, that the RLS-19 text is unavailable, was wrong: the FGSV
PDFs sit under `interoperability/RLS-19/` (gitignored — local reference material, never checked
in), and the 2019 edition there already incorporates Korrekturblatt 2/2020. Tabellen 2–8 and
Eqs. 7a–7c, 8, 9, 10, 12–15 have been read against the module. Seven defects were found and fixed;
`docs/conformance/rls19-konformitaetserklaerung.md` rows C2–C8 carry them with magnitudes.

Two constraints for the next pass over this or any other scanned standard. `pdftotext -layout` is
not sufficient evidence — it drops terms from stacked fractions and flattens the crossed-out cells
of Tabelle 4a, and two of the five defects were invisible in the extraction while one apparent
discrepancy turned out to be an extraction artefact. Render the page and read it. And extracted
text stays in a scratchpad: RLS-19 is FGSV-published and not clearly amtliches Werk, so cite
section and equation numbers rather than copying table text into the repo, which is what the
`no-third-party-data` gate protects.

Two live constraints follow from the last two fixes and govern anything built on top.

**A table cell that does not exist is not a zero.** `SurfaceCorrection` collapsed three unrelated
causes to `0` — Kräder, an unknown surface, and a cell Tabelle 4a crosses out — and the NaN that
distinguished the third was thrown away on the way out. `lookupSurfaceCorrection` now returns
`(value, ok)` and `RoadSource.Validate` refuses an out-of-band pairing; nine of the seventeen
surfaces can produce that error. The rule generalises: a lookup that can fail must say so to its
caller rather than pick a plausible number, and the refusal must be decided by the **same** lookup
the compute path reads, or the two drift.

**An omitted field is not a default, and a table ordinal is not a wire format.** The Parkplatz path
had both failures at once: `vehicle_type` was a Tabelle 6 ordinal tagged `omitempty`, so an
omission meant Pkw at 0 dB, and an omitted movement rate meant `N = 0`, which is the silence
sentinel. Both Parkplatztypen are now named strings with an explicit unset value that `Validate`
refuses, and the rates are pointers so an explicit `0` stays legal while an omission does not.
This is P1.2's rule reaching a second module: **a new table-backed enum joins a string vocabulary
rather than being serialised as an int**, and a field whose zero value is a legitimate input needs
a representation for "not stated".

Closing the parking half required making the path reachable at all — it was library-only while the
conformance declaration called it implemented — so `aconiq run` now accepts `rls19_parking_*` on an
`area` source feature.

**A mirror source is a source.** Nr. 3.5 says so in one clause — "Bei der Schallquelle kann es sich
auch um eine Spiegelschallquelle handeln" — and Gl. 11 then gives it the whole chain,
`D_div + D_atm + max{D_gr; D_z}`. Reflected paths were taking only the first three terms, so a
barrier across a mirrored path did nothing; three CI-safe fixtures were over-predicted, by up to
3.26 dB. The same clause is why Parkplätze reflect at all: Gl. 3 names `D_RV1,j` and `D_RV2,j` "für
die Parkplatzteilfläche j", and the deviation declaring otherwise was wrong on the text and wrong
about the code, which was point-based all along. The rule generalises: **a new propagation path
takes the entire §3.5 chain, or the reason it does not belongs in the conformance document with the
sentence from the standard that permits it.** Watch for the trap that made this more than a one-line
fix — a mirrored ray crosses its own reflector by construction, and a building is barrier and
reflector at once.

### 1.6 The EPSG:25832 ↔ 4326 round trip loses metres, and the map save path runs it — closed

`geo.TransverseMercator` — the Krüger n-series in Karney's formulation, to sixth order in the third
flattening — is substituted for the library's projection on every transverse-Mercator code the
package supports (25831-25834, 31466-31469, 32632, 32633), leaving its datums and Helmert shifts
untouched. The `25832 → 4326 → 25832` residuals that ran to 8.53 m are now under 4e-9 m, and the
save path this section was named for is unchanged and lossless.

Four constraints are live, and the first two are not about coordinates at all.

**`3/2` in a floating-point expression is `1`.** The whole defect was
`math.Pow(1-e²sin²φ₁, 3/2)` in the library's inverse: an untyped integer constant expression, so
the radius of curvature in the meridian came out 0.21% large. Go will not warn, `go vet` will not
warn, and the same file writes `2.0` and `4.0` correctly a few lines away. Any exponent, divisor or
coefficient written as a bare ratio in numeric code is suspect until someone has checked its type.

**A round trip cannot tell you which direction is wrong, and a clean one tells you nothing.**
`TestEPSGTransform_Roundtrip` started in degrees, so it ran inverse∘forward, and on that ordering
the error largely cancels — it passed at `0.0001°` throughout. Tightening it would not have caught
this: the bug was one-sided, the forward agreeing with PROJ to sub-millimetre, which is exactly why
the round trip hid it. Each direction is now asserted **on its own** against PROJ 9.8.1 reference
vectors (`internal/geo/testdata/`, `crs_reference_vectors_test.go`), and that is the shape any
future transform work takes. The round-trip tests remain, tightened, as a cheap floor — not as
evidence.

**The vectors are the fixture; PROJ is not a dependency.** `testdata/proj-reference-vectors.json`
was generated once by `cs2cs` and checked in with its provenance and its generator
(`testdata/README.md`). Nothing in `just go-ci` calls PROJ, and nothing should: adding it would
trade a reviewable 52-row fixture for a toolchain pin on every developer and CI runner.

**The DHDN Gauss-Krüger codes are still ~1.8 m from PROJ, and that is the datum, not the
projection.** `wgs84` carries one Helmert set for DHDN where PROJ 9.8.1 prefers the BETA2007 grid.
The projection on the same Bessel ellipsoid is pinned to a micrometre, so the two are separable and
the tests separate them. Closing the datum gap means shipping a grid file; nobody has asked.

Two routes are closed rather than untried. Correcting the constant is not enough: rebuilt with
`1.5`, the library's inverse is still 0.0963 m out at the western edge of zone 32, one-way against
PROJ — Snyder truncation, and this time almost entirely in the **longitude**, which `R1` never
touched. And "move to a maintained binding" is not an open option: a cgo PROJ binding is ruled out
by `backend/cmd/wasm`, which must compile to `js/wasm`, while `wroge/wgs84` v2 has replaced this
series with Krüger but is alpha-only (`v2.0.0-alpha.20`), with a changed API and at 4th order
rather than 6th. Reported upstream as https://github.com/wroge/wgs84/issues/30, cited from
`transversemercator.go` so the next reader knows why the projection is ours.

### 1.7 A geographic project CRS made every level wrong, and it was the default — closed

`aconiq run` projects a geographic project CRS into an ETRS89 / UTM zone taken from the model's own
centre before anything reads a coordinate, and records `project_crs` and `compute_crs`.

**The bullet this closes called it the auto receiver grid's defect. It was not**: every module
measures distance with `geo.Distance`, so the units error was the whole compute path — it
reproduced with custom receivers and reached `rls19-road`, on a model that validated without a
warning. `aconiq init` defaults `--crs` to EPSG:4326, so this was the out-of-the-box path.

Five constraints are live:

- **Only zones 31-34 exist**, and a site outside them is refused rather than projected into the
  nearest zone that does. ETRS89 is the target for EPSG:4326 too: the datum difference is a
  near-rigid sub-metre shift that changes no distance, where a WGS84 / UTM table would reach only
  zones 32 and 33.
- **Results are in the compute CRS**, not the project CRS. This bullet used to rest on 1.6's lossy
  round trip; that argument is gone, and the constraint stands on the stronger one: transforming
  results back would move coordinates nothing computed from, and label them with a CRS they were
  not computed in. Which is also why an export bundle labels the model GeoJSON and the results
  separately, and why contour GeoJSON is reprojected to WGS84 rather than labelled (RFC 7946 fixes
  its CRS).
- **A projected project is not touched**, evidenced by the 13 digest goldens moving by exactly the
  two new provenance keys and nothing else.
- **Coordinates embedded in properties move with the geometry.** RLS-19 directional sources carry
  their own centerline and Schall 03 track features their own point, and both are consumed as
  geometry. `modelgeojson.propertyGeometries` is the list; a new coordinate-bearing property has to
  be added to it or it silently stays in degrees.
- **Terrain is wrapped, not resampled.** The DTM stays in the project CRS and compute-CRS queries
  are transformed back per lookup, because `terrainElevationAt` turns an out-of-grid miss into an
  elevation of 0 without saying so.

`aconiq compare-raster` deliberately does **not** reproject: it compares against SoundPLAN rasters
in the project's own CRS.

### 1.8 RLS-19 measured the propagation path above sea level — closed

`h_m` in Gl. 14 is the mean height of the path **above the ground**. The module computed the mean
path elevation correctly and then subtracted an average terrain elevation that `computeTerrainAvgZ`
answered with **0** whenever no declared slope edge crossed the path — and the CLI never populates
`cfg.Terrain`, so that was every path of every run. On a project carrying elevations `h_m` became the
height above sea level, `D_gr` went far negative, Gl. 14's `minimum 0` clamped it, and the
Bodendämpfung disappeared without a word: up to +4.8 dB, measured at +4.39 dB end to end on a site
400 m up. Recorded as C11 in the conformance declaration.

Four constraints follow, and the first is the general lesson.

**Zero is an elevation, not an absence.** A lookup that cannot answer must say so rather than return
a plausible number — the same rule P1.5 drew from RLS-19's `SurfaceCorrection`, reached here by a
different route. `computeTerrainAvgZ` now returns `(value, ok)`.

**Where nothing is known, the ground under each end is the ground at that end.** That fallback —
not DTM sampling — is the core of the fix, and it is bit-identical to the old output when elevations
are 0. That identity is why 843 tests and 94 acceptance fixtures were blind to this: every fixture
but two sits at elevation 0. Only `i8_ascending` and `i9_receding` moved, by −0.5732 dB.

**A DTM must be read for its shape, not its datum.** The ordinary project has a DTM and 2D GeoJSON
sources, so the model's declared ground is 0 while the DTM says 400. Sampling absolute elevations
would have produced `h_m ≈ −197` and ~41 dB of invented attenuation — a worse defect than the one
being fixed. `geo/terrain.MeanRiseAboveChord` therefore returns the mean rise of the terrain above
the chord joining its own endpoint samples, and the module adds that to the chord between the ground
elevations it already knows.

**Schall 03 has the same bug, and this paragraph said the opposite.** The claim rested on reading
`schall03.meanPathHeight(hg, hr)` as operating on heights above ground without tracing where `hg`
comes from: it is `elevation_m + heightAboveSO`, and `elevation_m` is an absolute Z — that is what
`aconiq import --from-soundplan` writes — while `receiver.HeightM` is a height above ground. The
correction is the useful part, because the module is worse off than RLS-19 was. Four terms read those
heights, not one, and the two obvious ones cancel: `A_gr,B` loses its ground attenuation (too loud)
while `d` inflates `A_div` (too quiet), netting −2.73 dB in free field. The one that does not cancel
is `ComputePathBarrierAttenuation` — a source at an apparent 404 m clears every wall, so **shielding
disappears and a receiver behind a Schallschutzwand reads +7.0 dB high**. Reproduced and fixed
against `main` in its own pull request, deliberately not stacked on this branch.
**A near-cancelling total is how this stayed invisible.** Anyone measuring only the receiver level
would have read −2.7 dB and moved on; the components have to be measured separately.
Deviation 4 is a different, weaker thing and remains open: the flat-ground special case of `S/d`.
`MeanRiseAboveChord` is what closes it — add the sampled rise to `(h_g + h_r)/2` — and it is
deliberately left undone, because it lives on this branch and the datum fix was based on `main`.

Cost: a DTM-attached run is ~28 % slower on the propagation path (25 m nominal sampling, capped at
64 intervals). Only projects that import a DTM pay it; a geographic project pays more, because every
sample goes through `terrainInComputeCRS`.

### 1.9 Facade Immissionsorte and their own facade — closed

A receiver's facade link now reaches the compute (`geo.PointReceiver.OwnFacade`): RLS-19 leaves out
the paths whose last reflection is on the own facade, Schall 03 every path touching it (#151), and
in neither does that facade shield the point, should it lie slightly behind it. Both also leave out,
at a linked receiver only, a path whose last reflection is on the inner side of any building's wall
or whose last leg runs through the own building, and a Schall 03 panel through the point itself, the
flank at a corner, shields nothing. A lone house and the middle of a closed row read free field, end
to end (`TestFacadePilotAloneReadsFreeField`, `row_facade_test.go` in both modules). Four constraints
stay live:

- **The rules above change nothing at a receiver without a link**; the unlinked pins in both
  `own_facade_reflection_test.go` hold that. A link that names no building of the scene computes
  as no link. (RLS-19's leg shielding, below in Priority 8, moved every receiver's levels; it is
  not a facade rule.)
- **The own facade is the linked edge and the same building's edges within
  `geo.FacadeCoplanarToleranceM` of its plane** — decided 2026-12-11; a neighbour across a party
  wall is not part of it. Walls are matched by building and geometry, never by the key's indices,
  which are canonical where the walls are not.
- **The Schall 03 panels of the own facade stay in the obstacle** and only their crossings are
  ignored: without them the ring opens, and its ends become lateral diffraction edges. RLS-19 has
  one barrier per ring, and crosses the own ring anew without them (`openOwnFacade`).
- **Only a mirrored path's last leg may not run through the own building**; an earlier one may, and
  is shielded by all its walls, the own facade included. Both modules shield every leg (RLS-19
  #154, Schall 03 #157).
  The shared chunk cache key names no code, so a fix that moves levels for the same inputs bumps
  `chunkCacheFormatVersion` (`engine-chunk-v13`).

### 1.10 GeoTIFF terrain and export

**Live constraint:** a test that writes a GeoTIFF states whether its tie point is a pixel's corner
(`PixelIsArea`, also meant by a file without the key) or its centre (`PixelIsPoint`).

- [ ] **An infinite DTM cell still reads as a height.** `isGap` counts NaN and the nodata value,
      not ±Inf: `EachCell` yields it, `ElevationAt` interpolates it wherever it carries weight, and
      a +Inf and a −Inf neighbour that both carry weight give `(NaN, true)`. Whether ±Inf is a gap
      is the owner's decision.

## Priority 2 — Make the CLI run the normative code

**The gap this priority named is closed**; the open list further down is follow-up work the wiring
exposed. `aconiq run --standard schall03` reaches `ComputeNormativeReceiverLevelsWithScene`.
The gap this priority described was not a code-quality issue but a mismatch between what the
conformance declaration claimed and what the binary did: `run_pipeline.go` called
`ComputeReceiverOutputs`, whose `BuiltinDataPack()` supplies invented spectra
(`{73,76,80,84,87,85,81,76}`, a scalar `GroundAttenuationDB: 1.2`), while the real Anlage-2 chain
was reached from exactly one caller outside the package — the acceptance runner.

The two chains are now named and separated by a `schall03_engine` run parameter. `auto` (the
default) resolves to the normative chain when the model carries `schall03_operations` and **fails
otherwise** rather than degrading silently; `preview` is an explicit opt-in that logs a warning and
stamps `baseline-preview-no-normative-tables`. Normative inputs come from a `schall03_*` GeoJSON
vocabulary (Zugart or Fz composition, Fahrbahnart, Streckenhöchstgeschwindigkeit, Tabelle 8 surface
measures, bridge type, station and Langsamfahr flags, water fraction), documented in
`docs/geojson-schema-v1.md`. The vocabulary is strings, deliberately: the enum ordinals are table
row positions and P1.2 already renumbered them once.

Three consequences fell out of the work:

- The provenance contradiction is gone, and not by picking one side. `model_version` and
  `compliance_boundary` are no longer stamped at `CreateRun` time, because the engine is not known
  until the model is read; `projectfs.Store.MergeRunProvenanceMetadata` completes the manifest once
  it is. `phase20-normative-eisenbahn-strecke-v1` — which was being stamped on preview runs — is
  replaced by `anlage2-2014-strecke-v1` and `baseline-preview-datapack-v1`.
- The data-pack question is answered: the out-of-repo pack is **not** the distribution mechanism
  for the normative tables and never was. Anlage 2 is an amtliches Werk under §5 UrhG and its
  coefficients are already embedded (`beiblatt1.go`, `beiblatt2.go`, `beiblatt3.go`, the Tabellen).
  `LoadDataPack` stays only so an operator can substitute measured data behind the preview boundary.
- The Schienenbonus statements in `docs/conformance/schall03-konformitaetserklaerung.md` are
  reconciled with the code. "+5 dB retained für Straßenbahnen" and "−5 dB nur für den
  Streckenanteil" were both wrong; K_S = 0 dB on both sides since 2015 / 2019. Gl. 35-36 keeps the
  term on the Strecke side only, at value zero.

**The receiver table's row order is the model's order, in both targets, and `output_hash` is
computed over it.** Changing either side's ordering is therefore a hash change. Browser runs already
in IndexedDB keep their old rows and their old hash, so re-running the same model does not reproduce
a stored run; `PERSISTED_STATE_VERSION` stayed at 1 deliberately, because the stored documents still
parse and discarding a user's model and runs over a row order is the larger harm.

**The kernel is told which CRS a run computes in; it cannot resolve one itself.** `aconiq run`
reads the project CRS off the manifest and projects the model. Browser mode projects the model in
TypeScript, through `aconiq.transform`, and hands the kernel coordinates that are already metric —
so a compute request arrives as bare numbers naming no CRS, and the GeoTIFF loader reads the tie
point, the pixel scale and the raster type but no CRS key, so the raster names none either. `loadTerrain`
therefore takes the DTM's CRS as a required second argument, and a request computing over a loaded
terrain must carry `projection` (`project_crs`, `compute_crs`, `applied`) or it is refused. Anything
new that crosses into the kernel and needs to know where the model sits has to be handed the same
pair; there is nothing in the request for it to infer one from.

**An uncovered terrain query reads 0 m in both targets, on purpose.** `cli.terrainElevationAt` and
`wasmkernel.TerrainAtGridCenter` both turn a DTM miss into an elevation of zero. Sea level is a poor
reading of "the DTM does not reach here" — it is indistinguishable from a genuine 0 m plain unless
`ok` is read — but the two targets have to agree on it or the same model answers differently in the
browser and on the command line. Changing it is a decision that moves both targets in one commit,
not a divergence introduced on one side. (Schall 03 already refuses a terrain that covers no
receiver rather than taking Z = 0; RLS-19 does not, in either target.)

**A grid receiver inside a building is computed, tabled, and written to the raster as nodata.**
The receiver keeps its row, so `output_hash` and the raster's shape are untouched; only the cell
is `-9999`, set through `Raster.SetReceiver`, which every grid writer goes through. The rule is
**strict interior**: a point on a facade or a courtyard edge is not masked, which is why this is
`geo.PointInPolygonInterior` and not `PointInPolygon` (whose edge-is-inside rule stays for
receiver assignment). Both targets reach one function, `geo.MaskPointsInFootprints` — browser mode
through the kernel's `maskFootprints` — so any change to the rule moves both at once. The mask
reads every `building` feature, holes included; `buildBuildings`' exterior-only footprints must not
be reused for it, or courtyards go dark.

### Open

The geographic refusal is no longer written out twice. `crstransform.GeographicRefusal` is the
one place that sentence exists; `resolveTarget` and `app/cli/run_crs.go` both call it, and
`cli.TestGeographicRefusalReadsTheSameOnAllThreeSurfaces` compares CLI, API and kernel byte for
byte at both refusal sites. Four things it leaves live:

- **The CLI names the CRS as `geo.ParseCRS` canonicalises it**, not as the caller typed it. That
  is what makes a byte-for-byte comparison possible at all, and the parity test pins it — reverting
  to the raw string fails with `cli: "project CRS epsg:4326 …"` against `api: "… EPSG:4326 …"`.
- **A byte-for-byte comparison cannot be made on the CLI's `error.Error()`.**
  `domainerrors.AppError.Error()` renders `"<Op>: <Msg>: <Err>"`, so the rendered strings can never
  be equal. The test compares `AppError.Msg`, and asserts the kind and op separately.
- **`aconiq run` renders the cause twice** — the shared sentence already ends with
  `": " + err.Error()`, and `AppError.Error()` appends the same cause again. Pre-existing, left
  unchanged because fixing it changes user-visible CLI output and is owed its own commit.
- The endpoint's own two constraints stand. **Its message is unprefixed**, alone among this
  package's handlers, and only a test keeps it that way. And **it reads no project**, which is what
  keeps it on the right side of the invariant that governs the map: it is a projection _of_ the
  model, never a source _for_ it.

- [ ] **Property geometry is unreachable in browser mode.** `rls19_directional_sources` and
      `schall03_track_features` carry coordinates in the project CRS inside a feature's properties
      (`geo/modelgeojson/reproject.go`'s `propertyGeometries`), and the batched `aconiq.transform`
      contract takes a flat coordinate array, so browser mode cannot move them. `compute-crs.ts`
      refuses such a model rather than projecting around it — leaving them in degrees inside a
      metric model puts a directional source millions of metres from its own receivers. Reaching
      them needs either a nested-batch transform contract or a second collection pass that walks
      the property trees; neither is worth building until a browser-mode model can express one.
- [ ] **`aconiq compare` still runs the preview chain, by explicit opt-in.** The SoundPLAN import
      produces the `rail_*` preview vocabulary only, so `compare_test.go` and `cmdoutput_test.go`
      now pass `--param schall03_engine=preview` rather than reaching it by accident. The ~25 dB
      delta in Priority 3 is therefore still a preview-chain number and P2 no longer explains it.
      Mapping SoundPLAN rail geometry onto `TrackSegment`/`TrainOperation` is Priority 13, and it
      is now the blocker for the only real validation evidence this project has.
- [ ] **Schall 03 yard area sources (Gl. 5) are library-only.** Points, lines and yard movements
      of Rangier- und Umschlagbahnhöfe run through `aconiq run` (`schall03_yard_*`, stamped
      `anlage2-2014-strecke-rangier-v1`, Strecke and Rangier `L_pAeq` in the receiver table, the run
      summary and the report). Flächenschallquellen are not: Gl. 5 aggregation exists as a library
      function, but no area is put into the scene, subdivided to S ≤ d²/4 or held to the 0.1 dB
      halving test. Not in the first release (owner, 2026-12-19).
- [ ] **A contour is traced through silent cells.** `contour.FromRaster` (behind
      `GET /api/v1/runs/{id}/contours` and the kernel's `contours`) interpolates between a level and
      a −999 cell as if both were levels, so a contour next to a silent receiver lands in the wrong
      place. The map and table read silence as "no level" through `frontend/src/results/level.ts`
      (`SILENCE_THRESHOLD_DB`, mirroring `acoustics.SilenceThresholdDB`); the tracer does not.
- [ ] **A missing indicator reads as 0 dB in the results table and cards.** A row without the
      indicator sorts and averages as 0 (`?? 0`, pinned by tests), while a silent one now reads
      "–" and sorts last. Whether a missing value should read as "no level" too is the owner's
      decision.
- [ ] **The report does not show the sources a run left out.** The run summary carries
      `left_out_source_count` (written only above 0) and `run.log` the ids, but
      `report-context.json` and the rendered reports read neither. A Schall 03 run without a yard
      writes no count at all: its `left_out_source_count` lives in the `schall03_rangier` block.
- [ ] **The run dialog's proposed-source message understates the model.** It reads "N sources traced
      from imagery are still proposed" with the count the run computes (`POST /api/v1/sources/review`),
      so where a run leaves proposed sources out, the model holds more than it says. Rewording needs
      `frontend/messages/*.json`.
- [ ] **`just wasm-build` fails on its second run in a checkout.** It copies `wasm_exec.js` from
      GOROOT, which is read-only, and the next `cp` cannot overwrite the copy in
      `frontend/public/`. `cp -f` or `install -m 644` would do.
- [ ] **Schall 03 drops an obstacle that ends just below the sight line.** Nr. 6.5 gives z a negative
      sign where source and receiver see each other, so D_z falls from 4.77 dB at the sight line to 0
      below it. `IsObstructing` drops such an obstacle, and the level jumps by up to 4.77 dB when an
      edge rises through the line — on the safe side. What the text leaves open has to be decided
      first: how K_met (Gl. 23) and the ways round the sides are to be read for z < 0, and which
      edges the rubber band offers below the line. It moves every scene with a low wall or a house
      near the path, and costs run time there. Deviation 8 in the conformance declaration.
      Owner decisions (2026-12-19), from the text of Nr. 6.5: K_met = 1 for z ≤ 0 (Gl. 24), so
      D_z is 4.77 dB at the line; with no edge breaking the line, the single edge of least
      negative z carries the way over the top (C₃ = 1); the side ways are computed as above the
      line; an obstacle below the line counts in a band while its D_z there is above 0. Needs a
      run-time benchmark on a large scene before merging. ISO 9613 and RLS-19 hold the same
      z ≤ 0 → 0 rule; they are not part of this item.
- [ ] **RLS-19 may shield a linked receiver a few centimetres behind its facade from grazing sound.**
      Schall 03 moves such a receiver onto the wall its key names (the owner's rule of 2026-12-19); RLS-19 does not,
      and a path that meets the facade's plane beyond its end may cross the flank or the neighbour
      as it did in Schall 03. Unverified: needs the Schall 03 grazing scene run through RLS-19.
- [ ] **A linked Schall 03 receiver exactly on a party-wall corner can be shielded by the neighbour.**
      At the vertex where a facade ends and the neighbour's party wall and facade begin, a source
      straight in front sends a ray almost along the party wall; its computed crossing lands about
      1.5e-5 m from the receiver, beyond `receiverTouchToleranceM` (1e-6 m), so the party wall shields
      the loudest sources: up to −0.51 dB in 41 of 1,030 rotation/origin cases. A first-order
      reflection off the neighbour's facade can also reach it with a last leg of 1e-13 m, which
      `FresnelCheck` (refuses only ≤ 0) counts. Facade mode never places a point on a corner; a hand-
      placed one can. The cure is in the path search: ignore a crossing of a panel that touches the
      receiver where the leg runs along it, and drop a last bounce within `coincidentBounceM` of the
      receiver, as between bounces.
- [ ] **A Schall 03 pocket round a very large obstacle falls back to one corner.** Memory is linear
      in the corners and in the search states reached. Each search round one obstacle on one path
      has a fixed work budget (`pocketBudget`, 2^29 units: every panel or corner test, grid cell a
      sight check crosses, panel looked at while the shape is made, neighbour tried and state
      expanded), counted the same in either direction and whatever paths came before; past it the
      obstacle keeps one corner, and `run.log` and the run summary count such searches
      (`schall03_pocket_budget_fallbacks`). On the development machine the budget is about 3.5 s;
      a 1,000-corner block costs about 10 ms for the first path and 1 ms for each further one, a
      3,000-corner block about 96 ms, a 2,000-corner wall zigzagging along the line 1.4 s
      (2.28e8 units); a 20,000-corner block or zigzag wall reaches the budget and falls back on
      every path. Grid building, `joinNearCorners`' sort, `isConnected` and the per-path O(n)
      steps are not yet charged. No city-scale scene has been timed. Cures: share the obstacle's
      shape across sources at scene level, with synchronisation, or visibility-polygon edges
      instead of corner pairs.
      Owner decisions (2026-12-20): budget 2^29; ship with the fallback; this item follows.
- [ ] **Round several Schall 03 pocket obstacles together.** Each side's way goes round one
      obstacle, or is the string round the others, and the side keeps the longest: a lower bound.
      With two obstacles on a path, 59 % of pocket sides still run through the other one (main
      before the pocket rule: 89 %; one obstacle: 0 %, main 83 %), so D_z is under-stated
      (deviation 8, erhöhend). The faithful cure is a joint search with one winding counter per
      obstacle, the sides being the two shortest joint classes; what "two sides" means for vector
      classes, a direction-free reference and the cost are open.
      Owner decision (2026-12-20): ship the single-obstacle rule, declare the shares, file this.
- [ ] **Terrain, explicit reflectors and per-direction sources are still CLI-only.** Browser mode
      builds road sources, barriers, buildings and Parkplätze, and `wasm/types.ts` now mirrors the
      terrain and reflector types because the kernel accepts them — but no model can express them
      in the browser, so the parity fixtures cannot cover them.

## Priority 3 — Establish real validation evidence

**The comparison now asserts, it matches real pairs, and it fails.** `compare_test.go` ran the
whole `init → import --from-soundplan → compare` pipeline against the reference project and never
read a single delta field. It does now (`ac33895`), and the pairs it reads are now the right ones
(#37). Against the real fixture Aconiq reads systematically high on
**every one** of the 30 matched receivers:

| indicator | mean abs | p95 abs | max abs | exceeding |
| --------- | -------- | ------- | ------- | --------- |
| LrDay     | 28.131   | 37.084  | 37.193  | 30 / 30   |
| LrNight   | 26.808   | 35.360  | 35.507  | 30 / 30   |

**Do not compare these to the 24.479 / 23.068 that stood here before.** Those were means over 60
pairs the matcher invented by list position, on an Aconiq side that was the map label layer rather
than the immission points. The mean going up by 3.7 dB is not a regression; it is the first number
in this table that measures anything. The maximum came down, from 39.745 to 37.193.

This is the single most important number in this file. Note the shape of it: ~27 dB high, on a
Schall 03 rail project, measured against `BuiltinDataPack()`'s invented spectra. Priority 2 has
since wired the CLI to the normative Anlage-2 chain, but **the comparison still does not reach
it**: the SoundPLAN import produces only the preview `rail_*` vocabulary, so `compare` now opts
into the preview engine explicitly. **The delta above is a preview-chain number and nothing should
be concluded from it. Priority 13's `TrackSegment` mapping is what makes it measurable.**

**The reference project is a Schall 03 _1990_ model, not an Anlage-2-2014 one**, which bounds what
this comparison can ever claim. `Project.sp` selects `[RAIL] SELECTED=20490` and its own description
says _„Häkchen 5 dB Schienenbonus setzen"_; `TS03.abs` holds the 1990 train library (`ICE (v<=250)`,
`D / FD-Zug (2000)`, `Eilzug (2000)`, `Güterzug (Fernv.)` …), whose `ZugArt` ordinals are exactly the
ones `railops.go:231-278` hardcodes. `soundplanimport.go:165` parses `RAILBONUS` and nothing consumes
it. So even after Priority 13's `TrackSegment` mapping lands perfectly, the delta measures the
1990 → 2014 method change **plus** the Aconiq implementation, with the 5 dB Schienenbonus inside it:
a residual of a few dB against this fixture is not evidence of a defect, and agreement to 0.5 dB
would be evidence of something wrong. Two further consequences for Priority 13: a 1990 `TS03` row
carries a single A-weighted base level and **no Fz decomposition**, so `FzComposition` has to come
from a declared editorial lookup table rather than from the data; and `Fahrbahn`, `BridgeType` and
`Surface` arrive only as dB surcharges (`DFb` +2 dB Betonschwellen, `DBue` +3 dB), which have no
categorical 2014 counterpart. A 2014 reference project is what would make this comparison a
conformance measurement.

- [ ] Tighten the thresholds. What is in the test today is a deliberately loose regression
      bound (mean*abs ≤ 34 dB, max_abs ≤ 45 dB) labelled in the source as \_not* a tolerance, sitting
      alongside exact self-consistency assertions that do hold the compare command to a real
      standard. Once Priority 2 and Priority 13 are done, this must come down by a large factor.
- [ ] Get reference data into CI — submodule or Git LFS, licence permitting — so the comparison
      runs. Today `interoperability/` is gitignored and the SoundPLAN tests skip in CI. The
      plumbing for it is in place: `internal/qa/fixtures.SoundPLANProjectDir` is the single place
      that resolves the fixture, honours `ACONIQ_SOUNDPLAN_FIXTURES` so CI can mount the data
      anywhere, and discovers it locally by looking for the one directory under
      `interoperability/` containing a `Project.sp` — which is what removed the customer project
      name from tracked source. What is left is the licence question and the CI wiring itself.

- [ ] Replace the `(to be filled from conformance report)` placeholders in
      `docs/conformance/rls19-konformitaetserklaerung.md` — all 20 TEST-20 task rows and every
      Max-delta column are blank, under a document titled _Konformitätserklärung_. The document now
      states plainly that they stay empty until the official task set is run, which is honest but
      not evidence.
- [ ] Set tolerances that mean something: ~0.5 dB against a reference tool, not 1e-6 dB against
      yourself. Keep the 1e-6 dB comparison, but rename it what it is — a determinism check.

### Landed

- [x] **Receiver matching is exact, and `ordinal` is gone** (#37). The defect was in the import,
      not the matcher: two `GeoObjs.geo` object types were swapped, so map text captions became
      receivers and the Immissionsorte were discarded. Four things it leaves live:
  - A SoundPLAN Immissionsort is **a column of receivers, one per floor**, keyed by
    `(soundplan_obj_id, soundplan_floor)` — what `RREC*.abs` is itself indexed by. A duplicate key
    on either side is a hard `KindValidation` error; floor 0 marks a point that could not be
    expanded, and never matches.
  - `aconiq compare` reads **one** result run, chosen by the geometry the _model_ carries against
    what each `.res` records, and overridable with `--soundplan-run`. `RSPS0011` and `RSPS0021` are
    the same receivers without and with the noise barrier, differing by up to 8 dB.
  - The matching tests must stay runnable **without** the licensed fixture, in
    `compare_match_test.go`. The `t.Skip` that fires in CI is how a matcher that never matched
    anything shipped.
  - Synthetic raster receivers take their height from the bundle's `RLKHEIGHT`, not from the
    model's first receiver, which made every raster number a hostage to the receiver import.

- [x] **The raster path selects one grid map too** (#40). Four things it leaves live:
  - **The barrier signal alone does not select one raster run.** It selects two. The reference
    project holds the same site four times — without and with `GeoWand.geo`, each at a 4 m and a
    2 m grid — so the second discriminator is the grid height in the `GNM<spacing>:<height>` token
    of the run's `RunCommands`, matched against `RLKHEIGHT`. Any future "just reuse the receiver
    selector" reasoning has to account for that.
  - The evidence travels on `GridMapMetadata` (`geometry_files`, `run_layout`), written by
    `LoadGridMapMetadata` from the `*RunResult` it already holds, rather than being re-read from a
    `.res` whose name is guessed from a result subfolder. **An import report written before those
    fields existed carries no evidence**, so a project has to be re-imported for the choice to be
    made on anything but name order; without it the run is picked by name and warned about.
  - `soundplan_runs` and `soundplan_raster_run_count` stay the number of grid maps **discovered**.
    Exactly one is compared, and which one is reported beside them — shrinking the count to 1 would
    have hidden the other three rather than explaining them.
  - **Absent geometry evidence and contradicted geometry evidence are different branches.** A model
    that provably describes none of the imported grid maps — an edited `--model` that adds a barrier
    the bundle never computed with — must not fall through to a height match and report
    `grid_height_match`; it selects, warns and reports `geometry_contradicted`. And the synthetic
    receivers take the **selected run's** `run_layout.height_m`, not the project's `RLKHEIGHT`,
    because `--soundplan-grid-run` and the geometry signal can both land on a run computed at
    another height.

## Priority 4 — Honest standards labelling

**Closed.** The registry no longer offers 13 standards as peers. `framework.EvidenceTier`
(`normative` | `preview` | `scaffold` | `test-fixture`) is a **required** field on
`StandardDescriptor`, enforced by `Validate()` — which `NewRegistry` calls — so a module cannot be
registered without a deliberate tier decision, and `standards_test.go` pins the assignment and the
registry's exact membership in both directions.

The tier is derived once, from the resolved descriptor, and carried into every artifact a third
party reads: `provenance.json` (stamped centrally in `buildRunProvenanceMetadata`, so the ten
per-module `ProvenanceMetadata` functions were not touched and the free-text `compliance_boundary`
they return now has a machine-readable companion rather than a competitor), `run-summary.json`, the
`aconiq run` banner and `run.log`, the `--json` run payload, `aconiq status`, the Markdown/HTML/Typst
reports, the export bundle summary, and `GET /api/v1/standards`. Reports and the export summary read
the **as-run** tier from provenance rather than re-resolving it, so a later re-tiering cannot rewrite
what an archived bundle says; `aconiq status` deliberately reports the _current_ tier and says so.

Scaffold-tier standards — eight of the thirteen — are gated behind `--experimental`, refused before
`CreateRun` so a refused run persists nothing. The API gates in the handler rather than parsing the
subprocess's exit code, so the refusal carries a real error envelope; both sites call the same
`RequiresExperimentalOptIn()`, so they cannot disagree.

Three things fell out of the work:

- **`bub-rail` and `bub-industry` are wired into the run pipeline.** They were registered and
  unreachable — `run_pipeline.go`'s `default:` branch. Wiring them cost less than deregistering them
  would have cost in trust, and it removed duplication rather than adding it: the shared
  rail/industry options and persist paths were factored, three now-unused `//nolint:dupl`
  suppressions went with them, and `run_persist.go` lost 63 lines net while gaining a parameter and
  a key. `TestEveryRegisteredStandardCompletesARun` drives every registered ID end to end, so the
  `default:` branch cannot silently acquire a new occupant.
- **The aircraft modules keep their IDs.** Renaming `cnossos-aircraft` / `buf-aircraft` would break
  every manifest that names them, and the package name is not the only place the disclosure can
  live. CNOSSOS-EU defines no aircraft method at all — Directive 2015/996 Annex II is road, rail and
  industry; aircraft is ECAC Doc 29 — and that now appears in the descriptor strings, in the scope
  declaration, and behind the `--experimental` gate. Revisit only if a real ECAC Doc 29 module is
  ever built, at which point the rename has a destination.
- **`docs/conformance/` is where the disclosures live now.** The honest limitations were buried in
  `docs/phase1[0-6]-*-baseline.md`, named after internal sprint numbers. They are lifted into two
  German scope statements — explicitly _not_ Konformitätserklärungen — with the phase files left as
  historical baselines carrying a pointer.

### Open

- [ ] **The kernel's standards list is hand-maintained, and must stay honest.**
      `internal/wasmkernel.Standards()` is the single declaration of what the WASM build can run —
      descriptor and entry-point name together — and `aconiq.standards()` publishes it through the
      same `descriptorjson` encoding `GET /api/v1/standards` uses. It deliberately does **not**
      import `internal/standards`: `NewRegistry` links all thirteen modules, and the kernel would
      then advertise twelve it has no entry point for. So adding a standard to the kernel is two
      edits, and `TestEveryStandardHasItsEntryPoint` reads `cmd/wasm/main.go` to catch the one that
      is forgotten. A generated registration would remove the coupling; nothing needs it yet.
- [ ] **Browser mode's model extraction is still RLS-19-only, and now says so.** The refusal by
      name is gone: `startRun` asks `kernel.standards()`, so it cannot disagree with the list the
      same kernel serves the run page. What remains is a second, differently worded gate — the
      kernel publishes the standard but this build has no extraction for it — which is the
      TypeScript twin of `TestEveryStandardHasItsEntryPoint` and is what a second kernel entry
      point will meet. Closing it is Phase F's "move RLS-19 extraction into the kernel", after which
      the dispatch disappears rather than growing an arm.
      Live constraint: **`RunSpec.standardId` is `string`**, so no compiler-checked exhaustiveness
      is available and the `default` arm is what carries the refusal. Giving it a union would
      re-declare which standards exist, which is the duplication this removed.
- [ ] **`Headline()` is English-only.** The CLI banner and the report row are English, but the
      reports are the artifact a German authority reads, and the assessment modules already emit
      German. Decide whether the report row should be localised, and against which message source.
      (The third item — folding the tier into the standard-data digest — is closed: the evidence tier is
      an input to the `standard_data` hash, so re-tiering a module moves the digest. See Priority 5.)

---

# Gate 2 — Trustworthy product

## Priority 5 — Provenance integrity and release engineering

**Closed, except the tag itself.** Build identity landed earlier (`0a3b11a`); this pass closed the
rest. `provenance.json` carries a `standard_data` digest — SHA-256 per named coefficient table plus
an overall digest, with the evidence tier as an input to the hash, so re-tiering a module moves it
and two runs whose digests agree used byte-identical coefficient data. It is a dedicated field, not
an `input_hashes` entry, for the reason this file already gave: that map is input-file path →
SHA-256 and every entry renders as an "Input files" row. The encoding is reflection-based rather
than JSON because RLS-19's Tabelle 4 stores `NaN` for "nicht anwendbar", which `encoding/json`
refuses outright, and because a table holding unexported fields would otherwise encode as `{}`.
Digests for all three normative modules are pinned by tests.

The `phaseNN` model versions are gone. `phase18-baseline-preview` → `2014-anlage2` is a user-visible
`--version` value; the rest were `phaseNN-preview-vN` → `baseline-preview-<subject>-vN`, appearing
only in artifacts. No golden moved — no snapshot had ever captured a model version.

Release engineering exists: `CHANGELOG.md`, `docs/policies/releases.md`, `.goreleaser.yaml`,
`.github/workflows/release.yml` and issue templates. The versioning rule is the decision worth
knowing about, and it is not stock SemVer: **a change to a `normative`-tier module's computed levels
is a breaking change**, regardless of direction or size, and including changes that are unambiguously
corrections — an archived run is evidence someone may hold under a permit application. Scaffold- and
test-fixture-tier numbers get the opposite rule and carry no stability promise at all. That is
enforceable rather than aspirational because the release workflow runs `just update-golden` and
fails on a dirty tree.

**Until the first tag, norm-closeness outranks golden stability.** The rule above protects an
archived run someone may hold under a permit application, and `git tag` is still empty, so there is
no such run yet — `CHANGELOG.md` already says as much. A numeric change that brings a normative
module closer to its standard is therefore taken now rather than deferred, and every one still
carries a **numeric** changelog entry and a conformance-document update in the same change. That is
what makes the shift deliberate rather than silent, and it is what the rule starts enforcing at the
first tag.

### Open

- [ ] **Cut the first release.** Everything needed is in place and `git tag` is still empty, which
      is deliberate — tagging is a maintainer decision, not an agent's. Until a tag exists,
      `SECURITY.md`'s "supported version" is `main` and every artifact's `tool_version` is a
      `git describe` string rather than something a reader can resolve to a download.
- [ ] **Enable Issues on the repository.** The templates are committed; the setting is a GitHub
      admin action nobody in the repository can perform.
- [ ] **A run's provenance does not record its terrain.** `run_pipeline.go` hashes the model and
      any `--input` paths into `InputPaths`, but not `.noise/model/terrain.tif`, which
      `loadRunTerrain` reads and which moves levels wherever a module uses the DTM. Swapping the
      DTM therefore changes results under unchanged input hashes. Hashing it changes
      `provenance.json`, so it is a release decision under the versioning rule above.

## Priority 6 — Security hardening

**Closed.** The threat model was untrusted third-party files plus a local API a browser talks to.
The file half closed in `a8f3bc2`; both remaining halves closed in this pass.

**The API.** Three controls now sit in front of the router: a `Host` allowlist (loopback plus the
host part of `--listen`), which is what closes DNS rebinding — the attacker's own name still travels
in the `Host` header, which is exactly what an Origin check cannot see; a media-type requirement on
every body-reading endpoint, which closes the CORS simple-request path that let a cross-origin
`text/plain` `fetch` reach `exec.CommandContext` with attacker-chosen argv; and a required
`X-Aconiq-Client` header on every state-changing method, whose value is never checked because its
presence is the proof a preflight happened. A bearer token (`--api-token`, `ACONIQ_API_TOKEN`) is
opt-in on top: the three controls close the browser vectors, and a mandatory token answers a
different threat model. Request bodies are bounded per endpoint; both file-serving handlers go
through `filepath.IsLocal` + `os.OpenInRoot`; `overpass_endpoint` is an https allowlist.

Two premises in the old text were wrong and are worth recording. `MaxBytesReader` was **not** absent
— the terrain upload had one; the real defect was narrower and worse, that `ParseMultipartForm` was
handed the 50 MB _body_ cap as its _maxMemory_ argument, so a 50 MB upload buffered whole in RAM.
And no gosec finding was removed: G120 had to stay suppressed because gosec does not model
`MaxBytesReader` and reports the call whatever its argument.

**G304: verdict re-litigated, and it stands.** The case for reopening was that the count had doubled
from 47 to 97. Both prior measurements undercounted — golangci-lint caps at three findings per rule
unless `max-same-issues: 0` is set. The true figure is 108, of which **47 are non-test, exactly the
number when the rule was first waved through**. All growth is in `_test.go` files, covered by a
separate exclusion that was never part of the question. That is a growing test suite, not creeping
exposure, and the opposite of G301. Recorded with the evidence and with what would overturn it in
`docs/lint-triage.md`. **G702** at the run executor stands unchanged and is removed outright by
Priority 7's "move the run pipeline out of `app/cli`".

**FlatGeobuf.** The `Verify`-versus-`recover()` question answered itself: flatbuffers v23.5.26 ships
no verifier — `grep "Verif"` over its `go/` package returns nothing — and the generated flatgeobuf
tables carry no per-table helpers either. So a per-element `recover()`, scoped to one header-field
read and one feature decode, producing typed errors, and re-panicking untouched when the raise site
is Aconiq's own code. `FuzzReadFGB` then found three crashers, **none of them a vtable panic** — all
three were unbounded allocations, including a 65-byte input requesting 1 TiB. The premise that the
target would only find unfixable library panics was simply false.

### Open

- [ ] **Report the three `gogama/flatgeobuf` v1.0.0 bugs upstream.** `DataRem`,
      `FileReader.readFeature` and `PropReader.ReadBinary` each size a `make` from an unvalidated
      file field. All three are worked around on our side; they are still library bugs, and the
      workaround is code this repo would rather not own.
- [ ] **A token and `EventSource` do not compose.** A browser cannot set headers on an SSE
      connection, so `/api/v1/events` is unreachable when `--api-token` is set; the same applies to
      the bare URL handed to the DOM by `getArtifactContentURL`. Nothing uses either today, so
      nothing is broken — but a query-parameter or cookie escape hatch is needed before they are.
- [ ] **`--listen 0.0.0.0:8080` now serves loopback only.** A wildcard bind names no host to add to
      the allowlist. This is deliberate and documented in `serve --help`, but if binding a real
      interface is wanted, it needs an explicit `--allowed-hosts` flag.

## Priority 7 — Architecture: make standards actually pluggable

`AGENTS.md` claims standards are plug-in modules. The dispatch is now one: `runModuleTable` in
`app/cli` maps a standard id onto a `runModule`, nine of the thirteen built from a single generic
`receiverRunModule[Opt, Src, Out]`, and `TestRunModuleTableMatchesTheRegistry` pins the table
against the registry in both directions. The 562-line `switch` and its five-linter suppression are
gone, and `run_pipeline.go` is 238 lines rather than 887.

What is not done is the half that makes the claim true. `framework.StandardDescriptor` still
carries only metadata: the contract lives in `app/cli` because the halves it binds do — option
parsing, extraction and persistence are all `app/cli` files, and `framework` cannot import them
without a cycle. `internal/app/cli` is 13 014 non-test LOC, and adding a standard still means
editing several of its files rather than one package of its own.

- [ ] **Finish the shared acoustics core.** `internal/acoustics` owns the END indicator model and,
      since this pass, `EnergySum`: the seven byte-identical `energySumDB` copies
      (`rls19/road`, `cnossos/road|rail|industry|aircraft`, `bub/road`, `buf/aircraft`) are one
      function with one pair of sentinels, `SilenceDB` and `SilenceThresholdDB`. Every golden is
      byte-identical, so the deduplication is provably not a behaviour change.
      **Two claims this entry used to make were wrong.** `cnossos/road` _does_ skip
      `level <= -900`; it was behaviourally identical to `rls19/road`, and the only variation across
      the seven was whether the numbers were named constants or inline literals. And the two
      sentinels do **not** both reach `results.ReceiverTable`: `finiteOrSilence` converts `-Inf` to
      `-999` at schall03's own output boundary, so only `-999` ever lands in a receiver table.
      What is genuinely left is smaller and sharper than "nine copies":
  - [ ] **Compensate `EnergySum`, and re-cut five goldens deliberately.** The switch to
        `numeric.CompensatedSum` is one line, and it is **not** free — which is the finding that
        matters here, because Priority 1.3 observed compensation leaving every golden unchanged and
        **that does not generalise to these call sites.** These reductions really do scale with
        model size (`rls19/road/propagation.go` sums one contribution per source, per reflection
        path and per line-source subsegment), so compensation recovers real low bits: measured at
        **1-2 ulps, max 2.8e-14 dB**, moving `rls19-road`, `cnossos-road`, `cnossos-rail`,
        `bub-road` and `bub-rail`. Receiver tables persist `float64` at full round-trip precision
        and the run digests hash every byte, so a negligible delta is still a golden diff.
        Until it is taken, `EnergySum` accumulates with a plain `+=` — byte for byte what the seven
        copies did — and says so in its doc comment, with
        `TestEnergySumLosesTermsAnUncompensatedSumMustLose` pinning the terms the naive sum drops so
        the follow-up has a test to invert.
        **Note what this costs under Priority 5's versioning rule**: `rls19-road` is normative-tier,
        and a change to a normative module's computed levels is a breaking change there regardless
        of direction or size. This is a release decision, not a cleanup.
        **Take `math.Pow` with it, in the same commit.** `EnergySum` converts each level with
        `math.Pow(10, level/10)`, and Go's `math.Pow` has no base-10 fast path — it is
        Frexp/Modf/Log/Exp/Sqrt/Ldexp. `math.Exp(level * ln10Over10)` is one `Exp`. Measured with
        `BenchmarkLevelToEnergy` over 2 000 terms: **193 µs → 18 µs native (10.7x)** and
        **482 µs → 118 µs under js/wasm (4.1x)**. Note the browser ratio is the _smaller_ one, the
        opposite of the intuition — native `math.Exp` has an assembly implementation that
        `math.Pow` cannot reach, and `js/wasm` has neither. `Pow` is ~95% of `EnergySum`, and
        `EnergySum` was 51.5% of the open-field profile before the pool landed, so this is worth
        roughly **1.8x** on an open-field run on its own.
        It differs by about one ulp, so it moves the same goldens compensation moves — which is
        exactly why the two belong in one commit and one announced breaking change rather than two.
        Predict and then verify: compensation _recovers_ low bits (~2.8e-14 dB) while `Exp`
        _perturbs_ each term by ~4.8e-16 dB through `10·lg`, so the combined delta should stay in
        the 1e-14 band and be dominated by compensation. A materially larger delta is a finding to
        chase before re-cutting anything. Report it three ways — `Exp` alone, compensation alone,
        both — with a column for how many receivers move _after_ 0.1 dB rounding, because that is
        the column that says whether any assessed result changed.
        Keep the blast radius to these five. The other ~20 `math.Pow(10, …)` sites
        (`schall03/compute.go`, `iso9613/propagation.go`, `rls19/road/emission.go`) each belong to
        a module with its own goldens, and `schall03` is normative tier.
  - [ ] **Decide the two outliers, or declare them.** `bimschv16.energySumDB` has no NaN/Inf guard
        and no silence threshold; `schall03.EnergeticSumLevels` works in `-Inf` internally and
        returns NaN on a `+Inf` term rather than skipping it. Both now carry a comment saying why
        they differ. Converging either changes numbers, so neither belonged in a refactor. "One
        sentinel" is a two-module question now, not a nine-module one.
  - [ ] **One `Level` type** is still untouched.
- [x] **The four Schall 03 normative propagation kernels are one.** `subsegmentContrib`
      (`compute.go`) is the single implementation of Gl. 6, 8–16, parameterised by `dRho`
      (0 direct, the Gl. 28 wall absorption loss reflected), a `rayOrigin` (the real subsegment
      point direct, the fully unfolded image source reflected, read only when barriers exist) and
      a possibly-empty barrier set. The four entry points keep their names and signatures, so no
      caller and no test moved, and the Gl. explanations — which had survived in one copy each —
      now sit on the kernel. The four line-source integrators were the same duplication a second
      time and collapsed with it, into `eachSubsegment` + `directRayTerms`/`reflectedRayTerms` +
      `lineSourceLevel`. Net −126 LOC. Two things it leaves live.
      **The line numbers this entry used to carry were stale** and cost the next reader a search:
      `compute.go:61` was inside `buildVehicleInputs` and two of the four cited lines landed in doc
      comments. Cite a function name, not a line, for anything that will outlive one commit.
      **The per-band accumulation is deliberately not compensated**, while the per-subsegment sum
      above it is. That is not an oversight: the inner reduction runs over at most 3 Teilquelle
      heights × `NumBeiblattOctaveBands` terms, the fixed-length case
      `docs/policies/determinism.md` §3 exempts; the outer one grows with the model. The asymmetry
      is now stated on the kernel so it is not “fixed” by someone who reads only half of it.
- [ ] **Move the module contract into `framework` and register implementations.** The dispatch
      exists and the switch is gone; what is still CLI-side is the contract. A standard's four
      halves — its options (`run_options.go`), its extraction (`run_extract_*.go`), its compute
      (its own package) and its persistence (`run_persist.go`) — are bound in `runModuleTable`
      instead of in the module itself, so `standards.NewRegistry` still registers bare descriptors.
      This bullet and "move the run pipeline out of `app/cli`" below are one piece of work in two
      orders: move the per-standard halves into `internal/standards/modules`, and the contract
      follows them into `framework`.
      The output oracle stays what it is: `run_results_digest_test.go` runs every registered
      standard end to end twice and pins a SHA-256 over every file under
      `.noise/runs/<id>/results/`, plus the normalized `run-summary.json` and `provenance.json`,
      against `testdata/digest/<standard>.golden.json`. Only four fields are normalized away
      (`created_at`, `run_id`, `generated_at`, `tool_version`) and each must still be present, so
      the harness cannot quietly stop pinning something. **Do not regenerate those goldens during
      the move** — a diff there is the refactor changing output, not a snapshot needing an update.
      The acceptance fixtures do not cover this: they import the standards packages directly and
      never reach the CLI run path.
- [ ] **Move the run pipeline out of `app/cli`** into `internal/engine` (or `internal/app/run`) as
      `Run(ctx, store, req) (RunResult, error)`. Today `api/httpv1` reaches it by fork/exec'ing its
      own binary (`handler.go:408-478`, parsing exit code 2 back into a typed error) — fork/exec
      used as dependency inversion. Delete `newCLIProcessRunExecutor` once this lands.
- [x] **The in-process manifest read-modify-write is serialised.** (2026-09-19, #74)
      Two constraints are live. **The `Handler` mutex must stay a pointer**: `mux.HandleFunc` takes
      a method value, which copies the `Handler` once per route, so a `sync.Mutex` value becomes
      fourteen independent mutexes — with one, `go vet` reports "passes lock by value" for all 25
      receivers and the race test still fails. And **`POST /runs` is still open against the
      `aconiq run` child**, deliberately: closing it needs a file lock, `go.mod` has no locking
      dependency, and it would touch seven more CLI writers. It becomes the mutex's job once the
      run pipeline moves in-process.
      This entry named the wrong routes: `POST /import/osm` writes no manifest, `POST /runs` has
      no in-process `Save`, and the unlisted `DELETE /runs/{id}` is the third. And it missed that
      both writers derived the temp file from the destination, so every writer in every process
      shared one name — `writeFileAtomic` is the only half of this a cross-process writer reaches.
- [x] **The SoundPLAN import goes through `Store.SaveModel`.** (2026-09-19, #74)
      `SaveModel` takes variadic extra artifact refs, so the importer's report lands in the same
      manifest save and the three path parameters are gone — the caller seeded all three from
      `store.ModelArtifactPaths()` anyway. Two constraints are live. **The real cost of the second
      writer was atomicity, not duplication**: `cli.writeJSONFile` writes in place, so the model
      files were replaced atomically through the API and non-atomically through this importer.
      And **the import report stays in the importer** — it is not part of the model.
      `cli.writeJSONFile`'s other call sites were non-atomic too; that is closed below.
- [ ] **Generalise the engine.** `engine/runner.go:20,485` hard-codes `dummy/freefield`, so all ten
      real standards run single-threaded from the CLI, bypassing chunking and caching — which
      makes the "identical output regardless of worker count" guarantee vacuous for everything a
      user would actually run. Parameterise on a
      `Kernel func(ctx, []Receiver) ([]ReceiverResult, error)`.
- [x] **The shared chunk cache key names the resolved standard.** (2026-09-20, #75)
      `RunConfig.StandardKey` carries id, version and profile — three fields, because a joined
      string needs an escaping rule the first time an id contains the separator — and
      `chunkCacheFormatVersion` is at `v3` so the cold entries have a greppable reason.
      Two constraints are live. **`DeterminismTag` still must not be the key**: two runs of one
      calculation routinely carry different tags, so keying on it makes the shared cache miss
      wherever it should hit. And **`bench` has no standard to resolve** — it feeds synthetic
      sources through the hard-coded freefield kernel — so its three configs pass one constant.
      This entry had the right conclusion for the wrong mechanism. `aconiq bench`'s cold and warm
      runs do not share the cache "precisely" through the tag; the tag reaches no cache path at
      all. They share it because both pass the same `RunID` and `computeOrLoadChunk` consults the
      run-local cache first — which is also why `TestBenchGeneratesSummaryAndReusesCache` passes
      with a sabotaged warm key and cannot guard this.
- [x] **Ctrl-C stops a run, and the run says so.** (2026-10-06, #93) `cli.Execute` installs a
      signal context; every standard's run, `bench`, and the GeoPackage export and import take it,
      and every compute loop the run pipeline calls checks it once per receiver. An interrupted run
      is recorded `failed` with `run cancelled` in its log and no `results/`, and
      `TestEveryStandardStopsOnACancelledContext` pins that for all 13 standards. Five constraints
      are live. **A module entry point keeps its context-free signature and gains a `…Context`
      twin**; the plain one delegates with `context.Background()` so `wasmkernel`, the acceptance
      runners and the tests stay on it, and the run pipeline must call the twin — the registry-wide
      test fails the standard that does not. **The check reads no number**: every run digest is
      byte-identical to `main`. **Only the first signal is caught** — `interruptContext` drops
      its handler once it fires, so a second Ctrl-C kills whatever does not check, such as one
      Schall 03 receiver over a large scene. And **a cancelled run is `failed`, not a status of its
      own**, with exit code 1; the API's child gets SIGINT and `runInterruptGrace` (10 s) before the
      kill, so `closeRunInterruptedBy` now only meets children that ignored it. **A run stops at
      `stopBeforePersist` at the latest, never during persistence** — every module calls it
      between compute and persist, or a signal during the last receiver completes the run.
- [x] **The feeder-goroutine leak is closed** — by `ac33895`, not by the batch that ticked this.
      (2026-09-19) The live constraint is the one `computeChunks` now states in a comment: the
      feeder's `select` must watch `computeCtx`, not `ctx`, because production passes
      `context.Background()` and a guard on `ctx` never fires.
      Two beliefs this entry carried were wrong. **`errgroup` is not a dependency**, so its
      suggested remedy would have added one where the stdlib `sync.WaitGroup.Go` sufficed; and the
      leak was never at the lines it cited.
      Still missing here: **no test injects a non-cancel engine error**, because `RunConfig` has
      no error hook, so `collectChunkResults`' `firstErr` branch is unreachable from tests.
- [ ] Collapse the mechanical duplication — ~4 300 non-test LOC, about 9 % of the backend.
      Live constraint for anything touching `bub/road`: it aliases `cnossos/road`'s `RoadSource`,
      whose `Validate` accepts only the CNOSSOS categories, so BUB sources must be validated
      through `bubroad.ValidateSource`; the struct's JSON tag is `road_category` for both
      standards, while the CLI parameter stays `road_function_class`.
  - [x] **`buf/aircraft` is an alias package over `cnossos/aircraft`.** (2026-09-19, #73)
        Three constraints are live. **Keeping it digest-neutral is what bounds the saving to
        −657 LOC** rather than the −1 050 this entry promised: the descriptor with its seven
        divergent defaults, `BuiltinModelVersion`, the compliance boundary, `StandardData()`'s
        `preview-aircraft-mapping/` names and `LateralDirectivityDB = 1.0` all stay, so
        `model.go`, `indicators.go` and `standarddata.go` stay with them. Sharing them the way the
        bub pair does moves three goldens. **`standarddata.go` samples the model**, which is why
        seven helpers in `cnossos/aircraft` are now exported. And **the delegations return the
        callee's error unchanged**, under a `wrapcheck` suppression each: wrapping would double
        `compute receiver outputs:` and put a first prefix on two messages that had none.
        This entry claimed `compute.go` and `emission.go`; `export.go` was byte-identical too.
  - [ ] Finish the persist/hash generics. **The "11 `persist*RunOutputs` and 10 `hash*Outputs`
        clones" this entry used to describe are gone** — `persistReceiverRunOutputs[Output any]`
        and `hashReceiverOutputs[Output, Indicators any]` exist, and five per-standard functions are
        now thin adapters building a `receiverPersistPlan[T]` rather than clones. What is left
        outside them is three: `persistDummyRunOutputs`, `persistBEBExposureRunOutputs` and
        `hashBEBExposureOutputs`, each of which writes a different shape and may well be right as
        it stands. Decide that before generalising further.
  - [x] **`AirAbsorption` and `ClampDistance` have one home too.** (2026-09-19, #73)
        Two constraints are live. **The parenthesisation is test-pinned now**, by
        `TestAirAbsorptionDividesBeforeMultiplying`: `a * (d / 1000)` and `(a * d) / 1000` differ
        in the last ulp, and every per-module test compares at `1e-9` and would not notice. It
        uses variables, not constants, because untyped constant arithmetic folds at arbitrary
        precision. And **`schall03` keeps its own air term** (a band factor sits between the
        operands) while **`rls19/road` keeps its own geometric term** (the 2π convention of
        Eq. 12); only schall03's geometric term was lifted.
        Four counts in this entry were wrong. `airAbsorption` is in six of the **seven** files
        `GeometricDivergence` touched — `iso9613` has none — plus an uncounted seventh site in
        `rls19/road` reading a package constant, which is the real reason the signature takes two
        floats. The clamp has **eleven** call sites, not nine: four inlined, not two.
        `groundEffect`'s six copies all return the **same** field, so the stated reason to exclude
        it was false; it stays excluded because `acoustics` cannot import `standards/*`, which
        makes any shared version an identity wrapper.
  - [x] **`json.MarshalIndent` appears in exactly one place in non-test code.** (2026-09-19,
        #73) Two constraints are live. **`qa/golden.AssertJSONSnapshot` compares rather than
        writes**, and is what pins the indentation and trailing newline of 59 goldens — a run
        digest does not, because `digestPayload` re-encodes compact and key-sorted before hashing.
        **`api/httpv1.writeJSON`'s marshal-failure branch is intact** — canned body, status
        rewritten to 500 — and that body now carries its own newline.
        **This entry's framing was wrong**: there was never a `writeJSONFile` to consolidate into.
        `jsonio.Marshal` was already the encode step, and the writers around it differ on purpose
        — atomic rename against plain `WriteFile`, `domainerrors` against `fmt.Errorf`. The
        writers stay apart; `jsonio.go`'s package doc carries the reasoning.
  - [ ] Decide whether the eight hand-maintained provenance key lists should be derived from the
        descriptor instead. `iso9613` and `schall03` already pass `parameterNames()` /
        `provenanceParameterNames()`; the other eight carry a slice that must stay in step with the
        parameter schema by discipline alone. **This is not a refactor** — converging them changes
        _which_ `key_parameter.*` entries land in `provenance.json`, so it moves the digests and is
        a release decision under Priority 5's versioning rule.
  - [x] ~~Merge `extractCnossosAircraftSources` / `extractBUFAircraftSources`.~~ One
        `buildAircraftSource` serves both, and since the alias above the BUF path reuses the
        result rather than mapping it across — `toBUFAircraftSource` is gone. **This item's
        premise was wrong** while it stood: the source types really were distinct Go types, whose
        nested `AirportRef` and `MovementPeriod` were declared per package, so no conversion was
        possible. That is what the alias removed.
- [x] **`internal/results` no longer sits under the reporting tree.** (2026-10-05, #92) A pure
      move; the package name stayed `results`. The live constraint is that **two frontend parity
      tests reach its testdata by relative path** (`raster-bin.parity.test.ts`,
      `receiver-csv.parity.test.ts`), so moving it again breaks `fe-test`, not `go test`.
- [ ] Replace `context.Value` dependency injection (`app/cli/root.go:127-149`) with an explicit
      `app` struct.
- [ ] Give `domain/errors` real reach into the domain. It appears in 20 files, essentially all at
      the CLI/API boundary, so classification is retrofitted at the edge instead of carried from
      where the failure occurs. There are 690 inline `errors.New` strings in non-test code and zero
      package-level sentinels; add typed/sentinel errors for the recurring conditions and classify
      at the source. This is what makes the exit-code taxonomy testable (Priority 3).
- [x] **The export panics on a user-supplied CRS are errors.** (2026-09-19, #74)
      Three constraints are live. **The refusal sits at the export boundary, not at `init`**: what
      a project may contain is unchanged, so `init --crs EPSG:102100` and `run` still succeed and
      only the export says no. **A GeoKey value is `uint16` by the GeoTIFF specification**, so a
      larger code is unrepresentable rather than merely awkward to narrow, and the message names
      the format's limit. And **negative GeoPackage srs_ids are legal** — the header field is
      `int32` and `initGeoPackage` writes rows for -1 and 0 itself — so `srsIDBits` encodes two's
      complement where `mustUint32` used to panic on the very sentinel its neighbour registered.
      This entry knew about one panic; `mustUint32` had the same one, reachable because
      `export_formats.go:115` discards the error from its `Sscanf`, and its `//nolint:gosec`
      claimed a bounds check it only half did.
- [x] **Every GeoPackage geometry header carries the caller's SRS id.** (2026-09-20, #75)
      The bytes of `receivers.gpkg` and `contours.gpkg` move, so it carries a non-numeric
      `CHANGELOG.md` entry; no computed level does, so Priority 5's versioning rule does not bite.
      **This entry named the wrong functions.** `createReceiverTable` and `createContourTable`
      both take `srsID` and both write it into `gpkg_contents` and `gpkg_geometry_columns`
      correctly. The literal `0` was one level down, in `insertReceivers` and `insertContours`,
      which did not receive `srsID` at all — which is why it was a hardcoded literal rather than a
      mistyped variable.
      And **the pinning test only ever covered the receiver path**, never the contour path its
      name claimed. Both are covered now, and both halves were seen failing before the fix.
- [x] **The atomic file replacement has one home, and `app/cli` goes through it.** (2026-09-20,
      #75) `internal/atomicfile` holds what was `projectfs.writeFileAtomic`; both JSON
      writers call it, and no bytes changed.
      Two constraints are live. **This does not reopen the `json.MarshalIndent` decision** — that
      one kept the error taxonomies apart on purpose, and they stay apart; only the write moved,
      and `jsonio`'s package doc no longer claims the mechanism difference was deliberate. And
      **`atomicfile.WriteFile` does not create the parent directory**, because the mode it should
      carry is the caller's to decide; both callers still `MkdirAll` first.
      This entry said 17 call sites. There are **14**, all non-test — `cli.writeJSONFile` had no
      test of its own, which is part of how it stayed in place while its twin did not.
- [ ] **Validate the project CRS at `init`** against the 13 codes `geo.SupportedEPSGCodes`
      lists. It and `geo.IsSupportedEPSG` are still called from **no** non-test code. This is a
      product decision, not a bug fix: it would refuse projects that run end to end today whenever
      the import CRS matches.
      The mechanical half is closed (2026-09-20, #75). `report/export.parseEPSGCode` and
      `app/cli`'s two `Sscanf` copies now go through `geo.ParseCRS`, the one parser that
      validates, and return the error instead of answering `0`. Three constraints are live.
      **The refusal is at the export boundary**, so `init --crs garbage` and `run` still succeed.
      **An empty CRS stays legal and stays `0`** — it means no projection was declared — and so
      does a `WKT:` identifier. And **`app/cli` holds the reason on the context rather than
      raising it in the constructor**, because only the GeoPackage formats read an EPSG code.
- [x] **Every whole-buffer artifact writer replaces rather than overwrites.** (2026-10-05, #92)
      `terrain.tif` (both writers), the engine's chunk cache, `run-state.json` and
      `run-output.json`, both `run.log` rewrites, the run result JSON and rasters, and the bundle
      and report writers now go through `atomicfile.WriteFile`; `engine.writeChunk`'s clock-named
      temporary file is gone, and a test pins that concurrent writes to one shared chunk both
      succeed. Four constraints are live. **Replacement is atomic for readers, not durable** —
      `atomicfile` never fsyncs, so a power loss can still leave an empty or stale file. **A crash
      leaves `<base>.<random>.tmp` behind**, and only the run-local `chunks/` directory is swept.
      **A raster is two files**, each replaced whole, so a reader between the two renames of an
      overwrite pairs the new `.bin` with the old sidecar. And **an append opened on `run.log`
      before a rewrite lands on the replaced inode** — harmless while `appendRunLogNote` only
      touches dead runs.
      `cli.finalizeRun`'s `run.log` rewrite was a second in-place writer this list never named.
- [ ] **The streaming writers still write in place**: `reporting.writePDF` (a failed Typst
      compile leaves a partial PDF), `results.SaveReceiverTableCSV`, `cli.copyFileIfExists` and the
      three GeoPackage exports, which SQLite writes itself. They hold no buffer for
      `atomicfile.WriteFile`; they need a streaming temp-and-rename helper, for which
      `io/lglnimport/fetch.go` is the precedent (and the only writer that already syncs). Decide
      the fsync question for both helpers at the same time.
- [x] **The god files are split.** (2026-10-05, #92) `handler.go`, `openapi.go`, `report.go`,
      `compare.go`, `compare_raster.go`, `export.go`, `run_options.go` and `run_persist.go` (987 to
      1 446 lines) were split by route area, per-format writer and standard family, as pure moves:
      declaration inventories, test lists, the OpenAPI document and the report templates are
      byte-identical. No non-test file now exceeds 965 lines. One constraint is live: **an
      OpenAPI file must be named `openapi_<area>.go`**, a single lowercase segment, or it falls
      outside the `goconst` exclusion in `.golangci.yml` and the wire vocabulary comes back as
      findings.
- [x] **`cnossosIndustryParts` refuses a source type it has no geometry handler for.**
      (2026-09-19, #74) Decided: an error, not a silent drop. The live constraint is that
      **the arm is unreachable, and the two declarations that keep it so are the thing to watch** —
      the guard above the switch admits only a `source_type` the profile lists in
      `SupportedSourceTypes`, and cnossos-industry's single profile lists exactly the two the
      switch builds, which are also the only two `SourceType` constants the package defines. So
      the cost was never a live defect: it was that whoever adds a third type would otherwise get
      a successful run with every source of that type missing from the result.

## Priority 8 — Frontend correctness and rework

The shipped crashes and the correctness defects behind them are fixed (`be19871`, `e55e366`,
`ad47eaa`): the `calcArea` autosave data loss, the map being destroyed and rebuilt on every model
edit, three render-phase `setState` sites, the global Ctrl+Z hijacking text inputs, object URLs
revoked while still rendered, swallowed layer errors, `loadReceivers` bypassing the command stack,
`CommandStack` never unsubscribing, four module-scope message calls freezing labels at import time,
and the bundle budget, which is now measured in gzipped bytes against a real build (map chunk
314.3 KB gz against a 400 KB budget) and enforced in `frontend-ci.yml`. `gh-pages.yml` no longer
deploys to production Pages with no test gate. Unit tests went 112 → 132.

Three items on the old list turned out to rest on false premises and are recorded in `ad47eaa`
rather than here: the "receiver" case was not missing, `ValidationPanel` was an unfinished feature
rather than dead code and has been wired up, and "58 unused message keys" was 38, of which ~24 were
un-wired i18n whose English text is hardcoded in the pages — deleting those would have cemented an
English-only UI, so they were wired up instead.

A six-lens review (architecture, UX, visual system, map editing, a11y + i18n, code quality) rated the
frontend ≈ 4/10 overall. The foundations hold — oklch tokens, shadcn primitives, the command-stack
model store, paraglide plumbing, strict TypeScript and ESLint — and are kept. The product layer on
top does not close the loop: in API mode the drawn model never reaches the backend, results never
reach the map, geometry cannot be edited after creation, three visual dialects coexist across eight
pages, and ~50 strings bypass i18n. The rework below is ordered so that contracts land before
components and components before pages; a phase is not started until the one above it is green.

One belief this review corrected: `run.tsx` is not untested. `run.test.tsx` drives the setup dialog
through Radix in 15 tests and is the template for page tests. `results.tsx` and `export.tsx` have
none.

Decisions taken up front: the API-mode model contract is a new `POST /api/v1/model` (backend work is
in scope); the route structure changes to the target IA below; the German UI uses the Sie/impersonal
register and Fachbegriffe (Immissionsort, Schallquelle, Schallschirm/Lärmschutzwand, Norm).

### Phase A — Contracts and robustness

Landed; the gates below hold and every later phase builds on them:

- [x] `POST /api/v1/model` replaces the project model through `projectfs.Store.SaveModel`, the path
      `aconiq import` uses too (#21, hardened after review in the same PR). Refused models write
      nothing.
- [x] One `Backend` interface selected once; pages and hooks branch on `capabilities`, never on the
      mode, and every non-OK response goes through `api-error.ts` (#21).
- [x] "Save to project" in the header; `dirty` means "differs from the project", so imports and
      restored drafts start dirty, only a successful save clears it, and the run dialog refuses to
      start on unsaved changes (#21). The calculation area is not in the payload — see the
      Phase C item.
- [x] Runs poll by activity (2 s active, 15 s idle, never in browser mode); the run log polls while
      running and is invalidated from the runs list on completion (#21).
- [x] Browser-mode runs live in IndexedDB as one versioned document with a 20-run cap and quota
      eviction; the draft document is versioned too (#21).
- [x] A lost WebGL context recovers on its own; the "Map unavailable" panel has Retry (#21).
- [x] The E2E suite runs in WASM mode under `/Aconiq/` (`just fe-e2e`, `frontend-e2e` job) and
      carries the axe baseline (#21): WCAG A/AA clean on every route in `de` and
      `en`; `best-practice` findings are pinned per route in `KNOWN_VIOLATIONS` in both directions,
      so the list must be pruned as Phase B lands.

### Phase B — Design system foundation

Landed in #22; the gates below hold and the pages are built on them:

- [x] Semantic tokens `success`/`warning`/`info` (+ `-foreground`) beside `destructive`, with
      `tokens.test.ts` measuring every text/surface pair at ≥ 4.5:1 in both themes — dark
      `--destructive` was 2.1:1. IBM Plex is self-hosted; the type scale is six steps, 11–20 px,
      and `rounded-lg` is the largest radius, so `text-2xl`+ and `rounded-xl`+ emit no CSS by
      design (`docs/frontend-design-system.md`); `prefers-reduced-motion` collapses animation; the
      axe baseline also runs under `colorScheme: "dark"`.
- [x] The eleven missing shadcn primitives with a Toaster mounted once, and the shared
      `StatusBadge`, `Callout`, `PageHeader`/`SectionHeading`, `KeyValueList`, `EmptyState`,
      `MasterDetail`/`ListItem`, `CopyButton`/`CopyField`, `MapPanel` and the locale-aware
      `ui/format.ts`.
- [x] Every page and map panel sits on those components: no Tailwind palette class and no `dark:`
      patch is left outside `ui/components/`, the tab strips are `Tabs`, the checkbox and the
      boolean parameter are `Checkbox`/`Switch`, and `window.alert` is gone. The populated map
      workspace carries an `sr-only` `<h2>`, so `waitForPage` in `e2e/app.ts` holds for every
      route state. Still hardcoded: the "Map unavailable"/"Retry" strings in `map-view.tsx`,
      because `map-view.test.tsx` mocks the messages module to `""` — Phase E.
- [x] One `<main>`, a labelled `<nav>` with `aria-current`, a skip link, `<html lang>` from the
      locale, contiguous headings and one `useGlobalShortcut` hook with the text-entry guard.
      `KNOWN_VIOLATIONS` in `e2e/a11y.spec.ts` is empty on every route and stays two-way, so a
      best-practice regression fails the suite.

### Phase C — Information architecture and pages

The backend contracts this phase needs have landed, and the characterisation nets are in place
before the pages they protect are cut apart.

- [x] **The calculation area is a model feature.** `calc-area` is a fifth kind in the v1 GeoJSON
      schema — Polygon only, no `height_m`, at most one (`model.calc_area.duplicate` refuses a
      second) — so it travels through `POST /api/v1/model`, is reprojected by `NormalizeWithCRS`
      like everything else, and is honoured by `aconiq run` as well as by the API (#23).
      `buildReceiversFromPoints` takes the extent from it when present; `run.log`
      records `grid_extent=calc_area|source_extent`, and the over-cap refusal names which extent
      produced it, because a user can now trip the 250 000-receiver cap by drawing. **Padding still
      applies to the drawn area** — `browser-backend.ts` already pads it and `browser-parity.test.ts`
      pins the two kernels together, so suppressing it here would be a silent divergence; set
      `grid_padding_m` to 0 for the area exactly. `schema_version` stays 1: it has write sites and
      no reader, and `ToFeatureCollection` does not emit it.
- [x] **`GET /api/v1/model` and a model hash on `ProjectStatusResponse`** (#23). Both, because
      they answer different questions: the GET returns the content a reloaded workspace needs, with
      `?crs=` reusing `NormalizeWithCRS` in reverse (the frontend has no proj4). **The hash is a
      receipt, never recomputed by the client** — `POST /api/v1/model` returns the hash of what it
      wrote, the draft stores it, and startup compares two strings. A canonical form hashed on both
      sides would need the spec implemented twice over coordinates that do not survive a
      WGS84→25832→WGS84 round trip. The normalized file is byte-deterministic for identical content,
      which is what makes a file-bytes hash a content identity; `TestSaveModelIsByteDeterministic`
      pins it. The model hash is part of the SSE dedupe key, or the stream would serve a stale hash
      forever with every test still green.
- [x] **`DELETE /api/v1/runs/{id}`** plus `aconiq delete-run` (#23). Manifest first, then
      `os.OpenRoot` + `RemoveAll`, so a failed removal leaves orphan bytes rather than a manifest
      that lies. Refused with 409 while a run is still writing its directory. Export bundles are
      kept and reported in `retained_paths`: a bundle may already have been delivered. It answers
      200 with a body rather than 204, both so the UI can say the bundle was kept and because
      `http-backend.ts`'s request helper always parses JSON.
- [x] **One project-status builder** (#23), which also closed the three `context` fields that
      were emitted but absent from schemas declaring `additionalProperties: false`
      (`StandardDescriptor` — required, it has no `omitempty` — plus `RunSummary` and
      `LastRunStatus`). Phase F's premise is generating a strict client from this document, so it
      cannot start by fixing backend bugs.
- [x] **Characterisation nets before the splits** (#23): first tests
      for `results.tsx` and `export.tsx`, and coverage for `run.tsx`'s timeline and cascade. The
      cascade test asserts the _sequence_ of values a parameter field held, via a `MutationObserver`
      — a final-DOM assertion cannot catch an effect-based rewrite of the render-phase update,
      because `fireEvent` flushes effects before it returns. A locale key-parity test
      guards the ~40 key changes the rest of this phase makes; nothing in `src/` reads `de.json`,
      so a forgotten translation was previously invisible.

- [x] **The six defects those nets pinned are fixed.** The nets worked as intended: each fix was
      the expectation flip the comment promised. Three of them were wider than the entry said.
      The colon belonged to 18 `label_*` messages, not 19, and those messages are rendered _bare_
      in four more places than the one this file named — `import.tsx`'s `KeyValueList` terms,
      the map layer toggles (the legend read "Gebäude:"), and five headings and `<Label>`s in
      `run.tsx` — so stripping the colon from the message fixed all of them and only three sites
      needed one added back. `sheet.tsx` carried the same hardcoded English "Close" as
      `dialog.tsx`. And removing the false "PDF generation is planned" notice emptied its whole
      section, which went with it. The timeline is now an `<ol>` whose markers carry
      `role="img"` and a localised status name, with `aria-current="step"` on the active one; both
      test helpers read roles and accessible names instead of `animate-spin` and
      `parentElement.parentElement`. A new locale-parity assertion forbids a trailing colon on any
      `label_*` message in either catalogue, so the class cannot come back.

- [x] **The routes say what is selected** (#28). `/results` and `/export` each carry a bare index
      route and a `:runId` child holding the _same_ element — React Router keys no rendered route,
      so one instance spans the index and every run, and the detail pane's open tab survives a
      selection change; a parent/`<Outlet/>` split or a second `lazy()` would remount it. Four
      constraints the remaining pages inherit. An unresolvable id has **three** outcomes, not two
      — absent from the run list, present but not completed, or selectable — and "unknown" is
      decided on `data !== undefined`, so a deep link that lands before `useRuns` resolves shows
      the spinner rather than a warning at a good URL. A row that changes the URL takes
      `ListItem`'s `to`, not `onSelect`: a button has no href, no middle-click and no links rotor
      entry, and **no axe rule catches it**. The rail matches route patterns (`/results/:runId?`),
      never a pathname prefix, so it neither drops the highlight under `/results/<id>` nor lights
      a section on the not-found page. And retired paths get no redirect — `/map` falls through
      to a not-found page inside the shell (an `errorElement` replaces the layout, so
      `waitForPage` would hang on a missing `h1` instead of reporting the error), because a
      redirect keeps a missed migration working forever.
- [x] **Target IA, the pages half** (#29). `/` is one project page — get-started, validation
      summary, backend health, project facts — replacing a welcome page whose only live content
      was a project summary under three cards of static marketing copy and a status page carrying
      that same summary again. Three copies of `ProjectSummary` became one. `/welcome` and
      `/status` are gone with no redirects; sixteen keys went with them.
      **The page heading renders outside every query branch**, and a test asserts a contiguous
      outline across all twelve combinations of the two requests' states: `waitForPage` waits for
      a header `h1` _and_ an `h2`/`h3` inside `main`, so a heading inside a success branch would
      make a stopped backend hang every e2e spec on the route for the full Playwright timeout
      rather than fail legibly.
      `/model` mounts the map from the start, with the empty-model hint as a labelled region over
      it rather than instead of it — the screen telling the user to start a workspace was
      previously the one screen with no way to draw one. `ModeChip` names the backend in the
      header (decorative: an `aria-label` on a role-less element is what axe's
      `aria-prohibited-attr` flags), and `ModeGate` disables the export dialog's Generate button
      with a reason instead of hiding it. Settings is down to General and Connection, ids kept
      because `?category=` is a URL.
      Three things this turned up. **`ModeGate` uses `aria-disabled`, not `disabled`** — a
      disabled button takes no focus and fires no pointer events, so a tooltip over one never
      opens; the tests hover and Tab for real, because every DOM-shaped assertion passes while the
      tooltip is invisible. The same shape is still live in `undo-redo-bar.tsx:33-47`, though it
      costs far less there — **left open, listed under Phase D**.
      **`validateModel` must not be called from the UI**; `useModelValidation` passes the
      receivers and answers "empty" above the validator, so a fresh install no longer reads "1
      error" in hardcoded English. And **terra-draw tore down against a removed map**: React
      destroys a deleted subtree's effects parent-first, so `MapView`'s `map.remove()` ran before
      `useDraw`'s `draw.stop()` and threw `getSource` of undefined, which React surfaced as a
      crashed page on whatever route the user had just navigated to. Leaving `/model` for
      `/import` reproduced it every time; it was invisible only because the map never mounted on
      an empty model.
- [x] **Drawing worked nowhere, and now works** (#29). `useDraw` ran one level above the
      `MapContext` provider, so the map was always null, the terra-draw init effect
      early-returned, and a draw-tool click only moved React state. A `DrawProvider` rendered
      _inside_ `MapView` owns the instance, which makes the position structural. The test stubs
      the terra-draw library rather than the hook — mocking the hook is what hid this — and
      `map.test.tsx`'s `MapView` stub now renders its children inside a real context, so anything
      laid over the map is exercised at all.
- [x] **The workspace hydrates from the project, and the drawn area reaches it** (#26). Both
      halves together, because either alone loses the area on reload:
      `use-project-hydration.ts` sits in `RootLayout` beside `useAutosave`, gated on
      `runsAgainstSavedModel`, and `ModelPayload.calcArea` is required so the compiler
      enumerated the emit sites. Four constraints follow.
      **Exactly one writer may put a hash on a draft** — `useProjectSync.save()`, in the branch
      that has established the store did not move during the request. An autosave that carried
      the last save's receipt over newer edits would be restored _clean_ on the next start, a
      workspace silently claiming to be the project; hydration writes no draft at all, or it
      would overwrite the divergent one that must still be offered.
      **The id lives in `properties.id`, not the GeoJSON `id` member** —
      `ToFeatureCollection` writes it there and `projectfs` stores it that way, so a reader
      that consults only the member mints fresh UUIDs and the next save rewrites every id in
      the project. An area the user drew has no stored id, so one is derived at emit time from
      the ids already in the payload: nothing reserves `calc-area` in an imported file, and the
      backend refuses the whole model with `feature.id.duplicate` when two features share one.
      **A load is not a hydration** — `loadModel` sets `dirty` because its content comes from
      outside the project; hydrated content comes from it and lands through `hydrateModel`
      clean, or the unload guard arms on every reload and the autosave writes a hash-less draft
      of the project's own model two seconds later.
      **Startup must not act on a question it has not answered.** Child effects run before
      parent effects, so the draft offer is decided in the hydration store rather than in
      `DraftBanner`; an errored project status is not an answer of "no model", so it leaves the
      hook armed for a later refetch; and no route renders until the decision settles, because
      every route is editable and an edit made over the not-yet-hydrated store makes the next
      save replace the project with it.

- [x] **Placeholders and apologies are gone, and the hand-offs are commands.** The raster
      colour-ramp/probe block, the "Phase 24+" description, the run-to-run diff notice and the
      permanently disabled Cancel button are removed, and seven message keys retired with them.
      Five constraints follow.
      **`api/cli.ts` is the only place an `aconiq` command is spelled**, and it mirrors
      `export.go`'s flag surface: `EXPORT_FORMATS` is a `const` tuple, so a bad `--format` is a
      type error, and flags are emitted in the registration order `export.go` uses. It carries
      `--run-id`, `--format` and `--pdf` and nothing else — add a flag when a call site wants
      one, not before.
      **A blank `--run-id` is a correctness bug, not a formatting one.** `aconiq export`
      defaults that flag to the _latest_ run, so a command built from an unselected id acts on
      a different run than the one on screen. The builder substitutes a placeholder, and that
      fallback lives there rather than at each call site.
      **`ArtifactRef` carries no run id** — it is `id`, `kind`, `path`, `created_at` — so
      anything building a `--run-id` command out of an artifact needs the run threaded to it.
      `RasterArtifactCard` takes one from `RasterTab`.
      **Every kind `export.go` appends an `ArtifactRef` for needs a row in
      `EXPORT_KIND_LABELS`, added with it.** The PDF half of the old entry had already landed
      in `759d119`; the live instances were `export.report_typst` and
      `export.assessment_16bimschv_json`, both now labelled. `kindMeta`'s raw-string fallback
      stays as the guard for the next one, not as a design. Two CLI hand-offs were false rather
      than merely prose: `/results` and `/export` sent the user to the CLI while `/run` starts
      runs in both modes and the export header already carries a New Export button. Both empty
      states now point at the UI that does the work.
      **`map/color-ramp.ts` was deliberately kept although it had zero importers and 0 % coverage**,
      because "Results on the map" below named `NOISE_LEVEL_RAMP`. That instruction has expired:
      `result-layers.tsx` imports it, so the module is now reached by the code rather than only by
      a promise in this file.
- [x] **Split run/results/export** (#30). `pages/run.tsx` is a route module
      again and its parts live in `src/run/`, with `useRunSetupSelection` and `useRunFromRoute`
      carrying the cascade and the URL→run rule. Six constraints follow.
      **Not `pages/run/` as this file asked for**: `pages/map.tsx` already answers this the
      other way, and keeping the route module where it was made the move reviewable as a move.
      **The parameter seeding stays render-phase** — an effect paints the fields empty for one
      commit, which `run.test.tsx`'s `MutationObserver` pins as `["999", "25"]`.
      **`useRunFromRoute` takes eligibility as a parameter** because `/results` resolves against
      completed runs and `/export` against every run; the run page's own first-visible fallback
      stayed inline rather than share a name with a rule that refuses exactly that.
      **A standard's name is a name, and its evidence qualifier is derived from
      `evidence_tier`** — never from a second table keyed by id, which is the parallel signal
      `AGENTS.md` forbids and which `STANDARD_LABELS` had already demonstrated by being keyed on
      a _parameter_ name and never matching anything. `useStandardLabel` resolves the tier for
      the sites that hold only a `RunSummary`.
      **Parameter labels are derived, not translated.** The RLS-19 vehicle classes get the
      terminology the catalogue already carries; everything else keeps the backend's own name,
      humanised. Composing German across all 98 would have invented `Gleisrauheitsklasse` for a
      published norm — Phase E owns that. The raw name stays on screen, because it is what
      `--param` takes.
      **`PERSISTED_STATE_VERSION` stayed at 1, against what this file called mandatory.**
      `decodePersisted` throws on an unknown version and `loadState` swallows that into
      `initialState()`, so the bump buys nothing upward — `decodeState` already reads field by
      field — and downward it discards the user's runs. `runHighWaterMark` is additive, raised
      in `setRun`, and its `max(stored ids)` fallback is exact for every document written before
      it, because nothing could delete a run then.
      **A confirmed destructive action must say where focus goes.** Radix restores it to the
      trigger, which these actions delete; no axe rule covers landing on `<body>`, and the
      run-delete case only settles after the mutation does, so it is answered in an effect
      rather than in `onCloseAutoFocus`.
      Still open from the review: the frontend's list of registered standard ids
      (`standards-meta.ts`) is a copy, because the Go registry composes its ids inside each
      module's `Descriptor()` and no file names them all. A standards manifest generated from
      the registry and read by both targets would make the drift a test failure instead of a raw
      id on screen.
- [x] **The receiver table is a window, and it says how big the table is**
      (#33). `ReceiversTab` moved to `src/results/receiver-table.tsx` and
      mounts only the rows near the viewport. Five constraints stay live; each is argued where
      it is enforced.
      **The window is spacer `<tr>`s, never absolute positioning** — absolutely positioned rows
      force `display: flex` onto every `<tr>`, and the `scope="col"` and `aria-sort` on the
      headers then describe a grid that no longer exists. `/results` is `NONE` in
      `e2e/a11y.spec.ts`, and that list is checked in both directions.
      **`aria-rowcount` and `aria-rowindex` travel with the rows**, or the table announces its
      window as its size.
      **The scroll element needs a resolved `max-height` of its own.** `overflow-auto` bounds
      nothing; without it the div grows to the spacer rows, `virtual-core` reads that back as
      the viewport, and every row mounts. The ancestor in `pages/results.tsx` is what scrolled,
      and the virtualizer does not watch it.
      **`virtual-core` measures with `offsetWidth`/`offsetHeight`, not `getBoundingClientRect`**,
      which jsdom answers with 0 — where no rows mount at all. The viewport stub in
      `results.test.tsx` is load-bearing for 12 other assertions.
      **The sort collator keeps the default options.** `numeric: true` would put "R2" before
      "R10", which is a behaviour change owed its own commit and its own test.
      The "~100k" spread ceiling this file used to assert is not a constant: a spread takes one
      stack slot per argument, so where it gives out depends on what the caller already spent —
      125 000 survives in bare node and throws under vitest. `results/summarise.ts` counts in
      one loop and has no ceiling.
- [x] **Import page** (#34). The wizard reads the whole v1 schema, adds to the
      workspace or replaces it, and its three flows live in `src/import/` beside the route module.
      Four constraints are still live.
      **Skipping, not re-minting, is what makes a re-import idempotent**, over one id namespace
      spanning features and receivers, because `validateProjectModel` checks them as one. A merge
      that changes nothing pushes no command, or an import that did nothing would clear the redo
      stack.
      **Add needs no confirmation and Replace does**: Add is a single undo, Replace resets the
      command stack. An empty workspace gets one button and neither question.
      **The done step revalidates the merged model** rather than filtering the preview's report by
      the landed ids — a skip can resolve the finding it is filtered by. The preview names a
      feature id without linking it, because nothing is in the store until Add or Replace is
      chosen.
      **`model.empty` is answered above the validator**, whose message is hardcoded English. A file
      holding only a calculation area runs no validator at all, and still counts as one object to
      import: `countModelObjects` is the only definition of that count.
- [x] **One receiver CSV, Go's spelling, pinned across the tree boundary.** `encoding/csv` is
      canonical — comma, LF, a trailing newline on every record including the last, minimal
      quoting — and `frontend/src/model/receiver-csv.ts` mirrors it for both the page download and
      the stored browser artifact. Three live constraints follow.
      **Go's `unicode.IsSpace` is not JavaScript's `\s`**: Go includes U+0085 and excludes U+FEFF,
      `\s` does the opposite, so the leading-whitespace quoting rule needs an explicit character
      class in TS and the fixture carries all three leading characters to prove it.
      **`strconv.FormatFloat(v,'f',-1,64)` and `String(v)` share their digits but not their
      presentation** — JS switches to an exponent past 1e21 and below 1e-6 and prints `-0` as `0`,
      so the TS formatter expands and special-cases; 199 894 doubles built from raw bit patterns
      agreed on every one.
      **A fixture whose point is its bytes must be exempt from EOL normalization** — the
      `csv-parity` directory carries `.gitattributes` with `* -text`, or git would rewrite the CR
      the self-test exists to check. That directory is the second golden directory read from the
      frontend tree; `docs/testing/golden-tests.md` no longer calls `testdata/parity/` the only one.
      `PERSISTED_STATE_VERSION` was deliberately not bumped: that guard refuses a document the code
      cannot read, and re-spelling one downloadable does not justify discarding a user's model and
      twenty runs. Runs already in IndexedDB keep their old bytes; both spellings parse.
- [x] **`ParameterDefinition` carries a unit**, as a short SI-style symbol from a `framework`
      constant, required through `cloneParameterSchema` or it vanishes in profile resolution, and
      published on `GET /api/v1/standards` and in the OpenAPI document. 75 of the 117 parameters
      carry one; 42 are genuinely dimensionless. `standards-meta.ts` must therefore read `unit`
      from the API rather than being born with a table of its own — the drift test this entry used
      to ask for is unnecessary if the mirror is never written.
      Two constraints: the suffix conventions cover most names but **not the RLS-19 traffic
      counts**, which carry `1/h` from their descriptions and not from `traffic_day_pkw`, so the
      suffix drift test says in its own comment that it cannot see them. And `c0_met` is **not**
      dimensionless as this file previously implied — `MeteorologicalCorrection` feeds C0 into
      `10^(-0.1·C_met)`, so it carries dB per ISO 9613-2 Eq. 22.
- [x] **`aconiq import --soundplan` emits a `calc-area` feature.** An imported project's auto-grid
      now matches the original's extent: the run log says `grid_extent=calc_area`. The z ordinate
      is dropped from the ring and kept as `soundplan_base_elevation_m`, following what the
      building appender already does. Closure is decided in **2D**, deliberately: the import
      report's `IsClosed` compares x, y _and_ z, so a footprint that closes in plan but differs in
      elevation would otherwise gain a zero-length closing segment.
- [x] **The model's `calc-area` wins the raster comparison; the import report is the fallback**
      (#32). `calc_area_source` records which area was chosen and `calc_area_role`
      what it did there — the GM-metadata path places receivers from the grid's own origin and
      consults the area only for the row direction, so `model` there does not mean "the model's area
      placed these".
      **An agreement tolerance is now possible and still unset.** It was blocked while the map
      save path moved geometry further than the grid resolution — any threshold below 5 m fired on
      a save that changed nothing, any above it hid a real edit. Priority 1.6 closed that; the save
      path now moves a vertex by nanometres, so a tolerance can be chosen on what a real edit looks
      like rather than around a defect. The comparison warns on the vertex
      count after normalising closure and records `calc_area_bounds_delta` with its unit, which is
      the project CRS's axis unit and not always metres.
      **`ACONIQ_SOUNDPLAN_FIXTURES` is what makes the licensed-fixture suite visible** — without it
      `TestCompareSoundPlanReceivers` and the SoundPLAN import tests skip and the run still reports
      green.

### Phase D — Map workspace

- [x] **A `disabled` Button under a Radix tooltip is the live constraint, not an open item.**
      (2026-09-19) — ticked as what it always was: a recorded constraint, not work. It is enforced
      in the code today (`map/draw-toolbar.tsx:113,137`, `map/undo-redo-bar.tsx:65,86`), so an open
      box here only ever misread as a pending fix.
      Every control on the map that refuses an action now uses `aria-disabled` plus a
      click handler that swallows activation — `ui/mode-gate.tsx` carries the argument,
      `map/draw-toolbar.tsx` and `map/undo-redo-bar.tsx` both use it. `disabled` puts
      `disabled:pointer-events-none` on the button and takes it out of the focus order, so a
      tooltip whose trigger is one never opens, by mouse or keyboard, in exactly the state it
      describes. Two corrections the undo/redo fix produced, worth keeping for the next control:
      the `aria-label` and the tooltip being byte-identical is what made that instance harmless,
      so severity has to be read off the tooltip's own text rather than off the shape; and jsdom
      computes no Tailwind stylesheet, so a `hover` + `findByRole("tooltip")` assertion passes
      over a real `disabled` button too — `aria-disabled` and Tab-reachability are what catch the
      regression (`map/draw-toolbar.test.tsx`, `map/undo-redo-bar.test.tsx`).
- [x] **The stale `soundplan_base_elevation_m` comments are corrected** (#51). Two sites claimed a
      save from the map drops the property, which `calcAreaToGeoJSON`'s passthrough ended:
      `calcAreaFromModel` and the `without base elevation` case in `compare_raster_test.go`.
      Two live constraints, and the second is why this took a second pass.
      **An absent property records no provenance.** The first correction asserted that an absent
      value meant a _drawn_ area — trading one over-claim for another, since an ordinary GeoJSON
      import carries the property only if its source did. Absence says that no base elevation was
      recorded and nothing more; 0 is the right reading either way.
      **This entry's own claim that the reread "came back empty" was false**, and review caught what
      a grep over non-test files did not: the test comment repeated the same stale sentence. The
      passthrough also carries a rule worth keeping — a carried `properties.id` is rewritten to the
      id `resolveCalcAreaID` settled on, because `featureID` reads `properties.id` before the
      GeoJSON `id` member and a stale one would recreate the `feature.id.duplicate` the resolution
      just stepped past.
- [x] **The selected feature is marked, and `FeaturePopup` is gone** (#50). Two constraints it
      leaves live: the highlight is a `feature-state` and never a model property, because the map
      is a projection of the model and a highlight that reached the store would be an input to a
      run; and it is written from `ModelLayers` alone, because `featuresToSourceGroups` splits the
      features into three sources by kind and only that component knows which one an id is drawn
      from — a state written against the wrong source paints nothing and reports no error. The
      docked editor is now the one click surface, and it shows a feature's properties as form
      fields rather than as an HTML string built by concatenation from values an import supplied.
- [x] **Geometry editing** (#56): the selected feature is fed into select mode and reshaped back
      into the model (`map/use-geometry-edit.ts`). Five constraints it leaves live. **A reshape is
      not a _draw_ finish** — `use-draw.ts`'s finish handler resets the mode to "static" and removes
      the feature, which in select mode would disarm the tool and delete the feature being reshaped
      — but the event is still the end of a gesture, and the only one that says so: terra-draw
      leaves a dropped feature selected, so `deselect` arrives once for a whole run of drags.
      Select-mode `finish` is therefore forwarded to the edit owner and is the per-drag commit and
      seal boundary. **Two commit triggers, chosen by the store's CRS**: in `DISPLAY_CRS` the
      inverse is the identity so every `change` commits, while over a metric model the latest
      geometry is held and projected once per drag — otherwise a drag costs one
      `POST /api/v1/transform` per mousemove. **The merge keeps the newest `execute` and the oldest
      `undo`** (`model/command-stack.ts`), because the geometry commands capture `previous` before
      they run. **Terra-draw's copy is its own**: an undo or any other outside write leaves it
      stale, so a session re-arms when the store's geometry object is no longer the one it wrote,
      and on `DrawApi.instanceEpoch`, because a basemap switch rebuilds the instance and empties its
      store. **One inverse transform, two callers** (`map/use-inverse-projection.ts`), so the map
      still has exactly one place where a coordinate travels into the model; it is newest-wins, and
      that is safe here only because terra-draw's geometry is cumulative. Left out: `Multi*`
      geometry is refused rather than silently reduced to its first ring, and a metric reshape whose
      projection fails is reported by the feature snapping back rather than by a notice.
- [x] **Editor completeness**: the array-valued `schall03_operations` and `schall03_track_features`
      are still reported by count and not edited, so a rail model's Zugarten still have to be
      written into the model file by hand. That is a decision rather than a gap: a form for them is
      a second model editor, and half of one is how an Fz composition silently loses a vehicle.
      `schall03_track_features` carries coordinates in its properties besides, which puts it in
      `PROPERTY_GEOMETRIES` — browser mode cannot move those and refuses a model that carries one
      outright — so an editor for it would be filling in a model that half the app cannot run.
      (2026-09-19) — ticked as a decision taken, not a gap closed. The choice is pinned by the
      comment at `map/feature-editor.test.tsx:1300`; an open box implied an editor was still owed.
- [x] **The receiver's Gebietskategorie** (#52). The receiver panel writes
      `bimschv16_area_category`, the first of `categoryFromFeature`'s five tries, so a value set
      here outranks an older spelling the same receiver still carries;
      `model/bimschv16.test.ts` pins the four values, their labels and the key against
      `assessment.go`. Absent is not a default but `ExportEnvelope.Skipped`, and a select shows a
      stored spelling its vocabulary does not list rather than blanking it.
- [x] **The field tables, and the three rules they encode** (#50). The help under a field says what
      an _absent_ value means, and that answer is per property rather than per panel — "the run's
      default applies" is true for the RLS-19 road properties and false for every Parkplatz and
      Schall 03 one, where absent means either a refusal or a named reference row. The vocabularies
      and property names the editor writes are pinned against the Go extractors by
      `model/schall03.test.ts` and `wasm/parking-vocabulary.test.ts`; those pins are the only thing
      that catches a name drifting here, because a misspelled property is no type error anywhere —
      it is simply written, saved and never read. And a field's own bounds are enforced before the
      write, not by the `min`/`max` attributes, which mark an input invalid and let the value
      through: `step` is the stepper increment and never a constraint, so a whole-number field says
      so explicitly.
      `sourceType` is derived from the geometry, with the correction offered explicitly rather than
      applied on open — deriving alone would have left an imported contradiction visible and
      unrepairable, and a silent write would dirty a project for a panel that was only looked at.
- [x] **Results on the map, as receiver levels** (#55). `ResultLayers` draws the newest
      completed run's receiver table from `NOISE_LEVEL_RAMP`. Four constraints follow.
      `newRunSummary` writes `project_crs` and `compute_crs` (provenance's own keys, which browser
      mode already wrote), because provenance is not an `ArtifactRef` and the API never serves it;
      the 13 digest goldens carry both, so a further summary key moves them again.
      The ramp is a decibel ramp and only paints a table whose `unit` says decibels: `beb-exposure`
      writes `"mixed"` and puts dwelling and person counts in `indicator_order`.
      The row→map link is offered only for an id the model store holds — `auto-grid` receiver ids
      are the run's own and `ArrivalParams`/`FeatureEditor` find nothing under them — and is a real
      `<a>`, never a button that navigates, which no axe rule would catch.
      No style in `basemap.ts` declares `glyphs`, so a future label layer needs one added first.
- [x] **Results on the map: the raster** (#60). Four constraints stay live. MapLibre 5 has no
      `raster-color` and no `["raster-value"]`, so the ramp is applied cell by cell and
      `map/raster-canvas.ts` is the only file that touches a 2D context. It is the one layer
      inserted with a `beforeId` and re-asserted with `moveLayer`, because it arrives after
      `ModelLayers` has run. The band is resolved by name, never by index — the picker's names are
      the receiver table's and the bands are the sidecar's. And `MAX_RASTER_DIMENSION` is a
      correctness cap, not a performance one, needed because only API mode caps its receivers.
- [x] **Results on the map: the contours** (#61). The blocker was never the layer:
      `GenerateContours` had one caller, so browser mode wrote no contour at all. The geometry is
      now `internal/report/contour`, below the CLI, the kernel and `httpv1` the way
      `geo/crstransform` is, and `window.aconiq.contours` and `GET /api/v1/runs/{id}/contours` both
      answer from `contour.FromRaster`. Three constraints stay live. The kernel **cannot** import
      `internal/report/export` — its GeoPackage writer pulls eight `modernc.org/sqlite` packages
      into a 4.4 MB WASM binary — which is why the geometry had to move out rather than be
      re-exported from there. `FromRaster` refuses a CRS with no EPSG code where
      `cli.contoursInWGS84` passes one through, and the split is deliberate: a file opened in QGIS
      is a different risk from a layer this app draws under its own legend. And labels remain out
      structurally, not by omission — no style in `basemap.ts` declares `glyphs`, and adding one
      means adding it to `OFFLINE_STYLE`, which exists to survive without a network.
- [x] **The map→table direction** (2026-09-19). `INTERACTIVE_LAYERS` splits into `MODEL_LAYERS` and
      `RESULT_LAYERS`, queried in that order, and `/results` honours a `receiver` param the way
      `/model` honours its three. Four constraints stay live.
      A model feature under the pointer wins and opens the editor; the result circle is reported
      through its **own** callback, so the two paths cannot be confused at the call site. Model
      receivers reach the table through a real `<a>` in the editor instead, offered only for an id
      that run's table holds.
      **`ResultLayers` reports the run it drew** (`onRunDrawn`), because `requestedRunId` is `null`
      for a reader who did not arrive from a results row while the map still draws the newest
      completed run — resolving it again on the map page would be a second answer to which run is
      on screen.
      **An arrival is a run and an id, never a bare id**: `RunResultDetail` is not remounted when
      the run-list selection changes, and two runs of one scenario share receiver ids.
      **The mark is `aria-current` and paint only** — `ROW_HEIGHT_PX` and `ROW_CLASS`'s `h-[29px]`
      are one fact spelled twice, and a mark that touched the box would make the virtualizer
      mismeasure. **The arrival must not be decided before the table loads**: `useReceiverTable`
      answers `undefined` first, and recording "not in this table" from that is permanent.
- [ ] **A deleted run takes its export artifact refs with it.** `dropRunArtifacts`
      (`io/projectfs/deleterun.go`) removes every ref belonging to the run and reports the
      `export.`-prefixed paths as `retained_paths` — the bytes survive, the manifest entries do
      not. That is deliberate and predates the format artifacts, but it now means a GeoTIFF the map
      could read becomes unreachable the moment its run is deleted, because an `ArtifactRef` id is
      the only handle `GET /api/v1/artifacts/{id}/content` takes. Decide whether a delivered
      bundle should keep addressable refs; do not change it as a side effect of the map work.
      (2026-09-19) — still open, and re-checked rather than inherited: the claim holds exactly.
      `dropRunArtifacts` never appends a matching ref to `kept`, export or not, and
      `handleArtifactContent` scans `proj.Artifacts` for the id with no path or kind fallback, so
      the 404 is certain. One correction to the wording above: **the test is on `ref.Kind`, not on
      the path** — `exportArtifactKindPrefix` is deliberate, because `aconiq export --out` writes
      bundles anywhere and a path test would recognise only the ones that landed in the default
      directory. The affected kinds are the six `export.format_*` ones.
- [x] **An OSM import saves, and the geometry check answers the same in every CRS**
      (2026-09-20, #76). Four constraints stay live; the reasoning is in that PR's commit message.
      **`orientation`'s tolerance is relative, and must stay relative.** It compared a cross product
      — an area, so the coordinate unit squared — against a fixed `1e-9`, which made one footprint
      self-intersecting in EPSG:4326 and simple in EPSG:25832. A wrong "collinear" falls through to
      `onSegment`, a bounding-box test sound only for a genuinely collinear triple, so the error is
      not a near miss: 219 of 631 buildings in a Berlin extract, none of them self-intersecting.
      **A ring's self-intersection is an error and a line's is a warning**, because a ring's winding
      is read by point-in-polygon and the screening crossing counts and a line's is read by nothing.
      A road drawn as one way that touches itself is a roundabout — 45 of 2397 ways in that extract.
      **An assumed height must say so.** `osmimport` answers `defaultBuildingHeightM` for an
      untagged building and marks the feature `height_source: "assumed"`, as it does for the
      barriers it had been defaulting to 2 m silently. **Absence of that property records no
      provenance**, not "read from OSM" — `soundplan_base_elevation_m`'s lesson. `modelgeojson` is
      unchanged and still refuses `height_m == nil`; the assumption belongs to the importer.
      **This entry's own earlier diagnosis was wrong twice**, and both errors changed the fix:
      `validate.ts` had no geometry section rather than a laxer one, and `building.height.required`
      agreed across both validators but was never reached because the normalizer invented a height
      first. Read a claim about the two validators disagreeing as unproven until measured.
- [x] **`osmimport` names itself, and an upstream failure says which one it was**
      (2026-09-20, #76). Three constraints stay live.
      **The User-Agent is load-bearing, not politeness.** overpass-api.de answers Go's default
      `Go-http-client/1.1` with 406. go-overpass exposes no header hook, so the wrapping happens
      inside `Fetch` over the `overpass.HTTPClient` it already takes — not at the call sites, since
      neither the handler nor the CLI passes a client.
      **`details.upstream_status` is what separates the three causes.** A blocked agent, a rate
      limit and an outage have three different remedies and used to arrive as one sentence.
      **The 502 branch has no integration test and should not grow one cheaply**: reaching it needs
      an httptest server standing in for Overpass, and `validateOverpassEndpoint` admits neither
      `127.0.0.1` nor `http`. The mapping is a pure function so it can be tested without weakening
      the allowlist. Still open: the CLI classifies the failure `KindUserInput`, which decides the
      exit code, and a 504 from a third party is not the user's input.
- [x] **A raster byte write that hits quota is retried, and browser mode sweeps the byte records
      nothing names** (2026-09-19). Shipped together: the retry's intermediate state — bytes stored
      under a document that does not yet name them — is what the sweep reclaims. Both files are
      `src/api/browser-storage.ts` and `src/api/browser-backend.ts`; `src/wasm/` holds only the
      kernel. Four constraints stay live.
      **`loadState` returns `{ state, origin }`.** Without it "store unavailable", "document
      corrupt" and "nothing stored" are indistinguishable and all can carry an empty run list, so
      "do not sweep when the document was unreadable" is not expressible. A module-scope flag is
      the wrong shape: it is only right until the next load, so the sweep would read the origin of
      _some_ load rather than of the one whose run list it is about to delete against.
      **The sweep runs under `withStoreLock` and before its body**, because the retry leaves the
      orphan state inside that body; a sweep afterwards reclaims the raster just stored. Safe only
      because `withStoreLock` is never nested.
      **No Web Locks, no sweep.** The unlocked fallback is survivable for the writes themselves —
      `reloadState()` keeps sequential cross-tab writes from dropping each other — but not for the
      sweep: the latch is per module, so another tab's in-flight bytes look like orphans. A lost
      write can be repeated; a deleted raster cannot.
      **The eviction stands when the byte retry fails after it committed**, unlike `persistRun`'s
      rollback: it took the victim's raster with it in the same transaction.
- [x] **CRS and basemap** (#53). The constraints it leaves live. The tile URL is a per-browser
      localStorage override (`map/tile-source.ts`, edited in Connection settings), so `basemap.ts`
      builds its styles on demand — one captured at import time would ignore the override — and a
      change takes effect on the _next_ map build. A tile failure falls back to `OFFLINE_STYLE` by
      **rebuilding** the map, not by `map.setStyle`: `ModelLayers` syncs on data and not on
      `styledata`, so swapping the style in place drops every model layer until the next edit. A
      rebuild must therefore carry the viewport, which `map-view.tsx` reads off the dying instance
      in its cleanup because the workspace page computes `center`/`zoom` once, and it must carry
      `layerVisibility`, which `ModelLayers` reapplies after adding the layers because a re-added
      layer comes back at its specification's visibility. And a tile failure must never reach
      `mapError` or the WebGL kill switch — that panel unmounts the canvas, and a failed tile is
      not a failed map, the same distinction a lost context already relies on. Only an `error`
      naming the basemap source counts; a failing model source is a model problem an offline
      basemap would hide.
      No proj4 was added and projection stays `aconiq.transform`'s, so the frontend cannot place a
      model where `aconiq run` would not — including the one direction that writes,
      `use-draw-projection.ts`'s inverse 4326 → `store.crs` transform on the draw-finish path. That
      path is the single deliberate exception to "a projection _of_ the model, never a source _for_
      it"; anything else on the map side that wants to write a coordinate is a second exception and
      needs arguing for. Drawing is gated on `backend.capabilities.canReprojectForDisplay`, not on
      the store's CRS — keep new gates on the capability, or a model the map can project will be
      refused for being metric.
- [x] **Map options in Settings** (#80). Two constraints stay live.
      **`resetLayerVisibility` is load-bearing now that the layer toggles persist**: hiding a group
      used to survive only until a refresh, and the Karte settings tab is the only way back. It
      resets to `{}` and never to a record of `true`s, so each group keeps taking its own
      `defaultVisible` instead of a third copy of the defaults living in the store.
      **The stored result indicator is a preference resolved on read, never a seed.** Which bands
      exist is a property of a run's receiver table, which has not arrived when the value is read,
      so `map-preferences.ts` does not validate it and `ResultLayers` resolves it against the table
      it actually has — seeding component state from it in an effect would strand a run on a band
      its table lacks.
- [x] **Keyboard path** (#54). `NewFeatureDialog` takes typed coordinates when it is opened with no
      drawn geometry, and `map/feature-list.tsx` lists features and receivers as Tab-reachable
      controls that set the page's `editingFeatureId`. Two constraints stay live. **The typed
      numbers are read as the store's own CRS and written into the store untouched, and no transform
      may be added to that path** — that is why it is no second exception to "a projection _of_ the
      model, never a source _for_ it"; `use-draw-projection.ts` needs its inverse only because
      terra-draw emits 4326 whatever the model holds. And the coordinate control must **not** take
      the `drawingDisabled` gate the drawing tools take: every reason that gate fires is a reason
      terra-draw's 4326 output could not be moved into the model's CRS, and on such a model typing is
      the only way left to add a feature.

### Phase E — i18n and German

- [x] **A validation finding is a code and its parameters** (#66). `ValidationIssueParams` in
      `model/types.ts` is the vocabulary and `ValidationIssue` a union over it. Four constraints
      stay live.
      **`model/validation-message.ts` is the only place a finding becomes a sentence**, and it is a
      `switch`, not a table keyed by code: TypeScript narrows `issue.params` per branch where an
      index into a `Record` cannot without a cast, and the exhaustive `switch` makes an added code a
      compile error rather than a blank row on screen.
      **`${kind}.id.duplicate` is two spelled-out codes**, not one with a `kind` parameter — the
      kind is a noun inside the sentence, and a language that declines it cannot take it as a
      parameter.
      **Parameters are rendered unformatted.** They are property keys (`traffic_day_lkw1`), enum
      members and the joined vocabularies a reader has to type back, which is Phase C's rule that
      the raw name stays on screen because it is what `--param` takes.
      **A German key missing from the catalogue is invisible to the compiler** — it falls back to
      English and renders — so `validation-message.test.ts` asserts that no code's two locales agree.
- [x] **Counts select their own plural** (#66). Fourteen messages declare `count: plural`; the four
      hand-rolled conventions are gone. Three constraints stay live.
      **`locale-parity.test.ts` reads `patterns()`, every string a message can render.** A variant
      is an array of objects, so the old "no blank message" check failed on one outright and the
      placeholder check passed _vacuously_ — its helper returned `[]` for a non-string, which is
      silent agreement rather than agreement. Placeholders are compared as the union across
      variants, because a locale may drop the number from one arm while the compiled function still
      takes the same parameters.
      **Every variant needs an `other` arm**, now asserted: without one, a plural category the
      catalogue did not list renders empty, and the blank check cannot see it because every arm that
      _is_ declared is fine.
      **`e2e/app.ts`'s `message()` throws on a variant** rather than casting one to `string`, which
      would hand a spec `[object Object]` and fail it far from the cause.
- [x] **The language switch stops reloading the page** (#66). `src/locale.ts` passes `reload: false`
      and carries the subscription React needs. One belief this corrected: **there was never a
      `location.reload()` in `src/`**, which is what this file used to say — paraglide's `setLocale`
      defaults `reload: true`, so a grep for the call reports the item done. Four constraints stay
      live.
      **`App` keys `RouterProvider` on the locale, and the remount is the mechanism rather than a
      workaround.** A context reaches only its own consumers and the modules calling `m` consume
      nothing, while `RouterProvider` renders its routes through a memo on router state, so a plain
      re-render from above stops there. The remount costs component state inside the routes — the
      map instance, an open dialog, the scroll position — and nothing above them: the model and its
      command stack are at module scope, the query cache sits above the key, the URL is the router's.
      **`src/locale.ts` is not in `src/i18n/`.** That directory is paraglide's output — gitignored,
      wiped and rewritten by `compile:i18n`, and excluded from eslint — so hand-written code placed
      there vanishes on the next compile.
      **`<html lang>` moves with the switch**, because `main.tsx` only ever set it at startup and no
      axe rule fires on a `lang` that is merely wrong. `ui/format.ts` needs nothing: its `Intl`
      formatters are built inside the functions, so numbers and dates follow on their own.
      **jsdom cannot prove a reload did not happen** — its `location` is non-configurable and
      `reload()` is a console notice, not an exception. `src/locale.test.tsx` asserts the argument
      through `overwriteSetLocale`; `e2e/smoke.spec.ts` asserts the absence, with a `window` marker a
      reload would wipe.
- [x] **The two paraglide option sites are held in lockstep** (#66). `src/paraglide-options.test.ts`
      holds `scripts/compile-i18n.mjs` and `vite.config.ts` to the same `project`, `outdir` and
      `strategy`. It reads both files as text, because `vite.config.ts` pulls the plugin graph into
      the test environment and `compile-i18n.mjs` spawns a compiler on import; a regex that stops
      matching fails the test rather than comparing nothing.
- [x] The last English strings moved into the catalogue, and `react/jsx-no-literals` now guards
      `src/pages`, `src/map` and `src/ui` (#67). Two constraints stay live. **A message must not be
      read at module scope** — `mapError` carries a `MapErrorKind` and the render resolves it,
      because the language switch no longer reloads the page. **`noStrings` stays off**: with it on
      the rule also polices every string-valued prop, which outnumbers the prose by two orders of
      magnitude. Two beliefs this file carried were wrong: `map-view.test.tsx` had fourteen English
      assertions, not sixteen, and the rule reported two nodes, not 41 — Phase B had closed the
      rest.
- [x] German terminology and register pass over 57 messages: `Empfänger` → `Immissionsort`,
      `Schallquelle`, `Schallschirm`, and `Standard` split into `Norm` and `Vorgabe` (#67). Three
      constraints stay live. **`label_experimental_opt_in` says "Gerüst-Modul", not "Gerüst-Norm"**
      — the German must not assert what the evidence tier denies. **`Lärmschutzwand` and
      `Hindernis` are reserved for the Schall 03 rail-wall fields**; the model kind is
      `Schallschirm` everywhere else. **The established acoustic compounds (`Flächenquelle`,
      `Punktquelle`) are not shortenings of `Schallquelle`** and stay. The counts this file used to
      quote were stale, and the register was informal in four strings, not three —
      `msg_api_endpoint_help` was missed by a grep for du-forms, as the others were.
- [ ] **The backend's own findings are still English.** `ui/save-status.tsx` renders
      `APIValidationIssue.message` from `POST /api/v1/model`, and
      `backend/internal/geo/modelgeojson/types.go` carries the same message-only shape the frontend
      just left: `Code`, `Message`, `FeatureID` and no parameters. Giving it `{code, params}` means
      ~28 more codes, a change to the API schema and the OpenAPI document, and a second catalogue
      block — about 7 of those codes overlap the frontend's, and the messages differ even there
      ("Building requires height_m" against "building feature requires height_m"), so the two
      vocabularies are a partial mirror rather than one list.
- [x] **The run dialog stopped speaking two languages, and a unit stopped being part of a name**
      (#84). `ui/components/unit-input.tsx` puts the unit on the control; `run/parameter-meta.ts`
      gained `parameterLabel` and `parameterDescription`, `run/standards-meta.ts`
      `getStandardDescription` — all keyed on the id or the name the backend already publishes, so
      `framework.ParameterDefinition` did not have to grow a field. Five constraints stay live.
      **The gate is on the standard, not the parameter**: a module is catalogued whole — label,
      sentence and the descriptor's own paragraph — or not at all, because a per-parameter fallback
      leaves `cnossos-road` half German and half English. **The German terms are written down, not
      composed**: composing them token by token invents words like `Gleisrauheitsklasse`, so the
      three normative modules carry 33 hand-written labels that need a reviewer who can defend
      them. **`sharedDescription`'s membership is an explicit set**, not a `traffic_`/`speed_`
      prefix, so a later parameter that is not a per-source default gets a missing sentence rather
      than a wrong one. **The unit vocabulary is the backend's**: `standards/units.ts` names the
      five symbols the map's own model fields need, and `units.test.ts` reads `framework.Unit*` and
      refuses a sixth spelling. **`parameter-description.test.ts` reads the Go tables**, so a
      parameter added to a normative module without German is a red test, not a silent English
      line. Still open: the ten scaffold modules render the backend's English throughout — whole,
      which is the point. Closing that means coining German for modules that are not the norms they
      name, or the standards manifest generated from the Go registry that Phase C left open.
- [x] No message spells a plural in parentheses; `locale-parity.test.ts` checks every locale and
      every variant arm (#67). One constraint stays live: **`status_validation_warnings` was
      deleted, not pluralised**, because `msg_validation_warning_count` already said "2 warnings"
      with a rule — reach for that one.

### Phase F — Tests, types and the kernel boundary

- [x] The hooks and the run assembly are tested (#68). Three constraints stay live.
      **Two seams, two files**: `hooks.test.ts` mocks `./backend`, which its polling cases need
      because a `fetch` stub cannot say `capabilities.kind === "browser"`; `hooks.http.test.ts`
      stubs `fetch` and lets the real HTTP layer run underneath, which is what puts the URL, the
      headers and the envelope under assertion. Write the next hook test into the file whose seam
      it needs.
      **The `startRun` golden test asserts the assembly, not the numbers** — those come from the
      stub. The parity suites already compare numbers, and a flat 50/40 agrees with every column,
      so swapping the raster's two bands passed both suites until this test existed.
      **What is left is out of jsdom's reach**: `map-view.tsx` is MapLibre lifecycle, so the
      rebuild fix in `ad47eaa` still has no test, and `src/wasm` is the browser loader, since every
      test reaches the kernel through `kernel-node.ts`. Both belong in `frontend/e2e/`.
      The floors are **not** in `fe-ci` — they live in `frontend/vitest.config.ts` and are applied
      by an advisory `frontend-coverage` job, because a coverage regression must not be able to fail
      a required check. The numbers and the ratchet are in `docs/testing/coverage.md`.
- [x] **The four vendored shadcn components with no importers are deleted** (2026-09-19).
      `table.tsx`, `resizable.tsx`, `scroll-area.tsx`, `textarea.tsx`, and with them
      `@radix-ui/react-scroll-area` and `react-resizable-panels`. The decision this file asked for
      was delete or keep as design-system stock, and it is delete: stock nothing has reached for is
      a second answer to what a table looks like here, waiting to disagree with the first.
      The honest gaps named beside this entry are unchanged: `src/wasm` (the browser-side kernel
      loader — `kernel-node.ts` is what the parity suites exercise) and `src/layouts`.
- [x] `src/api/schema.ts` is generated from `aconiq openapi`, and `just fe-api-check` fails on
      drift (#68). Three constraints stay live.
      **`client.ts` is not the generated file** — it stays hand-written as the façade, aliasing the
      generated schemas under the names the app already imported. Three things there cannot come
      from the document, each marked: the two model endpoints, whose GeoJSON body it declares as a
      bare `object`; the artifact-content payloads `ReceiverTable` and `RasterMetadata`, which are
      files a run writes rather than schemas the API declares; and `apiHeaders`, which is transport.
      **`src/api/schema.ts` has one writer.** It is excluded from eslint and from treefmt's
      prettier, or two formatters over one generated file would make `fe-api-check` report an API
      change on every run. It is _not_ excluded from coverage — it compiles to nothing.
      **The spec is generated on the fly and never stored**, and `openapi-typescript` is pinned
      exactly with `defaultNonNullable` off; `frontend/scripts/generate-api-client.mjs` says why at
      each decision. `/api/v1/import/terrain` has generated types now and still no caller.
- [x] **"Gehe zu" moves the camera, and the whole review queue is walkable** (#79). Three
      constraints stay live. **A focus is not a selection**: everything that names a feature the
      reader cannot see builds a `FocusRequest`, and `handleFeatureClick` deliberately does not —
      the same click arms terra-draw, so a camera flight would slide the vertex handles out from
      under the drag that follows. **The camera reads the display model and holds its request until
      `display.status` is `ready`**, which is the only way `?select=` into a metric project can
      work. **The review flag is a model property, never the validation report** — a report computed
      over the store, fed into layers drawn from the display model, would make the map a source
      _for_ the model. `useModelValidation` is now a process-wide memo: four callers, one
      validation.
- [x] **An imported source's acoustics can be signed off** (#81). Three
      constraints stay live. **The sign-off is a second property, `source_acoustics_reviewed`, not a
      flip of the import's flag** — the flag records what OSM gave us and a run stamps it into
      provenance, so overwriting it would erase the only evidence the acoustics were guessed. **An
      event handler must not derive a queue from the `report` of the render it was built in**: it
      answers the question the reader asked one edit ago, which is why `modelValidation` exists
      beside the hook. **A feature id is not a key into the store** — `feature.id.duplicate` is a
      finding the validator raises rather than a state the store refuses, so `updateFeatures`
      addresses positions. `@maplibre/maplibre-gl-style-spec` is now an explicit devDependency and
      `map/layers.test.ts` runs the review filter through MapLibre's own evaluator; every other
      data-driven filter and paint expression in `layers.ts` can be tested the same way.
- [ ] **The frontend validator is a second code list, and it has drifted once already.**
      (2026-09-20) `model/validate.ts` and `geo/modelgeojson/validate.go` are two hand-maintained
      vocabularies with no generator between them — `schema.ts` types `ValidationIssue.code` as an
      open `string`, so nothing reconciles them — and the gap cost an OSM import the preview called
      clean and the save refused. The self-intersection half is closed by a **port**
      (`model/self-intersection.ts`), which is the same shape of answer that went stale the first
      time. The standing fix is the rule `AGENTS.md` already states for `transform` and `contours`:
      export validation from the WASM kernel so both targets read one severity table, in Go. It
      needs `POST /api/v1/validate` as well, because http mode has no other route to it, and a
      decision about running it per keystroke over the network rather than in-process. Still absent
      from `validate.ts` meanwhile: finite coordinates on features, ring closure, and minimum vertex
      counts.
- [x] **The WASM kernel runs off the main thread** (#82). A module
      Worker behind an RPC client, time-sized progress chunks, cancellation by terminating
      the worker. Three constraints stay live for anything built on it. A progress channel has to
      be measured against the _expensive_ scene: chunking by a fixed receiver count reported every
      few milliseconds on open field and only every twenty seconds with buildings in the model, so
      the kernel times its chunks and the client reports 0 of n before it dispatches at all.
      Terminating is the only
      mechanism there is, not the cheapest: the compute runs synchronously inside the Promise
      executor, so the worker's event loop is pinned and a cancel _message_ could never be
      dequeued in time. And a Go `js.Func` cannot throw — a panic out of one ends the module and
      every later call answers "Go program has already exited" — which is why the synchronous
      exports rethrow from a JavaScript frame.
- [x] **The RLS-19 road scene is derived once per run, and the obstacle searches are pruned**
      (#82). No golden moved, and no distance cutoff was added: every prune skips
      only work that provably contributes zero. That bound is the constraint to keep — an
      approximate cutoff is a normative decision, not an optimisation.
- [x] **An RLS-19 grid run is ~9.8x faster, and no golden moved** (#85). Three constraints stay
      live for anyone extending it. **Bit-identity here is structural**: there is no reduction
      across receivers in RLS-19, so a split changes no floating-point operand and the merge is a
      concatenation by chunk index — do not weaken that into "the partition is deterministic".
      **The browser must shard by window, not by slice**: `TerrainAtGridCenter` derives the
      grid's one ground elevation from the centroid of the receiver list it is handed, so a
      Worker sent only its own receivers computes over different ground, silently
      (`TestShardsAgreeOnTheGridCentreElevation`). **Three cadences are separate numbers**: the
      kernel's progress chunk size is adaptive on elapsed time, the worker's `postMessage`
      throttle is a wire-rate limiter, and `internal/partition` is pure in two integers and must
      never see a clock. Also closes line 1116's complaint that the worker-count guarantee was
      vacuous for every standard a user would actually run.
- [x] **The run dialog states the receiver count before the run** (#85). The grid
      arithmetic is shared with `receiverGridDescriptor` rather than duplicated, and must stay
      that way: a preview computed by a second copy would go on quoting a number the run had
      stopped producing. The kernel refuses a grid over `geo.MaxGridReceivers` — the CLI's cap,
      in the CLI's words — before expanding it. The _time_ estimate is the kernel probe of #99.
- [ ] Move RLS-19 extraction, OSM mapping and the standards descriptor into the Go WASM kernel so
      `browser-backend.ts` shrinks to run bookkeeping + storage. Only the extraction is left: the
      threading is done, and the standards descriptor already comes from the kernel's `standards`
      export.
- [ ] Store one IndexedDB record per run instead of one document — `persist` in
      `browser-backend.ts` structured-clones every stored run (receiver tables, CSV, export HTML)
      on each write. The raster bytes are already out of that document, under an `artifact-bytes:`
      key each (`browser-storage.ts`), because they were the one part large enough to make the
      re-clone matter; that is one key space for one payload, not the split this item asks for, and
      the eviction, cap and clear paths each have to forget those records by hand today.
- [x] **What the reflection model admits: decided, against the standard's text** (#85).
      All three candidates for pruning the ~307 Spiegelschallquellen per (Teilstück, receiver)
      pair are rejected, and each rejection is a belief this work proved wrong rather than a
      preference — do not re-propose one without new text.
      **Occlusion test:** not licensed. Nr. 3.5.5 gives an obstruction a finite `D_z` and Nr. 3.6
      treats Spiegelschallquellen "wie Originalschallquellen", so discarding a blocked path
      under-predicts, where every declared deviation over-predicts.
      **Distance or energy cutoff:** byte-exactness needs Δ ≈ 160–170 dB and the divergence
      spread across a 2 km model is ~34 dB, so an exact cutoff prunes nothing, ever, on this
      model; any useful Δ moves assessed levels with no text behind it.
      **First-order only:** contradicts "Es sind Reflexionen erster und zweiter Ordnung zu
      berücksichtigen", and `EvidenceTier` is per descriptor, so it would make one standard ID
      emit both normative and non-normative levels.
      Line 2076's doctrine therefore stands unamended.
- [ ] **Inhibit distance-scaled coarsening where the Faustregel's precondition fails.** The
      `segment_length_mode` parameter landed and `distance_scaled` is selectable, stamped through
      provenance and declared in `docs/conformance/rls19-konformitaetserklaerung.md`. What it does
      not yet do is check the precondition it rests on. The Anmerkung to Nr. 3.2 states
      `l_i ≤ s_i / 2` "bei freier Schallausbreitung über ebenem Boden", and the implementation
      applies it to every source line alike — a road in a building's plan-shadow is coarsened
      exactly as a freely visible one is. Inhibiting the coarsening inside a barrier/building
      plan-shadow and across a Bild-14 active/inactive boundary is cheap against
      `Scene.barrierGrid` and `reflectors.grid`, and it is the condition for this mode ever
      becoming the default. Until it exists the mode stays opt-in.
- [x] **A mirrored path drops its own reflectors by integer class** (#102). Every wall owner
      gets a class (the index of its first wall) and every barrier the class of the reflector
      sharing its ID, resolved once in `prepareScene` (`reflectorField.bindBarriers`), so
      `dropExcludedBarriers` compares two `int32`s per candidate instead of string IDs — ~4x
      faster in isolation, 35 ns against 149 ns per mirrored path. `TestReflectorClassesDropWhatIDsDrop`
      holds it to the string compare it replaced. On the Linden calc-area in fixed mode it cut
      CPU from 66 098 s to 62 193 s (−5.9 %; `dropExcludedBarriers` 4.5 % → 0.8 % of the profile),
      and `receivers.csv` came out byte-identical to `main`'s in fixed and in `distance_scaled`
      mode. One constraint stays live: a field's paths can only be shielded against the barrier
      set it was bound to.
      **The sign pre-test this file proposed for `geo.SegmentIntersection` was built, shown exact
      and measured slower**: 6.1 ns a call against 3.3 ns, because the CPU overlaps the two
      divisions and does not overlap the branches that skip them; deferring the second division
      alone gains nothing either. It is not in the tree. Do not re-propose it as an arithmetic
      saving.
- [ ] **What is left of a building-dense RLS-19 run is the mirrored paths' crossing test.** With
      the reflection search running from the receiver's side and the barrier fan in place, a
      fixed-mode Linden receiver spends ~70 % of its CPU shielding mirrored paths and ~30 % in
      the remaining search. The fan's candidates are already the crossed buildings. The edge test
      itself is now branch-free and reads the scene's `geo.RayEdges` layout, and on arm64 it runs
      a NEON kernel (#148): two edges per instruction, no fused instruction, held to the pure-Go
      loop bit for bit by `FuzzNearestEdgeCrossingMatchesReference`. On the small synthetic city
      that cut `geo.nearestEdgeCrossing` from 16.9 % to 12.5 % of the CPU and the run's user time
      by 5.4 % (pprof and user time over ten alternating rounds on an M5 Pro; wall time was not
      measurable under the machine's load). Two exact levers are left. Fewer facade edges tested
      per candidate: any prune there must keep `LineStringIntersectsSegment`'s nearest-crossing
      answer, edge index included. Or an AVX2 kernel on amd64, measured before it is written.
      Two constraints from the NEON kernel stay live. **`rayEdgeT`, `SegmentIntersection` and
      `SegmentCrossingWithin` round every product on its own** (`float64(...)`), on every
      architecture: `LineStringIntersectsSegment` and `SegmentCrossingWithin` promise
      `SegmentIntersection`'s bits, and a kernel that must not fuse holds all three to that
      (`TestRayCrossingsRoundEachProduct`). **The pure-Go loop, `nearestEdgeCrossingGo`, stays**
      as the amd64 and wasm path and as the reference a kernel is fuzzed against. One more
      constraint stays live: the receiver-side search is bit-identical to the source-side one on
      every scene compared, but it can _add_ a second-order path the old search's fixed-margin
      source-side prune dropped by rounding (source millimetres off a facade's line, second wall
      far away) — see "The one way it can differ" in `reflections_receiver.go`. A mismatch of
      that shape against `reflections_reference_test.go` is that, not a regression.
- [ ] **The receiver-side reflection table is not bounded.** It holds one entry per wall pair a
      receiver can see, 40 bytes each, per worker for the worker's lifetime (`road.Walker`). The
      pair count grows faster than the facade count — ~1 M (~40 MB) on Linden's 8 083 facades —
      so a larger extract costs proportionally more per worker, times the worker count, and
      nothing caps it. A cap needs a fallback that stays exact: the source-side search for a
      receiver over the limit, or a table built and consumed in second-wall slices.
- [x] **The Linden scene can be profiled through the real binary** (#96). `aconiq run --cpuprofile`
      and `--memprofile` write pprof profiles, on a failed or cancelled run too, and
      `just repro-linden DIR` reruns the scene from `SOURCE_PROJECT` or a fresh OSM import (which
      has no calc-area). Measure every change to the per-pair cost against it.
- [ ] **Regenerate `city-levels-full.golden.json` on amd64.** RLS-19's leg shielding (#154) moved
      the synthetic city's levels; `city-levels.golden.json` was rewritten from `go-ci`'s amd64 log,
      but the full city's golden is opt-in (`ACONIQ_EXHAUSTIVE_REFLECTION_CHECK=1`), runs in no CI
      job, and still holds the old levels. Rewrite it in the linux/amd64 container with
      `ACONIQ_REWRITE_SOURCE_SIDE_GOLDENS=1 UPDATE_GOLDEN=1`; until then that test fails when run.
- [x] **A grid run sends its receivers as a descriptor, not as JSON objects** (#106). The
      request carries `grid: {origin_x, origin_y, resolution_m, width, height, height_m}` and
      `rls19RoadGrid` answers with indicators only; the receiver-list path stays as the reference
      the tests hold it to. Three constraints stay live. **The two expansions must agree to the
      bit**: the kernel (`wasmkernel.ReceiverGrid.Receivers`) and the browser
      (`@/model/receiver-grid`) both compute `origin + index * resolution_m` with each operation
      rounded on its own — Go needs the `float64(...)` conversion, because it fuses the
      multiply-add on arm64, and `TestGridReceiversAreUnfused` holds a witness where the two
      differ. **The grid is expanded once, before the terrain** (`PrepareComputeRequest`), so the
      centroid elevation and every shard read the identical list. **Ids are `padStart`'s**,
      `R10000` included. The persisted receiver table is still materialised at persist time; making
      it lazy would change the stored run format.
- [x] **FMA fusion is caught in CI** (#107). The `go-arm64` job runs `just test-arm64` on
      `ubuntu-24.04-arm`: the whole suite, with only the comparisons against goldens that hold
      amd64's bits left out (run digests, `city-levels.golden.json`) — the two-run agreement and
      the rest of those tests still run. It is not a required
      check. Two constraints stay live. **A new golden that holds one machine's bits goes behind
      `golden.SkipAMD64Bits`**, or it fails the job; everything else must state a fact that holds
      on any architecture. **`GOAMD64=v3` is not a substitute**: Go 1.26 fuses only `x*y + z`
      there, where arm64 also fuses the subtracting and negated forms and runs different math
      assembly.
- [x] **An arm64 build computes the same CI-safe levels as amd64** (#108). The 0.3 dB was no
      rounding drift: fused multiply-adds moved inputs by one ulp across three knife edges that
      round-coordinate scenes sit on exactly — a collinear rubber band, a specular point on a
      facade end, and a two-bounce path through an outer corner (which was spurious on amd64 too,
      +0.317 dB on the parity fixture). Each decision now carries a tolerance:
      `geo.HullCollinearToleranceM` (1 µm, vertical) and `reflectionEndToleranceM` (0.1 µm),
      the second also refusing coincident bounce points. Two constraints stay live.
      **`reflectionEndToleranceM` must stay inside the receiver-side wedge budget**, which it
      uses half of (see its comment). **A golden that holds amd64's bits is regenerated in a
      linux/amd64 container**, never on arm64; the container reproduces `main`'s goldens,
      digests included. Release binaries still fuse on arm64, so the last bits differ there.
- [ ] **Decide whether arm64 release binaries fuse multiply-adds.** Measured on an M5 Pro with
      go1.26.9, the same commit built twice, eight clean alternating rounds. **Speed:** fusion
      is worth 1.5 % geomean on the RLS-19 benchmarks, 3.6 % on the small and 5.4 % on the full
      synthetic city, and 3.4 % on `acoustics.EnergySum` (all p ≤ 0.01). It is worth 0–3 % on
      the `geo` queries. `aconiq run` of Schall 03 and ISO 9613-2 shows no difference inside
      its ±10 % noise. **Bits:** turning fusion off buys less than it seems to. Fused or not,
      arm64's levels differ from amd64's by at most 4e-14 dB. Unfused arm64 still misses
      amd64's run digests for 8 of 13 standards (12 when fused), rls19-road and schall03 among
      them. The likely cause, not isolated, is that `math.Log`, `Hypot` and `Exp` run different
      code on the two architectures: assembly on amd64. Unfused, five digests match amd64's:
      iso9613, dummy-freefield, cnossos-industry and bub-industry, plus beb-exposure, which
      matches fused as well. The small synthetic city's levels match too. **Switch:** the only whole-build switch is
      `-gcflags=all=-d=fmahash=qn`, a compiler debug flag with no compatibility promise. It
      leaves 8 of 710 fused instructions, `math`'s `exp_arm64.s`. Keeping the default is
      faster. Turning it off is no route to bit-identical binaries across architectures,
      should that become a requirement.
- [x] **Schall 03 writes progress, Schall 03 and ISO 9613-2 stop inside a receiver, and the
      frontend listens to `/api/v1/events`** (#102). Three constraints stay live.
      **Schall 03 logs through `runLog` as it goes**, not into a buffer appended afterwards, so
      progress lines land after the lines that precede them and a failed run keeps what it had
      logged.
      **The checks read no number.** They are non-blocking receives on `ctx.Done()` — per 10 m
      subsegment in the normative Schall 03 chain, per source in its preview chain, per path in
      ISO 9613-2 — and a stop abandons the receiver before its sums become a level.
      **The stream is read with `fetch`, not `EventSource`** (`api/event-stream.ts`), so the API
      token travels as a header and never in the URL. One stream is shared by every `useRuns`
      (`api/project-events.ts`), and polling stays the fallback: the runs list drops to the idle
      rate only while the stream carries every active run.
- [ ] **Stream run logs, the last thing about a running run that is still polled.** The run
      log is fetched every second while its run runs (`useRunLog`), because `/api/v1/events`
      has no event for it: one needs a cursor — the lines after an offset — or each event would
      resend the whole log. Decide its shape before building it.
- [ ] **Make the run-time estimate (#99) honest on a dense scene.**
      `rls19-road`, `iso9613` and `schall03` (both chains) implement `runestimate.Kernel`; the
      latter two walk receivers on one goroutine and are priced on one worker, so what follows
      is RLS-19's alone. The parallel efficiency (0.8 point, 0.55 slow end) is a constant,
      not a measurement of the machine, and a hybrid laptop sits near the slow end. On Linden in
      fixed mode a 3 s budget times ~10 pairs whose cost is heavy-tailed, so the band rests on
      `minUnitCV` rather than on observed spread — sampling pairs stratified by source distance,
      or a longer budget when the first receiver is slow, would narrow it. A Schall 03
      normative unit is one whole line-source walk, whose cost spans orders of magnitude between
      a short stub and a long line; the same stratification would narrow its band too. Both
      levers need the Linden scene to measure against.
- [ ] **Paint a coarse raster first, then refine.** Compute at 4x the chosen spacing (a sixteenth
      of the receivers), show it, then compute the full grid and replace it. The final numbers are
      the ordinary computation, unchanged. Align the coarse grid to the fine one — same origin,
      spacing an exact multiple — so every coarse receiver _is_ a fine-grid receiver and the
      refine pass can reuse them. The coarse pass must never persist as a run, or must be marked
      provisional: a half-resolution raster that later reads as a finished run in the run list is
      the failure to design against.
- [ ] **Give browser mode a chunk cache.** Native has a two-tier content-hashed one
      (`engine/runner.go`); the browser has none, so changing one traffic parameter recomputes
      every receiver. The same content hash works against IndexedDB, and the chunk the pool hands a Worker is the chunk to key on.
      It needs its own object store (`DB_VERSION = 2`, upgrade path) plus an eviction policy and a
      quota check: a cache that fills the origin's quota and then fails every write is worse than
      no cache.
- [ ] **A perf gate, once the engine is generalised.** `just bench` exists; what does not is CI
      comparing it against the merge base with `benchstat`. Gate hard on `allocs/op` and `B/op` —
      exactly reproducible on a shared runner, and the signal the allocation work moved — and
      report-only on `sec/op`, which will flap. Do not check in a baseline file; it goes stale and
      encodes one runner's speed. `aconiq bench` cannot grade RLS-19 until Priority 7's
      "generalise the engine" lands, because it hard-codes `dummy-freefield`.
- [ ] `SplitLineIntoSegments` is O(segments x vertices) even now that it is hoisted out of the
      receiver loop: `interpolateAlongPolyline`/`interpolateZAlongPolyline` re-walk the polyline
      from vertex 0 for every sub-segment. A single-walk rewrite is O(segments + vertices) but
      changes float accumulation order, so it needs its own golden review rather than folding into
      a performance change.

### Order and gates

**`just fe-ci` no longer needs the public internet.** `frontend/project.inlang/settings.json` used
to load both inlang plugins from `cdn.jsdelivr.net`, and `paraglide-js compile` treats a failed
plugin import as a warning: it wrote an **empty** message catalogue and exited 0, after which
everything downstream read as catastrophe — ~2 200 eslint findings and ~325 test failures, all of
them `m.<key>` resolution noise — with nothing pointing at the cause. Both remedies this file named
were taken: the plugins are pinned npm devDependencies loaded off disk, and `compile:i18n` runs
`frontend/scripts/compile-i18n.mjs`, which refuses a `PluginImportError` by name and then counts
what was written against the base locale's catalogue. The count is the load-bearing check — it does
not care why the catalogue came out short. Two live details: a local module path resolves against
the project directory's **parent**, so the settings read `./node_modules/...` and not
`../node_modules/...`, and the compiler's three options still have to match `paraglideVitePlugin`
in `vite.config.ts` by hand.

B before C; D and E can run in parallel with C once B is green. The coverage floor is now live
(84% of statements, floors in `frontend/vitest.config.ts`, ledger in `docs/testing/coverage.md`),
so every refit from here is measured — advisory, so it reports rather than blocks. Each phase ends
with `just fe-ci` and `just fe-e2e` green, which includes the axe baseline on every route in `de`
and `en`.

## Priority 9 — Documentation truth

`AGENTS.md` and `README.md` are rewritten and every structural claim in them was checked against
the repository (`1257365`). `AGENTS.md` now defers all status to this file, carries a 29-row
package table and every CLI command `root.go` registers, and describes the standards modules by evidence tier rather
than as peers. The "all linters enabled" claim is gone from `AGENTS.md` and from
`docs/policies/formatting.md`, which also carried it — `README.md` never did.

- [ ] **Bump `GOLANGCI_LINT_VERSION` past the `exhaustruct` rename, and absorb it.** `lint` and
      `lint-fix` now gate on `check-tools.sh --quiet lint`, so a binary off the pin refuses to run
      rather than inventing findings — but the pin is still v2.12.2, and the second half of this
      item could not ship with the first. **golangci-lint v2 errors on a linter name it does not
      know**, so `exhaustruct_v5` cannot be added to the disable list until the binary that reads
      the config recognises it; adding it early breaks `just lint` for everyone, CI included.
      Bump the pin, add the line in the same commit, and re-measure: `default: all` means the
      enabled set is the binary's, so a minor bump can enable more than the one renamed linter, and
      `docs/lint-triage.md`'s counts are all from v2.12.2. The rename itself is the third of its
      kind here, after `wsl` → `wsl_v5` and `gomodguard` → `gomodguard_v2`.

- [ ] Promote the security scanners that only exist in a developer's `.trunk/`. That directory is
      gitignored and was never tracked, so it is one machine's tooling, not a second lint stack in
      the repository — "drop trunk" would change nothing here. What it does hold is `osv-scanner`,
      `trivy`, `trufflehog`, `checkov`, `gokart` and `actionlint`: exactly the coverage CI lacks,
      and the frontend's npm dependencies are scanned by nothing at all. Wire them into CI, as
      their own workflow, so the coverage belongs to the repository.

---

# Gate 3 — Feature roadmap

Everything below was already on the roadmap and remains open. It is deliberately behind Gates 1
and 2: a nicer Gutachten template does not help if the level in it is 23 dB low.

**The gate is about the work, not about where a line sits in this file.** Priority 10 carried two
items that belonged above it and were worked on 2026-09-19 for that reason: "A_bar is identically
zero in every ISO 9613-2 run" was a Gate 1 numeric defect in a normative module — a whole term of
Gl. 4 missing — and the shared-geometry extraction beside it was Gate 2 architecture. Both had been
filed under a feature heading because they read like geometry features. Before inheriting "this is
behind the gate" from a heading, check what the item actually is.

## Priority 10 — ISO 9613-2 geometry extensions

- [x] **The screening geometry is one implementation, in `internal/geo/screening.go`.** (2026-09-19,
      #71) `UpperConvexHull`, `ObstructsLineOfSight`, `SelectDiffractionEdges` and
      `RayCrossings`, shared by RLS-19, Schall 03 and ISO 9613-2.
      Three constraints are live for a fourth caller. `SelectDiffractionEdges` takes **pre-filtered**
      candidates and returns indices, because Schall 03 merges the two crossings a ray makes through
      a footprint corner and can only do that once the crossings are known. The endpoint tolerance
      is a **parameter** (RLS-19 passes 1e-6, Schall 03 passes 0); collapsing it moves Schall 03's
      numbers. Schall 03 keeps its own segment-based `FindBarrierCrossings`, because converting its
      `BarrierSegment` pairs to polylines would allocate per path on a hot loop.
      **This entry's guess at the home was wrong**, and P7 is unaffected by it: `internal/acoustics`
      holds zero geometry and its package doc disclaims both German modules, so the asserted overlap
      with the acoustics-core extraction was nil. That P7 item is untouched and still open.
- [ ] Add reflections via image sources for enclosed industrial-yard cases, once building geometry
      is readily available from the SoundPLAN import path.
      **(2026-09-19) The gate was re-checked and still holds.** Priority 13's "Convert SoundPLAN
      buildings, barriers, terrain, receivers and calculation areas" is open, so the import path
      this names produces no buildings. Buildings _are_ reachable from a GeoJSON import, so the
      item could be re-scoped off SoundPLAN — that is a scoping decision, not an inference to make
      here. Note the neighbouring Schall 03 defect in Priority 2: obstacles are not mirrored into a
      reflection's unfolded frame, which is the same geometry this would need.
- [ ] Add line and area source subdivision for extended industrial sources (conveyor belts,
      cooling towers, facades).
      **(2026-09-19) Blocked on a scope decision, not on code.** `Descriptor()` declares
      `SupportedSourceTypes: []string{SourceTypePoint}` and `iso9613-konformitaetserklaerung.md`
      declares point-source-only scope; widening either is a claim about what the module conforms
      to, which is the user's call.
- [x] **Spatial ground zones: G is resolved per region from polygon geometry.** (2026-09-19,
      #72) A `ground-zone` feature kind carries a `Polygon` and a `ground_factor`
      in [0,1], and `ResolveRegionFactors` hands `GroundEffectBands` three different numbers.
      Four constraints are live. **A region's G is the length-weighted mean over its own span**,
      which is where this entry's own call for "a point-in-polygon lookup per region" was wrong:
      Abschnitt 7.3.1 defines G as the porous fraction of a region, so a probe point would let a
      zone a path merely clips speak for the whole of it. `geo.SegmentPolygonSpans` cuts the path
      at every ring crossing, so the weighting is exact and carries no resolution parameter.
      **Overlapping zones resolve by file order**, first one wins. **`ground_factor` is required
      rather than defaulted**, so a typo in the property name cannot read as hard ground; the
      global `ground_factor` stays the fallback for ground no zone covers, which is why no golden
      moved. And **`ResolveRegionFactors` returns `(gs, gr, gm)` in `GroundEffectBands`' argument
      order**, not in path order, so the two cannot be wired up transposed.
      Two limits stay open: browser mode still cannot run `iso9613` at all, which is P4's "model
      extraction is still RLS-19-only", and a zone is a horizontal polygon with no height
      reference.
- [x] **A_bar is reachable: ISO 9613-2 detects its barriers from the model.** (2026-09-19,
      #71) The scene travels on `PropagationConfig.Barriers`, `BandAttenuation`
      derives the per-path geometry, and `iso9613` has the bespoke module shape `rls19-road` and
      `schall03` already had.
      Four constraints are live. `PropagationConfig.Barrier` still **wins when set**, so a caller
      that computed its own geometry keeps it. Gl. 16/17's **a is derived from the crossed segment's
      orientation**, with d*ss and d_sr measured perpendicular to the diffraction edge; for several
      edges the source-side edge fixes that plane, which is Bild 7's parallel case and the only one
      the standard defines. **Browser mode still cannot run `iso9613` at all** — the kernel accepts
      only the RLS-19 request — so this reaches the CLI alone; the browser half is P4's
      "model extraction is still RLS-19-only". And `docs/conformance/` carries the boundary that
      replaced the pre-computed-geometry one.
      **Three beliefs this entry held were wrong.** It blamed the acceptance decoder for dropping
      the fixture's barrier value: no Go struct in the backend has a `barrier_attenuation_db` tag at
      all — it is a \_cnossos-road CLI parameter* name, in two iso9613 fixtures. It called the wiring
      a breaking change against the repository's goldens: every fixture was barrier-free, so only
      the one fixture deliberately given a wall moved. And a first cut of the derivation set a = 0,
      which over-states z for any screen not square to the ray — up to 1.6 dB of D_z at 10° — in the
      direction that under-states the level.
- [x] **The ISO 9613-1 α model replaced the nearest-row Table 2 lookup.** `AlphaForBand` evaluates
      the analytical model — classical absorption plus O₂ and N₂ relaxation — at every condition.
      **This entry understated the defect by describing the table's span rather than the resulting
      error.** The `dt/10, dh/50` weighting weighted temperature five times more heavily than
      humidity per unit, so 5 °C / 30 % RH selected the 10 °C / **70 %** row: 32.8 dB/km at 4 kHz
      where the formula gives 83.0, which is 25 dB over 500 m against the ±1 to ±3 dB clause 9
      claims for the whole method. Whole regions of input space were indistinguishable — 5 °C/30 %
      returned exactly what 10 °C/70 % did. Three constraints are live.
      **Table 2 is now a test oracle, not a rechenweg**, and that is what made the change safe to
      make without the ISO text: the table is a tabulation of the same formula, so it validates it.
      Agreement is ≤ 0.05 dB/km through 1 kHz and ≤ 1.4 % at 2–8 kHz, which is the table's own
      rounding. Do not loosen those tolerances to make a band pass — a disagreement is a
      transcription error in the formula.
      **The coefficient is evaluated at the reference pressure** (101,325 kPa); site pressure is not
      parameterisable, and that is the residual limitation that replaced the old one in the
      declaration.
      **`air_temperature_c` is bounded to [−60, 60] °C.** It previously accepted −273, where the
      formula divides by an absolute temperature at or below zero.

## Priority 11 — 16. BImSchV scope completion

- [ ] Define the exact 16. BImSchV scope Aconiq claims to support.
- [ ] Clarify which sections and annexes are covered and which are intentionally excluded.
- [ ] Decide whether workflow coverage should expand beyond the current explicit-receiver model to
      support the reporting and onboarding scenarios below.

## Priority 12 — DACH reporting and report verification

Goal: move from generic report/export capability to authority-facing German report packages that
are deterministic, reviewable, and CI-checked.

- [ ] Decide whether a DOCX path is required or whether Typst/PDF remains the only target.
- [ ] Define DACH report template requirements for TA Lärm Gutachten, 16. BImSchV Gutachten, and
      generic Schallimmissionsprognose.
- [ ] Implement Typst templates:
  - [ ] Cover page, table of contents, and the standard sections — Aufgabenstellung, Grundlagen,
        Beurteilungsgrundlagen, Berechnungsverfahren, Ergebnisse, Beurteilung.
  - [ ] Embedded result tables, maps, and contour plots.
  - [ ] Provenance section with standard version, data-pack version, evidence tier (P4) and input
        hashes.
- [ ] German-language assessment text generation: threshold comparison tables with pass/fail per
      receiver and area; Auflagen / Nebenbestimmungen suggestion blocks where appropriate.
- [ ] Add PDF golden/snapshot checks in CI, including metadata validation and selected page
      text/image probes. Note `aconiq export --pdf` shells out to an external `typst` binary
      (`report/reporting/report_typst.go:49-63`) — an undeclared runtime dependency for an
      "offline-first" product, and the reason no real PDF is produced in any test today.
- [ ] Add end-to-end report/export checks for Schall 03 and the common report/export paths.
- [ ] Embed report templates with `//go:embed` and `template.Must` at package level;
      `report/reporting/report.go:825-1077` holds ~250 lines of Markdown/HTML in string constants
      and re-parses them on every call.
- [ ] Define a template/versioning policy for backward-compatible report styles.
- [ ] Survey published Gutachten to pin down the minimum structure expected in practice.

## Priority 13 — SoundPLAN import and cross-validation

Parsers and the comparison harness are in place; the remaining work is model mapping and turning
the comparison into evidence (the assertion itself is Priority 3).

- [ ] Convert SoundPLAN rail geometry into Aconiq `TrackSegment` and `TrainOperation` structures.
      **This is now the blocker for Priority 3.** Since Priority 2, `aconiq run` reaches the
      normative chain whenever the model carries `schall03_operations` — but the SoundPLAN import
      writes only the preview `rail_*` properties, so `compare` opts into the preview engine and
      the 25 dB delta it reports says nothing about the normative code.
      Two things bound who can do this work, and they are the reason it keeps being deferred.
      **It cannot be validated without the licensed fixture.** `interoperability/` is gitignored and
      `repo-hygiene.yml` refuses to track it, so a checkout that has not been handed the project —
      or `ACONIQ_SOUNDPLAN_FIXTURES` pointing at one — makes `qa/fixtures.SoundPLANProjectDir` skip
      every test that would measure the mapping. The work is writable blind and testable against
      synthetic `RailTrack`/`TrainType` values, but the number it exists to move is unobservable.
      **And `FzComposition` is an editorial decision, not a conversion.** A 1990 `TS03` row carries
      one A-weighted base level and no Fz decomposition, so the 19 `Zugarten` of `beiblatt1.go` have
      to be reached through a declared lookup table someone is willing to defend against the norm.
      `railops.go`'s `classifyTrainClass`/`classifyTractionType` ordinal switch produces only the
      three-value preview vocabulary and is not a starting point for it.
      What the import already carries and does not yet use: `soundplan_train_names`,
      `soundplan_day_train_count`, `soundplan_night_train_count`, `soundplan_track_vmax_kph` and
      `soundplan_assessment_*_hours` are emitted per segment today. `StreckeMaxKPH` is available and
      reliable (`RailEmission.TrackV`); `Fahrbahn`, `Surface` and `BridgeType` arrive only as dB
      surcharges with no categorical 2014 counterpart, and all three reference enums are the zero
      value by design, so defaulting them is the safe choice rather than a gap.
- [ ] Map SoundPLAN track parameters and train types to Aconiq emission fields and Fz categories.
- [ ] Convert SoundPLAN buildings, barriers, terrain, receivers, and calculation areas into the
      internal model.
- [ ] Determine SoundPLAN project CRS and route it through the CRS pipeline. The transform accuracy
      that used to block this is settled (Priority 1.6), but read its live constraints first — in
      particular, a DHDN Gauss-Krüger project still sits ~1.8 m from PROJ in the **datum**, so a
      SoundPLAN comparison in 31466-31469 must not attribute that offset to the geometry.
- [ ] Fix the top-edge boundary rule in the heuristic raster alignment.
      `heuristicRasterRowCenters` (`app/cli/compare_raster.go:859`) places row 0 at exactly
      `y == maxY` whenever the row grid fills the CalcArea bounding box
      (`(rowCount-1)*resolution == maxY-minY`), and `calcAreaHorizontalSpan:928` uses a half-open
      scanline rule (`y < minY || y >= maxY`) that rejects every edge at that y. Row 0 therefore
      always falls back to the bounding-box span and emits a warning. Harmless for rectangles —
      the bbox span is the true span — but wrong for non-convex or non-rectangular CalcAreas, and
      the trigger condition is exact float equality, so real data hits it unpredictably. Either
      make the top boundary inclusive at the polygon's global `maxY` or nudge row centres
      epsilon-inward. Current behaviour is pinned by
      `TestBuildHeuristicRasterReceiversRowOnTopEdgeFallsBack`, which must be updated with the fix.
- [ ] Extend raster comparison from decoded values to fully validated spatial alignment —
      direction/anchor ambiguity remains for some GM variants.
- [ ] Generate a cross-validation report artifact with tables, deviation distribution, map overlay,
      and provenance.
- [ ] Add unit tests for all parsers.
- [ ] Research: how stable is the binary `.geo` format across SoundPLAN versions? Are there XML /
      ASCII export options easier to parse? Can SoundPLAN export via CadnaA-compatible exchange?
      Confirm and document the legal interoperability position for parsing the proprietary format.

## Priority 14 — QA hardening and conformance packaging

`just update-golden` is trustworthy again, and the entry that stood here named the wrong test.
The bullet blamed `TestCISafeSuiteExecutesTasks` and `TestRunCISafeSuiteProducesPassingReport`;
both are **readers**. The writer was a third test, `TestUpdateCISafeExpectedSnapshots`, which
called `t.Parallel()` _before_ its `golden.UpdateEnabled()` skip — so under `UPDATE_GOLDEN` Go
deferred it into the same parallel batch as the readers and rewrote all 38 CI-safe snapshots
while they were being decoded. It writes through the package's own `writeJSONFile`, never through
`golden.AssertBytesSnapshot`, so no amount of locking in the helper could have fixed it. Dropping
the `t.Parallel()` puts the rewrite ahead of the whole batch, which is how the sibling
`qa/acceptance/schall03` updater was already written. 5 failures in 6 before; 10 clean runs after.

Three things it leaves live:

- **There are four readers, not one** — the three that make a full `Run(ModeCISafe)` pass plus
  `TestParkingFixtureRelationsHoldByArithmetic`, which reads four goldens directly. `t.TempDir()`
  in the readers is only the report output directory; fixtures always come from the checked-in
  `testdata/ci_safe/` via `packageDir()`.
- **A second package had the same defect** and no entry here: `qa/acceptance`'s
  `TestAcceptanceFixtures` writes while `TestISO9613ToleranceCompliance` reads. Far rarer — it
  never surfaced in 60 whole-package update runs, and took `-count=300` over the two tests to
  produce six mid-write reads, because only three iso9613 goldens exist. There the writer _is_ the
  fixture assertion, so the reader skips under `UpdateEnabled()` instead, the way
  `TestCatalogProvidesDeterministicFixtures` already guarded itself.
- **`UPDATE_GOLDEN=true` used to regenerate half the tree.** `qa/acceptance/schall03` compared
  `os.Getenv("UPDATE_GOLDEN") != "1"` rather than calling `golden.UpdateEnabled()`, which accepts
  five spellings. Anything reading that variable goes through the helper.

- [ ] **The backend coverage guard's parser cross-check compares two different populations.**
      `scripts/coverage-check.sh` asserts that `go tool cover -func`'s total and the raw profile sum
      agree to 0.05 pp, on the stated premise that "if the two ever disagree, one of them is parsing
      the profile wrongly and neither number can be trusted". **That premise is wrong**, and the
      check fires as a result: it reported "the backend coverage measurement failed its sanity
      checks" on this branch while the coverage was fine.
      Diagnosed rather than guessed. `go tool cover -func` reports **functions**, so it attributes
      nothing from a file holding only package-level declarations —
      `internal/app/cli/run_modules_table.go` has zero top-level `func`s, being the `runModuleTable`
      var of function literals. The profile carries 233 files, `-func` 232. The two numbers are
      therefore both correct over different populations, and the gap is the dropped file's weight:
      0.0048 pp on `main` (78.9048 exact vs 78.9 printed), 0.0638 pp here (79.1638 vs 79.1). `main`
      passes by luck, not by construction, and any change to overall coverage can move an unrelated
      branch across the 0.05 threshold.
      The fix is to compare like with like — evaluate the exact ratio over only the files `-func`
      attributes — not to widen the tolerance, which would keep a check whose stated meaning is
      false. The headline percentage should stay the full-profile one. `go-coverage` is advisory, so
      nothing is blocked meanwhile; what is damaged is the credibility of a warning that says the
      measurement cannot be trusted when it can.
- [ ] Expand `internal/qa/` with loaders for standard test tasks, result comparison with tolerances
      and outlier reports, and a snapshot exporter for debugging.
- [ ] Expand fuzz/property tests: geometry robustness, numeric monotonicity where applicable.
- [ ] Add numeric drift tracking across commits.
- [ ] Add a repro-bundle export capturing run, inputs, standard, and profile in one package.
- [ ] Define the conformance package structure per module: supported scope and sub-scope;
      tolerance rules and comparison methodology; reference cases with provenance, source version
      and licence status; known deviations with rationale; machine-readable conformance JSON.
- [ ] Publish conformance packages for RLS-19 (leveraging TEST-20), Schall 03, and ISO 9613-2.
      The CNOSSOS-family scope statement is published
      (`docs/conformance/cnossos-umfangserklaerung.md`, P4); what is missing is the machine-readable
      conformance JSON and the CI gating alongside it.
- [ ] Automate conformance-report generation in CI with per-module pass/fail gating where practical.

## Priority 15 — Performance and scaling

Live constraint (#148): `internal/engine` runs only `dummy-freefield`, which sums every source
into every receiver with no cutoff, so a source index has nothing to prune there without moving
levels; one returns only with a kernel that has a range. `run-state.json` is rewritten at most
every 250 ms while chunks complete, and always for the last chunk and every terminal state, whose
write error is returned.

- [ ] Compare numeric drift across worker and topology variants inside the benchmark flow.
- [ ] Optional, non-normative: `algo-fft` / `algo-dsp` post-processing pipelines; `algo-pde` for
      research-only wave and low-frequency experiments; WebAssembly delivery for interactive demos.

## Priority 16 — Examples and DACH onboarding

- [ ] Synthetic, licence-safe example projects: RLS-19 road corridor in a 16. BImSchV context;
      Schall 03 rail section; ISO 9613-2 industrial point source in a TA Lärm context; combined
      road-plus-rail.
- [ ] Each example ships input data, run config, expected outputs, and a step-by-step README.
- [ ] German-language getting-started guide.
- [ ] CI jobs that keep example projects green across releases.

## Priority 17 — Community

- [ ] Keep a public roadmap — this file, or a GitHub project board.
- [ ] Documentation site: getting started (EN + DE), project format specification, standards-module
      overview with status and conformance boundaries, QA/acceptance process and tolerances.
- [ ] German-language community presence — blog post, conference talk, or Fachzeitschrift article.

## Priority 18 — Facade Immissionsorte from site and image evidence

**Outcome:** place the Immissionsorte where the standard puts them — at the facades and windows
of the affected rooms — and match them, and the sources around them, against what imagery of the
site shows, with every placed point traceable to its evidence.

Today an engineer places receivers by hand or takes the auto-grid. Neither knows which facade has
windows of _schutzbedürftige Räume_, on which floors, or where on the facade they sit; that
knowledge comes from a site visit, building plans or imagery, and it is the step that takes the
longest in a real study. Pilot site: **a block-perimeter row house in Linden-Mitte** inside
`LINDEN_BBOX` in `scripts/repro-linden.sh`, so its building and the surrounding roads are
already part of the scene the RLS-19 performance work is measured on. Its address stays out of
the tree: a residential address in tracked source is a disclosure (`docs/policies/data-handling.md`).

**What the rules ask for**, read from the texts under `interoperability/`. The research note
cites RLS-19 by section only, because its text may not enter the tree (`data-handling.md`); TA
Lärm and the 16. BImSchV are amtliche Werke and may be quoted:

- **RLS-19** (Begriffe, Anmerkung zu _Schallimmission, Immissionsort_): at buildings the
  Immissionsort is at the height of the floor slab, 5 cm in front of the outer facade, and paths
  whose last reflection lies on the facade belonging to the Immissionsort are not counted. For
  balconies and loggias it is at the outer facade or parapet at slab height; for an
  _Außenwohnbereich_ 2.00 m above the centre of the area. So under RLS-19 a window decides
  **which facade and which floor** carries an Immissionsort and where along the facade it sits.
  Its height comes from the floor slab, not from the window.
- **TA Lärm** A.1.3 a): 0.5 m outside, in front of the centre of the **opened window** of the
  most affected _schutzbedürftiger Raum_ (DIN 4109). Here the window centre _is_ the position.
- **Schall 03** (16. BImSchV Anlage 2 Nr. 2.2.10): _auf der Fassade_ (0 m), at slab height
  given as 0.2 m above the window head, and **all** reflections at the associated facade are
  excluded, not only the last one. The 16. BImSchV main text has no rule of its own.

**What exists:** `aconiq run --receiver-mode facade` places receivers on the facades of named
buildings (`geo.FacadeReceiverSet`: `rls19-facade` and `schall03-facade`), and a custom receiver
may carry the same facade link. The run refuses unconfirmed points in a normative run without
`--allow-unconfirmed`, and the receiver table names each row's building, facade and storey.
RLS-19 and Schall 03 leave out the own facade by that link (Priority 1 §1.9,
#151). `--facade-building` (and the API's
and MCP's `facade_buildings`) also takes `"<street> <number>"`, matched exactly, without case and
extra spaces, against `addr:street` / `addr:housenumber`, which the OSM import keeps and the
CityGML import reads from `bldg:address` (a part inherits its building's; in the one LGLN tile
checked, 994 of 2282 buildings carry a street and number); an address two buildings share is
refused (#133). Validation measures a facade key's move in metres on a geographic project too
(#133). A facade key's `part` / `ring` / `edge` are canonical in the compute CRS, and a CRS
round trip that breaks a tie on x renumbers them, which validation reports as `.moved`
(`facade-receivers.md`, The facade key). `aconiq reattach-facades` re-keys an unresolved or moved
receiver to the edge whose directed endpoints still match its `from` / `to`, within 1 mm unless
`--max-shift-m` says otherwise, refuses to choose between two, and marks it `proposed`; it is a
CLI step only, with no API, MCP or UI path. SoundPLAN-imported receivers stay rule-less (§7
question 8) (#134). Browser mode places facade receivers too: the WASM kernel's
`facadeReceivers` runs `internal/facadeset`, the package the CLI's facade mode now calls, so
both targets select, place and refuse alike; the run dialog offers the mode in both modes where
the standard's descriptor publishes a `facade_placement_rule`, with the opt-in for a normative
standard; and the browser OSM import keeps `addr:*` (#135). Browser custom mode drops and refuses what
`aconiq run --receiver-mode custom` does, through the kernel's `customReceivers`
(`facadeset.Custom` and `Gate`), with a receiver's `facade.from` / `to` moved into the compute CRS
alongside it. A save through another CRS (the map's EPSG:4326, MCP `save_model`) keeps the stored
coordinates of every feature that arrived within 1 µm of them, and a facade's stored `from` / `to`,
so a round trip renumbers no facade key; a re-import through `aconiq import` is not covered
(#136). Windows are model features of their own (`kind: window`): a rectangle in the frame of
the facade key they carry, with `sensitive` and `review_status`, written by `aconiq import
--windows` from a CSV or JSON window list (building by id or address, canonical part, ring and
edge). Facade mode places one point per sensitive window that is not rejected in place of that
facade's stations: `rls19-facade` 0.05 m out at window head + 0.2 m (Schall 03's relation, recorded
as borrowed in `facade_window_height_basis`), `schall03-facade` on the facade at the same height,
and `talaerm-window` 0.5 m out at the window centre, which gives `iso9613` a facade mode that
places only at windows. A window with a broken link or on a party wall refuses the run;
`reattach-facades` re-keys windows too; browser mode keeps them through a save and hands them to
the kernel, but neither draws nor edits them (C1, #138). A window whose head rises above its
building's `height_m` is a validation warning (`window.frame.above_building`) that refuses the
facade run when the window is sensitive, and the map validates a window's property shapes itself;
where a window sits on its edge stays the Go code's to check (C1c, #139). A CityGML import also
reads LoD3: each `bldg:Window` in a `WallSurface` becomes a window on the one edge whose line its
outline lies within 0.5 m of, proposed and not sensitive, citing its `gml:id` and the file's
sha256; doors, roof windows and openings in no facade plane or in two are reported in
`citygml-import-report.json`, not placed (C1b, #139). The building editor opens a read-only facade
elevation: each canonical edge with its length and facing bearing, the storeys' slab heights facade
mode places at, and the windows on it with their findings, the detached ones listed apart, all
measured by `facadeset.Elevation` through the kernel's `facadeElevation` or
`POST /api/v1/facades/elevation` over the model projected as a facade run projects it (C2a, #140).
Windows are drawn, moved, resized and deleted there, by pointer, arrow keys or a form; each change is
placed by `facadeset.PlaceWindow` (the kernel's `placeWindow`, `POST /api/v1/facades/window`), the
placer `--windows` uses, and is one undo step. A drawn window starts `proposed` and not sensitive
with no evidence; a move keeps its review fields and evidence (C2b, #141). The view hatches each
facade's party walls, found by the probe facade mode drops a point by (`geo.PartyWallSpans`), and
flags a window whose centre stands on one; the frontend sends the buildings within 1 m of the one
it unfolds for that (C2c, #142). A photo of a facade can be laid under that view: the four corners
clicked in it are solved against the frame corners (0, 0), (L, 0), (L, `height_m`), (0, `height_m`)
by `geo.FacadeHomography` (the kernel's `rectifyFacade`, `POST /api/v1/facades/rectify`), and a
window drawn, moved or confirmed over it records a `site-photo` evidence entry with the photo's
SHA-256 and the four pairs as `transform`, which validation re-solves; reopening the same photo
reuses those corners. The photo stays an object URL in the open view and reaches neither the
kernel, the API nor the model. A ridge `height_m` makes the top corners a judgement, and no other
reference points are offered (D1, #143). An agent on `aconiq mcp` can add windows it read off an
image through `propose_windows` (`POST /api/v1/facades/windows`, `facadeset.ProposeWindows`), offered
only when the server was started with `--allow-writes` and `--photo-transmission <reference>`, the
engagement's recorded decision that the photo may be sent to the model reading it. A proposal is
proposed and not sensitive and cannot claim otherwise, needs evidence naming the image (a known
`kind`, an opaque `source_id`, `content_sha256`), is stamped with the reference as
`transmission_basis`, only adds new ids, and is a compare-and-write on the model hash; each audit
line names the reference (D2, #145). Validation cross-checks windows against the geometry as review
flags that refuse neither a save nor a run, shown in the elevation with the building or facade they
concern: `building.levels.disagrees` (a facade's window sills in more rows than `building:levels`, or
a height not derived from the count giving a storey outside 2.2–4.5 m) and
`facade.windows.no_candidate` (windows on a facade another footprint covers end to end); a window
outside its facade was already reported (D3, #145). The map shows LGLN's DOP20 orthophoto over the
basemap, straight from LGLN's open WMS and never stored. A source drawn over it and ticked as traced
is saved `proposed`, with an `orthophoto` evidence entry: the GetMap request for its padded area in
the project CRS and the SHA-256 of the response, or why there is none. The feature editor confirms or
rejects it; the map dashes proposed sources and fades rejected ones. `internal/sourcereview` decides
on both targets which sources a run computes (the kernel's `reviewSources`): a rejected one is left
out, and a normative run over a proposed one is refused without `--allow-unconfirmed`, with
`source_proposed_count` / `source_rejected_count` in provenance, the run summary and the report
(E2, #147). The feature editor carries a road's `lane_count`, which browser runs now apply as the CLI
does, and splits a two-way road into one LineString per direction group: `roadsplit.Split` (the
kernel's `splitRoad`, `POST /api/v1/sources/split-road`) moves each to the centre of its own
carriageway, divides the `traffic_*` totals by share, turns the gradient round for the backward one,
and marks both `proposed`. With the orthophoto shown, a split or a moved or re-laned road offers the
same traced tick as a drawn one. The OSM import no longer turns `lanes=`, which counts both
directions, into a lane shift: the raw tags stay as `osm_*`, a one-way road alone gets
`lane_count`, and a stored `lanes` is ignored with a `source.lanes.ignored` warning (E1, #150).
LGLN LoD2 carries building `gml:id`s but no
openings, and Lower Saxony does not publish LoD3. The footprint mask
(`geo.MaskPointsInFootprints`) is strict-interior, so a point 5 cm in front of a facade is kept,
as it must be.

**Live constraints for everything below:**

- **Imagery is evidence for the model, never an input to the compute.** Image analysis — by hand
  or by a vision model — runs before a run, and what it produces is frozen into the model as
  ordinary receiver features with provenance. The run hashes those features like any others and
  stays deterministic. Nothing in `engine/` or a standards module reads an image.
- **A detected window is a proposal until a person confirms it.** Every derived Immissionsort
  carries a review state. A normative run over a `proposed` point, or over one whose slab height
  is assumed, is refused unless the run opts in, for the same reason a scaffold standard is; with
  the opt-in, the count of such points goes into provenance and the report
  (`facade-receivers.md`, Data model).
- **Licence before pixels.** Google Maps and Street View are not a source Aconiq fetches or
  derives features from: the Maps Platform terms (§3.2.3) forbid extracting or scraping their
  content and creating content based on it, and the consumer Maps terms (§2) forbid using Maps to
  create or augment a mapping-related dataset. A desk-study look at Street View may decide where
  someone goes to photograph, but nothing seen there is recorded: no feature has a Google image
  as its evidence. CC BY-SA street-level imagery (Mapillary, Panoramax) is held to the same rule
  until the share-alike question in A1 is answered. Sources that can be recorded as
  derived-from: own site photos, client building plans, and open imagery whose licence is checked
  and written down (see A1).
- **Site photos are personal data.** Photos of a residential facade show windows, people and
  number plates. They are treated like licensed material in `docs/policies/data-handling.md`.
  They stay out of the tree, the model stores a hash and a reference instead of the image, and
  the CI fixture for the pilot is synthetic.

### Phase A — Research and specification

- [ ] **A1 Imagery source matrix**, in `docs/research/facade-evidence-sources.md`. For each
      source: what it shows (roofs, facades, both), resolution, coverage at the pilot site,
      licence, required attribution, and whether derived features may be stored. Candidates:
      LGLN DOP20 orthophotos (nadir: roofs, courtyards, rooftop plant and parking areas, but no
      windows; the licence is quoted as both dl-de/by-2-0 and CC BY 4.0 in public sources, so check
      the current LGLN terms), oblique aerial imagery (Stadt/Region Hannover, availability and
      terms unknown), Mapillary (CC BY-SA 4.0: does share-alike reach a receiver table?),
      Panoramax, own site photos, client plans (Bauantrag, Ansichten), and Google, recorded as
      excluded together with the reason.
      (2026-10-22) — partial: one cell remains, the licence of the Hannover 3D oblique imagery.
      Nothing the city publishes answers it; ask its Servicecenter Geoinformation whether the
      collections are CC BY 4.0 as the viewer says, and whether an access path exists that gives
      an image id to cite or a file to hash. Until then it is look only.

### Phase B — Facade receivers from geometry alone — closed

Deterministic, no imagery. This is useful by itself (a facade level map per building), and it
produces the candidates Phase D confirms or rejects. Every item has landed (#126 to #136); what
exists is summarised above.

### Phase C — Windows as model features

- [ ] **C1d LoD3 outlines the import does not read yet**: a window whose outline is an
      `xlink:href` to a polygon elsewhere in the document, or an implicit geometry, is reported
      and not placed, as is one across a vertex that splits a wall into two collinear edges. Read
      same-document references, and merge collinear edges for the fit, if a client's LoD3 needs
      it. Balconies and loggias still wait on `facade-receivers.md` Section 7, questions 2 and 3,
      and TA Lärm's own-facade practice on question 6.

### Phase D — Mapping windows from images — closed

Every item has landed (#143, #145); what exists is summarised above. Live constraint: the
transmission decision is the person's who starts `aconiq mcp`, never the agent's, and a proposal
never confirms, marks sensitive or replaces a window.

### Phase E — Matching sources against imagery

Source matching uses the same evidence mechanism, but on nadir imagery. It comes after the
windows, which are the user's immediate need.

Live constraint (#147): which sources a run computes is `sourcereview.Review`'s on both targets,
never the frontend's, and a source traced from imagery is `proposed` until a person confirms it.
The orthophoto reaches the map from LGLN's WMS only; a feature references it by the GetMap request
and the response's SHA-256, never by a copy (`data-handling.md`).
`roadsplit.Split` is the only offset of a road into its directions; the frontend grows none (E1).

- [x] **E1 Road sources**: overlay OSM road lines on an orthophoto in the map, and let the user
      split roads into Fahrstreifen and correct lane count and position, with evidence recorded
      as in the data model. (2026-12-10) — split per direction group, not per single lane: RLS-19's
      lane count belongs to the group and sets the source line's offset. The OSM `lanes` defect
      found on the way is fixed, and breaking (#150).

### Phase F — Pilot: a Linden-Mitte row house

- [ ] **F1 Pilot run.** Import the building and roads (OSM or LGLN LoD2 plus OSM roads), generate
      facade candidates for the pilot building, map its windows from own site photos through D1, and run
      RLS-19 on the facade receivers. Report per window: facade, floor, rule, level, evidence,
      review state. Compare against the auto-grid level at the same spot and record the
      difference (the own-facade term of Priority 1 §1.9 should be visible in it). Photos and
      the resulting project stay outside the tree.

---

## Deferred and optional tracks

### Deferred frontend features

Distinct from Priority 8, which is correctness. These are genuinely optional.

- [ ] WebSocket progress streaming (SSE already works).
- [ ] Headless E2E smoke flow on the API side: import → validate → run → export.
- [ ] Box select and multi-select on the map.
- [ ] Contour labels on the result map (the overlay itself landed in #61). Blocked on a glyph
      source: see the Phase D entry for why `OFFLINE_STYLE` is what makes that a real decision.
- [ ] Contribution breakdown per receiver or selected result.
- [ ] Run-to-run diff layer; scenario change-set summary for model and parameter differences.
- [ ] Performance guardrails for large feature counts — clustering or tile fallback.
- [ ] Building-footprint import pipelines beyond GeoJSON and the LGLN LoD2 import (file upload
      of CityGML/GeoPackage/FlatGeobuf in the UI).
- [ ] LGLN LoD2 follow-ups:
  - browser/WASM mode: the tile host sends `Access-Control-Allow-Origin: *`, so what is missing is
    a CityGML entry point in the kernel.
  - `aconiq import --input` still replaces the whole model, so a CityGML file imported after OSM
    loses the roads; only `--from-lgln` merges.
  - Height semantics: LGLN `measuredHeight` is ground to ridge. Decide whether screening should
    use an eaves or mean roof height from the LoD2 roof surfaces.
  - Other Länder publish LoD2 through different portals; only Lower Saxony is wired.
  - Attribution: `lglnimport.Attribution` writes `Quelle: LGLN (<year>), CC BY 4.0` with the
    newest tile `Updated` year. LGLN's AGNB §7.2 asks every open geodataset on its hub, LoD2
    included, for `© GeoBasis-DE/LGLN <year of download>, Daten geändert` ("Daten geändert" only
    if modified). Both the wording and the year are wrong (`facade-evidence-sources.md`, LGLN).
- [ ] Per-source acoustics: UI coverage for editing/clearing/restoring overrides; surface overrides
      and inferred review flags in popups or run-setup summaries; decide whether further
      OSM-derived defaults are deterministic enough to enable; define follow-on source-editing
      scopes for other standards.

### Tiling and PMTiles

- [ ] Evaluate vector tiles for model and result delivery; evaluate an end-to-end PMTiles pipeline;
      define storage and size budgets.

### Desktop packaging

- [ ] Make the API runnable in-process with no external port requirement.
- [ ] Embed frontend assets into the Go binary.
- [ ] Define build targets for `web` versus `wails`; add smoke tests for desktop builds.
- [ ] Re-check Wails v3 maturity and define fallback options.

### Project format v2

- [ ] Map the data model to PostGIS with geometry storage and indexes.
- [ ] Store artifacts in object storage for rasters, tiles, and reports.
- [ ] Add minimal auth/users only if genuinely required.
- [ ] Add migration tooling from v1 projects to v2.

---

## Research backlog

### Standards and validation data

- [ ] CNOSSOS Road/Rail/Industry/Aircraft: obtain the JRC reference report coefficient sets and
      worked examples, and decide whether real implementations are on the roadmap at all (P4).
- [ ] BUB/BUF/BEB: obtain current documents and annexes; define exact input requirements per module.
- [ ] TA Lärm: survey published Gutachten for structural conventions and assessment patterns.
- [ ] 16. BImSchV: clarify combined assessment rules for road plus rail.

### GIS, CRS, and format research

- [ ] GeoTIFF export: settle the long-term dependency strategy for writing, given a pure-Go reader.
- [ ] Contour generation: define the preferred algorithm and quality requirements.
- [ ] Decide whether NTv2 (BeTA2007) datum shifts are needed. `geo/crs.go` uses Helmert
      (`wgs84.DHDN2001GK`), which gives ~1 m on DHDN→ETRS89 — irrelevant for noise, relevant if
      cadastral interoperability is ever claimed.

### Determinism and tolerances

- [ ] Standardize numeric tolerances per standard and test suite — and stop presenting 1e-6 dB
      determinism checks as conformance tolerances.

### UX and workflow questions

- [ ] Define DTO-generation strategy and backward-compatibility policy.
- [ ] Define which exports are must-have versus deferred — GeoTIFF, CSV, PNG, report artifacts.
- [ ] Define map-layer performance thresholds and tile-fallback triggers.
- [ ] Define the accessibility baseline for map-heavy interactions.

---

# Gate 4 — SuedLink construction-noise interoperability (proposed)

This is a **proposed** workstream, not an assertion that the referenced functionality is complete or that AVV Baulärm conformity has been established. It follows the existing correctness, legal, CRS and interoperability gates. Each phase is tracked by its own GitHub issue and may be implemented independently where dependencies permit. For the Springe–Göttingen pilot, prefer EPSG:25832 for metric geometry and record source provenance. Existing generic GeoPackage, GeoTIFF and LGLN LoD2 import capabilities should be reused, not duplicated.

## Phase SL-1 — MCP integration ([#111](https://github.com/CWBudde/Aconiq/issues/111))

**Outcome:** Provide a local MCP interface for AI-assisted modeling.

### Subphase SL-1.1 — Research and specification

Settled by `docs/adr/002-mcp-server-boundaries.md` (#119). Live constraint: the subphases below
implement that ADR — placement, the write gate, the security policy and the exposed fields — and a
change to any of them amends the ADR first.

### Subphase SL-1.2 — Implementation

- [ ] Expose scenario discovery and editing tools. Project, source and receiver discovery and
      editing exist: `aconiq mcp` serves `project_status`, `get_model` and, under `--allow-writes`,
      the audited `save_model`. The scenario tools wrap the routes the item below adds; until
      then an agent sees only `scenario_count`.
- [ ] List, create and update scenarios. Nothing does today: `projectfs.Store.Init` seeds `default`
      and no CLI or API path appends to `Project.Scenarios`. Needs a `projectfs` path and an API
      route before an MCP tool can wrap it (ADR-002, Consequences). Open before it starts: what a
      scenario's `standard` and `parameters` mean for a run (`CreateRun` uses the standard only as
      a fallback and never reads the parameters), whether a scenario that runs reference may be
      updated or deleted, and whether scenarios will ever own model variants — today all share the
      one project model.

### Subphase SL-1.3 — Integration and validation

- [ ] Expose dry-run validation as `validate_model`. Execution, progress and result retrieval
      exist: `aconiq mcp` serves `list_runs`, `get_run`, `get_run_log`, `get_run_results`,
      `get_contours`, `estimate_run` and `aconiq://artifacts/{id}`, and under `--allow-writes`
      the audited `start_run` and `cancel_run` (#124). `validate_model` depends on the open
      `POST /api/v1/validate` decision (Open decisions → Behaviour and API); until it is taken,
      validation runs on `save_model`.
- [ ] Make the frontend's model save and terrain replace send `expected_hash` (the receipt it
      already holds, or `none`). The API compares atomically since SL-1.2, but the UI still saves
      unconditionally, so a browser save overwrites an edit an MCP agent made meanwhile instead of
      answering 409. Open before it starts: what a save does on 409 `hash_mismatch` (reload the
      project's model, overwrite it, or offer both). No UI path replaces terrain yet
      (`frontend/src/api/client.ts`), so the terrain half waits for one.

### Subphase SL-1.4 — Evidence and documentation

Live constraint (#132, #146): every tool's input schema is pinned in
`internal/mcpserver/testdata/tools-*.golden.json`, and every tool that takes arguments has its
refusals in `TestEveryToolRefusesArgumentsItsSchemaDoesNot`, which fails when a listed tool is
missing from it. A new tool joins both, and the README's MCP Server section lists it. A new read
tool also joins `TestReadToolsAreDeterministic`, or `nonDeterministicTools` with the reason its
answer is a measurement. A tool that reads a file takes a path relative to the project root and
opens it through `os.Root` (`openProjectFile`), as `import_terrain` does (ADR-002, amended).

## Phase SL-2 — AVV Baulärm assessment ([#112](https://github.com/CWBudde/Aconiq/issues/112))

**Outcome:** Add a validated construction-noise assessment workflow without overstating normative conformance.

### Subphase SL-2.1 — Research and specification

- [ ] Research authoritative AVV Baulärm requirements and document applicability

### Subphase SL-2.2 — Implementation

- [ ] Define day/night periods, land-use classifications, limits and corrections

### Subphase SL-2.3 — Integration and validation

- [ ] Connect supported propagation methods to the assessment pipeline

### Subphase SL-2.4 — Evidence and documentation

- [ ] Implement assessment outputs, traceability and reference-case tests

## Phase SL-3 — SuedLink route and construction corridor ([#113](https://github.com/CWBudde/Aconiq/issues/113))

**Outcome:** Import traceable official alignment geometry for a Springe–Göttingen pilot.

### Subphase SL-3.1 — Research and specification

- [ ] Identify authoritative route datasets and verify license/version

### Subphase SL-3.2 — Implementation

- [ ] Implement or document reproducible GIS/PDF conversion and CRS handling

### Subphase SL-3.3 — Integration and validation

- [ ] Distinguish cable alignment, work areas, access roads and temporary sites

### Subphase SL-3.4 — Evidence and documentation

- [ ] Validate sample corridor geometry and preserve provenance

## Phase SL-4 — ALKIS land-use and receiver context ([#114](https://github.com/CWBudde/Aconiq/issues/114))

**Outcome:** Map Lower Saxony ALKIS attributes into acoustically useful GIS context.

### Subphase SL-4.1 — Research and specification

- [ ] Identify relevant ALKIS layers and attribute semantics

### Subphase SL-4.2 — Implementation

- [ ] Reuse GeoPackage import with configurable mapping to model features

### Subphase SL-4.3 — Integration and validation

- [ ] Flag potential sensitive receivers and require review of legal area classification

### Subphase SL-4.4 — Evidence and documentation

- [ ] Add EPSG:25832 sample fixture, tests and documentation

## Phase SL-5 — Basis-DLM landscape and transport context ([#115](https://github.com/CWBudde/Aconiq/issues/115))

**Outcome:** Map LGLN Basis-DLM landscape and transport features for corridor studies.

### Subphase SL-5.1 — Research and specification

- [ ] Select relevant road, path, water and landscape classes

### Subphase SL-5.2 — Implementation

- [ ] Implement class filtering and mapping using existing GIS importers

### Subphase SL-5.3 — Integration and validation

- [ ] Preserve geometry, CRS and provenance without assuming acoustic barrier properties

### Subphase SL-5.4 — Evidence and documentation

- [ ] Add corridor-sized fixture and import tests

## Phase SL-6 — Moving construction-site scenarios ([#116](https://github.com/CWBudde/Aconiq/issues/116))

**Outcome:** Generate independently evaluated work phases along a route.

### Subphase SL-6.1 — Research and specification

- [ ] Reuse chainage utilities for configurable spacing (e.g. 100 m)

### Subphase SL-6.2 — Implementation

- [ ] Generate phased source/equipment sets with heights, duty cycles and durations

### Subphase SL-6.3 — Integration and validation

- [ ] Ensure inactive construction positions do not contribute to a scenario

### Subphase SL-6.4 — Evidence and documentation

- [ ] Support receiver comparison, worst-case reporting and deterministic tests

## Phase SL-7 — SoundPLAN-compatible export ([#117](https://github.com/CWBudde/Aconiq/issues/117))

**Outcome:** Transfer Aconiq-prepared models and scenarios into SoundPLAN for calculation.

### Subphase SL-7.1 — Research and specification

Settled for the model hand-off by `docs/research/soundplan-export.md` (#130). Live constraint:
QSI (DIN 45687) is the second target only once the standard text is held.

- [ ] Import an `aconiq export --format soundplan-shp` bundle into licensed SoundPLANnoise and
      SoundPLANessential, and record the versions, dialogs and deviations in the note. Nothing in
      it has met SoundPLAN yet: whether the `.prj` and `.cpg` are read, and whether `terrain.txt`
      imports without a column definition, are open.

### Subphase SL-7.2 — Implementation

The model mapping is described in the same note (#130). Two constraints are live. **The layers
are written in the run's compute CRS**, not the project's: a geographic project goes over in
the UTM zone the run chose, and Web Mercator is refused. **Sum levels only** — the model carries
no octave bands.

- [ ] Map phase and scenario membership of construction sources, once SL-6 defines it.
- [ ] Carry the route geometry, once SL-3 delivers it.

### Subphase SL-7.3 — Integration and validation

- [ ] Export acoustical source parameters of construction phases: AVV Baulärm operating
      periods and duty cycles once SL-2 defines them, and one export per phase rather than every
      candidate position as simultaneously active.

### Subphase SL-7.4 — Evidence and documentation

- [ ] Validate a round trip through SoundPLAN with the ~100 m moving-site example from SL-6. The
      lossy report and the Shapefile structure are tested; the SoundPLAN side is not.

## Pilot acceptance and dependencies

Phase ordering:

- **No prerequisites:** SL-1 (#111), SL-2 (#112), SL-3 (#113), SL-4 (#114) and SL-5 (#115) can start in parallel.
- **SL-6 (#116) after SL-3 (#113):** chainage utilities can be developed against any line, but the pilot scenarios need the validated route alignment.
- **SL-7 (#117) after SL-2 (#112), SL-3 (#113) and SL-6 (#116):** the export carries the route geometry, the phased construction scenarios and their assessment attributes, so its mapping is defined last.
- **Pilot acceptance after all phases:** the checks below exercise every phase together.

Acceptance checks:

- [ ] Validate a small Springe–Göttingen route segment against an authoritative source (#113).
- [ ] Load terrain and buildings through the existing import paths; confirm coordinate and elevation references.
- [ ] Generate separate moving-construction scenarios, e.g. at 100 m chainage (#116).
- [ ] Classify receivers with reviewable context, not automatic legal assumptions (#114, #115).
- [ ] Demonstrate a documented SoundPLAN import workflow with a representative scenario (#117).
- [ ] Treat AVV Baulärm results as non-conformant until normative evidence and tests are complete (#112).
- [ ] Ensure MCP automation does not bypass validation or provenance checks (#111).
