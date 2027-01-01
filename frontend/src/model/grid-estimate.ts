/**
 * What the automatic receiver grid will be, before anything computes on it.
 *
 * Two callers, one arithmetic. `buildReceiverGrid` in `api/browser-backend.ts`
 * turns these numbers into receiver positions; the run dialog prints them as
 * "103 × 103 = 10.609 Immissionsorte" while the user is still typing a
 * resolution into the field. A preview computed by a second copy of the
 * formula is worse than no preview at all — it would go on quoting a number
 * the run stopped producing — so the parameter defaults and the cell counting
 * live here and nowhere else, and so does the choice between a calculation area
 * and the sources. Where the sources are is not decided here: an RLS-19 run
 * moves a road by its lanes, so both callers have their extent from the kernel.
 *
 * It sits under `model/` rather than under `run/` because the run dialog is
 * the junior caller: the backend adapter needs the same arithmetic, and a
 * module `api/` has to reach into the UI folder for is a layering the next
 * reader would undo.
 *
 * Everything here is pure, and everything is in the CRS it is handed.
 * `grid_resolution_m` and `grid_padding_m` are metres by contract, so the
 * caller must have projected the model into a metric CRS first —
 * `resolveComputeModel` does that for a run, `useGridExtent` for the dialog.
 * Fed degrees, these functions answer confidently and absurdly.
 */

import { directionalSources } from "./directional-sources";
import { goNumber } from "./normalize";
import type { CalcArea, ModelFeature } from "./types";
import type { SourceExtent } from "@/wasm/types";

/** An axis-aligned extent in the CRS its coordinates came in. */
export interface GridExtent {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

/** The two grid parameters that decide how many receivers there are. */
export interface GridSizing {
  /** Cell spacing in metres — `grid_resolution_m`. */
  resolutionM: number;
  /** Metres added on all four sides of the extent — `grid_padding_m`. */
  paddingM: number;
}

/** The grid an extent and a sizing produce. */
export interface GridShape {
  /** Columns, west to east. */
  width: number;
  /** Rows, south to north. */
  height: number;
  /** `width * height`: every receiver the run will compute a level for. */
  count: number;
  /**
   * The padded south-west corner, which is the centre of cell (0,0) and the
   * position of the first receiver. `buildReceiverGrid` records it as the
   * raster's georeference origin.
   */
  originX: number;
  originY: number;
}

/**
 * The defaults the backend's parameter schema declares. Repeated here because
 * a preview has to render before any profile is loaded, and because a run
 * whose `--param` was left off uses exactly these.
 */
export const DEFAULT_GRID_RESOLUTION_M = 10;
export const DEFAULT_GRID_PADDING_M = 20;

/**
 * Where the preview stops being reassuring and starts warning.
 *
 * 20 000 receivers is roughly a 141 × 141 grid — a 1.4 km square at 10 m, or
 * a 2.8 km square at 20 m. The number is chosen from what browser mode costs,
 * not from what is representable: the WASM kernel spends well under a
 * millisecond per receiver on a bare scene but tens of milliseconds on one
 * with buildings in it, so 20 000 is somewhere between a few seconds and
 * several minutes. Several minutes is the point at which a reader stops
 * believing the tab is working and reloads it.
 *
 * It deliberately sits below the ~42 000 a 2 km × 2 km site produces at the
 * default 10 m, because that case — a plausible site, an untouched default
 * and an hour of compute — is the one this preview exists for. It is a
 * warning and never a refusal: a large grid is a legitimate thing to want,
 * and the user has been told what it costs.
 */
export const RECEIVER_WARNING_THRESHOLD = 20_000;

/** The most receivers an automatic grid may hold: `geo.MaxGridReceivers`. */
export const MAX_GRID_RECEIVERS = 250_000;

/**
 * How far past its maximum an extent still takes a receiver, in metres:
 * `gridBoundTolerance` in `geo/receivers.go`.
 */
const GRID_BOUND_TOLERANCE = 1e-9;

/**
 * Reads a numeric run parameter, falling back where the field is empty or
 * holds something that is not a number.
 *
 * Shared with the dialog on purpose: the dialog's fields are free text, and
 * a half-typed one has to resolve to whatever the run would resolve it to,
 * `Number.parseFloat`'s leniency included, or the preview describes a grid
 * nobody is going to get.
 */
function numberParam(
  params: Record<string, string>,
  key: string,
  fallback: number,
): number {
  const parsed = Number.parseFloat(params[key] ?? "");
  return Number.isFinite(parsed) ? parsed : fallback;
}

/** The two grid parameters as the run's parameter map spells them. */
export function gridSizingFromParams(
  params: Record<string, string>,
): GridSizing {
  return {
    resolutionM: numberParam(
      params,
      "grid_resolution_m",
      DEFAULT_GRID_RESOLUTION_M,
    ),
    paddingM: numberParam(params, "grid_padding_m", DEFAULT_GRID_PADDING_M),
  };
}

/**
 * The extent over every coordinate in the trees handed in, or `null` when
 * they hold no finite coordinate pair.
 *
 * Every vertex, not a centroid. The CLI had to be taught the same thing: a
 * grid padded around the middle of an area source sits entirely inside it.
 */
export function extentOfCoordinates(
  trees: readonly unknown[],
): GridExtent | null {
  let minX = Number.POSITIVE_INFINITY;
  let minY = Number.POSITIVE_INFINITY;
  let maxX = Number.NEGATIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;

  function visit(coords: unknown): void {
    if (!Array.isArray(coords)) return;
    // As the run reads a position (`parseCoordinateNumber`), text included.
    const x = goNumber(coords[0]);
    const y = goNumber(coords[1]);
    if (!Number.isNaN(x) && !Number.isNaN(y)) {
      minX = Math.min(minX, x);
      minY = Math.min(minY, y);
      maxX = Math.max(maxX, x);
      maxY = Math.max(maxY, y);
      return;
    }
    for (const item of coords) visit(item);
  }

  for (const tree of trees) visit(tree);

  if (!Number.isFinite(minX)) return null;
  return { minX, minY, maxX, maxY };
}

/** The extent over a set of features' geometry, as it is drawn. */
export function getFeatureBBox(features: ModelFeature[]): GridExtent | null {
  return extentOfCoordinates(features.map((f) => f.geometry.coordinates));
}

/**
 * The extent over a model's sources as they are drawn, a road's directional
 * lines in place of its geometry. Not where an RLS-19 grid is laid: that is
 * moved by the lanes, and the kernel's to say ({@link resolveGridExtent}).
 */
export function drawnSourceExtent(features: ModelFeature[]): GridExtent | null {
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

/** An extent as the kernel answers it. */
export function gridExtentFrom(box: SourceExtent | null): GridExtent | null {
  return box === null
    ? null
    : { minX: box.min_x, minY: box.min_y, maxX: box.max_x, maxY: box.max_y };
}

/**
 * The extent the automatic grid covers: the calculation area when the model
 * carries one, and otherwise that of the sources as the run computes them.
 *
 * `sourceExtent` is handed in because this module cannot know it: an RLS-19 run
 * moves a road by its lanes, which only the kernel does. A run reads it off its
 * scene and the run dialog asks for it (`useGridExtent`); `getFeatureBBox` of a
 * road is the line as drawn, and not where a grid is laid.
 *
 * The fall-through on a degenerate calculation area is deliberate and matches
 * what `computeRLS19Road` did before this moved: an area whose ring holds no
 * usable coordinate is not an instruction to produce no grid.
 */
export function resolveGridExtent(
  calcArea: CalcArea | null,
  sourceExtent: GridExtent | null,
): GridExtent | null {
  const area =
    calcArea === null
      ? null
      : extentOfCoordinates([calcArea.geometry.coordinates]);
  return area ?? sourceExtent;
}

/** The cells between two bounds by division, as `CellCount` counts them. */
function quotientCells(min: number, max: number, spacing: number): number {
  return Math.floor((max - min + GRID_BOUND_TOLERANCE) / spacing) + 1;
}

/**
 * The cells between two bounds as `geo.GridReceiverSet.Generate` lays them: the
 * spacing added up again and again, rounding and all, which a division misses
 * by one now and then. `null` where the sum stops growing, which never ends.
 *
 * Only for bounds {@link quotientCells} counts few cells between. A step is at
 * least two thirds of the spacing, or nothing, so that bounds the loop too.
 */
function steppedCells(
  min: number,
  max: number,
  spacing: number,
): number | null {
  const bound = max + GRID_BOUND_TOLERANCE;
  let cells = 0;
  for (let at = min; at <= bound; cells++) {
    const next = at + spacing;
    if (next === at) return null;
    at = next;
  }
  return cells;
}

/**
 * The grid an extent produces at a given resolution and padding, or `null`
 * when the resolution cannot describe one.
 *
 * It counts the columns and rows `aconiq run` lays. Beyond
 * {@link MAX_GRID_RECEIVERS}, which neither target computes, it divides: the
 * run dialog counts on every keystroke, and "0.00001" typed over a whole city
 * must not walk it.
 *
 * A resolution of zero — a field the user has just cleared, or a `--param 0` —
 * makes the cell count infinite, which as a loop bound freezes the tab. The
 * old code had no guard and did exactly that; the caller now gets a `null` it
 * has to answer for.
 */
export function gridShape(
  extent: GridExtent,
  sizing: GridSizing,
): GridShape | null {
  const { resolutionM, paddingM } = sizing;
  if (!Number.isFinite(resolutionM) || resolutionM <= 0) return null;
  if (!Number.isFinite(paddingM)) return null;

  const minX = extent.minX - paddingM;
  const minY = extent.minY - paddingM;
  const maxX = extent.maxX + paddingM;
  const maxY = extent.maxY + paddingM;

  // `Math.max(1, …)`: an extent smaller than one cell, or one turned inside
  // out by a negative padding, still yields the single receiver a run has to
  // have something to compute.
  let width = Math.max(1, quotientCells(minX, maxX, resolutionM));
  let height = Math.max(1, quotientCells(minY, maxY, resolutionM));
  if (width * height <= MAX_GRID_RECEIVERS) {
    const columns = steppedCells(minX, maxX, resolutionM);
    const rows = steppedCells(minY, maxY, resolutionM);
    if (columns !== null && rows !== null) {
      width = Math.max(1, columns);
      height = Math.max(1, rows);
    }
  }

  return { width, height, count: width * height, originX: minX, originY: minY };
}

/**
 * Resolutions the suggestion is allowed to offer.
 *
 * A ladder rather than the exact value that lands on the budget, because
 * "17,3 m" is an answer nobody would have typed and nobody can defend in a
 * report. These are the spacings noise maps are actually drawn at.
 */
const RESOLUTION_LADDER = [
  5, 10, 15, 20, 25, 30, 40, 50, 75, 100, 150, 200, 250, 500, 1000,
];

/**
 * The finest resolution from {@link RESOLUTION_LADDER} whose grid stays within
 * `budget` receivers, or `null` when even the coarsest does not.
 *
 * This is the useful half of the warning: telling a reader that 42 000
 * receivers is a lot leaves them to bisect the field themselves.
 */
export function resolutionForReceiverBudget(
  extent: GridExtent,
  paddingM: number,
  budget: number,
): number | null {
  for (const resolutionM of RESOLUTION_LADDER) {
    const shape = gridShape(extent, { resolutionM, paddingM });
    if (shape !== null && shape.count <= budget) return resolutionM;
  }
  return null;
}
