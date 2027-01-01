# Golden Test Conventions

Status date: 2026-03-06

## `testdata/` Conventions

- Golden snapshots live under the package that owns the tests, in `testdata/`.
- Naming format: `<scenario>.golden.<ext>` (for example `run-summary.golden.json`).
- Use stable, canonical serialization in tests (sorted keys and normalized indentation).

## Snapshot Update Workflow

1. Intentionally change behavior.
2. Run `just update-golden` from repository root.
3. Review changed files in `testdata/` for expected deltas.
4. Run `just test` and ensure tests pass without `UPDATE_GOLDEN`.
5. Commit code and updated snapshots together.

## Goldens read from outside the Go tree

Four are exceptions to "the package that owns the tests owns its
snapshots". They are written by a Go test and read by a frontend test:

- `backend/internal/standards/modules/testdata/parity/` — `*.geojson` models and
  `*.golden.json` levels and automatic grids, written by
  `parity_golden_test.go` and read by
  `frontend/src/api/browser-parity.test.ts`, which checks that browser mode
  builds the same scene out of the same model that the CLI does.
  `grid_cells.golden.json` there is written by `grid_cells_golden_test.go` and
  read by `frontend/src/model/grid-estimate.test.ts`, which checks that the
  browser counts the cells of an automatic grid as the CLI does.
- `backend/internal/results/testdata/csv-parity/` —
  `receiver_table.golden.json` (the input), `receiver_table.golden.csv` (the
  bytes) and `float_spelling.golden.json`, written by
  `receiver_table_csv_test.go` and read by
  `frontend/src/model/receiver-csv.parity.test.ts`, which checks that the
  browser CSV builder emits what `encoding/csv` emits. See
  `docs/result-containers-v1.md`, section "Receiver table CSV — byte contract".
- `backend/internal/geo/modelgeojson/testdata/validation-issue-params.golden.json`
  — every code validation reports and the params it carries, written by
  `issue_params_test.go` and read by
  `frontend/src/model/backend-finding.test.ts`, which checks that each has a
  sentence in both locales. A new code or param therefore needs its reader in
  `frontend/src/model/backend-finding.ts` and its sentence in
  `frontend/messages/`.
- `backend/internal/api/httpv1/testdata/refused-save/` — a model and the
  refusal of its save, written by `model_refused_test.go` and read by
  `frontend/e2e/refused-save.spec.ts`, which answers the browser with it.

Two consequences follow for each, and no Go tool will warn about either:

- Renaming, moving or reshaping anything there breaks a test
  in the other tree. Grep `frontend/` before you do.
- A deliberate change there moves a golden that a frontend test asserts, so
  `just update-golden` alone does not finish the job — `just fe-test-wasm`, and
  `just fe-e2e` for the refused save, have to pass too.

`frontend/src/wasm/kernel-parity.test.ts` reads the RLS-19 acceptance goldens in
the same way, but only reads them; they stay owned by the acceptance runner.

## Guardrails

- Never update goldens blindly in unrelated refactors.
- If a snapshot change is surprising, investigate before accepting.
