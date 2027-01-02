import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useModelStore } from "@/model/model-store";
import { resetComputeModelCacheForTests } from "@/model/compute-crs";
import type { ModelFeature } from "@/model/types";
import type {
  SplitRoadRequest,
  SplitRoadResponse,
  TransformRequest,
  TransformResponse,
} from "@/wasm/types";
import { m } from "@/i18n/messages";
import { kernelNotLoaded } from "@/wasm/kernel-worker-testing";
import { useMapStore } from "./map-store";
import { ORTHOPHOTO_GROUP_ID } from "./orthophoto";
import SplitRoadDialog from "./split-road-dialog";

/**
 * The backend the dialog splits through: a split shaped as `roadsplit`
 * answers one (±1.75 m off a road along x), and a projection that multiplies
 * by 1000 out of EPSG:4326 and divides on the way back, so the dialog's move
 * into the compute CRS and back is visible on sight.
 */
const fake = vi.hoisted(() => ({
  requests: [] as unknown[],
  refusal: null as string | Error | null,
  /** Set to hold the split's answer back until it resolves. */
  gate: null as Promise<void> | null,
}));

vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    splitRoad: async (req: SplitRoadRequest): Promise<SplitRoadResponse> => {
      fake.requests.push(req);
      if (fake.gate !== null) await fake.gate;
      if (fake.refusal instanceof Error) throw fake.refusal;
      if (fake.refusal !== null) throw new Error(fake.refusal);
      const id = (req.feature as { id: string }).id;
      const half = (suffix: string, y: number, lanes: number) => ({
        type: "Feature" as const,
        id: `${id}-${suffix}`,
        properties: {
          id: `${id}-${suffix}`,
          kind: "source",
          source_type: "line",
          lane_count: lanes,
          split_from: id,
          review_status: "proposed",
        },
        geometry: {
          type: "LineString" as const,
          coordinates: [
            [0, y],
            [1000, y],
          ],
        },
      });
      return {
        features: [
          half("forward", -1750, req.forward_lanes),
          half("backward", 1750, req.backward_lanes),
        ],
      };
    },
    transformCoordinates: (
      req: TransformRequest,
    ): Promise<TransformResponse> => {
      const geographic = req.source_crs === "EPSG:4326";
      return Promise.resolve({
        source_crs: req.source_crs,
        target_crs: geographic ? "EPSG:25832" : req.target_crs,
        applied: true,
        coordinates: req.coordinates.map((v) =>
          geographic ? v * 1000 : v / 1000,
        ),
      });
    },
  },
}));

function road(properties: Record<string, unknown> = {}): ModelFeature {
  return {
    id: "road-1",
    kind: "source",
    sourceType: "line",
    properties,
    geometry: {
      type: "LineString",
      coordinates: [
        [9.7, 52.3],
        [9.71, 52.3],
      ],
    },
  };
}

const other: ModelFeature = {
  id: "bld-1",
  kind: "building",
  heightM: 9,
  geometry: {
    type: "Polygon",
    coordinates: [
      [
        [9.72, 52.3],
        [9.73, 52.3],
        [9.73, 52.31],
        [9.72, 52.3],
      ],
    ],
  },
};

function open(feature: ModelFeature) {
  useModelStore.getState().addFeature(feature);
  useModelStore.getState().addFeature(other);
  const onOpenChange = vi.fn();
  const onSplit = vi.fn();
  const dialog = (shown: boolean) => (
    <SplitRoadDialog
      featureId={feature.id}
      open={shown}
      onOpenChange={onOpenChange}
      onSplit={onSplit}
    />
  );
  const { rerender, unmount } = render(dialog(true));
  return {
    onOpenChange,
    onSplit,
    unmount,
    close: () => {
      rerender(dialog(false));
    },
  };
}

function input(name: string): HTMLInputElement {
  return screen.getByLabelText(name);
}

beforeEach(() => {
  useModelStore.getState().reset();
  useModelStore.setState({ crs: "EPSG:4326" });
  resetComputeModelCacheForTests();
  fake.requests = [];
  fake.refusal = null;
  fake.gate = null;
});

afterEach(() => {
  vi.unstubAllGlobals();
  useMapStore.setState({ layerVisibility: {} });
});

describe("SplitRoadDialog", () => {
  it("opens with OSM's per-direction lanes and a 50 % share", () => {
    open(road({ osm_lanes_forward: 2, osm_lanes_backward: 1 }));
    expect(input(m.label_forward_lanes())).toHaveValue(2);
    expect(input(m.label_backward_lanes())).toHaveValue(1);
    expect(input(m.label_forward_share())).toHaveValue(50);
  });

  it("halves OSM's lanes per direction when no direction is tagged", () => {
    open(road({ osm_lanes: 3 }));
    expect(input(m.label_forward_lanes())).toHaveValue(2);
    expect(input(m.label_backward_lanes())).toHaveValue(2);
  });

  it("notes a one-way road without refusing it", () => {
    open(road({ osm_oneway: "yes" }));
    expect(screen.getByRole("note")).toHaveTextContent(
      m.msg_split_road_oneway({ oneway: "yes" }),
    );
    expect(
      screen.getByRole("button", { name: m.action_split() }),
    ).toBeEnabled();
  });

  it("replaces the road by both halves, in the store's CRS, as one undo step", async () => {
    const { onOpenChange, onSplit } = open(road({ traffic_day_pkw: 900 }));
    fireEvent.change(input(m.label_forward_lanes()), {
      target: { value: "2" },
    });
    fireEvent.change(input(m.label_forward_share()), {
      target: { value: "60" },
    });
    fireEvent.click(screen.getByRole("button", { name: m.action_split() }));

    await waitFor(() => {
      expect(onSplit).toHaveBeenCalledWith("road-1-forward");
    });
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(fake.requests[0]).toMatchObject({
      crs: "EPSG:25832",
      forward_lanes: 2,
      backward_lanes: 1,
      forward_share: 0.6,
    });

    const features = useModelStore.getState().features;
    expect(features.map((f) => f.id)).toEqual([
      "road-1-forward",
      "road-1-backward",
      "bld-1",
    ]);
    expect(features[0]?.geometry.coordinates).toEqual([
      [0, -1.75],
      [1, -1.75],
    ]);
    expect(features[0]?.properties).toMatchObject({
      lane_count: 2,
      split_from: "road-1",
    });
    // Without the overlay, nothing claims the split was read from an image.
    expect(features[0]?.properties).not.toHaveProperty("evidence");

    useModelStore.getState().undo();
    expect(useModelStore.getState().features.map((f) => f.id)).toEqual([
      "road-1",
      "bld-1",
    ]);
  });

  it("shows the kernel's refusal and leaves the road alone", async () => {
    fake.refusal =
      'split road: roadsplit: feature "road-1" is a MultiLineString';
    open(road());
    fireEvent.click(screen.getByRole("button", { name: m.action_split() }));

    expect(await screen.findByRole("alert")).toHaveTextContent("roadsplit");
    expect(useModelStore.getState().getFeatureById("road-1")).toBeDefined();
  });

  it("says in plain words when the kernel could not be loaded, and can be tried again", async () => {
    fake.refusal = kernelNotLoaded();
    open(road());
    const split = screen.getByRole("button", { name: m.action_split() });
    fireEvent.click(split);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.error_kernel_not_loaded(),
    );
    fake.refusal = null;
    fireEvent.click(split);
    await waitFor(() => {
      expect(useModelStore.getState().getFeatureById("road-1")).toBeUndefined();
    });
  });

  it.each(["unmounted", "closed"] as const)(
    "drops a split answered after the dialog is %s, and fetches no image",
    async (how) => {
      useMapStore.setState({
        layerVisibility: { [ORTHOPHOTO_GROUP_ID]: true },
      });
      vi.stubGlobal("fetch", vi.fn());
      let release = (): void => undefined;
      fake.gate = new Promise((resolve) => {
        release = resolve;
      });
      const { close, unmount, onSplit } = open(road());
      fireEvent.click(screen.getByRole("button", { name: m.action_split() }));
      await waitFor(() => {
        expect(fake.requests).toHaveLength(1);
      });

      if (how === "closed") close();
      else unmount();
      release();
      // Long enough for the answer to travel through every await.
      await new Promise((resolve) => setTimeout(resolve, 50));

      expect(fetch).not.toHaveBeenCalled();
      expect(onSplit).not.toHaveBeenCalled();
      expect(useModelStore.getState().features.map((f) => f.id)).toEqual([
        "road-1",
        "bld-1",
      ]);
    },
  );

  it("refuses a lane count below one before asking", () => {
    open(road());
    fireEvent.change(input(m.label_backward_lanes()), {
      target: { value: "0" },
    });
    expect(
      screen.getByRole("button", { name: m.action_split() }),
    ).toBeDisabled();
  });

  it("records the orthophoto as evidence of both halves when ticked", async () => {
    useMapStore.setState({ layerVisibility: { [ORTHOPHOTO_GROUP_ID]: true } });
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(new Response(new TextEncoder().encode("abc"))),
      ),
    );
    const { onSplit } = open(road());
    expect(
      screen.getByRole("checkbox", { name: m.label_traced_from_orthophoto() }),
    ).toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: m.action_split() }));

    await waitFor(() => {
      expect(onSplit).toHaveBeenCalled();
    });
    expect(fetch).toHaveBeenCalledOnce();
    for (const id of ["road-1-forward", "road-1-backward"]) {
      const properties = useModelStore
        .getState()
        .getFeatureById(id)?.properties;
      expect(properties?.["review_status"]).toBe("proposed");
      expect(properties?.["evidence"]).toEqual([
        expect.objectContaining({
          kind: "orthophoto",
          content_sha256:
            "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
        }),
      ]);
    }
  });
});
