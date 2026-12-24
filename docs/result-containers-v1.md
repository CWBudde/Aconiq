# Result Containers v1 (Phase 6)

Status date: 2026-03-06

## Decisions

1. Raster persistence: **Option A selected**

- Custom binary payload (`float64` little-endian) + JSON metadata sidecar.
- GeoTIFF is no longer deferred: `backend/internal/report/export` writes GeoTIFF,
  COG, GeoPackage and contours, and reads its georeferencing out of the sidecar
  described below.
- The contour _geometry_ is not in `export`: it is
  `backend/internal/report/contour`, which `export` re-exports by alias. The
  package sits below its three callers — `aconiq export`, the WASM kernel's
  `contours` and `GET /api/v1/runs/{id}/contours` — so a level line has one
  implementation, the way `geo/crstransform` gives the projection one. It is a
  separate package rather than a subset of `export` because the kernel cannot
  import `export`: the GeoPackage writer reaches `modernc.org/sqlite` through
  `database/sql`, and linking that into the WASM binary to reach one file of
  marching squares is not a trade worth making. `results`, which the
  geometry does need, has no non-stdlib dependency at all.
- `contour.FromRaster` requires a **declared** georeference and refuses a raster
  without one (`ErrNotAGrid`), where `aconiq export` can still infer the
  transform from receiver coordinates for sidecars written before the
  georeference existed. That is not a gap: a raster does not carry the receiver
  table inference reads.
- A band that range and interval would trace at more than 1,000 levels
  (`contour.MaxLevels`) is refused (`ErrTooManyLevels`) by every caller. Only a
  tiny interval or a damaged cell gets there, and neither would ever finish.

2. Receiver tables: **CSV + JSON selected for v1**

- CSV for interoperability.
- JSON for structured debugging and machine-readable exchange.
- Parquet deferred.

## Raster Container API

Implemented in `backend/internal/results`:

- Metadata: width, height, bands, nodata, units, band names, CRS, georeference
- Indexing: `At(x,y,band)`, `Set(x,y,band,value)`, and `SetReceiver(layout,index,values...)` for a grid run's receivers
- Utilities: `Fill`, `Values`, validation. `Set` and `Fill` refuse a NaN or an infinity

Persistence files:

- `<base>.json` metadata
- `<base>.bin` binary values

### Raster binary — byte contract

`<base>.bin` is a headerless little-endian `float64` array, tagged `float64-le-v1`
in the sidecar's `encoding`. Values are in the raster's own index order:
**band-major, then row, then column** — `(band*height + y)*width + x`. Every
value is finite; `results.SaveRaster` refuses a NaN or an infinity rather than
writing one, and `LoadRaster` checks the file is exactly `cell_count * 8` bytes.
A payload that holds a NaN or an infinity anyway is not refused: `LoadRaster` and
`DecodeRaster` read such a cell as the sidecar's `nodata`, in every band, so no
reader of the raster sees a non-finite value.

Row 0 is the **southernmost** row, because `geo.GridReceiverSet.Generate` walks
Y ascending and the raster is laid out in the order its receivers were
generated. The sidecar says so rather than leaving it to be known; see below.

### Nodata cells in a grid raster

A cell holding the sidecar's `nodata` value (`-9999`) carries no level. In an
automatic receiver grid that is the cell of a receiver standing **strictly inside
a building footprint**: a level there is not an Immissionsort, and a contour
traced through it would describe nothing. Such a receiver is still computed and
still present in the receiver table, in its row — so the table keeps one row per
cell, `output_hash` (computed over the table) is unaffected, and the raster keeps
its shape. `run-summary.json` carries the count as `grid_masked_cells`, and only
when it is non-zero.

A receiver on a facade or a courtyard edge is not masked, nor is one inside a
courtyard. Both targets mask through one function, `geo.MaskPointsInFootprints`
— the CLI directly, the browser through the WASM kernel's `maskFootprints` — so
they cannot disagree on a cell. Writers set cells through
`Raster.SetReceiver`, which applies the layout's mask
(`GridLayout.NoDataCells`).

Contours skip any cell with a nodata corner, COG overviews average around
nodata, and the map draws it transparent.

### Raster sidecar — where the cells are

`<base>.json` carries the metadata plus bookkeeping (`data_file`, `encoding`,
`created_at`, `cell_count`, `data_bytes`, `schema_name: "aconiq.raster.v1"`).
Two of its fields answer "where on the ground is this?", and they are the only
place that question is answered:

- **`crs`** — the CRS the values are in. This is the run's _compute_ CRS, not
  necessarily the project's: a run over a geographic project CRS is projected
  before it computes, and the results are in the projected one.
- **`georeference`** — `origin_x`, `origin_y`, `pixel_size_m`, `row_order`.
  **`origin_x`/`origin_y` is the centre of cell (0,0)**, not a corner, because
  a grid receiver is a point in the middle of the cell it stands for. It is
  therefore exactly the coordinate of the first row of `receivers.csv`.
  `row_order` is `"south-up"`; nothing writes anything else today, and a value
  that is not recognised is refused rather than guessed.

`georeference` is **absent** when the receivers are not a grid — explicit
receiver mode places points, and no cell size describes them. Absence means
"not a grid", never "a grid at the origin".

The conversion to GDAL's corner-based affine transform happens in exactly one
place, `exportfmt.GeoTransformFromGeoreference`: half a pixel west, and
`(height-1)` rows plus half a pixel north, because row 0 is the southernmost.

In the browser it happens in one place too, and they are pinned together.
`frontend/src/map/raster-extent.ts` mirrors that function so the map can place
an `image` source on the raster's outer corners; the fixture is
`backend/internal/report/export/testdata/raster-parity/geotransform.golden.json`,
written by `formats_parity_test.go` and read by `raster-extent.parity.test.ts`.
It lives under `export/` rather than beside the raster fixture in `results/`
because `export` imports `results`, so generating it from the `results` package
would close an import cycle. The mirror refuses a `row_order` it does not
recognise, exactly as `Georeference.Validate` does: a grid placed upside down
looks entirely plausible.

### Raster binary — the browser mirror

`frontend/src/model/raster-bin.ts` is the TypeScript half, as
`receiver-csv.ts` is for the CSV. Go is canonical; the mirror is pinned against
it by `backend/internal/results/testdata/raster-parity/`, written by
`raster_parity_test.go` and read by `raster-bin.parity.test.ts`.

It is **both halves of the contract**, not just the writer. `buildRasterBinary`
is what a browser-mode run writes; `readRasterBand` is what the map reads back
to paint a result raster, and it makes the same length check `LoadRaster` does.
The band it returns is **unflipped** — row 0 stays southernmost — because the
flip into canvas order is a display concern and belongs with whatever draws the
raster, under `frontend/src/map/`.

The part a mirror gets wrong is the index order, not the encoding: a run
produces one value per receiver in receiver order, and writing them in arrival
order gives a file of exactly the right length, full of finite values, with
every cell in the wrong place. The parity fixture is therefore 3x2 over two
bands, so that a width/height swap and a band/row swap both change the bytes.

Browser mode stores the bytes in their own IndexedDB record rather than inside
the state document (`browser-storage.saveArtifactBytes`). The document is
written whole on every change, so a raster inside it would be structured-cloned,
every stored run included, on every save. `Backend.getArtifactBytes` reads the
record on demand — a method of its own, because `getArtifactContent` is the
JSON/text reader and the HTTP backend parses every response it handles as JSON.
`getArtifactBlob` returns any artifact as a typed file, reading a binary one from
the byte store. No method answers with a URL, because an address handed to the
DOM cannot carry the API token.

`exportfmt.InferGeoTransformFromReceivers` reconstructs the same transform from
the receiver table's coordinates. It is the **fallback**, for sidecars written
before `georeference` existed, and it is never preferred where a declaration
exists: it cannot tell a grid from a scatter of receivers that happens to have
the right count. With neither, `aconiq export` refuses a georeferenced format
rather than writing one at the origin — which is what it used to do, silently.

## Receiver Table API

Implemented in `backend/internal/results`:

- `ReceiverTable` with ordered indicators and a unit **per indicator**
- `ReceiverRecord` with coordinates, height, and per-indicator values
- Optional facade attributes per record — see below
- Validation for duplicate IDs, required indicators, finite numeric values,
  and complete facade attributes
- Writers for JSON and CSV outputs

### Facade attributes

A facade receiver names its building, facade and storey, so a result row can be
traced back to the Immissionsort it stands for
(`docs/research/facade-receivers.md`, "Data model (A3)"). Three optional fields
on a record carry that, and they come **as a set**: all three or none.

```json
{
  "id": "F1",
  "x": 500012.05,
  "y": 5800019.95,
  "height_m": 3,
  "values": { "LrDay": 61.2 },
  "placement_rule": "rls19-facade",
  "facade": {
    "building_ref": "osm-way-1",
    "part": 0,
    "ring": 0,
    "edge": 3,
    "from": [500010, 5800020],
    "to": [500018.5, 5800022.5]
  },
  "storey": 0
}
```

- `placement_rule` — the rule the point was placed under.
- `facade` — the facade key, in the shape the model's `facade` property and
  `geo.FacadeKey` use: `building_ref`, the `part`, `ring` and `edge` indices in
  the canonical footprint, and the edge's endpoints `from` / `to` as `[x, y]`.
  `results.ReceiverFacade` declares it, so `results` does not import `geo`.
- `storey` — the storey index, 0 being the ground floor.

`ReceiverTable.Validate` refuses a record that carries some of the three but not
all, an empty `building_ref`, a negative `part`, `ring`, `edge` or `storey`, and
a non-finite `from` or `to`. It does not check `placement_rule` against a list
of identifiers: the table records what the run placed.

The fields are omitted when absent, so a record without them has exactly the
bytes it had before they existed. **A grid table never carries them**: grid
points are not Immissionsorte. A custom table may mix facade receivers with
plain ones. In the CSV the fields become columns, under the rule in the byte
contract below.

## Units are per channel

Both containers name several channels — the table's `indicator_order`, the
raster's `band_names` — and both declare a `units` **object keyed by channel
name**, not one string for the whole container:

```json
"indicator_order": ["Lden", "estimated_persons"],
"units": { "Lden": "dB", "estimated_persons": "count" }
```

Keyed by name and not a list parallel to the order, for the reason the band
index is resolved by name everywhere else: a reorder of the names would
silently relabel every value and nothing downstream could detect it.
`results.Validate` and `results.NewRaster` refuse a map that does not name
every declared channel and only those, which is the field's first-ever
validation. A raster that declares no `band_names` has nothing to hang a unit
on and must carry no units.

`beb-exposure` is why. Its table lists `Lden` and `Lnight` beside six dwelling
and person counts; under a single unit it wrote `"mixed"`, which was true of no
column, and every consumer had to treat the whole container as unreadable.

**Reading an older container.** A document carrying the scalar `"unit"` and no
`"units"` has that unit expanded across every declared channel on read —
`LoadReceiverTableJSON` for the table, `RasterMetadata.UnmarshalJSON` for the
sidecar. Lossless, because the scalar really was true of every channel in the
documents that carry it. Nothing is rewritten: runs already on disk keep their
bytes and no project has to be migrated before it can be opened.

## Receiver table CSV — byte contract

The receivers CSV is written by two independent implementations — the CLI and
the browser build — and a run must produce the same file either way. **Go's
`encoding/csv.Writer`, with the default `Comma` and `UseCRLF = false`, is
canonical.** The TypeScript side mirrors it; where they disagree, Go is right.

- `backend/internal/results/receiver_table_io.go` —
  `WriteReceiverTableCSV`, a thin shell around `csv.Writer`.
- `frontend/src/model/receiver-csv.ts` — `buildReceiverTableCSV`, the mirror.
- `backend/internal/results/testdata/csv-parity/` — the fixtures. Written
  by `receiver_table_csv_test.go` and, for the facade columns
  (`receiver_table_facade.golden.*`), `receiver_table_facade_test.go`; read by
  `frontend/src/model/receiver-csv.parity.test.ts`.

The contract, in full:

- Comma separator, no space after. **LF line endings, never CRLF.** Every record
  is terminated by `\n`, including the last one and including a header with no
  records — so an empty table is exactly `id,x,y,height_m,Lden\n`. No BOM.
- Header: `id`, `x`, `y`, `height_m`, then every entry of `indicator_order` in
  order. Data fields follow the same order. The units are not represented in the
  CSV at all — see "Units are per channel" above.
- **Facade columns, only when present.** When at least one record carries a
  `facade`, the header continues after the indicators with `building_ref`,
  `part`, `ring`, `edge`, `storey`, `placement_rule`. A record without facade
  attributes writes the empty field in each of the six. When no record carries
  a `facade` — every grid table, and a custom table of plain receivers — the
  columns are absent and the file has the bytes it had before they existed.
  The decision is taken over all records, not the first. `building_ref` and
  `placement_rule` are quoted under the rules below; the four integers are
  `strconv.Itoa`. The edge endpoints `from` / `to` are a check on the model, not
  a property of the result, and stay in the JSON only.
- A field is written verbatim unless one of these holds:
  - it is empty — then it is zero bytes, **not** `""`;
  - it is exactly the two characters `\.`, the Postgres-COPY end-of-data
    sentinel that `encoding/csv` special-cases;
  - it contains `,`, `"`, CR or LF;
  - its **first code point** is a Go `unicode.IsSpace` character. Trailing or
    interior whitespace never forces quoting.
- Go's `unicode.IsSpace` is **not** JavaScript's `/\s/`. Go includes U+0085
  (NEL), which `\s` excludes; `\s` includes U+FEFF, which Go excludes. The
  TypeScript side therefore spells the set out as an explicit character class.
  Do not "simplify" it to `/^\s/`.
- Inside a quoted field: `"` becomes `""`, and everything else — CR and LF
  included — is copied verbatim. CSV has no backslash escaping.
- Numbers are `strconv.FormatFloat(v, 'f', -1, 64)`: the shortest digits that
  round-trip, rendered positionally, **never with an exponent**. JavaScript's
  `String(v)` picks the same digits but presents them differently for
  `|v| >= 1e21`, for `0 < |v| < 1e-6`, and for `-0`, `NaN` and `±Infinity`, so
  the mirror expands the exponential form and special-cases those four.
  Non-finite values spell as Go does: `NaN`, `+Inf`, `-Inf`.
- A missing indicator value writes the empty field. Go cannot reach that state —
  `ReceiverTable.Validate` rejects a record missing an ordered indicator, and
  `SaveReceiverTableCSV` validates before it opens the file — but the browser
  has no such gate, and an empty field keeps "not measured" distinguishable from
  a measured zero.
- Likewise, a facade row missing its `storey` or `placement_rule` writes the
  empty field there. `Validate` refuses that state in Go; the browser writes
  what it has.

Browser runs already stored in IndexedDB keep whatever bytes they were written
with; only new runs get the canonical spelling. `PERSISTED_STATE_VERSION` is
deliberately **not** bumped for this: that guard exists to refuse a document the
code cannot read, and both spellings parse. Bumping it would discard the user's
model and every stored run to re-spell one downloadable.

## `aconiq export` Skeleton

`aconiq export` now:

- Selects a run (latest by default or explicit `--run-id`)
- Creates export bundle directory under `.noise/exports/`
- Copies available run log + provenance files
- Writes `export-summary.json`
- Optionally emits sample raster/table files (`--emit-sample-results`)
