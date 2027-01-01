import { directionalSources } from "./directional-sources";
import {
  extentOfCoordinates,
  resolveGridExtent,
  type GridExtent,
} from "./grid-estimate";
import type { CalcArea, ModelFeature, ModelReceiver } from "./types";
import type { TransformRequest, TransformResponse } from "@/wasm/types";

/** The API's cap on a terrain upload (`maxTerrainUploadBytes`). */
export const MAX_TERRAIN_BYTES = 50 * 1024 * 1024;

/** The CRS a terrain can be in: what `geo.SupportedEPSGCodes` transforms. */
export const TERRAIN_CRS = [
  { id: "EPSG:25832", name: "ETRS89 / UTM 32N" },
  { id: "EPSG:25833", name: "ETRS89 / UTM 33N" },
  { id: "EPSG:25831", name: "ETRS89 / UTM 31N" },
  { id: "EPSG:25834", name: "ETRS89 / UTM 34N" },
  { id: "EPSG:32632", name: "WGS84 / UTM 32N" },
  { id: "EPSG:32633", name: "WGS84 / UTM 33N" },
  { id: "EPSG:31466", name: "DHDN / Gauß-Krüger 2" },
  { id: "EPSG:31467", name: "DHDN / Gauß-Krüger 3" },
  { id: "EPSG:31468", name: "DHDN / Gauß-Krüger 4" },
  { id: "EPSG:31469", name: "DHDN / Gauß-Krüger 5" },
  { id: "EPSG:3857", name: "Web Mercator" },
  { id: "EPSG:4258", name: "ETRS89 (°)" },
  { id: "EPSG:4326", name: "WGS84 (°)" },
] as const;

/**
 * The sources as they are drawn, a road's directional lines in place of its
 * geometry.
 *
 * Not where a grid is laid: an RLS-19 run moves a road by its lanes, mostly by
 * a few metres, and pads the grid, by 20 m unless told otherwise.
 * {@link terrainExtent} counts neither, because it serves a hint, which is not
 * worth projecting the whole workspace and asking the kernel for.
 */
function drawnSourceExtent(features: ModelFeature[]): GridExtent | null {
  return extentOfCoordinates(
    features
      .filter((feature) => feature.kind === "source")
      .flatMap(
        (feature): unknown[] =>
          directionalSources(feature)?.map(({ line }) => line) ?? [
            feature.geometry.coordinates,
          ],
      ),
  );
}

/**
 * About where a run puts receivers: the calculation area or the sources as
 * drawn, and the placed receivers.
 */
export function terrainExtent(model: {
  features: ModelFeature[];
  receivers: readonly ModelReceiver[];
  calcArea: CalcArea | null;
}): GridExtent | null {
  const grid = resolveGridExtent(
    model.calcArea,
    drawnSourceExtent(model.features),
  );
  const xs = model.receivers.map((r) => r.geometry.coordinates[0]);
  const ys = model.receivers.map((r) => r.geometry.coordinates[1]);
  if (grid) {
    xs.push(grid.minX, grid.maxX);
    ys.push(grid.minY, grid.maxY);
  }
  if (xs.length === 0) return null;
  const least = (values: number[]) => values.reduce((a, b) => Math.min(a, b));
  const most = (values: number[]) => values.reduce((a, b) => Math.max(a, b));
  return { minX: least(xs), minY: least(ys), maxX: most(xs), maxY: most(ys) };
}

/** Whether a terrain's CRS counts in degrees rather than metres. */
export function isDegrees(crs: string): boolean {
  return crs === "EPSG:4326" || crs === "EPSG:4258";
}

/**
 * How far outside a terrain's bounds still counts as on its edge: 0.2 mm, in the
 * unit of its CRS. Between two codes with the same coordinates, EPSG:25832 and
 * 32632, the transform moves a point by up to 0.1 mm, while a run asks the
 * terrain directly and finds the edge covered (`geo.SameCoordinates`).
 */
function edgeTolerance(crs: string): number {
  return isDegrees(crs) ? 2e-9 : 2e-4;
}

/** How much of a model's extent a terrain reaches. */
export type TerrainCoverage = "all" | "part" | "none";

/**
 * Whether a terrain lies under the model, by their bounds. A CRS named wrongly
 * at the import nearly always shows here, before a run refuses it.
 */
export async function terrainCoverage(
  transform: (req: TransformRequest) => Promise<TransformResponse>,
  model: { extent: GridExtent; crs: string },
  terrain: { bounds: readonly [number, number, number, number]; crs: string },
): Promise<TerrainCoverage> {
  const { minX, minY, maxX, maxY } = model.extent;
  const { coordinates } = await transform({
    source_crs: model.crs,
    target_crs: terrain.crs,
    coordinates: [minX, minY, maxX, minY, maxX, maxY, minX, maxY],
  });
  const xs = coordinates.filter((_, i) => i % 2 === 0);
  const ys = coordinates.filter((_, i) => i % 2 === 1);
  const [left, bottom, right, top] = terrain.bounds;
  const west = Math.min(...xs);
  const east = Math.max(...xs);
  const south = Math.min(...ys);
  const north = Math.max(...ys);
  if (west > right || east < left || south > top || north < bottom) {
    return "none";
  }
  const slack = edgeTolerance(terrain.crs);
  return west >= left - slack &&
    east <= right + slack &&
    south >= bottom - slack &&
    north <= top + slack
    ? "all"
    : "part";
}
