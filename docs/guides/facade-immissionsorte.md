# Facade Immissionsorte: from a site to levels at the windows

Deutsch: [facade-immissionsorte.de.md](facade-immissionsorte.de.md)

How to place Immissionsorte on a building's facades and at its windows, record what each placement
rests on, and run over them. The rules behind it, with their citations, are in
[facade-receivers.md](../research/facade-receivers.md); every field is in
[geojson-schema-v1.md](../geojson-schema-v1.md).

## 1. Import the site

```bash
aconiq init --name Study --crs EPSG:25832
aconiq import --from-osm "<south>,<west>,<north>,<east>"
aconiq import --from-lgln "<south>,<west>,<north>,<east>"
aconiq validate
```

The OSM import brings roads and buildings. In Lower Saxony the LGLN import then replaces the
buildings in its box with LoD2 ones. A box is WGS84 degrees. Run both before placing anything: a
facade link names its building by feature id, and replacing the building breaks it.

Check traffic, road surface and building heights before relying on a level. Imported heights may be
estimates (`height_source`), and OSM carries no traffic counts.

A project of a real study holds personal data. Keep it, and every site photo, out of any repository
([data-handling.md](../policies/data-handling.md)).

## 2. Place the Immissionsorte

**Stations along the facades** need only the geometry. Each facade of the named buildings gets
points at the given spacing, one per storey; party walls get none. There is no default spacing.

```bash
aconiq run --standard rls19-road --receiver-mode facade \
  --facade-building "Musterstraße 1" --facade-spacing-m 5 --allow-unconfirmed
```

`--facade-building` takes a feature id or an address, and may be repeated. `--facade-courtyard` adds
the facades of a courtyard cut out of the footprint. Its walls shield, and reflect where the
building's outer walls do. A gateway cannot be modelled: the yard counts as closed all round.

**Windows** replace the stations on their facade with one point per _sensitive_ window. Draw them in
the map, or import a list:

```csv
id,building,edge,u_m,sill_z_m,width_m,height_m,sensitive,review_status
bedroom,Musterstraße 1,1,2.0,7.3,1.2,1.5,true,proposed
```

```bash
aconiq import --windows windows.csv
```

`edge` is the facade's index in the building's canonical outline, `u_m` the distance of the window's
left edge from the facade's start, `sill_z_m` the sill's height above ground. In the map, select the
building and open **Facade elevation**: it shows each facade with its bearing, and windows can be
drawn, moved and resized on it.

Where the point goes depends on the standard:

| Standard     | Offset from the facade  | Height at a window    | Without a window        |
| ------------ | ----------------------- | --------------------- | ----------------------- |
| `rls19-road` | 0.05 m                  | window head + 0.2 m ¹ | slab height of a storey |
| `schall03`   | 0 m (on the facade)     | window head + 0.2 m   | slab height of a storey |
| `iso9613`    | 0.5 m (TA Lärm A.1.3 a) | window centre         | no point                |

¹ Borrowed from Schall 03, and recorded as borrowed: RLS-19 does not tie the slab to the window.

## 3. Record the evidence

A window can carry where it was seen. In the elevation, lay a photo under the facade and click its
four corners: bottom left, bottom right, top right, top left, seen from outside. A window drawn,
moved or confirmed over it records the photo's SHA-256 and those corners. The photo itself stays in
the browser tab. Where `height_m` is the ridge, the top corners are points above the eave you have
to judge.

Use photos you took, client plans, or imagery whose licence allows it. **Google Maps and Street View
must not be a source**: their terms forbid deriving data from them. An agent may propose windows
through `aconiq mcp`, but only when the server was started with `--photo-transmission`, the recorded
decision that the image may be sent to it.

## 4. Confirm

A window starts `proposed` unless its list says otherwise. Compare each with its evidence and set **Review** to _Confirmed_ or
_Rejected_; a rejected window places no point. Set **Sensitive** for the windows of a
_schutzbedürftiger Raum_. The review flags in the elevation mark windows that contradict the
geometry.

A normative run refuses points nobody confirmed, and points whose storey height is assumed.
`--allow-unconfirmed` runs anyway and records their number in the provenance and the report.
Generated stations always stay proposed, so a run containing any needs it.

## 5. Run and read the result

Run as in step 2. The receiver table names each point's building, facade and storey, and the id names
the window. `aconiq export` writes the report.

At a point linked to its facade, a run leaves out what its standard does not count there:

- RLS-19: paths whose **last** reflection is at the point's own facade.
- Schall 03: **every** path reflected at it.
- Both: paths that reach the point through a building, off the inner side of any wall or through
  its own house. The facade also does not shield its own point, and a point up to 0.05 m behind it
  and between its ends, as rounded coordinates leave one, is computed on it; a point past an end
  stays where it is.

The own facade is the linked edge and the same building's edges in its plane. A neighbour's facade
still reflects. A point with no facade link, hand-placed or imported from SoundPLAN, gets none of
this: it reads too high in front of a reflecting wall, and under Schall 03 far too low exactly on it.

After re-importing buildings, `aconiq reattach-facades` reports links that broke and, with `--apply`,
re-keys them as proposals to confirm again.

## What the result claims

- **Confirmed** means a person compared the placement with its evidence. It does **not** mean the
  room behind the window is _schutzbedürftig_ in the legal sense. That follows from the room's use
  and the applicable rules, and stays the engineer's finding.
- **Sensitive** is that finding, entered by a person. No import or agent sets it from an image.
- **Evidence** shows which image a placement was read from. It does not show that the image is
  current or the building unchanged since.
- **No Immissionsort is missing** is not claimed. A facade nobody looked at has no windows.
