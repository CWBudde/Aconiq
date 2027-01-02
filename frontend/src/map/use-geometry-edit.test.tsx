// Reshaping with the real terra-draw, its real MapLibre adapter and real
// pointer events, over a stand-in for the map that only knows where a pixel is.
//
// `pages/map.test.tsx` covers the events with a stub of terra-draw. What the
// library accepts, and what it hands back, a stub answers as it was written to:
// one that took any id hid that the real one refused every imported feature.
//
// The metric half needs the kernel, for the projection and for what validation
// says about facade links. Skipped, not failed, when it is not built:
// `kernelSkipReason()` turns that into a failure under ACONIQ_REQUIRE_WASM,
// which CI sets.

import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { Map as MapLibreMap } from "maplibre-gl";
import { ValidateNotSelfIntersecting } from "terra-draw";
import { m } from "@/i18n/messages";
import { useModelStore } from "@/model/model-store";
import { modelToGeoJSON } from "@/model/to-geojson";
import type {
  Geometry,
  ModelFeature,
  ModelReceiver,
  Position,
} from "@/model/types";
import { TooltipProvider } from "@/ui/components/tooltip";
import { getNodeKernel, kernelSkipReason } from "@/wasm/kernel-node";
import type { TransformRequest } from "@/wasm/types";
import { DISPLAY_CRS, useDisplayModel } from "./display-model";
import { DrawProvider } from "./draw-provider";
import { FeatureEditor } from "./feature-editor";
import { ReshapeFailureNotice } from "./reshape-failure-notice";
import { UndoRedoBar } from "./undo-redo-bar";
import { useDrawContext } from "./use-draw-context";
import type { DrawApi } from "./use-draw-context";
import { useGeometryEdit } from "./use-geometry-edit";
import type { ReshapeNote } from "./use-geometry-edit";
import { MapContext } from "./use-map";
import { PROJECTION_FAILURES } from "./projection-failure-testing";
import { changeLocale } from "@/locale";

vi.mock(
  "@/wasm/validation-kernel",
  () => import("@/wasm/validation-kernel-node"),
);
// The real one, counted.
vi.mock("terra-draw", async (importOriginal) => {
  const real = await importOriginal<typeof import("terra-draw")>();
  return {
    ...real,
    ValidateNotSelfIntersecting: vi.fn(real.ValidateNotSelfIntersecting),
  };
});
vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    capabilities: { canReprojectForDisplay: true, projectionLimitMs: null },
    transformCoordinates: async (req: TransformRequest) => {
      if (req.source_crs === "EPSG:4326") {
        if (through.current !== null) return through.current(req);
        await wayBack.current;
        if (asked.hold) {
          await new Promise<void>((answer, reject) => {
            asked.list.push({
              answer,
              fail: (reason = "no answer") => {
                reject(new Error(reason));
              },
            });
          });
        }
      } else {
        await wayThere.current;
      }
      return (await getNodeKernel()).transform(req);
    },
  },
}));

/** What a reshape waits for on its way into a metric model. */
const wayBack = vi.hoisted(() => ({ current: Promise.resolve() }));
/** A real backend to ask for the way back instead, when it is its failure that counts. */
const through = vi.hoisted(() => ({
  current: null as ((req: TransformRequest) => Promise<never>) | null,
}));
/** What the map waits for before it shows a metric model. */
const wayThere = vi.hoisted(() => ({ current: Promise.resolve() }));
/** Each reshape on its way, in the order the drags ended, while `hold` is on. */
const asked = vi.hoisted(() => ({
  hold: false,
  list: [] as { answer: () => void; fail: (reason?: string) => void }[],
}));

const METRIC = "EPSG:25832";
const skipReason = kernelSkipReason();
const CRSES = skipReason === null ? [DISPLAY_CRS, METRIC] : [DISPLAY_CRS];
const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

/** A footprint in metres, aligned to the axes as a surveyed one often is. */
const E = 547000;
const N = 5795000;
const FOOTPRINT: Position[] = [
  [E, N],
  [E + 20, N],
  [E + 20, N + 12],
  [E + 8, N + 15],
  [E, N + 12],
  [E, N],
];

async function transform(
  positions: readonly Position[],
  source_crs: string,
  target_crs: string,
): Promise<Position[]> {
  if (source_crs === target_crs) return [...positions];
  const { coordinates } = await (
    await getNodeKernel()
  ).transform({ source_crs, target_crs, coordinates: positions.flat() });
  return positions.map(
    (_, i): Position => [
      coordinates[2 * i] ?? NaN,
      coordinates[2 * i + 1] ?? NaN,
    ],
  );
}

/** The footprint in degrees, with every decimal a projection gives. */
const FOOTPRINT_DEG: Position[] = [
  [9.689299534026746, 52.303329826132746],
  [9.68959282993865, 52.30332811414951],
  [9.689594505917125, 52.303435992248744],
  [9.689418946835268, 52.30346398905552],
  [9.689301209292537, 52.30343770423858],
  [9.689299534026746, 52.303329826132746],
];

// --- The map ---------------------------------------------------------------

const PX_PER_DEGREE = 1e6;
const [WEST, SOUTH] = FOOTPRINT_DEG[0] as Position;

const canvas = document.createElement("canvas");
/** What the adapter drew last, per GeoJSON source of its own. */
const drawn = new Map<string, GeoJSON.Feature[]>();

/** All the adapter asks of a MapLibre map. */
function fakeMap(): MapLibreMap {
  const handler = () => ({
    isEnabled: () => true,
    enable: vi.fn(),
    disable: vi.fn(),
  });
  const sources = new Map<string, unknown>();
  return {
    on: vi.fn(),
    off: vi.fn(),
    getCanvas: () => canvas,
    getContainer: () => canvas,
    dragPan: handler(),
    dragRotate: handler(),
    doubleClickZoom: handler(),
    addSource: (id: string) =>
      sources.set(id, {
        setData: (data: GeoJSON.FeatureCollection) =>
          drawn.set(id, data.features),
      }),
    getSource: (id: string) => sources.get(id),
    removeSource: (id: string) => sources.delete(id),
    addLayer: vi.fn(),
    getLayer: vi.fn(),
    removeLayer: vi.fn(),
    project: ({ lng, lat }: { lng: number; lat: number }) => ({
      x: (lng - WEST) * PX_PER_DEGREE,
      y: (SOUTH - lat) * PX_PER_DEGREE,
    }),
    unproject: ({ x, y }: { x: number; y: number }) => ({
      lng: WEST + x / PX_PER_DEGREE,
      lat: SOUTH - y / PX_PER_DEGREE,
    }),
  } as unknown as MapLibreMap;
}

// --- The page --------------------------------------------------------------

let draw: DrawApi;
/** Every note a render showed, null among them. */
let shown: (ReshapeNote | null)[] = [];

function Workspace({ id, disabled }: { id: string; disabled: boolean }) {
  draw = useDrawContext();
  const note = useGeometryEdit({
    display: useDisplayModel(),
    featureId: id,
    selectionEpoch: 0,
    disabled,
  });
  shown.push(note);
  return (
    <>
      <div data-map-notices>
        <ReshapeFailureNotice />
      </div>
      <FeatureEditor featureId={id} onClose={vi.fn()} reshapeNote={note} />
    </>
  );
}

let setMap: (map: MapLibreMap | null) => void;

function Page({ id, disabled }: { id: string; disabled: boolean }) {
  const [map, set] = useState<MapLibreMap | null>(fakeMap);
  setMap = set;
  return (
    <MapContext value={map}>
      <DrawProvider onFinish={vi.fn()}>
        <Workspace id={id} disabled={disabled} />
      </DrawProvider>
    </MapContext>
  );
}

/** Long enough for a projection there and back, and the re-arming after it. */
async function settle() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 40));
  });
}

interface Loaded {
  features?: ModelFeature[];
  receivers?: ModelReceiver[];
  crs: string;
}

/** The model with `id` selected and select mode armed. */
async function open(
  id: string,
  { features = [], receivers = [], crs }: Loaded,
  disabled = false,
) {
  useModelStore
    .getState()
    .loadModel({ features, receivers, calcArea: null, crs });
  const view = render(<Page id={id} disabled={disabled} />);
  act(() => {
    draw.setMode("select");
  });
  await settle();
  return view;
}

// --- The pointer -----------------------------------------------------------

type Button = "left" | "right";

function pointer(type: string, [lng, lat]: Position, button: Button = "left") {
  const code = { left: 0, right: 2 }[button];
  act(() => {
    canvas.dispatchEvent(
      new PointerEvent(type, {
        clientX: (lng - WEST) * PX_PER_DEGREE,
        clientY: (SOUTH - lat) * PX_PER_DEGREE,
        button: type === "pointermove" ? -1 : code,
        isPrimary: true,
        bubbles: true,
      }),
    );
  });
}

function click(at: Position, button: Button = "left") {
  pointer("pointerdown", at, button);
  pointer("pointerup", at, button);
}

const along = (from: Position, to: Position, share: number): Position => [
  from[0] + (to[0] - from[0]) * share,
  from[1] + (to[1] - from[1]) * share,
];

/** The first half of a drag: the pointer stays down, halfway. */
function grab(from: Position, to: Position) {
  // Over the handle first, as a hand does: terra-draw picks what to drag there.
  pointer("pointermove", from);
  pointer("pointerdown", from);
  for (const share of [0.3, 0.6]) {
    pointer("pointermove", along(from, to, share));
  }
}

function drop(from: Position, to: Position, { release = true } = {}) {
  for (const share of [0.8, 1]) {
    pointer("pointermove", along(from, to, share));
  }
  if (release) pointer("pointerup", to);
}

function drag(from: Position, to: Position) {
  grab(from, to);
  drop(from, to);
}

const offset = ([x, y]: Position, dx: number, dy: number): Position => [
  x + dx,
  y + dy,
];

// --- The model -------------------------------------------------------------

const footprintIn = (crs: string) =>
  crs === METRIC ? FOOTPRINT : FOOTPRINT_DEG;
const corner = (i: number) => FOOTPRINT_DEG[i] as Position;

const building = (
  id: string,
  coordinates: Position[][],
  properties: Record<string, unknown> = {},
): ModelFeature => ({
  id,
  kind: "building",
  heightM: 9,
  properties,
  geometry: { type: "Polygon", coordinates },
});
const road = (id: string, coordinates: Position[]): ModelFeature => ({
  id,
  kind: "source",
  sourceType: "line",
  properties: { surface: "SMA", "osm:tags": { lanes: "2" } },
  geometry: { type: "LineString", coordinates },
});

/** The list with `count` elements taken out at `at`. */
const without = <T,>(list: readonly T[], at: number, count = 1): T[] =>
  list.filter((_, i) => i < at || i >= at + count);

const held = () => useModelStore.getState();
const geometryOf = (id: string): Geometry => {
  const found =
    held().features.find((f) => f.id === id) ??
    held().receivers.find((r) => r.id === id);
  if (found === undefined) throw new Error(`no ${id} in the model`);
  return found.geometry;
};
const ringOf = (id: string) =>
  (geometryOf(id).coordinates as Position[][])[0] ?? [];

/** Where a position of the model is, in degrees. */
const inDegrees = async (position: Position, crs: string) => {
  const [moved] = await transform([position], crs, DISPLAY_CRS);
  if (moved === undefined) throw new Error("no position");
  return moved;
};

async function expectAt(
  position: Position | undefined,
  at: Position,
  crs: string,
) {
  const [x, y] = await inDegrees(position as Position, crs);
  expect(x).toBeCloseTo(at[0], 8);
  expect(y).toBeCloseTo(at[1], 8);
}

beforeEach(() => {
  document.body.append(canvas);
  drawn.clear();
  shown = [];
  wayBack.current = Promise.resolve();
  wayThere.current = Promise.resolve();
  asked.hold = false;
  asked.list = [];
  through.current = null;
  vi.mocked(ValidateNotSelfIntersecting).mockClear();
  held().reset();
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  changeLocale("en");
});

const IDS = [
  "osm-way-123",
  "4711",
  "0",
  "way/123:4#a?b=c d",
  "Gebäude Süd – Straße 7",
  "3f8b2c1e-9a4d-4e0f-8b6a-1c2d3e4f5a6b",
];

describe.each(CRSES)("a model in %s", (crs) => {
  it.each(IDS)("reshapes feature %s in one undo step", async (id) => {
    const house = building(id, [footprintIn(crs)]);
    await open(id, { features: [house], crs });

    const to = offset(corner(3), 4e-5, 3e-5);
    drag(corner(3), to);
    await settle();

    await expectAt(ringOf(id)[3], to, crs);
    expect(held().features.map((f) => f.id)).toEqual([id]);

    act(() => {
      held().undo();
    });
    expect(held().features[0]).toBe(house);
    expect(held().canUndo).toBe(false);
  });

  it.each(IDS)("moves receiver %s in one undo step", async (id) => {
    const receiver: ModelReceiver = {
      id,
      heightM: 4,
      properties: { bimschv16_area_category: "wohngebiet" },
      geometry: { type: "Point", coordinates: footprintIn(crs)[1] as Position },
    };
    await open(id, { receivers: [receiver], crs });

    const to = offset(corner(1), 4e-5, -3e-5);
    drag(corner(1), to);
    await settle();

    await expectAt(geometryOf(id).coordinates as Position, to, crs);
    expect({ ...held().receivers[0], geometry: null }).toEqual({
      ...receiver,
      geometry: null,
    });

    act(() => {
      held().undo();
    });
    expect(held().receivers[0]).toBe(receiver);
    expect(held().canUndo).toBe(false);
  });

  it("changes the geometry and no other property", async () => {
    const tags = { "addr:street": "Weg", nested: { list: [1, "2"] } };
    const house = building("osm-1", [footprintIn(crs)], tags);
    await open("osm-1", { features: [house], crs });
    drag(corner(3), offset(corner(3), 4e-5, 3e-5));
    await settle();

    const reshaped = held().features[0];
    expect(reshaped?.geometry).not.toEqual(house.geometry);
    expect({ ...reshaped, geometry: null }).toEqual({
      ...house,
      geometry: null,
    });
  });

  describe("the vertices not touched", () => {
    const id = "osm-way-5";
    const before = footprintIn(crs);

    beforeEach(async () => {
      await open(id, { features: [building(id, [before])], crs });
    });

    it("stay exact when one is dragged", async () => {
      const to = offset(corner(2), 3e-5, 4e-5);
      drag(corner(2), to);
      await settle();
      const after = ringOf(id);
      await expectAt(after[2], to, crs);
      expect(without(after, 2)).toEqual(without(before, 2));
    });

    it("stay exact when the first one is dragged, and the ring stays closed", async () => {
      const to = offset(corner(0), -3e-5, -4e-5);
      drag(corner(0), to);
      await settle();
      const after = ringOf(id);
      await expectAt(after[0], to, crs);
      expect(after[5]).toEqual(after[0]);
      expect(after.slice(1, 5)).toEqual(before.slice(1, 5));
    });

    it("stay exact when one is added, in the closing edge too", async () => {
      click(along(corner(1), corner(2), 0.5));
      await settle();
      const added = ringOf(id);
      expect(added).toHaveLength(7);
      expect(without(added, 2)).toEqual(before);

      click(along(corner(4), corner(5), 0.5));
      await settle();
      const again = ringOf(id);
      expect(again).toHaveLength(8);
      expect(without(again, 6)).toEqual(added);
    });

    it("stay exact when one is deleted", async () => {
      click(corner(3), "right");
      await settle();
      expect(ringOf(id)).toEqual(without(before, 3));
    });

    it("stay exact when the first one is deleted", async () => {
      click(corner(0), "right");
      await settle();
      expect(ringOf(id)).toEqual([...before.slice(1, 5), before[1]]);
    });

    it.each(["with", "without"])(
      "stay exact over two drags, %s time for the first to be written",
      async (pause) => {
        drag(corner(2), offset(corner(2), 3e-5, 4e-5));
        if (pause === "with") await settle();
        const first = ringOf(id)[2];
        const to = offset(corner(3), -2e-5, 5e-5);
        drag(corner(3), to);
        await settle();

        const after = ringOf(id);
        if (pause === "with") expect(after[2]).toEqual(first);
        await expectAt(after[2], offset(corner(2), 3e-5, 4e-5), crs);
        await expectAt(after[3], to, crs);
        expect(without(after, 2, 2)).toEqual(without(before, 2, 2));
      },
    );

    it("are none when the whole feature is moved", async () => {
      const middle = along(corner(0), corner(2), 0.5);
      drag(middle, offset(middle, 5e-5, 0));
      await settle();
      const after = ringOf(id);
      expect(after).toHaveLength(6);
      for (const [i, position] of after.entries()) {
        await expectAt(position, offset(corner(i), 5e-5 * 0.7, 0), crs);
      }
    });
  });

  it("keeps the heights of a line, and its other vertices exact", async () => {
    const before = footprintIn(crs)
      .slice(0, 4)
      .map((p, i) => [...p, 50.25 + i] as unknown as Position);
    await open("way", { features: [road("way", before)], crs });

    drag(corner(1), offset(corner(1), 4e-5, -4e-5));
    await settle();
    const after = geometryOf("way").coordinates as Position[];
    expect(without(after, 1)).toEqual(without(before, 1));
    expect(after[1]).not.toEqual(before[1]);
    expect((after[1] as number[])[2]).toBe(51.25);
  });

  it("keeps what follows a height in the vertices not touched", async () => {
    const before = footprintIn(crs)
      .slice(0, 4)
      .map((p, i) => [...p, 50 + i, 7.5, i] as unknown as Position);
    await open("way", { features: [road("way", before)], crs });
    drag(corner(1), offset(corner(1), 4e-5, -4e-5));
    await settle();
    const after = geometryOf("way").coordinates as Position[];
    expect(without(after, 1)).toEqual(without(before, 1));
  });

  it("keeps every height when several changes are written at once", async () => {
    // The first projection fails, so what it was to write goes with the next.
    const before = footprintIn(crs)
      .slice(0, 5)
      .map((p, i) => [...p, 10 * (i + 1)] as unknown as Position);
    const way = road("way", before);
    way.properties = { centerline_elevations: [10, 20, 30, 40, 50] };
    await open("way", { features: [way], crs });

    wayBack.current = Promise.reject(new Error("no answer"));
    wayBack.current.catch(() => {});
    click(corner(1), "right");
    await settle();
    wayBack.current = Promise.resolve();
    click(along(corner(3), corner(4), 0.5));
    await settle();

    const after = geometryOf("way").coordinates as Position[];
    expect(without(after, 3)).toEqual(without(before, 1));
    expect((after[3] as number[])[2]).toBeCloseTo(45, 3);
    const listed = held().features[0]?.properties?.["centerline_elevations"];
    expect(listed).toEqual(after.map((p) => (p as number[])[2]));
  });

  it("repairs a footprint that crosses itself", async () => {
    const bow = [0, 2, 1, 4, 0].map((i) => footprintIn(crs)[i] as Position);
    await open("bow", { features: [building("bow", [bow])], crs });
    const to = offset(corner(0), -1e-5, 2e-4);
    drag(corner(2), to);
    await settle();
    await expectAt(ringOf("bow")[1], to, crs);
  });

  it("reshapes a road that crosses itself", async () => {
    // A ramp or a roundabout drawn as one way; validation only warns of it.
    const loop = [0, 2, 1, 4].map((i) => footprintIn(crs)[i] as Position);
    await open("ramp", { features: [road("ramp", loop)], crs });
    const to = offset(corner(4), -4e-5, 4e-5);
    drag(corner(4), to);
    await settle();
    await expectAt((geometryOf("ramp").coordinates as Position[])[3], to, crs);
  });

  it("warns that the directional lines of an imported road stayed", async () => {
    const line = footprintIn(crs).slice(0, 2);
    const way = road("osm-way-9", line);
    way.properties = { rls19_directional_sources: [{ centerline: line }] };
    await open("osm-way-9", { features: [way], crs });
    const warning = () =>
      screen.queryByText(m.msg_directional_lines_left_behind());
    expect(warning()).toBeNull();

    drag(corner(1), offset(corner(1), 4e-5, 3e-5));
    await settle();
    expect(warning()).not.toBeNull();
    expect(held().features[0]?.properties).toEqual(way.properties);

    act(() => {
      held().undo();
    });
    await settle();
    expect(warning()).toBeNull();
  });

  it("gives its own handles ids that are none of the model's", async () => {
    await open("7", { features: [building("7", [footprintIn(crs)])], crs });
    await waitFor(() => {
      expect(drawn.get("td-point")?.length).toBeGreaterThan(5);
    });
    for (const handle of drawn.get("td-point") ?? []) {
      expect(handle.id).toMatch(UUID);
    }
    expect(drawn.get("td-polygon")?.map((f) => f.id)).toEqual(["7"]);
  });

  describe("the note in the editor", () => {
    const ring = footprintIn(crs);
    const courtyard = [1, 2, 3, 1].map((i) =>
      along(ring[0] as Position, ring[i] as Position, 0.5),
    );
    const note = () =>
      [
        m.msg_reshape_obstacle_parts(),
        m.msg_reshape_obstacle_hole(),
        m.msg_reshape_obstacle_facade(),
        m.msg_reshape_obstacle_refused(),
        m.msg_reshape_crossing(),
      ].filter((text) => screen.queryByText(text) !== null);

    it("names a courtyard, until the tool or the selection changes", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const house = building("block", [ring, courtyard]);
      const other = building("plain", [ring]);
      const view = await open("block", { features: [house, other], crs });
      expect(note()).toEqual([m.msg_reshape_obstacle_hole()]);
      expect(
        screen
          .getByText(m.msg_reshape_obstacle_hole())
          .closest('[role="status"]'),
      ).not.toBeNull();
      // Nothing was asked of terra-draw, and nothing of the feature changed.
      expect(warn).not.toHaveBeenCalled();
      expect(draw.getFeature("block")).toBeUndefined();
      expect(held().features[0]).toBe(house);

      view.rerender(<Page id="plain" disabled={false} />);
      expect(note()).toEqual([]);
      view.rerender(<Page id="block" disabled={false} />);
      expect(note()).toEqual([m.msg_reshape_obstacle_hole()]);
      act(() => {
        draw.cancel();
      });
      expect(note()).toEqual([]);
    });

    it.each<Geometry>([
      { type: "MultiPolygon", coordinates: [[ring]] },
      { type: "MultiLineString", coordinates: [ring] },
      { type: "MultiPoint", coordinates: ring },
    ])("names the parts of a $type", async (geometry) => {
      await open("m", { features: [{ ...road("m", []), geometry }], crs });
      expect(note()).toEqual([m.msg_reshape_obstacle_parts()]);
      expect(draw.getFeature("m")).toBeUndefined();
    });

    it("names the facade of a window and of a facade receiver", async () => {
      // Neither's facade key nor a window's frame would follow the point, and
      // validation would find nothing wrong with it.
      const geometry = { type: "Point" as const, coordinates: corner(1) };
      const facade = { building_ref: "b", part: 0, ring: 0, edge: 0 };
      const view = await open("w", {
        features: [
          { id: "w", kind: "window", properties: { facade }, geometry },
        ],
        receivers: [
          { id: "r", heightM: 4, properties: { facade }, geometry },
          { id: "free", heightM: 4, properties: { facade: null }, geometry },
        ],
        crs: DISPLAY_CRS,
      });
      for (const id of ["w", "r"]) {
        view.rerender(<Page id={id} disabled={false} />);
        await settle();
        expect(note()).toEqual([m.msg_reshape_obstacle_facade()]);
        expect(draw.getFeature(id)).toBeUndefined();
      }
      view.rerender(<Page id="free" disabled={false} />);
      await settle();
      expect(note()).toEqual([]);
      expect(draw.getFeature("free")).toBeDefined();
    });

    it("refuses an id that two features share", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const features = [ring, ring.map((p) => offset(p, 1e-4, 1e-4))].map((r) =>
        building("twin", [r]),
      );
      await open("twin", { features, crs });
      expect(note()).toEqual([m.msg_reshape_obstacle_refused()]);
      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining("useGeometryEdit"),
        "twin",
      );
      drag(corner(3), offset(corner(3), 4e-5, 3e-5));
      await settle();
      expect(held().features).toEqual(features);
    });

    it("names any other refusal, with terra-draw's reason on the console", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      await open("open", {
        features: [building("open", [ring.slice(0, 5)])],
        crs,
      });
      expect(note()).toEqual([m.msg_reshape_obstacle_refused()]);
      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining("useDraw"),
        "open",
        "Feature coordinates are not closed",
      );
    });

    it("gives way to handles when the feature changes into one without a hole", async () => {
      await open("block", {
        features: [building("block", [ring, courtyard])],
        crs,
      });
      act(() => {
        held().updateFeature(building("block", [ring]));
      });
      await settle();
      expect(note()).toEqual([]);
      expect(draw.getFeature("block")).toBeDefined();
    });

    describe("about an outline that crosses itself", () => {
      const bow = [0, 2, 1, 4, 0].map((i) => ring[i] as Position);
      const crossing = [m.msg_reshape_crossing()];
      /** In one of its two halves, and clear of the handles. */
      const inside = along(
        along(corner(1), corner(2), 0.5),
        along(corner(0), corner(4), 0.5),
        1 / 6,
      );
      const undo = async () => {
        act(() => {
          held().undo();
        });
        await settle();
      };
      const shape = () => draw.getFeature("bow")?.geometry;

      it("goes with the drag that repairs it, and comes back after an undo", async () => {
        await open("bow", { features: [building("bow", [bow])], crs });
        expect(note()).toEqual(crossing);
        expect(
          screen.getByText(m.msg_reshape_crossing()).closest('[role="status"]'),
        ).not.toBeNull();

        const to = offset(corner(0), -1e-5, 2e-4);
        grab(corner(2), to);
        drop(corner(2), to, { release: false });
        // Before the corner is let go of, too.
        expect(note()).toEqual([]);
        pointer("pointerup", to);
        await settle();
        expect(ringOf("bow")).not.toEqual(bow);
        expect(note()).toEqual([]);

        await undo();
        expect(ringOf("bow")).toEqual(bow);
        expect(note()).toEqual(crossing);
        act(() => {
          held().redo();
        });
        await settle();
        expect(note()).toEqual([]);
      });

      it("stays with a corner that terra-draw holds back", async () => {
        await open("bow", { features: [building("bow", [bow])], crs });
        const before = shape();
        drag(corner(2), offset(corner(2), 3e-5, 4e-5));
        await settle();
        expect(shape()).toEqual(before);
        expect(held().canUndo).toBe(false);
        expect(note()).toEqual(crossing);
      });

      it("stays while the whole is moved or a corner added, which are taken", async () => {
        await open("bow", { features: [building("bow", [bow])], crs });
        shown = [];
        click(along(corner(1), corner(2), 0.5));
        await settle();
        expect(ringOf("bow")).toHaveLength(6);
        drag(inside, offset(inside, -5e-5, 0));
        await settle();
        expect(ringOf("bow")[0]).not.toEqual(bow[0]);
        expect(note()).toEqual(crossing);
        // Not taken away for one render either, which a screen reader would say.
        expect(new Set(shown)).toEqual(new Set(["crossing"]));
      });

      it("goes when deleting a corner repairs it", async () => {
        await open("bow", { features: [building("bow", [bow])], crs });
        click(corner(1), "right");
        await settle();
        expect(ringOf("bow")).toHaveLength(4);
        expect(note()).toEqual([]);
      });

      it("comes when deleting a corner makes the outline cross itself", async () => {
        // A notch from the left; without the second corner an edge runs over it.
        const metres = [
          [0, 0],
          [18, 0],
          [18, 18],
          [0, 18],
          [0, 12],
          [12, 9],
          [0, 6],
          [0, 0],
        ].map(([x = 0, y = 0]) => offset([E, N], x, y));
        await open("bow", {
          features: [building("bow", [await transform(metres, METRIC, crs)])],
          crs,
        });
        expect(note()).toEqual([]);
        click(await inDegrees(metres[1] as Position, METRIC), "right");
        await settle();
        expect(ringOf("bow")).toHaveLength(7);
        expect(note()).toEqual(crossing);
      });

      it("is about touching itself too, which terra-draw takes for the same", async () => {
        // The fourth corner stands on the first edge.
        const touching = [
          corner(0),
          [corner(0)[0] + 3e-4, corner(0)[1]],
          [corner(0)[0] + 3e-4, corner(0)[1] + 2e-4],
          [corner(0)[0] + 1e-4, corner(0)[1]],
          [corner(0)[0], corner(0)[1] + 2e-4],
          corner(0),
        ] as Position[];
        await open("bow", {
          features: [building("bow", [touching])],
          crs: DISPLAY_CRS,
        });
        expect(note()).toEqual(crossing);
      });

      it("is there only with the tool, and only for that feature", async () => {
        const view = await open("bow", {
          features: [building("bow", [bow]), building("fine", [ring])],
          crs,
        });
        act(() => {
          draw.cancel();
        });
        expect(note()).toEqual([]);
        act(() => {
          draw.setMode("select");
        });
        await settle();
        expect(note()).toEqual(crossing);
        // Deselected on the map, there are no handles to speak of.
        click(offset(corner(0), -2e-4, -2e-4));
        await settle();
        expect(draw.getFeature("bow")).toBeUndefined();
        expect(note()).toEqual([]);
        act(() => {
          draw.cancel();
        });
        act(() => {
          draw.setMode("select");
        });
        await settle();
        expect(note()).toEqual(crossing);

        shown = [];
        view.rerender(<Page id="fine" disabled={false} />);
        await settle();
        expect(new Set(shown)).toEqual(new Set([null]));
        expect(draw.getFeature("fine")).toBeDefined();
      });

      it("is not there for a line, nor beside a reason why there are no handles", async () => {
        const features = [
          road("line", bow.slice(0, 4)),
          building("hole", [bow, courtyard]),
          {
            ...building("parts", []),
            geometry: {
              type: "MultiPolygon" as const,
              coordinates: [[bow]],
            },
          },
        ];
        const view = await open("line", { features, crs });
        expect(draw.getFeature("line")).toBeDefined();
        expect(note()).toEqual([]);
        view.rerender(<Page id="hole" disabled={false} />);
        await settle();
        expect(note()).toEqual([m.msg_reshape_obstacle_hole()]);
        view.rerender(<Page id="parts" disabled={false} />);
        await settle();
        expect(note()).toEqual([m.msg_reshape_obstacle_parts()]);
        expect(ValidateNotSelfIntersecting).not.toHaveBeenCalled();
      });

      it("is asked about once for an outline, and for the selected one only", async () => {
        const features = [building("bow", [bow]), building("fine", [ring])];
        await open("bow", { features, crs });
        expect(ValidateNotSelfIntersecting).toHaveBeenCalledTimes(1);
        // Held back, clicked, and another feature edited: the outline is the same.
        drag(corner(2), offset(corner(2), 3e-5, 4e-5));
        click(inside);
        act(() => {
          held().updateFeature({ ...building("fine", [ring]), heightM: 5 });
        });
        await settle();
        expect(ValidateNotSelfIntersecting).toHaveBeenCalledTimes(1);
        // Terra-draw takes the last of its four changes, and the drop is no fifth.
        drag(corner(2), offset(corner(0), -1e-5, 2e-4));
        await settle();
        expect(note()).toEqual([]);
        expect(
          vi
            .mocked(ValidateNotSelfIntersecting)
            .mock.results.map(
              ({ value }) => (value as { valid: boolean }).valid,
            ),
        ).toEqual([false, true]);
        // And from then on once for a drag.
        vi.mocked(ValidateNotSelfIntersecting).mockClear();
        drag(corner(1), offset(corner(1), 4e-5, 0));
        await settle();
        expect(ValidateNotSelfIntersecting).toHaveBeenCalledTimes(1);
      });
    });

    it("is not there where the map cannot project the model at all", async () => {
      await open(
        "block",
        { features: [building("block", [ring, courtyard])], crs },
        true,
      );
      expect(note()).toEqual([]);
    });

    it("never shows for a feature that can be edited", async () => {
      await open("fine", { features: [building("fine", [ring])], crs });
      drag(corner(2), offset(corner(2), 3e-5, 4e-5));
      await settle();
      // A basemap switch: the map goes, and another one comes a little later.
      act(() => {
        setMap(null);
      });
      act(() => {
        held().updateFeature({
          ...(held().features[0] as ModelFeature),
          heightM: 7,
        });
      });
      await settle();
      act(() => {
        draw.cancel();
      });
      act(() => {
        draw.setMode("select");
      });
      await settle();
      act(() => {
        setMap(fakeMap());
      });
      await settle();
      expect(draw.getFeature("fine")).toBeDefined();
      expect(new Set(shown)).toEqual(new Set([null]));
    });
  });
});

it.skipIf(skipReason !== null)(
  "does not write a reshape over an undo that came before its answer",
  async () => {
    const house = building("osm-1", [FOOTPRINT]);
    await open("osm-1", { features: [house], crs: METRIC });
    drag(corner(2), offset(corner(2), 3e-5, 4e-5));
    await settle();

    let answer = () => {};
    wayBack.current = new Promise((resolve) => {
      answer = resolve;
    });
    drag(corner(3), offset(corner(3), 3e-5, 4e-5));
    act(() => {
      held().undo();
    });
    answer();
    await settle();
    expect(held().features[0]).toBe(house);
    expect(held().canUndo).toBe(false);
  },
);

it.skipIf(skipReason !== null)(
  "drops a reshape when another edit is undone before its answer",
  async () => {
    const house = building("osm-1", [FOOTPRINT]);
    const other = road("other", FOOTPRINT.slice(0, 2));
    await open("osm-1", { features: [house, other], crs: METRIC });
    const renamed = { ...other, properties: { surface: "DSH-V" } };
    const shape = () => draw.getFeature("osm-1")?.geometry;
    const before = shape();

    // Undone, and done again: the building's geometry is the same throughout.
    for (const redo of [false, true]) {
      act(() => {
        held().updateFeature(renamed);
      });
      await settle();
      let answer = () => {};
      wayBack.current = new Promise((resolve) => {
        answer = resolve;
      });
      drag(corner(3), offset(corner(3), 3e-5, 4e-5));
      expect(shape()).not.toEqual(before);
      act(() => {
        held().undo();
        if (redo) held().redo();
      });
      answer();
      await settle();
      expect(held().features[0]).toBe(house);
      expect(held().features[1]).toBe(redo ? renamed : other);
      expect(held().canRedo).toBe(!redo);
      // The map shows the model's shape again, and takes the next drag.
      expect(shape()).toEqual(before);
    }
    const to = offset(corner(3), 4e-5, 3e-5);
    drag(corner(3), to);
    await settle();
    await expectAt(ringOf("osm-1")[3], to, METRIC);
  },
);

it.skipIf(skipReason !== null)(
  "takes back the first reshape of a session undone before its answer",
  async () => {
    // Nothing is on the undo stack yet, so no change of the model arms it anew.
    const house = building("osm-1", [FOOTPRINT]);
    await open("osm-1", { features: [house], crs: METRIC });
    const before = draw.getFeature("osm-1")?.geometry;
    drag(corner(3), offset(corner(3), 3e-5, 4e-5));
    act(() => {
      held().undo();
    });
    await settle();
    expect(held().features[0]).toBe(house);
    expect(draw.getFeature("osm-1")?.geometry).toEqual(before);
  },
);

it.skipIf(skipReason !== null).each([DISPLAY_CRS, METRIC])(
  "takes a feature off the map whose creation is undone, and back, in %s",
  async (crs) => {
    const ring = crs === METRIC ? FOOTPRINT : FOOTPRINT_DEG;
    await open("new", { crs });
    act(() => {
      held().addFeature(building("new", [ring]));
    });
    await settle();
    expect(draw.getFeature("new")).toBeDefined();
    act(() => {
      held().undo();
    });
    await settle();
    expect(draw.getFeature("new")).toBeUndefined();
    act(() => {
      held().redo();
    });
    await settle();
    expect(draw.getFeature("new")).toBeDefined();
  },
);

it.skipIf(skipReason !== null)(
  "has its handles where the model lies after one in another metric CRS is loaded",
  async () => {
    const other = "EPSG:25833";
    const house = building("osm-1", [FOOTPRINT]);
    await open("osm-1", { features: [house], crs: METRIC });
    // Another place, so that the projection of the model before is another one.
    const moved = FOOTPRINT.map((p) => offset(p, 1000, 1000));
    const load = { receivers: [], calcArea: null, crs: other };
    act(() => {
      held().loadModel({ ...load, features: [building("osm-1", [moved])] });
    });
    await settle();
    const handles = draw.getFeature("osm-1")?.geometry as GeoJSON.Polygon;
    await expectAt(
      moved[2],
      (handles.coordinates[0] as Position[])[2] as Position,
      other,
    );
  },
);

describe.skipIf(skipReason !== null)("drags not yet answered", () => {
  /** Beside A, so that neither is under the other's handles. */
  const FOOTPRINT_B = FOOTPRINT.map((p) => offset(p, 40, 0));
  const houses = [building("A", [FOOTPRINT]), building("B", [FOOTPRINT_B])];
  const receiver: ModelReceiver = {
    id: "R",
    heightM: 4,
    geometry: { type: "Point", coordinates: [E - 20, N] },
  };
  const ORDERS = [
    [0, 1, 2],
    [0, 2, 1],
    [1, 0, 2],
    [1, 2, 0],
    [2, 0, 1],
    [2, 1, 0],
  ];
  let view: ReturnType<typeof render>;
  let cornersB: Position[];
  let atR: Position;

  beforeEach(async () => {
    cornersB = await transform(FOOTPRINT_B, METRIC, DISPLAY_CRS);
    atR = await inDegrees([E - 20, N], METRIC);
    view = await open("A", {
      features: houses,
      receivers: [receiver],
      crs: METRIC,
    });
    asked.hold = true;
  });

  const cornerB = (i: number) => cornersB[i] as Position;
  const by = (at: Position, dx = 3e-5, dy = 4e-5) => offset(at, dx, dy);
  const select = async (id: string) => {
    view.rerender(<Page id={id} disabled={false} />);
    await settle();
  };
  const copyOf = (id: string) => draw.getFeature(id)?.geometry;

  /** A whole drag, seen to have moved terra-draw's copy and to be on its way. */
  async function dragged(id: string, from: Position, to = by(from)) {
    const before = copyOf(id);
    const count = asked.list.length;
    drag(from, to);
    expect(before).toBeDefined();
    expect(copyOf(id)).not.toEqual(before);
    await settle();
    expect(asked.list).toHaveLength(count + 1);
    return to;
  }
  const answer = async (i: number) => {
    asked.list[i]?.answer();
    await settle();
  };
  const model = () => {
    const { features, receivers } = held();
    return { features, receivers };
  };
  /**
   * The model after the drags `ids`, one undo step each and the last one first;
   * undone, it is the one loaded, and redone, what it was.
   */
  function expectSteps(...ids: string[]) {
    const all = [...houses, receiver];
    const last = model();
    const undone: string[] = [];
    while (held().canUndo) {
      const before = all.map(({ id }) => geometryOf(id));
      act(() => {
        held().undo();
      });
      undone.push(
        ...all
          .map(({ id }) => id)
          .filter((id, i) => geometryOf(id) !== before[i]),
      );
    }
    expect(undone).toEqual(ids.reverse());
    expect(JSON.stringify(model())).toBe(
      JSON.stringify({ features: houses, receivers: [receiver] }),
    );
    ids.forEach(() => {
      act(() => {
        held().redo();
      });
    });
    expect(model()).toEqual(last);
    expect(held().canRedo).toBe(false);
  }

  it.each([
    [0, 1],
    [1, 0],
  ])("lands A, then B, answered in the order %i, %i", async (...order) => {
    const a = await dragged("A", corner(3));
    await select("B");
    const b = await dragged("B", cornerB(3));
    for (const i of order) await answer(i);
    await expectAt(ringOf("A")[3], a, METRIC);
    await expectAt(ringOf("B")[3], b, METRIC);
    expect(without(ringOf("A"), 3)).toEqual(without(FOOTPRINT, 3));
    expect(without(ringOf("B"), 3)).toEqual(without(FOOTPRINT_B, 3));
    expectSteps("A", "B");
  });

  it.each(ORDERS)(
    "lands three of one feature, answered in the order %i, %i, %i",
    async (...order) => {
      const to: Position[] = [];
      for (const i of [2, 3, 2]) {
        to[i] = await dragged("A", to[i] ?? corner(i));
      }
      for (const i of order) await answer(i);
      await expectAt(ringOf("A")[2], to[2] as Position, METRIC);
      await expectAt(ringOf("A")[3], to[3] as Position, METRIC);
      expect(without(ringOf("A"), 2, 2)).toEqual(without(FOOTPRINT, 2, 2));
      expectSteps("A", "A", "A");
    },
  );

  it.each(ORDERS)(
    "lands A, B and A again, answered in the order %i, %i, %i",
    async (...order) => {
      const first = await dragged("A", corner(3));
      await select("B");
      await dragged("B", cornerB(3));
      await select("A");
      // The model still has the old shape; the handles are where A was left.
      const again = await dragged("A", first);
      for (const i of order) await answer(i);
      await expectAt(ringOf("A")[3], again, METRIC);
      await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);
      expect(without(ringOf("A"), 3)).toEqual(without(FOOTPRINT, 3));
      expectSteps("A", "B", "A");
    },
  );

  it("lands a receiver and a building, the later one answered first", async () => {
    await select("R");
    const once = await dragged("R", atR);
    const twice = await dragged("R", once);
    await select("A");
    await dragged("A", corner(3));
    for (const i of [2, 1, 0]) await answer(i);
    await expectAt(geometryOf("R").coordinates as Position, twice, METRIC);
    expectSteps("R", "R", "A");
  });

  it("keeps a drag under the pointer when an earlier one of it lands", async () => {
    await dragged("A", corner(2));
    const to = by(corner(3));
    grab(corner(3), to);
    await answer(0);
    await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
    expect(ringOf("A")[3]).toEqual(FOOTPRINT[3]);
    drop(corner(3), to);
    await settle();
    expect(asked.list).toHaveLength(2);
    await answer(1);
    await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
    await expectAt(ringOf("A")[3], to, METRIC);
    expectSteps("A", "A");
  });

  it("keeps a drag under the pointer when one of another feature lands", async () => {
    await dragged("A", corner(3));
    await select("B");
    const to = by(cornerB(3));
    grab(cornerB(3), to);
    await answer(0);
    drop(cornerB(3), to);
    await settle();
    expect(asked.list).toHaveLength(2);
    await answer(1);
    await expectAt(ringOf("B")[3], to, METRIC);
    expectSteps("A", "B");
  });

  it("takes a drag while the map still waits for the one just landed", async () => {
    await dragged("A", corner(2));
    let caughtUp = () => {};
    wayThere.current = new Promise((resolve) => {
      caughtUp = resolve;
    });
    await answer(0);
    expect(ringOf("A")[2]).not.toEqual(FOOTPRINT[2]);
    const to = by(corner(3));
    grab(corner(3), to);
    caughtUp();
    await settle();
    drop(corner(3), to);
    await settle();
    await answer(1);
    await expectAt(ringOf("A")[3], to, METRIC);
    expectSteps("A", "A");
  });

  it.each([
    [
      "the selection is cleared",
      () => {
        click(by(corner(3), -2e-4, 2e-4));
      },
    ],
    [
      "the tool is put away",
      () => {
        act(() => {
          draw.cancel();
        });
      },
    ],
    [
      "the page is left",
      () => {
        view.unmount();
      },
    ],
  ])("lands after %s", async (_, leave) => {
    const to = await dragged("A", corner(3));
    leave();
    await answer(0);
    await expectAt(ringOf("A")[3], to, METRIC);
    expect(copyOf("A")).toBeUndefined();
    expectSteps("A");
  });

  it("arms a feature on its way while the map waits for another that landed", async () => {
    await dragged("A", corner(3));
    await select("B");
    const first = await dragged("B", cornerB(3));
    wayThere.current = new Promise(() => {});
    await answer(0);
    await select("A");
    expect(copyOf("A")).toBeUndefined();
    await select("B");
    const again = await dragged("B", first);
    for (const i of [1, 2]) await answer(i);
    await expectAt(ringOf("B")[3], again, METRIC);
  });

  it("lands in order when the page was left and opened again between", async () => {
    await dragged("A", corner(2));
    view.unmount();
    view = render(<Page id="A" disabled={false} />);
    act(() => {
      draw.setMode("select");
    });
    await settle();
    await dragged("A", corner(3));
    await answer(1);
    await answer(0);
    await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
    await expectAt(ringOf("A")[3], by(corner(3)), METRIC);
    expectSteps("A", "A");
  });

  it("drops the drag whose projection fails, and none of another feature", async () => {
    await dragged("A", corner(3));
    await select("B");
    await dragged("B", cornerB(3));
    await answer(1);
    asked.list[0]?.fail();
    await settle();
    expect(ringOf("A")).toEqual(FOOTPRINT);
    await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);
    expectSteps("B");
  });

  it("lands a failed drag with the next one of its feature, which contains it", async () => {
    await dragged("A", corner(2));
    await dragged("A", corner(3));
    asked.list[0]?.fail();
    await settle();
    await answer(1);
    await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
    await expectAt(ringOf("A")[3], by(corner(3)), METRIC);
    expectSteps("A");
  });

  it("leaves a failed drag on the map until the selection changes", async () => {
    const before = copyOf("A");
    await dragged("A", corner(3));
    const after = copyOf("A");
    asked.list[0]?.fail();
    await settle();
    expect(ringOf("A")).toEqual(FOOTPRINT);
    expect(copyOf("A")).toEqual(after);
    await select("B");
    await select("A");
    expect(copyOf("A")).toEqual(before);
  });

  describe("an undo of a drag the handles hold with a later one", () => {
    const fail = async (i: number) => {
      asked.list[i]?.fail();
      await settle();
    };
    const undo = async () => {
      act(() => {
        held().undo();
      });
      await settle();
    };
    /** The next drag of A lands, and nothing but it. */
    async function expectOnlyTheNext() {
      const to = by(corner(1), 3e-5, -4e-5);
      await dragged("A", corner(1), to);
      for (const { answer: release } of asked.list) release();
      await settle();
      await expectAt(ringOf("A")[1], to, METRIC);
      expect(without(ringOf("A"), 1)).toEqual(without(FOOTPRINT, 1));
      expectSteps("A");
    }

    it.each<[string, number, (number | "undo")[]]>([
      ["the later one has failed", 2, [1, "undo"]],
      ["the later one fails afterwards", 2, ["undo", 1]],
      ["the earlier one has failed", 2, [0, "undo"]],
      ["the last of three has failed", 3, [2, "undo"]],
      ["the last two of three have failed", 3, [2, 1, "undo"]],
      ["the first and the last of three have failed", 3, [0, 2, "undo"]],
    ])("takes both off the map when %s", async (_, count, events) => {
      const before = copyOf("A");
      for (let i = 0; i < count; i++) await dragged("A", corner(i + 2));
      for (const event of events) {
        if (event === "undo") await undo();
        else await fail(event);
      }
      expect(copyOf("A")).toEqual(before);
      expect(held().features).toBe(houses);
      await expectOnlyTheNext();
    });

    it("takes both off the map when the earlier one was answered and waits for another feature", async () => {
      await select("B");
      await dragged("B", cornerB(3));
      await select("A");
      const before = copyOf("A");
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await answer(1);
      await fail(2);
      expect(held().features).toBe(houses);
      await undo();
      expect(copyOf("A")).toEqual(before);
      await expectOnlyTheNext();
    });

    it("takes both off the map when a redo drops the earlier one", async () => {
      const renamed = { ...houses[1], heightM: 5 } as ModelFeature;
      act(() => {
        held().updateFeature(renamed);
        held().undo();
      });
      await settle();
      const before = copyOf("A");
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(1);
      act(() => {
        held().redo();
      });
      await settle();
      expect(copyOf("A")).toEqual(before);
      const to = await dragged("A", corner(3));
      await answer(2);
      await expectAt(ringOf("A")[3], to, METRIC);
      expect(without(ringOf("A"), 3)).toEqual(without(FOOTPRINT, 3));
    });

    it("leaves the drag under the pointer, over the model's shape", async () => {
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(1);
      const to = by(corner(1), 3e-5, -4e-5);
      const copy = copyOf("A");
      grab(corner(1), to);
      expect(copyOf("A")).not.toEqual(copy);
      await undo();
      drop(corner(1), to);
      await settle();
      expect(asked.list).toHaveLength(3);
      for (const i of [0, 2]) await answer(i);
      await expectAt(ringOf("A")[1], to, METRIC);
      expect(without(ringOf("A"), 1)).toEqual(without(FOOTPRINT, 1));
      expectSteps("A");
    });

    it("takes the earlier one off the map after the feature was selected anew", async () => {
      const before = copyOf("A");
      await dragged("A", corner(2));
      const first = copyOf("A");
      await dragged("A", corner(3));
      await fail(1);
      await select("B");
      await select("A");
      // The failed one went with the selection, the one on its way did not.
      expect(copyOf("A")).toEqual(first);
      await undo();
      expect(copyOf("A")).toEqual(before);
      await expectOnlyTheNext();
    });

    it("keeps a failed one with nothing on its way, whose next drag writes both", async () => {
      await select("B");
      await dragged("B", cornerB(3));
      await select("A");
      await dragged("A", corner(3));
      await fail(1);
      const after = copyOf("A");
      // B's is what the undo takes back.
      await undo();
      expect(copyOf("A")).toEqual(after);
      await dragged("A", corner(2));
      await answer(2);
      await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
      await expectAt(ringOf("A")[3], by(corner(3)), METRIC);
      expect(ringOf("B")).toEqual(FOOTPRINT_B);
      expectSteps("A");
    });
  });

  it.each(["A", "B"])(
    "drops what an undo finds on its way, with %s under the pointer",
    async (id) => {
      const renamed = { ...houses[1], heightM: 5 } as ModelFeature;
      act(() => {
        held().updateFeature(renamed);
      });
      await settle();
      await dragged("A", corner(2));
      const from = id === "A" ? corner(3) : cornerB(3);
      if (id === "B") await select("B");
      grab(from, by(from));
      act(() => {
        held().undo();
      });
      await settle();
      drop(from, by(from));
      await settle();
      for (const { answer: release } of asked.list) release();
      await settle();

      // The drag under the pointer went on, over the model's shape.
      await expectAt(ringOf(id)[3], by(from), METRIC);
      expect(ringOf("A")[2]).toEqual(FOOTPRINT[2]);
      expectSteps(id);
    },
  );

  it.each([
    ["another", ["EPSG:25833"]],
    ["another and back", ["EPSG:25833", METRIC]],
  ])("drops what a change to %s CRS finds on its way", async (_, crses) => {
    await dragged("A", corner(3));
    act(() => {
      for (const crs of crses) held().setCRS(crs);
    });
    await answer(0);
    expect(held().features).toBe(houses);
    expect(held().canUndo).toBe(false);
  });

  it.each([
    [0, 1],
    [1, 0],
  ])(
    "drops a drag over a shape another writer replaced, answered in the order %i, %i",
    async (...order) => {
      await dragged("A", corner(3));
      await select("B");
      await dragged("B", cornerB(3));
      const other = building("A", [without(FOOTPRINT, 3)]);
      act(() => {
        held().updateFeature(other);
      });
      for (const i of order) {
        await answer(i);
        expect(held().features[0]).toBe(other);
        // B does not wait for the answer to a drag that is dropped anyway.
        if (i === 1) await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);
      }
    },
  );

  it("lands at once when the feature it waited for is deleted", async () => {
    await dragged("A", corner(3));
    await select("B");
    await dragged("B", cornerB(3));
    await answer(1);
    expect(ringOf("B")[3]).toEqual(FOOTPRINT_B[3]);
    await act(async () => {
      held().removeFeature("A");
      await Promise.resolve();
    });
    // A's answer is still out.
    await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);

    // The drag was written after the deletion, and is undone before it.
    act(() => {
      held().undo();
    });
    expect(held().features.map((f) => f.id)).toEqual(["B"]);
    expect(ringOf("B")[3]).toEqual(FOOTPRINT_B[3]);
    act(() => {
      held().undo();
    });
    expect(held().features.map((f) => f.id)).toEqual(["A", "B"]);
  });

  describe("one that fails", () => {
    const fail = async (i: number, reason?: string) => {
      asked.list[i]?.fail(reason);
      await settle();
    };
    const said = (id: string, reason = "no answer") =>
      m.msg_reshape_failed({
        kind: id === "R" ? m.option_receiver() : m.option_building(),
        id,
        reason,
      });
    /** What the notice says, a line for each feature. */
    const lines = () => {
      const notice = screen.queryByRole("status", {
        name: m.label_reshape_failures(),
      });
      return notice === null
        ? []
        : [...notice.querySelectorAll("li")].map((line) => line.textContent);
    };
    const reopen = async (id: string) => {
      view = render(<Page id={id} disabled={false} />);
      act(() => {
        draw.setMode("select");
      });
      await settle();
    };

    it("is named with its reason until the notice is closed", async () => {
      await dragged("A", corner(3));
      expect(lines()).toEqual([]);
      await fail(0, "server gone");
      expect(lines()).toEqual([said("A", "server gone")]);
      act(() => {
        screen.getByRole("button", { name: m.action_close() }).click();
      });
      expect(lines()).toEqual([]);

      // Closed is what was said, not what is still to come.
      await select("B");
      await dragged("B", cornerB(3));
      await fail(1);
      expect(lines()).toEqual([said("B")]);
    });

    it.each(PROJECTION_FAILURES)(
      "is named with a reason in the interface's language when $what",
      async ({ ask, en, de }) => {
        through.current = ask;
        const before = copyOf("A");
        drag(corner(3), by(corner(3)));
        expect(copyOf("A")).not.toEqual(before);
        await waitFor(() => {
          expect(lines()).toEqual([
            `The change to Building A was not applied: ${en}`,
          ]);
        });
        // As `App` does it: the routes are mounted anew.
        changeLocale("de");
        view.rerender(<Page key="de" id="A" disabled={false} />);
        expect(
          [...document.querySelectorAll("[data-map-notices] li")].map(
            (line) => line.textContent,
          ),
        ).toEqual([`Die Änderung an Gebäude A wurde nicht übernommen: ${de}`]);
      },
    );

    it("names a receiver", async () => {
      await select("R");
      await dragged("R", atR);
      await fail(0);
      expect(lines()).toEqual([said("R")]);
    });

    it("lets a drag of another feature after it land, and is still named", async () => {
      await dragged("A", corner(3));
      await select("B");
      await dragged("B", cornerB(3));
      await fail(0);
      await answer(1);
      await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);
      expect(ringOf("A")).toEqual(FOOTPRINT);
      expect(lines()).toEqual([said("A")]);
      expectSteps("B");
    });

    it("is named once for each feature, with the newest reason and the newest first", async () => {
      const to = await dragged("A", corner(3));
      await fail(0, "one");
      await select("B");
      await dragged("B", cornerB(3));
      await fail(1, "two");
      expect(lines()).toEqual([said("B", "two"), said("A", "one")]);
      // The list scrolls, so their number stands above it.
      expect(
        screen.getByText(m.label_reshape_failures(), { selector: "p" }),
      ).toHaveTextContent("2");
      await select("A");
      expect(copyOf("A")).toBeDefined();
      await dragged("A", corner(3), to);
      await fail(2, "three");
      expect(lines()).toEqual([said("A", "three"), said("B", "two")]);
    });

    it.each(["lands", "fails too"])(
      "is not named while a later one of its feature is on its way, which %s",
      async (outcome) => {
        await dragged("A", corner(2));
        await dragged("A", corner(3));
        await fail(0, "one");
        expect(lines()).toEqual([]);
        if (outcome === "lands") {
          await answer(1);
          await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
          expect(lines()).toEqual([]);
        } else {
          await fail(1, "two");
          expect(ringOf("A")).toEqual(FOOTPRINT);
          expect(lines()).toEqual([said("A", "two")]);
        }
      },
    );

    it("is named with the newest drag's reason when an older one fails after it", async () => {
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(1, "newest");
      await fail(0, "older");
      expect(lines()).toEqual([said("A", "newest")]);
    });

    it("is not named again after closing when an older one fails after it", async () => {
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(1);
      act(() => {
        screen.getByRole("button", { name: m.action_close() }).click();
      });
      await fail(0);
      expect(lines()).toEqual([]);
    });

    it("is still named when one made before another edit leaves the queue", async () => {
      // B holds the queue up, so that the first of A is still in it.
      await select("B");
      await dragged("B", cornerB(3));
      await select("A");
      await dragged("A", corner(2));
      await answer(1);
      act(() => {
        held().updateFeature({
          ...building("A", [FOOTPRINT.map(([x, y]) => [x + 1, y])]),
        });
      });
      await settle();
      await dragged("A", corner(3));
      await fail(2);
      expect(lines()).toEqual([said("A")]);
      await answer(0);
      await expectAt(ringOf("B")[3], by(cornerB(3)), METRIC);
      expect(lines()).toEqual([said("A")]);
    });

    it("stands in a live region that was there before it", async () => {
      const region = screen.getByRole("status", {
        name: m.label_reshape_failures(),
      });
      expect(region).toBeEmptyDOMElement();
      await dragged("A", corner(3));
      await fail(0);
      expect(region).toHaveTextContent(said("A"));
    });

    it("is reached by Tab from the editor, both ways round", async () => {
      await dragged("A", corner(3));
      const editor = screen.getByRole("dialog");
      editor.focus();
      const tab = (shiftKey: boolean) => {
        fireEvent.keyDown(document.activeElement ?? editor, {
          key: "Tab",
          shiftKey,
        });
      };
      // Without a notice the round stays in the editor.
      tab(true);
      const last = document.activeElement as HTMLElement;
      expect(editor).toContainElement(last);
      tab(false);
      expect(editor).toContainElement(document.activeElement as HTMLElement);

      await fail(0);
      last.focus();
      tab(false);
      expect(document.activeElement).toBe(
        screen.getByRole("list", { name: m.label_reshape_failures() }),
      );
      editor.focus();
      tab(true);
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: m.action_close() }),
      );
      expect(copyOf("A")).toBeDefined();
    });

    it("is named until the next one of its feature has landed", async () => {
      await dragged("A", corner(2));
      await fail(0);
      await dragged("A", corner(3));
      expect(lines()).toEqual([said("A")]);
      await answer(1);
      await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
      expect(lines()).toEqual([]);
    });

    it("is still named when earlier ones of its feature land without it", async () => {
      await dragged("A", corner(1), by(corner(1), 3e-5, -4e-5));
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(2);
      expect(lines()).toEqual([said("A")]);
      for (const i of [0, 1]) {
        await answer(i);
        await expectAt(
          ringOf("A")[i + 1],
          i === 0 ? by(corner(1), 3e-5, -4e-5) : by(corner(2)),
          METRIC,
        );
        expect(ringOf("A")[3]).toEqual(FOOTPRINT[3]);
        expect(lines()).toEqual([said("A")]);
      }
      // And goes with one that is made after it.
      await dragged("A", by(corner(3)), corner(3));
      await answer(3);
      expect(lines()).toEqual([]);
    });

    const edited = building("A", [without(FOOTPRINT, 3)]);
    it.each<[string, () => void]>([
      [
        "another edit changes its shape",
        () => {
          held().updateFeature(edited);
        },
      ],
      [
        "the feature is deleted",
        () => {
          held().removeFeature("A");
        },
      ],
      [
        "another model is loaded",
        () => {
          held().loadModel({
            features: [building("A", [FOOTPRINT])],
            receivers: [],
            calcArea: null,
            crs: METRIC,
          });
        },
      ],
      [
        "the CRS changes",
        () => {
          held().setCRS("EPSG:25833");
        },
      ],
    ])("is no longer named when %s", async (_, change) => {
      await dragged("A", corner(3));
      await fail(0);
      expect(lines()).toEqual([said("A")]);
      act(change);
      await settle();
      expect(lines()).toEqual([]);
    });

    it.each(["undo", "redo"] as const)(
      "is no longer named when its shape changes by %s",
      async (move) => {
        act(() => {
          held().updateFeature(edited);
          if (move === "redo") held().undo();
        });
        await settle();
        await dragged("A", corner(2));
        await fail(0);
        expect(lines()).toEqual([said("A")]);
        const before = geometryOf("A");
        act(() => {
          held()[move]();
        });
        await settle();
        expect(geometryOf("A")).not.toBe(before);
        expect(lines()).toEqual([]);
      },
    );

    it("is still named when something else is edited, undone and redone", async () => {
      await dragged("A", corner(3));
      await fail(0);
      for (const change of [
        () => {
          held().updateFeature({ ...(houses[0] as ModelFeature), heightM: 5 });
        },
        () => {
          held().updateFeature({ ...(houses[1] as ModelFeature), heightM: 5 });
        },
        () => {
          held().undo();
        },
        () => {
          held().redo();
        },
      ]) {
        act(change);
        await settle();
        expect(lines()).toEqual([said("A")]);
      }
    });

    it.each<[string, () => void]>([
      [
        "an undo",
        () => {
          held().undo();
        },
      ],
      [
        "a change of the CRS",
        () => {
          held().setCRS("EPSG:25833");
        },
      ],
      [
        "another edit of its shape",
        () => {
          held().updateFeature(edited);
        },
      ],
      [
        "a deletion",
        () => {
          held().removeFeature("A");
        },
      ],
      [
        "a deletion that is undone",
        () => {
          held().removeFeature("A");
          held().undo();
        },
      ],
    ])("is not named when %s has dropped it", async (_, drop) => {
      // Behind another, so that it is still queued where only its model changed.
      await select("B");
      await dragged("B", cornerB(3));
      await select("A");
      await dragged("A", corner(3));
      act(drop);
      await settle();
      await fail(1);
      expect(lines()).toEqual([]);
    });

    it("is still named when an undo takes back the one before it", async () => {
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      await fail(1);
      act(() => {
        held().undo();
      });
      await settle();
      expect(ringOf("A")).toEqual(FOOTPRINT);
      expect(lines()).toEqual([said("A")]);
      await dragged("A", corner(1), by(corner(1), 3e-5, -4e-5));
      await answer(2);
      expect(lines()).toEqual([]);
    });

    it("is not named when a redo has dropped it", async () => {
      act(() => {
        held().updateFeature({ ...(houses[1] as ModelFeature), heightM: 5 });
        held().undo();
      });
      await dragged("A", corner(3));
      act(() => {
        held().redo();
      });
      await fail(0);
      expect(held().features[0]).toBe(houses[0]);
      expect(lines()).toEqual([]);
    });

    it.each([true, false])(
      "is named when the page is open again, if it is still true: %s",
      async (still) => {
        await dragged("A", corner(3));
        view.unmount();
        await fail(0);
        if (!still) held().updateFeature(edited);
        await reopen("B");
        expect(lines()).toEqual(still ? [said("A")] : []);
      },
    );
  });

  it("lands each after a redo that had nothing to redo", async () => {
    await dragged("A", corner(2));
    const from = corner(3);
    grab(from, by(from));
    const copy = copyOf("A");
    expect(held().canRedo).toBe(false);
    act(() => {
      held().redo();
    });
    await settle();
    // The same session: a new one would have taken the drag from the pointer.
    expect(copyOf("A")).toEqual(copy);
    drop(from, by(from));
    await settle();
    expect(asked.list).toHaveLength(2);
    for (const i of [0, 1]) await answer(i);
    await expectAt(ringOf("A")[2], by(corner(2)), METRIC);
    await expectAt(ringOf("A")[3], by(from), METRIC);
    expectSteps("A", "A");
  });

  it("drops what a redo finds on its way", async () => {
    const renamed = { ...houses[1], heightM: 5 } as ModelFeature;
    act(() => {
      held().updateFeature(renamed);
      held().undo();
    });
    const before = copyOf("A");
    await dragged("A", corner(3));
    act(() => {
      held().redo();
    });
    await answer(0);
    expect(held().features[0]).toBe(houses[0]);
    expect(held().features[1]).toBe(renamed);
    expect(copyOf("A")).toEqual(before);
  });

  describe("the undo button", () => {
    const undoButton = () =>
      screen.getByRole("button", { name: m.tooltip_undo() });
    const redoButton = () =>
      screen.getByRole("button", { name: m.tooltip_redo() });
    const available = () => !undoButton().hasAttribute("aria-disabled");
    const expectFocusKept = () => {
      expect(undoButton()).toHaveFocus();
      // A browser takes the focus from a `disabled` button; jsdom does not.
      expect(undoButton()).toBeEnabled();
    };

    beforeEach(() => {
      render(
        <TooltipProvider>
          <UndoRedoBar />
        </TooltipProvider>,
      );
    });

    it.each<[string, () => void]>([
      [
        "button",
        () => {
          fireEvent.click(undoButton());
        },
      ],
      [
        "key",
        () => {
          fireEvent.keyDown(window, { key: "z", ctrlKey: true });
        },
      ],
    ])("takes back the first drag on its way, as a %s", async (_, undo) => {
      const before = copyOf("A");
      expect(available()).toBe(false);
      await dragged("A", corner(3));
      expect(held().canUndo).toBe(false);
      expect(available()).toBe(true);
      expect(redoButton()).toHaveAttribute("aria-disabled", "true");

      undoButton().focus();
      undo();
      expect(available()).toBe(false);
      expectFocusKept();
      await answer(0);
      expect(copyOf("A")).toEqual(before);
      expect(held().features).toBe(houses);
      expect(held().canRedo).toBe(false);
      expect(redoButton()).toHaveAttribute("aria-disabled", "true");
    });

    it("stays available when the drag lands, which is an undo step then", async () => {
      await dragged("A", corner(3));
      await answer(0);
      expect(held().canUndo).toBe(true);
      expect(available()).toBe(true);
      fireEvent.click(undoButton());
      expect(held().features[0]).toBe(houses[0]);
      expect(available()).toBe(false);
    });

    it("is unavailable once the last one on its way has failed", async () => {
      await dragged("A", corner(2));
      await dragged("A", corner(3));
      undoButton().focus();
      asked.list[0]?.fail();
      await settle();
      expect(available()).toBe(true);
      asked.list[1]?.fail();
      await settle();
      expect(available()).toBe(false);
      expectFocusKept();
    });

    it("is unavailable once another model is loaded", async () => {
      await dragged("A", corner(3));
      expect(available()).toBe(true);
      act(() => {
        held().loadModel({
          features: houses,
          receivers: [],
          calcArea: null,
          crs: "EPSG:25833",
        });
      });
      expect(available()).toBe(false);
    });
  });

  it("warns before the tab is closed while one is on its way", async () => {
    const warned = () =>
      !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
    act(() => {
      held().markClean();
    });
    expect(warned()).toBe(false);
    await dragged("A", corner(3));
    await select("B");
    await dragged("B", cornerB(3));
    expect(held().dirty).toBe(false);
    expect(warned()).toBe(true);
    await answer(0);
    expect(warned()).toBe(true);
    await answer(1);
    // From here on the model itself is what is not saved yet.
    expect(warned()).toBe(false);

    await dragged("B", cornerB(2));
    expect(warned()).toBe(true);
    act(() => {
      held().undo();
    });
    expect(warned()).toBe(false);
  });

  it("lands over a change of a property made meanwhile", async () => {
    await dragged("A", corner(3));
    act(() => {
      held().updateFeature({ ...(houses[0] as ModelFeature), heightM: 5 });
    });
    await answer(0);
    await expectAt(ringOf("A")[3], by(corner(3)), METRIC);
    expect(held().features[0]).toMatchObject({ heightM: 5 });
  });

  it("keeps heights and vertices over a vertex added and one deleted", async () => {
    const before = FOOTPRINT.slice(0, 5).map(
      (p, i) => [...p, 10 * (i + 1)] as unknown as Position,
    );
    act(() => {
      held().loadModel({
        features: [road("way", before)],
        receivers: [],
        calcArea: null,
        crs: METRIC,
      });
    });
    await select("way");
    click(corner(1), "right");
    await settle();
    click(along(corner(3), corner(4), 0.5));
    await settle();
    await dragged("way", corner(2));
    expect(asked.list).toHaveLength(3);
    for (const i of [2, 0, 1]) await answer(i);

    const after = geometryOf("way").coordinates as Position[];
    expect(without(after, 1)).toHaveLength(4);
    expect([after[0], after[2], after[4]]).toEqual([
      before[0],
      before[3],
      before[4],
    ]);
    expect((after[1] as number[])[2]).toBe(30);
    expect((after[3] as number[])[2]).toBeCloseTo(45, 3);
    for (const count of [5, 4, 5]) {
      act(() => {
        held().undo();
      });
      expect(geometryOf("way").coordinates).toHaveLength(count);
    }
    expect(geometryOf("way").coordinates).toEqual(before);
  });
});

describe.skipIf(skipReason !== null).each(CRSES)(
  "the facade links of an imported building in %s",
  (crs) => {
    const id = "DENI_0815";

    /** The building with the receivers a facade run placed on it, one a storey. */
    async function withFacadeReceivers(): Promise<ModelReceiver[]> {
      const kernel = await getNodeKernel();
      const placed = await kernel.facadeReceivers({
        crs: METRIC,
        model: modelToGeoJSON({
          features: [building(id, [FOOTPRINT], { "building:levels": "1" })],
          receivers: [],
          calcArea: null,
        }),
        standard_id: "rls19-road",
        buildings: [id],
        spacing_m: 100,
        allow_unconfirmed: true,
      });
      return Promise.all(
        placed.receivers.map(async ({ facade, ...receiver }) => {
          const [at, from, to] = await transform(
            [[receiver.point.x, receiver.point.y], facade.from, facade.to],
            METRIC,
            crs,
          );
          return {
            id: `edge-${String(facade.edge)}`,
            heightM: receiver.height_m,
            properties: {
              placement_rule: receiver.placement_rule,
              review_status: "confirmed",
              facade: { ...facade, from, to },
            },
            geometry: { type: "Point", coordinates: at as Position },
          };
        }),
      );
    }

    /** A window in the middle of an edge, keyed as the elevation view does it. */
    async function windowOn(edge: number): Promise<ModelFeature> {
      const { feature } = await (
        await getNodeKernel()
      ).placeWindow({
        crs: METRIC,
        model: modelToGeoJSON({
          features: [building(id, [FOOTPRINT])],
          receivers: [],
          calcArea: null,
        }),
        window: {
          id: `window-${String(edge)}`,
          building_ref: id,
          part: 0,
          ring: 0,
          edge,
          window: { u_m: 4, sill_z_m: 1, width_m: 1, height_m: 1 },
          sensitive: true,
        },
      });
      const properties = feature.properties;
      const facade = properties["facade"] as Record<string, Position>;
      const [at, from, to] = await transform(
        [
          feature.geometry.coordinates as Position,
          facade["from"] as Position,
          facade["to"] as Position,
        ],
        METRIC,
        crs,
      );
      return {
        id: `window-${String(edge)}`,
        kind: "window",
        properties: { ...properties, facade: { ...facade, from, to } },
        geometry: { type: "Point", coordinates: at as Position },
      };
    }

    /** What the kernel reports as no longer on its facade. */
    async function reported(): Promise<string[]> {
      const { features, receivers } = held();
      const kernel = await getNodeKernel();
      const { report } = await kernel.validateModel(
        modelToGeoJSON({ features, receivers, calcArea: null }),
        crs,
      );
      return [...(report?.errors ?? []), ...(report?.warnings ?? [])]
        .filter((finding) => finding.code.endsWith(".facade.moved"))
        .map((finding) => finding.feature_id ?? "")
        .sort();
    }

    it("stay valid but for the two edges a dragged corner ends", async () => {
      const receivers = await withFacadeReceivers();
      expect(receivers.map((r) => r.id)).toEqual(
        [0, 1, 2, 3, 4].map((edge) => `edge-${String(edge)}`),
      );
      const house = building(id, [footprintIn(crs)]);
      const windows = [await windowOn(0), await windowOn(2)];
      const features = [house, ...windows];
      await open(id, { features, receivers, crs });
      expect(await reported()).toEqual([]);

      drag(corner(3), offset(corner(3), 4e-5, 3e-5));
      await settle();

      expect(ringOf(id)[3]).not.toEqual(footprintIn(crs)[3]);
      expect(await reported()).toEqual(["edge-2", "edge-3", "window-2"]);
      // Nothing is moved along with the building.
      expect(held().receivers).toBe(receivers);
      expect(held().features.slice(1)).toEqual(windows);
    });
  },
);
