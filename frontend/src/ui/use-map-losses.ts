import { useDrawnShape } from "@/model/drawn-shape";
import { useReshapeLost } from "@/model/reshapes-on-their-way";
import { m } from "@/i18n/messages";

/**
 * What the map has a notice of: a drag and a newly drawn shape the model did not
 * take, a sentence each. The header of the other pages and the run dialog say it.
 * Only on the map can it be closed.
 */
export function useMapLosses(): string[] {
  const reshape = useReshapeLost();
  const drawn = useDrawnShape((s) => s.failure !== null);
  return [
    ...(reshape ? [m.msg_reshape_lost()] : []),
    ...(drawn ? [m.msg_drawn_shape_lost()] : []),
  ];
}
