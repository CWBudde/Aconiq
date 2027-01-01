# GeoJSON Schema v1 (Phase 4)

Status date: 2026-03-06

This schema is the minimal common input for `aconiq import` / `aconiq validate`.

## Container

- GeoJSON `FeatureCollection`.
- Each item must be a GeoJSON `Feature` with `properties` and `geometry`.

### The `crs` Member

A collection may declare the CRS its coordinates are in, as the OGC named-CRS
member:

```json
{ "type": "name", "properties": { "name": "EPSG:25832" } }
```

`aconiq export` and `GET /api/v1/model` write it, and the browser import reads
it; the URN spelling `urn:ogc:def:crs:EPSG::25832` is accepted on the way in.
A collection that declares nothing is read in the project's own CRS — in the
browser, `EPSG:4326`.

Declaring it matters for a projected file. Its coordinates are metric eastings
and northings, and read as `EPSG:4326` they are handed to the transform as
longitude and latitude, which refuses them as out of range. RFC 7946 deprecates
this member, and nothing here depends on a consumer honouring it: it is written
so a file Aconiq produced says what it is, and read so one can come back.

## Required Properties

- `id` (string or numeric, normalized to string)
- `kind` (string): one of
  - `source`
  - `building`
  - `barrier`
  - `receiver`
  - `calc-area`
  - `ground-zone`
  - `window`

### `source` Features

- `source_type` required: `point` | `line` | `area`
- Geometry compatibility:
  - `point` -> `Point` or `MultiPoint`
  - `line` -> `LineString` or `MultiLineString`
  - `area` -> `Polygon` or `MultiPolygon`

#### Sources mapped from imagery

A source someone traced from an image (P18 E2) carries the two review fields a
`window` carries, in the same shapes; a malformed one is `source.review.invalid`.
Both are optional. A source without them was taken from plans or an import and
is computed as it always was.

| Property        | Meaning                                                                                                                                                                                                                                                                                                                                                              |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `review_status` | `proposed`, `confirmed` or `rejected`.                                                                                                                                                                                                                                                                                                                               |
| `evidence`      | An array of objects, where the source was read from. A source traced over the map's LGLN orthophoto has one `kind: orthophoto` entry: the WMS GetMap request for its padded area as `source_id`, the SHA-256 of the response as `content_sha256` (absent, with a `note`, when none was had), `retrieved_at`, `licence` (`CC-BY-4.0`), `terms_url` and `attribution`. |

What a run does with them is `internal/sourcereview`'s, on both targets: a
`rejected` source is left out of every run, and a normative run over a
`proposed` one is refused unless it passes `--allow-unconfirmed` (the API's and
MCP's `allow_unconfirmed`), the opt-in that lifts the facade-receiver gate too.
A `proposed` source the run leaves out as another standard's — a rail line
under `rls19-road`, a road under the normative Schall 03 chain — is neither
refused nor counted as proposed, only as left out. With the opt-in, provenance
and the run summary carry `source_proposed_count`; `source_rejected_count` is
recorded whenever a source was left out.

### `building` Features

- `height_m` required and `> 0`. Missing is `building.height.required`, zero or
  negative is `building.height.invalid`. It is required rather than defaulted
  because it is a screening input: ISO 9613-2 reads it for the line-of-sight
  test, so a number chosen here would change computed levels without saying so.
- `height_source` optional — see [Height provenance](#height-provenance).
- Geometry must be `Polygon` or `MultiPolygon`

### `barrier` Features

- `height_m` required and `> 0`
- `height_source` optional — see [Height provenance](#height-provenance).
- Geometry must be `LineString` or `MultiLineString`

### `receiver` Features

- `height_m` required and `> 0`
- Geometry must be `Point`
- Optional for 16. BImSchV traffic-noise assessment on explicit receivers:
  - `bimschv16_area_category`
  - accepted examples:
    - `allgemeines Wohngebiet`
    - `Mischgebiet`
    - `Gewerbegebiet`
    - `Krankenhaus`
  - the current assessment/export slice uses explicit receiver IDs plus this
    property to compare `LrDay`/`LrNight` against the legal threshold table

#### Receivers imported from SoundPLAN

A SoundPLAN Immissionsort is a facade position **plus the floor geometry of the
building behind it**, and SoundPLAN evaluates it once per floor. `aconiq import
--from-soundplan` therefore emits one `receiver` feature per (immission point,
floor), at `soundplan-receiver-<obj_id>-f<floor>`, each at that floor's own
height above ground. Those features carry:

| property                             | meaning                                                                             |
| ------------------------------------ | ----------------------------------------------------------------------------------- |
| `soundplan_obj_id`                   | The SoundPLAN object id. It is the `ObjID` column of `RREC*.abs`.                   |
| `soundplan_floor`                    | The floor, counting from 1. `0` means the column could not be expanded — see below. |
| `soundplan_floor_count`              | How many floors the immission point declares.                                       |
| `soundplan_receiver_name`            | The Immissionsort's name, which in practice is the building's address.              |
| `soundplan_z_m`                      | The floor's absolute elevation.                                                     |
| `soundplan_ground_height_m`          | The ground elevation SoundPLAN cached for the point; `height_m` is the difference.  |
| `soundplan_limit_day_db`             | The day threshold the SoundPLAN project assesses this point against.                |
| `soundplan_limit_night_db`           | The night threshold.                                                                |
| `soundplan_floor_attributes_missing` | Present and `true` only on an unexpanded point.                                     |

`aconiq compare` matches against the SoundPLAN reference table on
`(soundplan_obj_id, soundplan_floor)`, which is the key `RREC*.abs` is itself
indexed by, so the correspondence is exact rather than geometric.

An immission point whose floor attributes could not be decoded, or whose
geometry puts a floor at or below ground level, is **not** expanded: it becomes
a single receiver at the project's default receiver height carrying
`soundplan_floor: 0`, and the import warns naming the point. Such a receiver has
no usable key and will not match a reference row.

#### Facade receivers

A facade Immissionsort is an ordinary `receiver` feature that also says which
building edge and storey it stands on and why it has its height. The properties
and the facade key are specified in
[`docs/research/facade-receivers.md`](research/facade-receivers.md), section
Data model. Each one is optional and is checked only where present; a property
written as `null` counts as absent, so a receiver carrying none of them is
validated exactly as before.

| property             | shape                                                    |
| -------------------- | -------------------------------------------------------- |
| `placement_rule`     | A placement rule id, listed below.                       |
| `facade`             | The facade key, an object; see below.                    |
| `storey`             | Integer `>= 0`; 0 is the ground floor.                   |
| `station_u_m`        | Finite number `>= 0`: metres along the edge from `from`. |
| `slab_height_source` | `measured`, `levels` or `assumed`.                       |
| `review_status`      | `proposed`, `confirmed` or `rejected`.                   |

The placement rule ids are `rls19-facade`, `schall03-facade`, `rls19-balcony`,
`rls19-outdoor-area`, `schall03-outdoor-area`, `talaerm-window` and
`talaerm-buildable-edge`. The facade key is

```json
"facade": {
  "building_ref": "b1",
  "part": 0,
  "ring": 0,
  "edge": 3,
  "from": [500010.0, 5800020.0],
  "to": [500018.5, 5800022.5]
}
```

`building_ref` is the `id` of a `building` feature. `part`, `ring` and `edge`
are integers `>= 0` indexing that building's **canonical** footprint, so they do
not depend on the vertex order, orientation, or part and hole order the building
was written in. `from` / `to` are the edge's endpoints in the project CRS, kept
as a check; they must be `[x, y]` arrays of two numbers, the only spelling a
reprojection moves.

| Code                         | Level   | Raised when                                                       |
| ---------------------------- | ------- | ----------------------------------------------------------------- |
| `receiver.facade.invalid`    | error   | A property above does not have its shape; one issue per property. |
| `receiver.facade.unresolved` | warning | `facade.building_ref` names no `building` feature in the model.   |
| `receiver.facade.moved`      | warning | The building exists, but the key no longer names its edge.        |

`receiver.facade.invalid` also refuses a `building_ref` of the form
`citygml-building-<n>`. That is the CityGML import's fallback for a building
without a `gml:id`, an index into the file that does not survive a re-import,
so such a building cannot carry facade receivers until it has a stable id.

`receiver.facade.moved` is raised when the building's footprint cannot be read,
has no edge at (`part`, `ring`, `edge`), or has one whose endpoints lie more
than 1 mm (Euclidean) from the stored `from` / `to`. 1 mm is far above what a
CRS round trip does to a coordinate and far below any real edit of a footprint.

The last two are warnings on purpose. Both describe a receiver whose building
changed under it, which is what re-importing a newer building source does, and
that import has to succeed. A normative run refuses them instead; re-attaching
such a receiver to a building is an explicit, reviewed step, never a side
effect of validation.

### `calc-area` Features

- Geometry must be `Polygon` — **not** `MultiPolygon`. A disjoint multi-part
  area would be reduced to one bounding box spanning the gap between its parts,
  which would compute receivers over ground the drawing explicitly excluded.
- No `height_m`: a calculation area is a footprint on the ground, not an object
  sound travels around.
- **At most one per model.** Two areas have no honest resolution — the union
  bounding box covers ground the user drew around, and picking the first one
  makes a run's extent depend on feature order in the file. A second one is
  rejected with `model.calc_area.duplicate`, naming the second feature.
- Like every other feature, it requires an `id`.

The calculation area is the extent the **automatic receiver grid** is built
over, replacing the extent of the sources. `grid_padding_m` is still applied to
it, so set `grid_padding_m=0` to use the drawn area exactly. `aconiq run` and
`POST /api/v1/runs` honour it identically, because it travels in the model file
rather than in the run request.

It has no effect in `custom` receiver mode: explicit `receiver` features are
used as they are, and no grid is built.

`aconiq compare` reads the same feature when it compares a run against imported
SoundPLAN grid maps, so that the comparison covers the ground the run actually
computed. A SoundPLAN bundle also records its own calculation area in
`.noise/model/soundplan-import-report.json`, which is used only when the model
carries no `calc-area` feature; `calc_area_source` in the comparison artifact
says which of the two was used.

`calc_area_role` says what that area then did. It is `receiver_placement` when
the raster receivers are synthesized over the area scanline by scanline, and
`row_direction_only` when the grid map's own origin and spacing were usable: the
decoded values exist at those cells and nowhere else, so the receivers go there
and the calculation area only decides which way the rows run.

### `ground-zone` Features

- `ground_factor` required, a finite number within `[0,1]`: 0 for acoustically
  hard ground, 1 for porous ground. It is **required rather than defaulted** —
  a zone whose factor is missing is indistinguishable from ground the model says
  nothing about, which the run already answers with its global `ground_factor`
  parameter, so defaulting it here would let a typo in the property name read as
  hard ground. Missing is `groundzone.factor.required`, out of range is
  `groundzone.factor.invalid`.
- Geometry must be `Polygon` — **not** `MultiPolygon`, for `calc-area`'s reason:
  a multi-part zone is a shape the UI cannot draw, and refusing one now settles
  how its parts combine before anything needs them to.
- No `height_m`: a ground zone is a footprint on the ground, not an object sound
  travels around.

A ground zone is where ISO 9613-2 Abschnitt 7.3.1's three regions get their
ground factors. The standard splits each propagation path into a source region
reaching 30·h_s from the source, a receiver region reaching 30·h_r back from the
receiver, and the middle region between them; G for a region is the porous
fraction of its ground, so a region crossing several zones resolves to the
**length-weighted mean** of their factors over its own span. Ground no zone
covers takes the run's global `ground_factor`, which is why a model with no
zones computes exactly what it always did.

Zones may overlap; the **first one in file order wins** over the stretch they
share, so the answer never depends on iteration order.

Only `iso9613` reads them today. Other standards ignore the kind rather than
refusing it, the way they ignore the vocabularies that are not theirs.

### `window` Features

A window in a building's facade (P18 C1). It is a rectangle in the frame of
the facade it belongs to, specified in
[`docs/research/facade-receivers.md`](research/facade-receivers.md), The facade
frame: `u` along the edge from its start vertex, `z` above the ground.

| property        | shape                                                                                                                                                                                                                                                                                                                              |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `facade`        | Required. The facade key, as on a facade receiver: the building edge the window is in.                                                                                                                                                                                                                                             |
| `window`        | Required. `{u_m, sill_z_m, width_m, height_m}`: the u of its left edge, its sill height, its width and height, in m.                                                                                                                                                                                                               |
| `sensitive`     | `true` for a window of a _schutzbedürftiger Raum_. Absent is `false`: the window is kept as context.                                                                                                                                                                                                                               |
| `review_status` | `proposed`, `confirmed` or `rejected`. Absent is `proposed`.                                                                                                                                                                                                                                                                       |
| `evidence`      | An array of objects, where the placement came from (facade-receivers.md, Receiver properties). An entry's `content_sha256`, where present, is 64 lowercase hex digits; its `transform`, where present, is `{image_points, facade_points}`, four `[x, y]` pairs each, that solves to a homography (a site photo's corners, P18 D1). |

- Geometry must be `Point`: the window centre on the facade plane. It is there
  for the map; nothing places from it, and the frame decides where the window is.
- No `height_m`: the window's size is its `window` property.
- The id must not contain `/`, which separates the parts of the receiver ids
  placed at it.

| Code                          | Level   | Raised when                                                                                          |
| ----------------------------- | ------- | ---------------------------------------------------------------------------------------------------- |
| `window.invalid`              | error   | A property above is missing or does not have its shape; one issue per property.                      |
| `window.geometry.invalid`     | error   | The geometry is not a `Point`.                                                                       |
| `window.facade.unresolved`    | warning | `facade.building_ref` names no `building` feature in the model.                                      |
| `window.facade.moved`         | warning | The building exists, but the key no longer names its edge (as for a receiver).                       |
| `window.frame.outside`        | warning | `u_m + width_m` runs more than 1 mm past the end of the edge, measured in metres.                    |
| `window.frame.above_building` | warning | `sill_z_m + height_m` is more than 1 mm above the building's `height_m`: no storey holds the window. |

The warnings are warnings for a facade receiver's reason: a re-import that
changed the building has to succeed. `aconiq run --receiver-mode facade`
refuses to place at a sensitive window that has one, for every standard, and
`aconiq reattach-facades` re-keys a window as it re-keys a receiver. Unlike a
receiver's position, the window's `Point` moves with the key: to its centre on
the new edge. It moves no window down, so one above its building stays for a
person to correct.

The model editor shows all six before a save, in both modes: it checks the
model through the WASM kernel, with the code `aconiq validate` runs.

No standard computes over a window. `aconiq run --receiver-mode facade` places
one point per sensitive window that is not `rejected`, in place of the station
grid on that window's facade, at the standard's rule: `rls19-facade` 0.05 m out
at the window head + 0.2 m (Schall 03's relation, recorded as borrowed in
`height_basis`), `schall03-facade` on the facade at the same height, and
`talaerm-window` (ISO 9613-2) 0.5 m out at the window centre. The point
inherits the window's `review_status`, and the run records
`facade_window_count` and `facade_window_height_basis` in its provenance. A
sensitive window on a party wall refuses the run rather than being dropped. `aconiq import --windows` writes window
features from a window list.

A CityGML import writes them too, from each LoD3 `bldg:Window` in a
`WallSurface` (P18 C1b). The window goes on the one edge of its building
whose line every vertex of its outline lies within 0.5 m of (a window sits in
its reveal) and inside whose span it falls; `u_m` and `width_m` are the
outline's extent along that edge, `sill_z_m` and `height_m` its extent in z
above the building's base, the lowest z of its `GroundSurface` (of its
geometry, for a building or part without one). It is
`proposed` and not `sensitive`, since LoD3 says where a window is and never
what the room behind it is used for, and its `evidence` is
`{kind: "citygml-lod3", source_id: <gml:id>, content_sha256: <the file's>}`.
A window in a roof or another non-wall surface, one in no facade plane or in
two, one without an inline 3D outline (an `xlink:href` or implicit geometry
is not followed), and every `bldg:Door` are not imported. A window across a
vertex where a wall turns by nothing, splitting it into two collinear edges,
lies wholly on neither and is not imported either. The
`openings` section of `.noise/model/citygml-import-report.json` and the
command's output name each one and why.

An agent writes them through `aconiq mcp`'s `propose_windows`
(`POST /api/v1/facades/windows`, P18 D2): `proposed`, not `sensitive`, only
new ids, each with at least one `evidence` entry of a known `kind` with a
`source_id` and a `content_sha256`. Each entry also carries
`transmission_basis`, the per-engagement decision the server was started
under (`aconiq mcp --photo-transmission`), which records that the image could
be sent to the model that read it.

Validation cross-checks the windows against their building's geometry
(P18 D3). Both checks are review flags: warnings that refuse neither a save
nor a facade run, on the building's feature id. Neither counts a rejected
window or one whose key is unresolved or moved. OSM's `building:levels`
leaves roof storeys out, so a facade with dormer or attic windows can trip the
row check on a count that is right; reject or re-check those windows rather
than the count.

| Code                          | Level   | Raised when                                                                                                                                                                                                                                          |
| ----------------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `building.levels.disagrees`   | warning | The building's `building:levels` (a positive integer) is less than the rows one facade's window sills form (a new row above a 1 m gap), or its `height_m`, when `height_source` is neither `levels` nor `assumed`, gives a storey outside 2.2–4.5 m. |
| `facade.windows.no_candidate` | warning | A facade carries a window while another footprint stands against all of it, so facade mode places no point there. The issue's `facade` names the edge (`{part, ring, edge}`).                                                                        |

## Standard-Specific Geometry Conventions

The normalized model stays standard-agnostic, but some standards consume extra
geometry conventions from feature properties.

### RLS-19 Road

- Line sources may use `LineString` / `MultiLineString` coordinates in either
  `2D` (`[x, y]`) or `3D` (`[x, y, z]`) form.
- A source feature may optionally provide `lane_count` to derive the normative
  source line automatically from the reference line. `lane_count` is the number
  of lanes of **one direction group** — the lanes the line's traffic runs in —
  not of the whole road. The current implementation applies the Bild 6
  lane-count placement rules with right-hand traffic and a default 3.5 m lane
  width, offsetting to the right of the line's direction. The automatic receiver
  grid is laid over the lines so offset, in the CLI and in browser mode. No other
  property is read as a lane count: `lanes` is not, and a source carrying `lanes`
  without `lane_count` gets the `source.lanes.ignored` validation warning.
- Both OSM imports (`aconiq import --from-osm` and the browser's) keep a
  highway's lane tags as tagged, as numbers where they parse, and derive
  `lane_count` only where the tags say what it is:

  | Property             | From OSM tag     |
  | -------------------- | ---------------- |
  | `osm_lanes`          | `lanes`          |
  | `osm_lanes_forward`  | `lanes:forward`  |
  | `osm_lanes_backward` | `lanes:backward` |
  | `osm_oneway`         | `oneway` (text)  |

  OSM's `lanes` counts both directions of a two-way road. So a way tagged
  `oneway` = `yes`, `true`, `1` or `-1` gets `lane_count` = `lanes` when `lanes`
  is an integer ≥ 1, and a two-way or untagged way gets no `lane_count` and is
  computed on its axis. A `oneway=-1` way runs against its node order, so its
  line is reversed on import and the offset falls to the right of the traffic.

- A road split into its two direction groups (`roadsplit`, answered by
  `POST /api/v1/sources/split-road` and the browser's `splitRoad`) becomes two
  line sources with the ids `<id>-forward` and `<id>-backward`. Each carries
  `split_from` — the id of the road it was split from, a string the run does
  not read — its own `lane_count`, its share of every `traffic_*` count,
  `inherited_traffic_share`, and `review_status` = `proposed`. The forward half
  runs in the drawn direction, the backward half reversed, each moved onto its
  own carriageway; the backward half's `gradient_percent` (or
  `road_gradient_percent`) changes sign, because the gradient is signed along
  the direction of travel. `evidence` is not carried over: the halves are new
  lines, and an image they were traced
  from is recorded on them afresh. `osm_*` keys are kept. A rail line — one with
  `railway`, a `rail_*` or `schall03_*` property or a train count — is refused.
- `inherited_traffic_share`, in (0, 1], is the share of the run-wide traffic
  defaults a road source takes for the counts it does not carry itself; absent
  means all of them. A split sets it, so that two halves of a road without
  counts of its own carry the run's traffic once. It never scales a `traffic_*`
  property of the feature. `rls19-road`, `cnossos-road` and `bub-road` read it.

- `building_height_m` (the height of the buildings along the road) and
  `street_width_m` (the distance between the facing facades), both `>= 0`, give
  a road with buildings on both sides its Mehrfachreflexionszuschlag (Gl. 9):
  2 · `building_height_m` / `street_width_m`, at most 1.6 dB. If either is
  absent or 0 there is no surcharge; no run parameter stands in for it.
  `reflection_surcharge_db`, written by earlier versions of the editor, is kept
  and not read; the editor warns about it
  (`source.rls19.reflection_surcharge.unread`), a save and `aconiq validate` do
  not.
- When `3D` coordinates are present, the vertex `z` values are mapped to
  per-vertex road elevations for rising / descending roads.
- Alternatively, a source feature may provide:
  - `elevation_m`: one uniform elevation for the whole line, or
  - `centerline_elevations`: one elevation value per line vertex.
- For explicit per-direction modeling inside one source feature, RLS-19 also
  accepts `properties.rls19_directional_sources`, an array of objects where
  each entry defines one directional line source with:
  - `centerline` or `coordinates`
  - optional `id` / `direction_id` / `direction`
  - optional `lane_count`
  - optional per-direction acoustic overrides such as `traffic_day_*`,
    `traffic_night_*`, `speed_*_kph`, `surface_type`, `gradient_percent`,
    `junction_type`, `junction_distance_m`, `building_height_m`, `street_width_m`,
    `elevation_m`, and `centerline_elevations`
- The coordinates of directional sources are in the project CRS, like the
  feature's geometry. An RLS-19 run computes these lines instead of that
  geometry, in the CLI and in browser mode, and lays its automatic receiver grid
  over them. The app's map draws both, these lines dashed and without the
  offset `lane_count` gives them, and cannot change them: moving the road on
  the map leaves them where they are.
- If directional sources would resolve to different `surface_type` values, the
  input must already be harmonized to a single shared surface choice that
  reflects the larger per-direction correction.
- A `source` feature with `source_type: area` under `rls19-road` is a Parkplatz,
  not a road; see the next section.
- A rail source is left out, the mirror of the Schall 03 rule below: a `source`
  carrying a rail marker (`railway`, a `rail_*` or `schall03_*` key, or a
  `*_trains_per_hour` count) and no road data — whatever its `source_type`, so a
  model may hold the tracks and Rangier sources a Schall 03 run computes.
  The road data are the road keys of that rule: `highway`, `lane_count`,
  `street_width_m`, `speed_pkw_kph`, `speed_lkw1_kph`, `speed_lkw2_kph`,
  `speed_krad_kph`, and any `road_*`, `rls19_*` or `traffic_*` key other than a
  train count. An empty value marks nothing. `run.log` counts the sources left
  out and names the first 20: `rls19_left_out_sources=N ids=…`, and the run
  summary counts them as `left_out_source_count` (written only when there are
  any). A source carrying both road data and a rail marker is refused, naming
  both keys. A line with neither is a road and takes the run-wide traffic
  defaults. Browser mode applies the same rule through the kernel's
  `reviewSources` (`roadrail`).

A surface/speed pairing that Tabelle 4a crosses out is refused rather than
computed as `D_StrO = 0` — `OPA` at or below 60 km/h, for instance. The error
names the vehicle group, the speed property and the band the row is tabulated
in. The check skips Kräder, for which Nr. 3.3.3 prescribes zero, and any vehicle
group with no traffic in either period.

### RLS-19 Parkplatz (§3.4)

A Parkplatz is a `source` feature with `source_type: area` and a single
`Polygon`. The polygon supplies both the Stellplatzfläche `P` and the centroid
the lot is propagated from, so neither is asserted by hand — a mistyped centroid
is the input that would silently move the level.

A polygon hole is subtracted from both the Stellplatzfläche and the centroid, so
a lot with a building in the middle is propagated from the Flächenschwerpunkt of
what is left — Nr. 3.2 puts the substitute point source "im Flächenschwerpunkt
jeder Teilfläche". A single-part `MultiPolygon` is accepted as a Polygon by
another spelling.

There is deliberately **no** `rls19_parking_area_m2` property: Eq. 10's
`−10·lg[P/1m²]` cancels when the lot is propagated as a total-power point
source, so such a property would be a required value that provably changes no
output.

A `MultiPolygon` is refused. The number of Stellplätze `n` can be neither split
across parts nor duplicated once per part, and §3.4 asks for a Parkplatz to be
divided into Teilflächen (Bild 10) — which is a modelling decision, so each
Teilfläche is its own feature with its own `n`.

Like the `schall03_*` vocabulary, the enumerations are carried as names rather
than ordinals: both are row identifiers of a published table, and a row ordinal
moves when the table does.

| Property                                  | Required                                      | Meaning                                                                                             |
| ----------------------------------------- | --------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `rls19_parking_num_spaces`                | yes                                           | Number of Stellplätze `n`, an integer ≥ 1                                                           |
| `rls19_parking_type`                      | yes                                           | Tabelle 6 Parkplatztyp: `pkw` (0 dB), `motorrad` (+5 dB), `lkw-omnibus` (+10 dB)                    |
| `rls19_parking_facility_type`             | no                                            | Tabelle 7 Parkplatztyp: `park-and-ride`, `tank-rastanlage`. Seeds both movement rates               |
| `rls19_parking_movements_per_space_day`   | unless `rls19_parking_facility_type` is given | Movements `N` per space and hour, 06–22 Uhr. An arrival and a departure each count as one movement  |
| `rls19_parking_movements_per_space_night` | unless `rls19_parking_facility_type` is given | The same for 22–06 Uhr                                                                              |
| `elevation_m`                             | no (default `0`)                              | Absolute Z of the parking surface. Polygon `z` ordinates are ignored; this is the elevation channel |

Omissions are errors, not defaults. An omitted `rls19_parking_type` does not
mean Pkw, and an omitted movement rate does not mean zero — a rate of zero is
the silence sentinel, which would report an occupied Parkplatz as inaudible. An
**explicitly stated** `0` is legal and means exactly that: a period with no
movements.

A stated `rls19_parking_facility_type` seeds both rates from Tabelle 7, and an
explicit rate then overrides its own period. Nr. 3.4.1 admits the Tabelle 7
standard values only where no suitable project-specific survey exists, so
stating the rates is the primary case; and Tabelle 7 carries only those two
rows, so an ordinary public car park has no standard rate to fall back on.

Parkplatz contributions are shielded by `barrier` and `building` features, and
reflect off `building` features and explicit reflectors, on the same §3.5 and
§3.6 chain road sources use. Eq. 3 gives the level of a Parkplatzteilfläche as
`L_W'' + 10·lg[P] − D_A − D_RV1 − D_RV2` and Eq. 1 sums Teilstücke and
Teilflächen "jeweils einschließlich etwaiger Spiegelschallquellen", so the two
source shapes differ only in how their sound power is composed. The remaining
deviations are listed in `docs/conformance/rls19-konformitaetserklaerung.md`.

### Schall 03 Rail

Schall 03 has two computation chains, and the properties are namespaced so they
cannot be confused. The `rail_*` properties feed the non-normative preview data
pack only; the `schall03_*` properties below feed the normative Anlage-2 chain.
A run resolves to the normative chain when at least one `source` feature carries
`schall03_operations` or `schall03_yard_kind`, and fails otherwise unless the
preview chain is opted into with `--param schall03_engine=preview`. See
`docs/conformance/schall03-konformitaetserklaerung.md`.

The normative chain computes every track (a `source` carrying
`schall03_operations`) and every source of a Rangier- oder Umschlagbahnhof (one
carrying `schall03_yard_kind`, below). Of the other sources:

- Another standard's source is left out. A source is one when it carries
  another standard's emission data and no rail marker. The data are the keys
  the other modules' extractions read and only their sources carry: for roads
  `highway`, `lane_count`, `street_width_m`, `speed_pkw_kph`, `speed_lkw1_kph`,
  `speed_lkw2_kph`, `speed_krad_kph`; for industry `operation_day_factor`,
  `operation_evening_factor`, `operation_night_factor`; for aircraft
  `airport_id`, `runway_id`, `reference_power_level_db`, `engine_state_factor`,
  `bank_angle_deg`, `lateral_offset_m`, `movement_day_per_hour`,
  `movement_evening_per_hour`, `movement_night_per_hour`,
  `track_start_height_m`, `track_end_height_m`; and any `road_*`, `rls19_*`,
  `iso9613_*`, `industry_*`, `aircraft_*` or `traffic_*` key other than a
  `*_trains_per_hour` count. The rail markers are `railway`, a `rail_*` or
  `schall03_*` key, and a `*_trains_per_hour` count. An empty value marks
  nothing. `run.log` counts the sources left out and names the first 20:
  `schall03_left_out_sources=N ids=…`.
- A rail line without `schall03_operations` — a source carrying a rail marker,
  such as an OSM `railway` or a CNOSSOS `rail_*` line — is refused by its id,
  also when it carries another standard's data as well: give it
  `schall03_operations`.
- A source with no standard's data at all is refused by its id.

A source with `review_status: rejected` is left out of every run before this
point, as above.

On a `source` feature with `source_type: line` (a track):

- `schall03_operations` (**required** for the normative chain): a non-empty
  array, one entry per train type operating on the segment. Each entry gives
  either
  - `zugart`: a name from Beiblatt 1 (Eisenbahn, Tabelle 4) or Beiblatt 2
    (Straßenbahn), which supplies both the Fz composition and a default speed —
    e.g. `ICE-3-Vollzug`, `Nahverkehrszug-ET`, `Gueterzug-E-Lok`,
    `Niederflur-ET`; or
  - `fz_composition`: an array of `{ "fz": <Fz-Kategorie>, "count": <n> }`,
    where `fz` is 1–10 for Eisenbahn and 21–23 for Straßenbahn vehicles;

  plus `trains_per_hour_day` and `trains_per_hour_night`, an optional
  `speed_kph` (required when no `zugart` supplies one; it overrides the Zugart
  default when both are present), and an optional `train_type` label.

- `schall03_strecke_max_kph` (**required**): Streckenhöchstgeschwindigkeit in
  km/h. The effective speed per Nr. 4.3 / Nr. 5.3.2 is derived from this and the
  operation speed.
- `schall03_fahrbahn`: Eisenbahn track type (Tabelle 7) — `schwellengleis`
  (default, the reference type carrying no correction), `feste-fahrbahn`,
  `feste-fahrbahn-mit-absorber`, `bahnuebergang`.
- `schall03_s_fahrbahn`: Straßenbahn track type (Tabelle 15) —
  `schwellengleis` (default), `strassenbuendig`, `begruent-tief`,
  `begruent-hoch`.
- `schall03_surface`: active surface measure (Tabelle 8) — `none` (default),
  `bug`, `schienenstegdaempfer`, `schienenstegabschirmung`.
- `schall03_bridge_type`: 0 (default, no bridge) to 4, per Tabelle 9
  (Eisenbahn) or Tabelle 16 (Straßenbahn).
- `schall03_bridge_mitigation`: boolean, K_LM noise reduction on the bridge.
- `schall03_curve_radius_m`: curve radius in metres; 0 (default) means straight.
- `schall03_is_station`: boolean, Nr. 4.3 Personenbahnhof/Haltepunkt — raises
  the effective Eisenbahn speed to at least 70 km/h.
- `schall03_permanently_slow`: boolean, Nr. 5.3.2 exception for Straßenbahn
  sections permanently at v ≤ 30 km/h.
- `schall03_track_features`: array of the Nr. 5.3.2 track features the 50 km/h
  substitute speed is scoped to. Each entry is an object with `kind`
  (`weiche`, `kreuzung` or `haltestelle`) and the coordinates `x` and `y`. Each
  feature is projected onto the track centerline and substitutes the speed over
  25 m on either side; a track that declares none keeps the substitution over
  its whole length. A feature more than 25 m from the centerline is rejected,
  and the array cannot be combined with `schall03_permanently_slow`, whose
  exception presupposes a section carrying none of these features.
- `schall03_water_body_fraction`: 0–1, the share of the source–receiver path
  crossing water (Gl. 16).
- `elevation_m`: the **absolute Z** of the Schienenoberkante, shared with the preview path. The
  normative chain measures every height against the ground under the receiver, which it reads from
  an imported GeoTIFF DTM (`aconiq import --terrain`), so a project with no terrain places that
  ground at Z = 0 — and there `elevation_m` is read as a height above ground, which is what a model
  written without a DTM means by it.
- `schall03_yard_movements`: boolean, default false. When true the track is a
  yard movement track of a Rangier- oder Umschlagbahnhof (Tabelle 10, rows 2
  and 3): its operations are the yard's own movements, each one event, computed
  from Beiblatt 1 at 70 km/h as the Festlegungen zu Tabelle 10 fix, with the
  rolling noise of every vehicle and the aggregates and drive of the driven
  ones at Höhenbereich 1 and 2. The speed a `zugart` supplies is dropped; a
  `speed_kph` on an operation, `schall03_strecke_max_kph`,
  `schall03_is_station`, `schall03_curve_radius_m` (yard curve noise is the
  `kurvenfahrgeraeusch` source below), `schall03_permanently_slow` and
  `schall03_track_features` are refused. `schall03_strecke_max_kph` is not
  required. The other track properties apply as on a Strecke.

A track carrying any other `schall03_yard_*` property is refused: those belong
to a Rangier source.

#### Rangier- und Umschlagbahnhöfe

A `source` feature carrying `schall03_yard_kind` is a source of a Rangier- oder
Umschlagbahnhof (Tabelle 10): a Beiblatt 3 data sheet, or Abdrücken. It cannot
also carry `schall03_operations`. Its geometry is the one Beiblatt 3 gives the
kind — a `Point` (`source_type: point`) for a Punktschallquelle, a `LineString`
(`source_type: line`) for a Linienschallquelle — and the other is refused. Each
point of a `MultiPoint` and each line of a `MultiLineString` becomes a source of
its own with the feature's full counts, its id suffixed `-01`, `-02`, ….

| `schall03_yard_kind`            | Geometry | Beiblatt 3 / Tabelle 10                                         | Also requires                                 |
| ------------------------------- | -------- | --------------------------------------------------------------- | --------------------------------------------- |
| `kurvenfahrgeraeusch`           | line     | Kurvenfahrgeräusch, r ≤ 300 m (Tabelle 11 row 4)                |                                               |
| `gleisbremse`                   | point    | Gleisbremse, i = 2–10 (Tabelle 11 rows 5–8)                     | `schall03_yard_brake`                         |
| `retarder_verzoegerungsstrecke` | point    | Retarder, Verzögerungsstrecke (row 9)                           |                                               |
| `retarder_beharrungsstrecke`    | line     | Retarder, Beharrungsstrecke (row 9)                             | `schall03_yard_retarders_per_m`               |
| `retarder_rangieren`            | line     | Retarder, Rangieren über die Beharrungsstrecke (row 9)          | `schall03_yard_retarders_per_m`               |
| `hemmschuhauflauf`              | point    | Hemmschuhauflaufgeräusch (row 10)                               |                                               |
| `auflaufstoss`                  | point    | Auflaufstoß (rows 11 and 12)                                    | `schall03_yard_technik`                       |
| `anreissen_abbremsen`           | line     | Anreißen und Abbremsen lose gekuppelter Wagen (row 13)          |                                               |
| `abdruecken`                    | line     | Abdrücken (Tabelle 10 row 5), from Beiblatt 1 at Höhenbereich 2 | `schall03_yard_fz`, `schall03_yard_speed_kph` |

- `schall03_yard_events_per_hour_day`, `schall03_yard_events_per_hour_night`
  (**required**): n of Gl. 3 and Gl. 4, events (or units) per hour averaged
  over the period, finite and ≥ 0; 0 is a silent period. For `abdruecken` they
  are the pushing operations per hour.
- `schall03_yard_brake`: the Gleisbremse of a `gleisbremse` —
  `zulaufbremse`, `talbremse_tw_ohne_segmente`, `talbremse_tw_gg_segmente`,
  `schalloptimiert`, `talbremse_tw_segmente`,
  `richtungsgleisbremse_twe_segmente`, `gummiwalkbremse`, `few_talbremse`,
  `schraubenbremse`.
- `schall03_yard_brake_elements`: whole number ≥ 1, the elements of about
  1.2 m of a `schraubenbremse`, whose Beiblatt 3 level is for one; required
  there and refused elsewhere.
- `schall03_yard_retarders_per_m`: n_ret, retarders per metre of track, > 0.
- `schall03_yard_technik`: the Rangiertechnik of an `auflaufstoss`, `modern`
  (vollautomatische Anlage) or `aelter`.
- `schall03_yard_friction_modifier`: boolean, default false. Reibmodifikatoren
  permanently prevent squealing here, which earns the K_LA of Tabelle 11; only
  rows 4 to 6 give one (`kurvenfahrgeraeusch`, and a `zulaufbremse`,
  `talbremse_tw_ohne_segmente`, `talbremse_tw_segmente`,
  `richtungsgleisbremse_twe_segmente` or `few_talbremse`), and it is refused on
  any other source.
- `schall03_yard_fz`: the Beiblatt 1 Fahrzeug-Kategorie of the pushing loco of
  an `abdruecken`, 7 (E-Lok) or 8 (V-Lok).
- `schall03_yard_speed_kph`: the speed the loco pushes at, finite and > 0.
  Anlage 2 fixes none, so it is **required** on `abdruecken`, and the run log
  names the speed and the loco each run is computed with.
- `elevation_m` and `schall03_water_body_fraction`: as on a track — the
  absolute Z of SO/FO under the source, and the share of the path over water.
  Beiblatt 3's source height is added to `elevation_m`.

Each of the parameters above is refused on a kind that does not take it. What
the norm fixes cannot be set: a `height_m` on a Rangier source, and keys such as
`schall03_yard_kl` or `schall03_yard_height_m`, are refused — Tabelle 11 fixes
`K_L`, and Beiblatt 3 the source height (for Abdrücken, Höhenbereich 2 of
Tabelle 10). So is any other `schall03_yard_*` key, and any track or barrier
property (`schall03_strecke_max_kph`, `schall03_fahrbahn`, …).

The counts are the user's. Aconiq does not apply the Festlegungen zu Tabelle 10,
Zeilen 8 und 9, which distribute the Hemmschuh and Auflaufstoß events over the
thirds of the Gleisharfe of a Richtungs- or Nachordnungsgruppe (15, 25 and 60
percent): place one point source per position, each with the count it carries.

Two readings are recorded in `run.log` (`schall03_rangier_note`) on every
source they touch: Tabelle 11 has no row for the `gummiwalkbremse`, which is
computed with K_L = 0 dB, and Beiblatt 3's L_W'A = 75 dB for
`anreissen_abbremsen` refers to a Rangiergruppe of 20 Wagen (400 m) and is used
unscaled, whatever the group or the line. A third note names the speed and the
loco of each `abdruecken`.

A model of a yard alone, with no Strecke, runs; the auto receiver grid spans
the yard's sources, point sources included. The receiver table carries the
total L_r; the Strecke and Rangier shares are not yet in the output. The
preview chain refuses a Rangier source.

On a `barrier` feature (`LineString`, `height_m` required): each consecutive
vertex pair becomes one barrier panel of that height.

- `schall03_reflective`: boolean, default false. A reflective barrier is
  additionally treated as a reflecting wall, and Gl. 20's D_refl applies.
- `schall03_base_height_m`: height of the absorbing Sockel, read only when the
  barrier is reflective (Gl. 20).
- `schall03_thickness_m` and `schall03_parallel_edges`: for wide barriers with
  double diffraction (Gl. 22, Gl. 25).
- `schall03_wall_surface`: Tabelle 18 category used when the barrier reflects —
  `hard` (default), `building`, `absorbing`, `highly-absorbing`.

A low noise wall is computed lower than it is built (Nr. 6.5). A panel whose
nearest point is less than 2 m from the nearest track axis (the centerline of a
`source` carrying `schall03_operations`), and whose top stands more than 0.5 m
and less than 1.0 m above that track's Schienenoberkante, is computed with that
height above the rail reduced by 30 percent. Both limits are excluded: a top
exactly 0.5 m or 1.0 m above the rail, or a panel exactly 2 m from the axis,
keeps its height.

- The height above the rail, h_LSW, is the ground where the panel is nearest
  to the track, plus `height_m`, less the track's `elevation_m`. A panel
  parallel to the track is nearest along a stretch, and the ground is read at
  the middle of it, whichever way the panel and the track are drawn; points
  less than 1 µm farther away count as equally near. Without a terrain the
  ground is Z = 0, so on level ground with the rail on it h_LSW is `height_m`;
  beside a rail 2 m up an embankment, a wall 2.8 m high is a low wall. Where an
  imported terrain has no height under that point, the panel keeps its height.
- The wall's foot stays where it is: the panel is computed `height_m` − 0.3·h_LSW
  high, for shielding and, on a reflective barrier, for the reflecting wall as
  well. `schall03_base_height_m` does not change, and the input checks read the
  height as built.
- Each panel is judged on its own, so a polyline that turns away from the track
  can be a low wall near it and a full-height one further on. A panel that
  reaches into the 2 m zone at one end only is lowered all along.
- Of two tracks equally near a panel, the first in the model decides.
- A `building` is no Schallschutzwand and is never lowered. Every panel of a
  `building` feature carries the feature's id as its building reference, which
  is what marks it as one; a scene assembled outside the GeoJSON import, as a
  library call or a JSON scenario, has to set `building_ref` on a building's
  panels for the same effect.

On a `building` feature (`Polygon`, `height_m` required):

Every edge becomes a shielding panel of the building's height, and all panels of
one footprint share an obstacle identity, so a way round it (Nr. 6.5) passes the
whole footprint and never cuts through it. Inner rings are courtyards: their
edges shield too, and no way round the building leads into one.
Shielding is unconditional: `height_m` is
already required on a `building` feature, so no model that validates today
starts failing.

- `schall03_reflecting_wall`: boolean, default false. When true, each
  edge additionally becomes a reflecting wall; `schall03_wall_surface` then
  defaults to `building`. Reflection stays opt-in because it raises levels for
  every model that never asked for it, and because reflection paths are
  enumerated to third order over every facade. Gl. 20's D_refl is never applied
  to a building wall — it is scoped to reflektierende Schallschutzwände mit
  absorbierendem Sockel.

## Import provenance

Importers stamp where a feature came from. None of these properties is read by a
standard; they exist so a reader, and the UI's merge step, can tell sources apart.

- `import_format` — `citygml` for a CityGML file import, `lgln-lod2` for a building
  from the LGLN LoD2 import (`POST /api/v1/import/lgln`, `aconiq import --from-lgln`). Both replace OSM
  buildings (`osm-way-*` ids) whose footprint centroid lies in the import box, and
  never a feature carrying `lgln-lod2`.
- `lgln_tile` — the LGLN tile id (`LoD2_32_<E km>_<N km>_1_ni`) the building came from.
- `citygml_source_id`, `citygml_class`, `citygml_function`, `citygml_usage`,
  `citygml_lod` — copied from the CityGML object.
- `citygml_parent_id` — set on a feature made from a `BuildingPart`: the `gml:id` of
  the `Building` it belongs to. Each part is its own feature with its own
  `height_m`, because LoD2 data splits a building exactly where its roof height
  changes.

A CityGML building's `height_m` is its `measuredHeight`, or else the Z extent of
its geometry. In the LGLN data that is ground to highest roof point — the ridge,
not the eaves. A footprint that crosses itself is skipped and reported, rather
than letting validation refuse the whole file.

## Height provenance

`height_source` is an optional property on any feature that carries `height_m`.
It is written by an importer rather than by a reader, and it takes one of two
values:

- `levels` — the height was derived as `building:levels` × 3.0 m. The storey
  count is a tag; the 3 m a storey is not, so the height is an estimate from the
  storey count and not a measurement.
- `assumed` — the height on this feature is the importer's assumption and
  nothing else.

`aconiq import --from-osm` and the browser's OSM import both set `levels` on

- a **building** whose way carries `building:levels` but no parseable `height`.

They both set `assumed` on

- a **building** whose way carries neither `height` nor `building:levels`, and
- a **barrier** (wall or fence) with no `height` tag, which has always been
  assumed to be 2 m — silently, until this property existed.

Its **absence records no provenance**, not "read from the source". An ordinary
GeoJSON import carries the property only if its own source wrote it, so absence
means nothing was recorded either way.

It matters because a building's height is an input and not a label: ISO 9613-2
reads it for the line-of-sight test, so a run over assumed heights is a run over
a number nobody measured. A consumer that must not do that reads this property;
one that does not care can ignore it. A consumer that divides the height again —
a facade receiver placing one point per storey — needs `levels` as much as
`assumed`, because a levels-derived height only restates the storey count, so
every slab height read off it is an estimate too.

`aconiq run --receiver-mode facade` reads a building with `building:levels` and
no `height_source` as `levels`, never as a measured height: a project imported
before the importers wrote `levels` carries none, and its levels-derived heights
are estimates all the same.

## Geometry Sanity Checks

- Coordinates must be finite numbers.
- `LineString` must have at least 2 points.
- Polygon rings must have at least 4 points and be closed.
- Self-intersection is checked on lines and on rings, and the two are **not**
  graded alike:

  | Code                                         | Level   |
  | -------------------------------------------- | ------- |
  | `geometry.polygon.self_intersection`         | error   |
  | `geometry.multipolygon.self_intersection`    | error   |
  | `geometry.linestring.self_intersection`      | warning |
  | `geometry.multilinestring.self_intersection` | warning |

  A ring's winding is read — point-in-polygon and the screening crossing counts
  both depend on it — so a footprint that crosses itself has no reliable inside
  and the model is refused. A line's winding is read by nothing, and a road
  drawn as one way that touches itself is a roundabout rather than a defect: 45
  of 2397 ways in a Berlin OSM extract are like that, which is not a proportion
  a reader can be asked to repair.

  The check compares every pair of segments, so its cost grows with the square
  of the vertex count. Above 10,000 points it is not attempted and the geometry
  is reported as unchecked, as a warning named `<code>.skipped`, rather than
  either walked or silently passed.

## CRS Plausibility Checks

Validation uses project CRS from `.noise/project.json`.

- Geographic CRS (for example EPSG:4326) enforces lon/lat bounds.
- Projected CRS with lon/lat-like bounds emits a mismatch warning.

## Debug Exports

`aconiq import` writes:

- `.noise/model/model.normalized.geojson`
- `.noise/model/model.dump.json`
- `.noise/model/validation-report.json`

## Changes to v1

`schema_version` stays at `1`. The field is written but never read back, and it
does not reach the file on disk — `ToFeatureCollection` does not emit it — so a
bump would be a stamp nobody consults. v1 has been widened in place before, for
`bimschv16_area_category` on `receiver` features.

- **2026-12-10 — `lanes` is no longer read as a lane count.** It was an alias
  of `lane_count`, and the OSM import wrote it from OSM's `lanes`, which counts
  both directions, so a two-way `lanes=2` road was offset 1.75 m to the right.
  The run reads `lane_count` alone; a source carrying `lanes` without it is
  warned about with `source.lanes.ignored`, and the OSM imports write the
  `osm_*` lane keys above instead.

- **2026-11-01 — `review_status` and `evidence` on `source` features.** Sources
  traced from imagery (P18 E2). An older binary ignores both, so it computes a
  proposed or rejected source like any other.

- **2026-10-23 — `window` feature kind.** Windows in their facade's frame,
  from which facade receiver mode places its points (P18 C1). The same
  older-binary limitation the `calc-area` entry below records applies.
  The same day, `window.frame.above_building` joined its codes (P18 C1c).

- **2026-09-19 — `ground-zone` feature kind.** Ground-category areas, from which
  ISO 9613-2 resolves G per region instead of reading one global number three
  times. The same older-binary limitation the `calc-area` entry below records
  applies: a model carrying one fails an older `aconiq` with
  `feature.kind.invalid`.

- **2026-09-12 — `calc-area` feature kind.** The calculation area a user draws
  on the map, carried as a model feature so that it is reprojected with the rest
  of the model and reaches both the CLI and the local API through one path.

  Limitation: an older `aconiq` binary reading a model that contains a
  `calc-area` feature fails validation with `feature.kind.invalid` and no
  explanation of why the kind is unknown to it. Nothing versions this file, so
  it cannot do better than that here.
