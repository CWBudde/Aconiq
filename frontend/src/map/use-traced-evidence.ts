import { useCallback, useEffect, useRef, useState } from "react";
import { useMapStore } from "./map-store";
import {
  ORTHOPHOTO_GROUP_ID,
  orthophotoEvidence,
  type BBox,
  type OrthophotoEvidence,
} from "./orthophoto";

/**
 * "Traced from the orthophoto" (P18 E2, E1): the tick a person sets when a
 * source came from the image, and the evidence fetch it starts. One place for
 * both, so a new source, a split road and a corrected road record the same
 * GetMap request and the same SHA-256 the same way.
 */

/** How long recording the image waits for LGLN before saving without a hash. */
export const EVIDENCE_FETCH_TIMEOUT_MS = 15_000;

/**
 * Whether the orthophoto overlay is on. The tick is offered only then — and
 * asked, never inferred: the overlay being open does not mean a source came
 * from it.
 */
export function useOrthophotoShown(): boolean {
  return useMapStore((s) => s.layerVisibility[ORTHOPHOTO_GROUP_ID] === true);
}

/**
 * The evidence fetch of a traced save, owned by the component that started
 * it: `abort`, a second `record` or unmounting cancels it, and the cancelled
 * one resolves `null` so its continuation writes nothing. A failed or slow
 * WMS still resolves an entry — the source was traced either way — with the
 * reason in place of the hash (`orthophotoEvidence`).
 */
export function useTracedEvidence(): {
  recording: boolean;
  record: (crs: string, bbox: BBox) => Promise<OrthophotoEvidence | null>;
  abort: () => void;
} {
  const pending = useRef<AbortController | null>(null);
  const [recording, setRecording] = useState(false);

  const abort = useCallback(() => {
    if (pending.current === null) return;
    pending.current.abort();
    pending.current = null;
    setRecording(false);
  }, []);
  useEffect(
    () => () => {
      pending.current?.abort();
      pending.current = null;
    },
    [],
  );

  const record = useCallback(
    async (crs: string, bbox: BBox): Promise<OrthophotoEvidence | null> => {
      pending.current?.abort();
      const controller = new AbortController();
      pending.current = controller;
      setRecording(true);
      const evidence = await orthophotoEvidence(crs, bbox, {
        fetch: (input) =>
          fetch(input, {
            signal: AbortSignal.any([
              controller.signal,
              AbortSignal.timeout(EVIDENCE_FETCH_TIMEOUT_MS),
            ]),
          }),
      });
      if (controller.signal.aborted) return null;
      pending.current = null;
      setRecording(false);
      return evidence;
    },
    [],
  );

  return { recording, record, abort };
}
