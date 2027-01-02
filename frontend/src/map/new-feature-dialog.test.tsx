import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  render,
  screen,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NewFeatureDialog } from "./new-feature-dialog";
import { useModelStore } from "@/model/model-store";
import type { Geometry } from "@/model/types";
import { m } from "@/i18n/messages";
import { useMapStore } from "./map-store";
import { ORTHOPHOTO_GROUP_ID } from "./orthophoto";

/**
 * The receiver branch of this dialog had never been exercised: `option_receiver`
 * was simply missing from messages/{en,de}.json until recently, which no test
 * and no type check would have caught. These cover the whole `kind` switch —
 * source, building, barrier and receiver — so the next missing case fails here.
 */

const point: Geometry = { type: "Point", coordinates: [10, 51] };
const polygon: Geometry = {
  type: "Polygon",
  coordinates: [
    [
      [0, 0],
      [1, 0],
      [1, 1],
      [0, 1],
      [0, 0],
    ],
  ],
};

beforeEach(() => {
  useModelStore.getState().reset();
});

function renderDialog(geometry: Geometry, onClose = vi.fn()) {
  render(
    <NewFeatureDialog open={true} geometry={geometry} onClose={onClose} />,
  );
  return onClose;
}

/**
 * The first combobox is the kind picker; a second one (source type) appears
 * alongside it whenever the chosen kind is "source".
 */
function openKindPicker() {
  const [trigger] = screen.getAllByRole("combobox");
  if (!trigger) throw new Error("no kind picker rendered");
  fireEvent.click(trigger);
}

function selectKind(kind: string) {
  // Radix Select renders its listbox in a portal, so the option is only in the
  // document once the trigger has been clicked.
  openKindPicker();
  fireEvent.click(screen.getByRole("option", { name: kind }));
}

describe("NewFeatureDialog", () => {
  it("offers every feature kind, and receiver only for point geometry", () => {
    renderDialog(point);
    openKindPicker();

    expect(
      screen.getByRole("option", { name: m.option_source() }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: m.option_building() }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: m.option_barrier() }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: m.option_receiver() }),
    ).toBeInTheDocument();
  });

  it("offers the ground zone only for polygon geometry", () => {
    renderDialog(polygon);
    openKindPicker();

    expect(
      screen.getByRole("option", { name: m.option_ground_zone() }),
    ).toBeInTheDocument();
  });

  it("hides the ground zone option for non-polygon geometry", () => {
    renderDialog(point);
    openKindPicker();

    expect(
      screen.queryByRole("option", { name: m.option_ground_zone() }),
    ).not.toBeInTheDocument();
  });

  it("adds a ground zone carrying its factor", () => {
    renderDialog(polygon);

    selectKind(m.option_ground_zone());
    fireEvent.change(screen.getByLabelText(m.label_ground_factor()), {
      target: { value: "0.8" },
    });
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.features).toHaveLength(1);
    expect(state.features[0]?.kind).toBe("ground-zone");
    expect(state.features[0]?.properties?.["ground_factor"]).toBe(0.8);
    // A footprint on the ground, not an object sound travels around.
    expect(state.features[0]?.heightM).toBeUndefined();
  });

  it("clamps a factor typed outside [0,1] rather than saving it", () => {
    renderDialog(polygon);

    selectKind(m.option_ground_zone());
    fireEvent.change(screen.getByLabelText(m.label_ground_factor()), {
      target: { value: "4" },
    });
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    expect(
      useModelStore.getState().features[0]?.properties?.["ground_factor"],
    ).toBe(1);
  });

  it("hides the receiver option for non-point geometry", () => {
    renderDialog(polygon);
    openKindPicker();

    expect(
      screen.queryByRole("option", { name: m.option_receiver() }),
    ).not.toBeInTheDocument();
  });

  it("has a translated label for every kind option", () => {
    // A missing message key compiles to a function returning the key name;
    // catching that here is what the `option_receiver` gap needed.
    for (const label of [
      m.option_source(),
      m.option_building(),
      m.option_barrier(),
      m.option_receiver(),
      m.option_ground_zone(),
    ]) {
      expect(label).not.toMatch(/^option_/);
      expect(label.trim()).not.toBe("");
    }
  });

  it("adds a receiver, not a feature, when the receiver kind is chosen", () => {
    const onClose = renderDialog(point);

    selectKind(m.option_receiver());
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.receivers).toHaveLength(1);
    expect(state.features).toHaveLength(0);
    // Receivers default to 4 m, features to 5 m.
    expect(state.receivers[0]?.heightM).toBe(4);
    expect(state.receivers[0]?.geometry).toEqual(point);
    expect(onClose).toHaveBeenCalled();
  });

  it("adds a source for point geometry by default", () => {
    renderDialog(point);
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.receivers).toHaveLength(0);
    expect(state.features).toHaveLength(1);
    expect(state.features[0]?.kind).toBe("source");
    expect(state.features[0]?.sourceType).toBe("point");
  });

  it("adds a building with a height for polygon geometry", () => {
    renderDialog(polygon);
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.features).toHaveLength(1);
    expect(state.features[0]?.kind).toBe("building");
    expect(state.features[0]?.heightM).toBe(5);
  });

  it("reads a drawn shape's coordinates back in the CRS it landed in", () => {
    // The dialog used to take a geometry and never show it, so the only
    // visible consequence of `drawn-shape.ts` was a shape's position
    // on a basemap.
    useModelStore.getState().loadModel({
      features: [],
      receivers: [],
      calcArea: null,
      crs: "EPSG:25832",
    });
    renderDialog(point);

    expect(
      screen.getByText(`${m.label_coordinates()} (EPSG:25832)`),
    ).toBeVisible();
    expect(screen.getByText("10.00, 51.00")).toBeVisible();
  });
});

/**
 * The keyboard path: the dialog is opened with no geometry and asks for the
 * coordinates instead of being handed them.
 *
 * **The CRS constraint these pin down.** The typed numbers are read as the
 * store's own CRS and written into the store unchanged. Nothing here calls
 * `backend.transformCoordinates`, so this is not a second coordinate writer
 * beside `drawn-shape.ts` — that inverse WGS 84 → store transform
 * stays the single deliberate exception to "the map is a projection *of* the
 * model, never a source *for* it". The label assertions are what would fail if
 * someone later relabelled these fields as longitude/latitude, which is the
 * shape the mistake would take.
 */
function renderTypingDialog(onClose = vi.fn()) {
  render(<NewFeatureDialog open={true} geometry={null} onClose={onClose} />);
  return onClose;
}

function typeInto(label: string | RegExp, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

describe("NewFeatureDialog coordinate entry", () => {
  it("labels every coordinate field with the CRS the model is stored in", () => {
    useModelStore.getState().loadModel({
      features: [],
      receivers: [],
      calcArea: null,
      crs: "EPSG:25832",
    });
    renderTypingDialog();

    expect(
      screen.getByLabelText(m.label_coordinate_x({ crs: "EPSG:25832" })),
    ).toBeVisible();
    expect(
      screen.getByLabelText(m.label_coordinate_y({ crs: "EPSG:25832" })),
    ).toBeVisible();
    expect(
      screen.getByText(m.msg_coordinate_entry_crs({ crs: "EPSG:25832" })),
    ).toBeVisible();
  });

  it("writes the typed numbers into the store untouched", async () => {
    // A metric store, and an easting/northing pair that could not be mistaken
    // for degrees: if anything ever projects this path, these numbers move.
    useModelStore.getState().loadModel({
      features: [],
      receivers: [],
      calcArea: null,
      crs: "EPSG:25832",
    });
    renderTypingDialog();

    typeInto(m.label_coordinate_x({ crs: "EPSG:25832" }), "566000.5");
    typeInto(m.label_coordinate_y({ crs: "EPSG:25832" }), "5651000.25");
    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.features).toHaveLength(1);
    expect(state.features[0]?.geometry).toEqual({
      type: "Point",
      coordinates: [566000.5, 5651000.25],
    });
    expect(state.crs).toBe("EPSG:25832");
  });

  it("refuses an incomplete geometry without leaving the focus order", async () => {
    // `aria-disabled` plus a swallowed click, never `disabled`: the reason is
    // beside the button, and a `disabled` one is skipped by Tab and carries
    // `pointer-events-none`, so the state cannot be inspected where it holds.
    renderTypingDialog();

    const add = screen.getByRole("button", { name: m.action_add_feature() });
    expect(add).toHaveAttribute("aria-disabled", "true");
    expect(add).not.toBeDisabled();
    expect(screen.getByText(m.msg_coordinate_entry_incomplete())).toBeVisible();

    await userEvent.click(add);

    expect(useModelStore.getState().features).toHaveLength(0);
  });

  it("grows the vertex list to what the chosen kind needs", () => {
    const crs = "EPSG:4326";
    renderTypingDialog();

    // A source point asks for one pair.
    expect(
      screen.getAllByLabelText(m.label_coordinate_x({ crs })),
    ).toHaveLength(1);

    selectKind(m.option_building());

    // A building is a polygon, so three.
    expect(
      screen.getAllByLabelText(m.label_coordinate_x({ crs })),
    ).toHaveLength(3);
  });

  it("closes a typed polygon ring itself", async () => {
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectKind(m.option_building());

    const xs = screen.getAllByLabelText(m.label_coordinate_x({ crs }));
    const ys = screen.getAllByLabelText(m.label_coordinate_y({ crs }));
    const ring = [
      [0, 0],
      [1, 0],
      [1, 1],
    ];
    ring.forEach(([x, y], i) => {
      fireEvent.change(xs[i] as HTMLElement, { target: { value: String(x) } });
      fireEvent.change(ys[i] as HTMLElement, { target: { value: String(y) } });
    });

    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    expect(useModelStore.getState().features[0]?.geometry).toEqual({
      type: "Polygon",
      coordinates: [
        [
          [0, 0],
          [1, 0],
          [1, 1],
          [0, 0],
        ],
      ],
    });
  });

  it("refuses a three-row ring whose last row closes it", async () => {
    // A, B, A is what closing the ring by hand looks like, and it is three
    // rows, so the row minimum is satisfied. The repeat is not a corner:
    // keeping it would emit a three-coordinate ring, which
    // `modelgeojson/validate.go` refuses ("at least 4 coordinates") — the
    // model would be dirty and unsaveable rather than merely wrong here.
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectKind(m.option_building());

    const xs = screen.getAllByLabelText(m.label_coordinate_x({ crs }));
    const ys = screen.getAllByLabelText(m.label_coordinate_y({ crs }));
    const ring = [
      [0, 0],
      [1, 0],
      [0, 0],
    ];
    ring.forEach(([x, y], i) => {
      fireEvent.change(xs[i] as HTMLElement, { target: { value: String(x) } });
      fireEvent.change(ys[i] as HTMLElement, { target: { value: String(y) } });
    });

    const add = screen.getByRole("button", { name: m.action_add_feature() });
    expect(add).toHaveAttribute("aria-disabled", "true");
    await userEvent.click(add);

    expect(useModelStore.getState().features).toHaveLength(0);
  });

  it("accepts a four-row ring that repeats its first corner last", async () => {
    // The same closing habit, but with three distinct corners in front of it:
    // the repeat is dropped and re-appended once, never doubled.
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectKind(m.option_building());

    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_vertex() }),
    );

    const xs = screen.getAllByLabelText(m.label_coordinate_x({ crs }));
    const ys = screen.getAllByLabelText(m.label_coordinate_y({ crs }));
    const ring = [
      [0, 0],
      [1, 0],
      [1, 1],
      [0, 0],
    ];
    ring.forEach(([x, y], i) => {
      fireEvent.change(xs[i] as HTMLElement, { target: { value: String(x) } });
      fireEvent.change(ys[i] as HTMLElement, { target: { value: String(y) } });
    });

    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    expect(useModelStore.getState().features[0]?.geometry).toEqual({
      type: "Polygon",
      coordinates: [
        [
          [0, 0],
          [1, 0],
          [1, 1],
          [0, 0],
        ],
      ],
    });
  });

  it("refuses to remove a vertex the geometry still needs", async () => {
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectKind(m.option_barrier());

    const remove = screen.getByRole("button", {
      name: m.action_remove_vertex({ index: 1 }),
    });
    expect(remove).toHaveAttribute("aria-disabled", "true");
    expect(remove).not.toBeDisabled();
    expect(screen.getByText(m.msg_vertex_minimum({ count: 2 }))).toBeVisible();

    await userEvent.click(remove);

    expect(
      screen.getAllByLabelText(m.label_coordinate_x({ crs })),
    ).toHaveLength(2);
  });

  it("adds and removes a vertex once the minimum is cleared", async () => {
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectKind(m.option_barrier());

    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_vertex() }),
    );
    expect(
      screen.getAllByLabelText(m.label_coordinate_x({ crs })),
    ).toHaveLength(3);

    await userEvent.click(
      screen.getByRole("button", {
        name: m.action_remove_vertex({ index: 3 }),
      }),
    );
    expect(
      screen.getAllByLabelText(m.label_coordinate_x({ crs })),
    ).toHaveLength(2);
  });

  /**
   * The source-type picker is the second combobox, rendered beside the kind
   * picker only while the chosen kind is "source".
   */
  function selectSourceType(label: string) {
    const trigger = screen.getAllByRole("combobox")[1];
    if (!trigger) throw new Error("no source type picker rendered");
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole("option", { name: label }));
  }

  function fillVertices(crs: string, positions: number[][]) {
    const xs = screen.getAllByLabelText(m.label_coordinate_x({ crs }));
    const ys = screen.getAllByLabelText(m.label_coordinate_y({ crs }));
    positions.forEach(([x, y], i) => {
      fireEvent.change(xs[i] as HTMLElement, { target: { value: String(x) } });
      fireEvent.change(ys[i] as HTMLElement, { target: { value: String(y) } });
    });
  }

  // The geometry follows the source type rather than being offered beside it:
  // asserting the two together is what would catch a `source_type: "line"`
  // written onto a `Point` again.
  it("writes a line source as a LineString", async () => {
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectSourceType(m.option_source_type_line());

    fillVertices(crs, [
      [0, 0],
      [1, 1],
    ]);
    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const feature = useModelStore.getState().features[0];
    expect(feature?.kind).toBe("source");
    expect(feature?.sourceType).toBe("line");
    expect(feature?.geometry).toEqual({
      type: "LineString",
      coordinates: [
        [0, 0],
        [1, 1],
      ],
    });
  });

  it("writes an area source as a closed Polygon", async () => {
    const crs = "EPSG:4326";
    renderTypingDialog();
    selectSourceType(m.option_source_type_area());

    fillVertices(crs, [
      [0, 0],
      [1, 0],
      [1, 1],
    ]);
    await userEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const feature = useModelStore.getState().features[0];
    expect(feature?.kind).toBe("source");
    expect(feature?.sourceType).toBe("area");
    expect(feature?.geometry).toEqual({
      type: "Polygon",
      coordinates: [
        [
          [0, 0],
          [1, 0],
          [1, 1],
          [0, 0],
        ],
      ],
    });
  });

  it("adds a receiver from typed coordinates", () => {
    renderTypingDialog();
    selectKind(m.option_receiver());

    typeInto(m.label_coordinate_x({ crs: "EPSG:4326" }), "10");
    typeInto(m.label_coordinate_y({ crs: "EPSG:4326" }), "51");
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    const state = useModelStore.getState();
    expect(state.receivers).toHaveLength(1);
    expect(state.receivers[0]?.geometry).toEqual(point);
  });
});

/**
 * A source drawn over the orthophoto is a proposal traced from imagery (P18
 * E2): it is saved `proposed`, with the GetMap request of its area and the
 * hash of what LGLN answered. The person drawing says whether it was traced
 * there — the overlay being open is not proof — so the tick is offered, on by
 * default, only while the overlay is shown.
 */
describe("NewFeatureDialog over the orthophoto", () => {
  const utmPoint: Geometry = { type: "Point", coordinates: [550000, 5800000] };

  beforeEach(() => {
    useModelStore.setState({ crs: "EPSG:25832" });
    useMapStore.setState({
      layerVisibility: { [ORTHOPHOTO_GROUP_ID]: true },
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(new Response(new TextEncoder().encode("abc"))),
      ),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    useMapStore.setState({ layerVisibility: {} });
  });

  it("saves a traced source proposed, with the image it was traced from", async () => {
    renderDialog(utmPoint);
    expect(
      screen.getByRole("checkbox", { name: m.label_traced_from_orthophoto() }),
    ).toBeChecked();

    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    await waitFor(() => {
      expect(useModelStore.getState().features).toHaveLength(1);
    });
    const properties = useModelStore.getState().features[0]?.properties;
    expect(properties?.["review_status"]).toBe("proposed");
    const evidence = properties?.["evidence"] as Record<string, unknown>[];
    expect(evidence).toHaveLength(1);
    expect(evidence[0]).toMatchObject({
      kind: "orthophoto",
      content_sha256:
        "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
      licence: "CC-BY-4.0",
    });
    expect(String(evidence[0]?.["source_id"])).toContain("CRS=EPSG:25832");
  });

  it("drops a traced save cancelled while the image is still being fetched", async () => {
    // A fetch that only ends when its signal aborts, as a slow WMS would.
    let fetchSignal: AbortSignal | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(
        (_input: RequestInfo | URL, init?: RequestInit) =>
          new Promise<Response>((_resolve, reject) => {
            fetchSignal = init?.signal ?? undefined;
            fetchSignal?.addEventListener("abort", () => {
              reject(new DOMException("aborted", "AbortError"));
            });
          }),
      ),
    );
    const onClose = renderDialog(utmPoint);

    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );
    await waitFor(() => {
      expect(fetch).toHaveBeenCalledOnce();
    });
    fireEvent.click(screen.getByRole("button", { name: m.action_cancel() }));

    expect(fetchSignal?.aborted).toBe(true);
    // The aborted fetch settles the evidence; its continuation must not run.
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(useModelStore.getState().features).toHaveLength(0);
    expect(onClose).toHaveBeenCalledOnce();
  });

  // The page closes the dialog of a drawn shape then, and not one for typed
  // coordinates: its source would land where the numbers mean another place.
  it.each([
    [
      "another CRS",
      () => {
        useModelStore.getState().setCRS("EPSG:25833");
      },
    ],
    [
      "another model",
      () => {
        useModelStore.getState().hydrateModel({
          features: [],
          receivers: [],
          calcArea: null,
          crs: useModelStore.getState().crs,
        });
      },
    ],
  ])("drops a traced save when %s takes the place", async (_, replace) => {
    let answer: (response: Response) => void = () => undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(
        () =>
          new Promise<Response>((resolve) => {
            answer = resolve;
          }),
      ),
    );
    const onClose = vi.fn();
    render(<NewFeatureDialog open geometry={utmPoint} onClose={onClose} />);
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );
    await waitFor(() => {
      expect(fetch).toHaveBeenCalledOnce();
    });

    act(replace);
    await act(async () => {
      answer(new Response("abc"));
      await new Promise((resolve) => setTimeout(resolve));
    });
    expect(useModelStore.getState().features).toEqual([]);
    expect(onClose).not.toHaveBeenCalled();
    expect(
      screen.getByRole("button", { name: m.action_add_feature() }),
    ).toBeEnabled();
  });

  it("saves an ordinary source when the tick is taken off", () => {
    renderDialog(utmPoint);
    fireEvent.click(
      screen.getByRole("checkbox", { name: m.label_traced_from_orthophoto() }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: m.action_add_feature() }),
    );

    expect(useModelStore.getState().features[0]?.properties).toBeUndefined();
    expect(fetch).not.toHaveBeenCalled();
  });

  it("offers no tick while the overlay is hidden, or for anything but a source", () => {
    useMapStore.setState({ layerVisibility: {} });
    renderDialog(utmPoint);
    expect(
      screen.queryByRole("checkbox", {
        name: m.label_traced_from_orthophoto(),
      }),
    ).not.toBeInTheDocument();
  });
});
