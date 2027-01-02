/**
 * A newly drawn shape on its way from terra-draw into the model.
 *
 * It is projected into the model's CRS and then waits for its details, which the
 * map's dialog asks for. Like the queue of drags (`reshape-queue.ts`) it belongs
 * to the model and not to the page: it outlives a visit to the map, and goes when
 * another model or another CRS takes the place of this one. So does the failure.
 */

import { useDrawnShape } from "@/model/drawn-shape";
import type { DrawnShape } from "@/model/drawn-shape";
import { useModelStore } from "@/model/model-store";
import type { Geometry, Position } from "@/model/types";
import { DISPLAY_CRS } from "./display-model";
import { projectIntoModel } from "./inverse-projection";
import type { DrawMode } from "./use-draw";

/**
 * terra-draw's finish handler. Over a model the map draws in, the shape needs no
 * projection and the dialog opens on the same tick.
 */
export function acceptDrawn(mode: DrawMode, { geometry }: GeoJSON.Feature) {
  // terra-draw emits points, lines and polygons and never a
  // GeometryCollection — the one GeoJSON geometry with no `coordinates`.
  // Narrowing rather than casting is what keeps that a fact the compiler
  // checks.
  if (!("coordinates" in geometry)) return;
  const drawn = geometry as Geometry;
  const { crs } = useModelStore.getState();
  if (crs === DISPLAY_CRS) {
    land(mode, drawn);
    return;
  }

  const shape: DrawnShape = { geometry: null };
  useDrawnShape.setState({ shape });
  const drop = projectIntoModel(
    drawn,
    crs,
    (projected) => {
      land(mode, projected);
    },
    (failure) => {
      useDrawnShape.setState({ shape: null, failure });
    },
  );
  // Whatever takes its place, and its own end too, which drops nothing.
  const stop = useDrawnShape.subscribe((now) => {
    if (now.shape === shape) return;
    stop();
    drop();
  });
}

/** Takes a shape in the model's CRS to its dialog. A calculation area has none. */
function land(mode: DrawMode, geometry: Geometry): void {
  if (mode !== "calc-area") {
    useDrawnShape.setState({ shape: { geometry } });
    return;
  }
  useDrawnShape.setState({ shape: null });
  if (geometry.type !== "Polygon") return;
  useModelStore.getState().setCalcArea({
    geometry: {
      type: "Polygon",
      coordinates: geometry.coordinates as Position[][],
    },
  });
}

useModelStore.subscribe((now, before) => {
  if (now.replacements !== before.replacements || now.crs !== before.crs) {
    useDrawnShape.setState({ shape: null, failure: null });
  }
});

const warnOfLoss = (event: BeforeUnloadEvent) => {
  event.preventDefault();
};

// The model does not count as changed by a shape that is not in it yet, so the
// warning before the tab is closed (`use-autosave.ts`) would not come for it.
useDrawnShape.subscribe(({ shape }) => {
  if (shape !== null) window.addEventListener("beforeunload", warnOfLoss);
  else window.removeEventListener("beforeunload", warnOfLoss);
});
