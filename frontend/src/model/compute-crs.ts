/**
 * The browser's copy of what `aconiq run` does before it reads a coordinate.
 *
 * Every standards module measures distance with `geo.Distance`, which is
 * `math.Hypot` over the coordinates it is handed. That is correct for a metric
 * projected CRS and silently wrong for a geographic one: in degrees a whole
 * city fits inside 0.05 units, every propagation distance falls under the
 * modules' minimum-distance clamp, and each receiver reports the source's
 * emission level verbatim. Browser mode defaults to EPSG:4326, so that was the
 * out-of-the-box path — tens of dB wrong, with no sign that anything was.
 *
 * The projection itself is the Go kernel's (`aconiq.transform`), not a second
 * transverse-Mercator implementation in TypeScript. The zone decision is the Go
 * kernel's too, so the browser cannot land a model in a different CRS than the
 * CLI would, or accept a site the CLI refuses.
 *
 * It runs once, over the whole workspace, before any scene is built. The scene
 * holds a Parkplatz's area in m² and the extent the automatic grid is laid over,
 * with roads moved by their lanes in metres, and the grid's padding and
 * resolution are metres by contract. All of it needs the model already in
 * metres. This mirrors `modules.ResolveComputeModel`, which projects the model
 * and then lets extraction run unchanged.
 */

import type { AconiqKernel } from "@/wasm/kernel";
import { AUTO_TARGET_CRS } from "@/wasm/types";
import type { TransformRequest, TransformResponse } from "@/wasm/types";
import { goNumber } from "./normalize";
import type { CalcArea, ModelFeature, ModelReceiver } from "./types";

/**
 * A batch coordinate projection — `aconiq.transform`, or whatever stands in
 * for it.
 *
 * A bare function rather than the kernel object, because the second caller is
 * the map, which reaches the same kernel through `backend.transformCoordinates`
 * and has no kernel handle of its own. There is still exactly one projection
 * behind both: the Go one.
 */
export type CoordinateTransform = (
  req: TransformRequest,
) => Promise<TransformResponse>;

/** Which CRS a run computed in, and whether getting there moved the model. */
export interface ComputeProjection {
  /** The CRS the workspace's stored coordinates are in. */
  projectCRS: string;
  /** The CRS the model was computed in. Results are expressed in it. */
  computeCRS: string;
  /** False when the model was already metric and nothing moved. */
  applied: boolean;
}

/** The workspace a run reads, as it is held in the store. */
export interface Workspace {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  crs: string;
}

/**
 * The same workspace, in the CRS the run computes in.
 *
 * The element types are the store's own: a nominal brand would make feeding a
 * builder the store's raw array a compile error, but every builder is also
 * called directly by its own unit tests with plain fixtures, and branding would
 * turn each of those call sites into a cast — which announces the brand without
 * checking anything. What holds the invariant instead is that `startRun` reads
 * the store exactly once, through this function, and that the `road_geographic`
 * parity fixture fails by tens of dB if it ever stops doing so.
 */
export interface ComputeModel {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  projection: ComputeProjection;
}

/**
 * A property whose coordinates are in the project CRS, beside
 * `geometry.coordinates`, and the shape they take: `propertyGeometry` in
 * `backend/internal/geo/modelgeojson/reproject.go`.
 */
export interface PropertyGeometry {
  /** The property holding an array of objects, or one object if `singleton`. */
  container: string;
  singleton?: true;
  /** The members of each object that hold a coordinate tree. */
  nested?: readonly string[];
  /** Whether x and y may be written as text there, because the run reads it. */
  text?: true;
  /** A pair of scalar members holding one coordinate. */
  pointXY?: readonly [string, string];
}

/**
 * Every property whose coordinates move with the model, as
 * `propertyGeometries` in `reproject.go` lists them; a test reads that list and
 * fails when this one differs.
 *
 * Left behind, they would be degrees inside a model in metres: a directional
 * source millions of metres from its own receivers, and a facade link the
 * kernel calls moved.
 */
export const PROPERTY_GEOMETRIES: readonly PropertyGeometry[] = [
  {
    container: "rls19_directional_sources",
    nested: ["centerline", "coordinates"],
    text: true,
  },
  { container: "schall03_track_features", pointXY: ["x", "y"] },
  { container: "facade", singleton: true, nested: ["from", "to"] },
];

/**
 * Projects the workspace into the CRS a run computes in.
 *
 * A workspace already in a projected CRS comes back untouched, reporting
 * `applied: false` — the same early return `modules.ResolveComputeModel` takes, so
 * a project in EPSG:25832 runs through exactly the code it ran through before.
 */
export function resolveComputeModel(
  kernel: Pick<AconiqKernel, "transform">,
  workspace: Workspace,
): Promise<ComputeModel> {
  const hit = cachedProjection(workspace);
  if (hit !== null) {
    return hit;
  }

  const projected = projectWorkspace(
    (req) => kernel.transform(req),
    workspace,
    AUTO_TARGET_CRS,
  );

  rememberProjection(workspace, projected);

  return projected;
}

/**
 * The last workspace projected, and the projection of it.
 *
 * Every run calls {@link resolveComputeModel}, and for a workspace nobody has
 * touched since the last run the answer is identical — but producing it costs
 * one or two round trips into the kernel plus two full traversals of the model and two
 * JSON passes over every coordinate, all on the main thread, all before the
 * progress bar can appear. On a large workspace that is the visible stall
 * between pressing the button and the bar showing up.
 *
 * Size one. A run projects the *current* workspace; the previous one comes
 * back only through undo, which replaces the arrays anyway (see below), so a
 * second slot would hold something nothing asks for.
 */
let projectionCache: {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  crs: string;
  projected: Promise<ComputeModel>;
} | null = null;

/**
 * The cached projection of this workspace, or null.
 *
 * Keyed on **reference identity** of the three collections, which is sound
 * rather than a guess: `model-store.ts` replaces its arrays on every mutation
 * (`[...s.features, f]`, `.map`, `.filter`) and never mutates one in place, and
 * `projectGeometry` below already leans on that same invariant for the
 * `applied: false` path. Import, undo and redo all replace the arrays too, so
 * each of them invalidates by construction.
 *
 * What deliberately does *not* invalidate: a respawned kernel worker.
 * `transform` is a pure function of (source CRS, target CRS, coordinates)
 * under docs/policies/determinism.md, so a fresh worker returns the same
 * doubles and re-asking it would buy nothing.
 */
function cachedProjection(workspace: Workspace): Promise<ComputeModel> | null {
  const entry = projectionCache;

  if (
    entry === null ||
    entry.features !== workspace.features ||
    entry.receivers !== workspace.receivers ||
    entry.calcArea !== workspace.calcArea ||
    entry.crs !== workspace.crs
  ) {
    return null;
  }

  return entry.projected;
}

/**
 * Cache the *promise*, not the resolved model, so two runs started back to
 * back share one round trip rather than racing two.
 *
 * A rejection drops the entry: a transform that failed once — a worker that
 * died mid-call, say — must not be the answer for the rest of the session,
 * which is the same reasoning `getKernel` applies to a failed kernel load.
 */
function rememberProjection(
  workspace: Workspace,
  projected: Promise<ComputeModel>,
): void {
  const entry = {
    features: workspace.features,
    receivers: workspace.receivers,
    calcArea: workspace.calcArea,
    crs: workspace.crs,
    projected,
  };

  projectionCache = entry;

  projected.catch(() => {
    if (projectionCache === entry) {
      projectionCache = null;
    }
  });
}

/** Drop the memoised projection. For tests, which share module state. */
export function resetComputeModelCacheForTests(): void {
  projectionCache = null;
}

/**
 * Moves a whole workspace into `targetCRS`, one traversal each way.
 *
 * The body `resolveComputeModel` used to be, with the target lifted out of it.
 * Two callers want the same traversal for different reasons: a run projects
 * into the CRS it computes in, and the map projects into the CRS it draws in.
 * Writing the second traversal separately is how the two would come to disagree
 * about the order they visit coordinates in — and a scatter that disagrees with
 * its collect silently moves a model to somewhere plausible.
 */
export async function projectWorkspace(
  transform: CoordinateTransform,
  workspace: Workspace,
  targetCRS: string,
): Promise<ComputeModel> {
  const { moved, projection } = await projectThrough(
    transform,
    workspace.crs,
    targetCRS,
    (visit, visitProperty) => walkWorkspace(workspace, visit, visitProperty),
  );

  if (moved === null) {
    return {
      features: workspace.features,
      receivers: workspace.receivers,
      calcArea: workspace.calcArea,
      projection,
    };
  }

  return { ...moved, projection };
}

/** A geometry in another CRS, and what getting it there took. */
export interface ProjectedGeometry<G extends GeometryLike> {
  geometry: G;
  projection: ComputeProjection;
}

/**
 * The narrowest thing this file can project: anything holding a GeoJSON
 * coordinate tree. `model/types`' `Geometry` is one, and so is the
 * `GeoJSON.Geometry` terra-draw hands the map — which has no `GeometryCollection`
 * member and therefore no coordinates, so the two cannot simply share a type.
 */
export interface GeometryLike {
  coordinates: unknown;
}

/**
 * Moves one geometry from `sourceCRS` into `targetCRS`.
 *
 * The map's inverse direction: terra-draw emits WGS84 whatever the store holds,
 * and a shape has to arrive in the store's CRS or the model is silently half in
 * degrees. That is the *one* place a coordinate travels from the map into the
 * model — "a projection of the model, never a source for it" holds everywhere
 * else — so it goes through the same collect/scatter as a whole workspace
 * rather than a second traversal written for one geometry.
 *
 * The argument is never mutated: the geometry comes back rebuilt, and a third
 * ordinate rides along untouched.
 */
export async function projectGeometry<G extends GeometryLike>(
  transform: CoordinateTransform,
  geometry: G,
  sourceCRS: string,
  targetCRS: string,
): Promise<ProjectedGeometry<G>> {
  const { moved, projection } = await projectThrough(
    transform,
    sourceCRS,
    targetCRS,
    (visit) => ({
      ...geometry,
      coordinates: mapCoordinates(geometry.coordinates, visit),
    }),
  );

  return { geometry: moved ?? geometry, projection };
}

/**
 * What a traversal does to each `[x, y]` it reaches: `null` leaves it where it
 * is, a pair replaces it.
 */
type CoordinateVisit = (x: number, y: number) => [number, number] | null;

/**
 * The coordinates out, the answer back, and the same traversal run twice over
 * them.
 *
 * `walk` is called once to collect and once to scatter, so the two passes
 * cannot disagree about the order they visit coordinates in — the defect that
 * moves a model to somewhere plausible instead of somewhere obviously wrong.
 * `moved` is `null` when the projection was a no-op, which is the caller's cue
 * to hand back whatever it already had rather than the rebuilt copy: the
 * workspace's own arrays, by reference, are what `useDisplayModel` relies on.
 *
 * The geometries go first, alone, and the coordinates out of properties follow
 * into the CRS they were answered in. `"auto"` takes the zone from the centre
 * of its batch, and `aconiq run` takes it from the geometries (`Model.Bounds`):
 * in one batch a directional line could move the whole model to the next zone.
 */
async function projectThrough<T>(
  transform: CoordinateTransform,
  sourceCRS: string,
  targetCRS: string,
  walk: (visit: CoordinateVisit, visitProperty: CoordinateVisit) => T,
): Promise<{ moved: T | null; projection: ComputeProjection }> {
  const geometries: number[] = [];
  const properties: number[] = [];
  const collectInto =
    (batch: number[]): CoordinateVisit =>
    (x, y) => {
      batch.push(x, y);
      return null;
    };
  walk(collectInto(geometries), collectInto(properties));

  const response = await transform({
    source_crs: sourceCRS,
    target_crs: targetCRS,
    coordinates: geometries,
  });

  const projection: ComputeProjection = {
    projectCRS: sourceCRS,
    computeCRS: response.target_crs,
    applied: response.applied,
  };

  if (!response.applied) return { moved: null, projection };

  const movedProperties =
    properties.length === 0
      ? []
      : (
          await transform({
            source_crs: sourceCRS,
            target_crs: response.target_crs,
            coordinates: properties,
          })
        ).coordinates;

  const moved = walk(
    scatterFrom(response.coordinates, geometries.length),
    scatterFrom(movedProperties, properties.length),
  );

  return { moved, projection };
}

/**
 * The visit of the second traversal: it consumes the answer from an index where
 * the first pass appended.
 */
function scatterFrom(answer: number[], sent: number): CoordinateVisit {
  if (answer.length !== sent) {
    throw new Error(
      `The compute projection returned ${String(answer.length)} values for ${String(sent)} sent; the model was not projected.`,
    );
  }

  let next = 0;
  return () => {
    const x = answer[next] ?? Number.NaN;
    const y = answer[next + 1] ?? Number.NaN;
    next += 2;
    return [x, y];
  };
}

/**
 * Visits every coordinate of the workspace in a fixed order — features in array
 * order, then receivers, then the calculation area's rings — and rebuilds it
 * from what `visit` returns for a geometry's and `visitProperty` for one out of
 * {@link PROPERTY_GEOMETRIES}.
 *
 * `visit` returning `null` means "leave this coordinate alone", which is what
 * the collecting pass returns for every one of them; it then discards the
 * rebuilt workspace, which is the price of reading and writing through one
 * traversal instead of two that could disagree. The depth-first descent through
 * the coordinate tree mirrors `walkCoordinates` and `transformCoordinates` in
 * `geo/modelgeojson/reproject.go`.
 */
function walkWorkspace(
  workspace: Workspace,
  visit: CoordinateVisit,
  visitProperty: CoordinateVisit,
): Omit<ComputeModel, "projection"> {
  return {
    // Whatever its kind: reproject.go asks no feature which one it is.
    features: workspace.features.map((feature) => ({
      ...feature,
      geometry: {
        ...feature.geometry,
        coordinates: mapCoordinates(
          feature.geometry.coordinates,
          visit,
        ) as ModelFeature["geometry"]["coordinates"],
      },
      ...(feature.properties === undefined
        ? undefined
        : { properties: mapProperties(feature.properties, visitProperty) }),
    })),
    receivers: workspace.receivers.map((receiver) => ({
      ...receiver,
      geometry: {
        ...receiver.geometry,
        coordinates: mapCoordinates(
          receiver.geometry.coordinates,
          visit,
        ) as ModelReceiver["geometry"]["coordinates"],
      },
      ...(receiver.properties === undefined
        ? undefined
        : { properties: mapProperties(receiver.properties, visitProperty) }),
    })),
    calcArea:
      workspace.calcArea === null
        ? null
        : {
            ...workspace.calcArea,
            geometry: {
              ...workspace.calcArea.geometry,
              coordinates: mapCoordinates(
                workspace.calcArea.geometry.coordinates,
                visit,
              ) as CalcArea["geometry"]["coordinates"],
            },
          },
  };
}

/**
 * The properties with the coordinates {@link PROPERTY_GEOMETRIES} names moved,
 * rebuilt rather than written through. What is not of the shape named there is
 * carried through as it is, as `reprojectProperties` carries it: extraction or
 * validation reports it, and inventing a coordinate here would hide it.
 */
function mapProperties(
  properties: Record<string, unknown>,
  visit: CoordinateVisit,
): Record<string, unknown> {
  const moved = { ...properties };

  for (const spec of PROPERTY_GEOMETRIES) {
    const value = properties[spec.container];
    if (spec.singleton === true) {
      if (isObject(value)) moved[spec.container] = mapEntry(value, spec, visit);
    } else if (Array.isArray(value)) {
      moved[spec.container] = value.map((entry: unknown) =>
        isObject(entry) ? mapEntry(entry, spec, visit) : entry,
      );
    }
  }

  return moved;
}

function mapEntry(
  entry: Record<string, unknown>,
  spec: PropertyGeometry,
  visit: CoordinateVisit,
): Record<string, unknown> {
  const moved = { ...entry };

  for (const member of spec.nested ?? []) {
    if (member in moved) {
      moved[member] = mapCoordinates(moved[member], visit, spec.text);
    }
  }

  if (spec.pointXY !== undefined) {
    const [xMember, yMember] = spec.pointXY;
    const x = entry[xMember];
    const y = entry[yMember];
    const replacement =
      typeof x === "number" && typeof y === "number" ? visit(x, y) : null;
    if (replacement !== null) {
      [moved[xMember], moved[yMember]] = replacement;
    }
  }

  return moved;
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/**
 * Rebuilds a GeoJSON coordinate tree with every `[x, y]` pair replaced by what
 * `visit` returns for it. A third ordinate is an absolute elevation in metres
 * and is carried through untouched, exactly as the Go side does.
 *
 * With `text`, an x or y written as text counts as the number Go reads in it.
 */
function mapCoordinates(
  coords: unknown,
  visit: CoordinateVisit,
  text = false,
): unknown {
  if (!Array.isArray(coords)) return coords;

  const values: unknown[] = coords;
  const [first, second] = text ? values.slice(0, 2).map(goNumber) : values;

  if (isNumber(first) && isNumber(second)) {
    const replacement = visit(first, second);
    if (replacement === null) return coords;
    return [replacement[0], replacement[1], ...values.slice(2)];
  }

  return values.map((element) => mapCoordinates(element, visit, text));
}

function isNumber(value: unknown): value is number {
  return typeof value === "number" && !Number.isNaN(value);
}
