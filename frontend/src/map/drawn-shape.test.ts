import { waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { TransformRequest, TransformResponse } from "@/wasm/types";
import { useDrawnShape } from "@/model/drawn-shape";
import { useModelStore } from "@/model/model-store";
import { acceptDrawn } from "./drawn-shape";

/**
 * The state machine around the map's one inverse transform. The projection
 * itself is `draw-projection.parity.test.ts`'s business — a fake answers in
 * whichever direction it was asked, so it can never catch a swapped CRS pair.
 * What this file pins is what the page sees while the answer is out, and which
 * answers are allowed to land. What becomes of the shape when the page is left is
 * `pages/map-drawn-shape.test.tsx`'s.
 */
const projection = vi.hoisted(() => {
  const scaled = (req: TransformRequest): Promise<TransformResponse> =>
    Promise.resolve({
      source_crs: req.source_crs,
      target_crs: req.target_crs,
      applied: true,
      coordinates: req.coordinates.map((value) => value * 2),
    });

  const value: {
    requests: TransformRequest[];
    respond: (req: TransformRequest) => Promise<TransformResponse>;
    readonly scaled: (req: TransformRequest) => Promise<TransformResponse>;
  } = { requests: [], respond: scaled, scaled };
  return value;
});

vi.mock("@/api/backend", () => ({
  backend: {
    capabilities: {
      kind: "browser",
      canReprojectForDisplay: true,
      projectionLimitMs: null,
    },
    transformCoordinates: (req: TransformRequest) => {
      projection.requests.push(req);
      return projection.respond(req);
    },
  },
}));

function drawn(lng: number, lat: number): GeoJSON.Feature {
  return {
    type: "Feature",
    properties: {},
    geometry: { type: "Point", coordinates: [lng, lat] },
  };
}

const setCRS = (crs: string) => {
  useModelStore.getState().setCRS(crs);
};
const shape = () => useDrawnShape.getState().shape;
const failure = () => useDrawnShape.getState().failure;

beforeEach(() => {
  useModelStore.getState().reset();
  projection.requests = [];
  projection.respond = projection.scaled;
});

describe("acceptDrawn", () => {
  /** Holds the answer back until the returned function gives it. */
  function holdAnswer(): () => void {
    let answer: ((response: TransformResponse) => void) | null = null;
    projection.respond = () =>
      new Promise<TransformResponse>((resolve) => {
        answer = resolve;
      });
    return () =>
      answer?.({
        source_crs: "EPSG:4326",
        target_crs: "EPSG:25832",
        applied: true,
        coordinates: [20, 102],
      });
  }
  const settle = () => new Promise((resolve) => setTimeout(resolve));

  it("hands a shape straight on where the store is already in WGS 84", () => {
    // Synchronously, and on the same tick: the new-feature dialog opening a
    // frame late is a flicker on the commonest path there is.
    acceptDrawn("point", drawn(10, 51));

    expect(shape()).toEqual({
      geometry: { type: "Point", coordinates: [10, 51] },
    });
    expect(projection.requests).toEqual([]);
    expect(failure()).toBeNull();
  });

  it("names the store's CRS as the target rather than leaving it to auto", async () => {
    // `auto` would resolve a zone from the drawn shape instead of honouring
    // the one the model is already stored in.
    setCRS("EPSG:25832");
    acceptDrawn("polygon", drawn(10, 51));

    await waitFor(() => {
      expect(shape()?.geometry).not.toBeNull();
    });
    expect(projection.requests).toEqual([
      {
        source_crs: "EPSG:4326",
        target_crs: "EPSG:25832",
        coordinates: [10, 51],
      },
    ]);
    expect(shape()?.geometry).toEqual({
      type: "Point",
      coordinates: [20, 102],
    });
  });

  it("reports the wait, and ends it when the shape lands", async () => {
    setCRS("EPSG:25832");
    const answer = holdAnswer();
    acceptDrawn("point", drawn(10, 51));
    expect(shape()).toEqual({ geometry: null });

    answer();
    await waitFor(() => {
      expect(shape()?.geometry).toEqual({
        type: "Point",
        coordinates: [20, 102],
      });
    });
  });

  it("drops the shape and says why when the projection fails", async () => {
    setCRS("EPSG:25832");
    projection.respond = () => Promise.reject(new Error("outside the zone"));
    acceptDrawn("point", drawn(10, 51));

    await waitFor(() => {
      expect(failure()).not.toBeNull();
    });
    expect(shape()).toBeNull();
    expect(failure()?.message).toBe("outside the zone");
  });

  it("does not land an answer the store has moved on from", async () => {
    // A CRS change while a shape is in flight makes the answer an answer to a
    // question nobody is asking any more — and landing it would write metres
    // of the wrong zone into the model.
    setCRS("EPSG:25832");
    const answer = holdAnswer();
    acceptDrawn("point", drawn(10, 51));
    setCRS("EPSG:4326");
    acceptDrawn("point", drawn(11, 52));

    answer();
    await settle();
    // The second, unprojected shape — not the first one's late answer.
    expect(shape()?.geometry).toEqual({ type: "Point", coordinates: [11, 52] });
  });

  it("drops an answer a CRS change alone has invalidated", async () => {
    // The same hazard as above without the second shape to take its place:
    // undoing a model merge restores the previous CRS while a transform is out.
    // Nothing else moves, so the answer would land coordinates computed for the
    // CRS the store has just left into the one it now declares. Nor does it land
    // when the store is back in that CRS.
    setCRS("EPSG:25832");
    const answer = holdAnswer();
    acceptDrawn("point", drawn(10, 51));
    setCRS("EPSG:25833");
    // Not stranded on the wait either: `pages/map.tsx` keeps the draw toolbar
    // disabled on it, which would disable drawing for the rest of the session.
    expect(shape()).toBeNull();
    setCRS("EPSG:25832");

    answer();
    await settle();
    expect(shape()).toBeNull();
    expect(failure()).toBeNull();
  });
});
