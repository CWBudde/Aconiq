import { resolveGridExtent, type GridExtent } from "./grid-estimate";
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

/** Where a run may put receivers: the automatic grid's extent and the placed ones. */
export function terrainExtent(model: {
  features: ModelFeature[];
  receivers: readonly ModelReceiver[];
  calcArea: CalcArea | null;
}): GridExtent | null {
  const grid = resolveGridExtent(model);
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
  return west >= left && east <= right && south >= bottom && north <= top
    ? "all"
    : "part";
}
