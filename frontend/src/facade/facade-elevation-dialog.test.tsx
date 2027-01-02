import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { m } from "@/i18n/messages";
import { kernelNotLoaded } from "@/wasm/kernel-worker-testing";
import { getLocale, overwriteGetLocale } from "@/i18n/runtime";
import { resetComputeModelCacheForTests } from "@/model/compute-crs";
import { useModelStore } from "@/model/model-store";
import type {
  ElevationWindow,
  FacadeElevationRequest,
  FacadeElevationResponse,
  Rectification,
  TransformRequest,
} from "@/wasm/types";
import FacadeElevationDialog from "./facade-elevation-dialog";
import { compassLabel } from "./elevation-labels";

/**
 * The dialog draws what the backend measured and nothing else, so the backend
 * is a stand-in that answers one elevation: a 10 m × 8 m house, a confirmed
 * sensitive window on its south facade, one above the roof, and one whose
 * key no longer names an edge.
 */
const kernel = vi.hoisted(() => {
  const value: {
    asked: FacadeElevationRequest[];
    answer: () => Promise<FacadeElevationResponse>;
  } = { asked: [], answer: () => Promise.reject(new Error("unset")) };
  return value;
});

vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    facadeElevation: (req: FacadeElevationRequest) => {
      kernel.asked.push(req);
      return kernel.answer();
    },
    // A straight-on photo, 100 px to the metre.
    rectifyFacade: (): Promise<Rectification> =>
      Promise.resolve({
        matrix: [0.01, 0, 0, 0, -0.01, 9, 0, 0, 1],
        inverse: [100, 0, 0, 0, -100, 900, 0, 0, 1],
      }),
    // `auto` leaves a projected workspace where it is, as the kernel does.
    transformCoordinates: (req: TransformRequest) =>
      Promise.resolve({
        source_crs: req.source_crs,
        target_crs: req.source_crs,
        applied: false,
        coordinates: req.coordinates,
      }),
  },
}));

function win(id: string, over: Partial<ElevationWindow> = {}): ElevationWindow {
  return {
    id,
    window: { u_m: 2, sill_z_m: 3.9, width_m: 1.2, height_m: 1.5 },
    sensitive: false,
    review_status: "proposed",
    on_party_wall: false,
    findings: [],
    ...over,
  };
}

const house: FacadeElevationResponse = {
  building_ref: "house",
  height_m: 9,
  levels: 3,
  slab_heights_m: [3, 6, 9],
  slab_height_source: "measured",
  facades: [
    {
      part: 0,
      ring: 0,
      edge: 0,
      from: [547000, 5795000],
      to: [547010, 5795000],
      length_m: 10,
      facing_deg: 180,
      courtyard: false,
      party_walls: [{ from_um: 4, to_um: 10 }],
      windows: [
        win("a-bed", { sensitive: true, review_status: "confirmed" }),
        win("attic", {
          window: { u_m: 5, sill_z_m: 8.5, width_m: 1.2, height_m: 1.5 },
          on_party_wall: true,
          findings: [
            {
              level: "warning",
              code: "window.frame.above_building",
              feature_id: "attic",
              params: { head_m: 10, building_height_m: 9 },
              message: "rises above the building",
            },
          ],
        }),
      ],
      findings: [],
    },
    {
      part: 0,
      ring: 0,
      edge: 1,
      from: [547010, 5795000],
      to: [547010, 5795008],
      length_m: 8,
      facing_deg: 90,
      courtyard: false,
      party_walls: [],
      windows: [],
      findings: [
        {
          level: "warning",
          code: "facade.windows.no_candidate",
          feature_id: "house",
          facade: { part: 0, ring: 0, edge: 1 },
          message: "a neighbour stands against all of it",
        },
      ],
    },
  ],
  findings: [
    {
      level: "warning",
      code: "building.levels.disagrees",
      feature_id: "house",
      params: { part: 0, ring: 0, edge: 0, rows: 3, levels: 2 },
      message: "more rows than storeys",
    },
  ],
  detached: [
    win("moved", {
      findings: [
        {
          level: "warning",
          code: "window.facade.moved",
          feature_id: "moved",
          params: { building_ref: "house", part: 0, ring: 0, edge: 9 },
          message: "its facade moved",
        },
      ],
    }),
  ],
};

const originalGetLocale = getLocale;

beforeEach(() => {
  overwriteGetLocale(() => "en");
  resetComputeModelCacheForTests();
  kernel.asked = [];
  kernel.answer = () => Promise.resolve(house);
  // jsdom has no object URLs; the editor only needs one to hand to an <img>.
  URL.createObjectURL = vi.fn(() => "blob:facade-photo");
  URL.revokeObjectURL = vi.fn();
  useModelStore.getState().reset();
  useModelStore.getState().loadModel({
    features: [
      {
        id: "house",
        kind: "building",
        heightM: 9,
        geometry: {
          type: "Polygon",
          coordinates: [
            [
              [547000, 5795000],
              [547010, 5795000],
              [547010, 5795008],
              [547000, 5795008],
              [547000, 5795000],
            ],
          ],
        },
      },
    ],
    receivers: [],
    calcArea: null,
    crs: "EPSG:25832",
  });
});

afterEach(() => {
  overwriteGetLocale(originalGetLocale);
});

function renderDialog() {
  return render(
    <FacadeElevationDialog buildingId="house" open onOpenChange={() => {}} />,
  );
}

describe("FacadeElevationDialog", () => {
  it("asks for the building in the CRS the workspace computes in", async () => {
    renderDialog();

    await screen.findByText("a-bed");
    expect(kernel.asked).toHaveLength(1);
    expect(kernel.asked[0]?.building).toBe("house");
    expect(kernel.asked[0]?.crs).toBe("EPSG:25832");
  });

  it("draws the first facade with its storeys and windows", async () => {
    renderDialog();

    expect(
      await screen.findByText(
        m.msg_facade_elevation_summary({
          height: "9.0",
          storeys: 3,
          source: m.label_slab_source_measured(),
        }),
      ),
    ).toBeInTheDocument();

    const drawing = screen.getByRole("group", {
      name: m.label_facade_elevation_svg({
        n: 1,
        length: "10.0",
        height: "9.0",
        count: 2,
      }),
    });
    expect(drawing.querySelectorAll("[data-window-id]")).toHaveLength(2);
    expect(within(drawing).getAllByText(/^[0-2]$/)).toHaveLength(3);

    const facades = screen.getByLabelText(m.label_facade_select());
    expect(
      within(facades).getByRole("option", {
        name: m.label_facade_option({
          n: 1,
          facing: m.label_compass_s(),
          length: "10.0",
        }),
      }),
    ).toBeInTheDocument();

    const attic = screen.getByText("attic").closest("tr");
    expect(attic).not.toBeNull();
    expect(
      within(attic as HTMLElement).getByText("window.frame.above_building"),
    ).toBeInTheDocument();
  });

  it("switches facades from the picker", async () => {
    renderDialog();
    const facades = await screen.findByLabelText(m.label_facade_select());

    await userEvent.selectOptions(facades, "1");

    expect(
      screen.getByRole("group", {
        name: m.label_facade_elevation_svg({
          n: 2,
          length: "8.0",
          height: "9.0",
          count: 0,
        }),
      }),
    ).toBeInTheDocument();
    expect(screen.getByText(m.msg_facade_no_windows())).toBeInTheDocument();
  });

  it("drops a facade's photo when another building's facade takes its place", async () => {
    const { rerender } = renderDialog();
    await screen.findByLabelText(m.label_facade_select());
    fireEvent.change(screen.getByLabelText(m.label_photo_file()), {
      target: { files: [new File(["not really a jpeg"], "IMG_0042.jpg")] },
    });
    await screen.findByRole("region", { name: m.heading_photo_corners() });
    const labels = [
      m.label_corner_bottom_left(),
      m.label_corner_bottom_right(),
      m.label_corner_top_right(),
      m.label_corner_top_left(),
    ];
    const corners = [
      [0, 900],
      [1000, 900],
      [1000, 0],
      [0, 0],
    ];
    labels.forEach((corner, i) => {
      fireEvent.change(
        screen.getByLabelText(m.label_photo_corner_x({ corner })),
        { target: { value: String(corners[i]?.[0]) } },
      );
      fireEvent.change(
        screen.getByLabelText(m.label_photo_corner_y({ corner })),
        { target: { value: String(corners[i]?.[1]) } },
      );
    });
    fireEvent.change(screen.getByLabelText(m.label_photo_reference()), {
      target: { value: "store/0042" },
    });
    fireEvent.click(
      screen.getByRole("button", { name: m.action_rectify_photo() }),
    );
    await waitFor(() => {
      expect(document.querySelector("img[data-facade-photo]")).not.toBeNull();
    });

    // A barn of the same size: its first facade has the house's length and
    // height, and the house's photo stands for none of it.
    kernel.answer = () => Promise.resolve({ ...house, building_ref: "barn" });
    rerender(
      <FacadeElevationDialog buildingId="barn" open onOpenChange={() => {}} />,
    );
    await waitFor(() => {
      expect(kernel.asked).toHaveLength(2);
    });
    await waitFor(() => {
      expect(document.querySelector("img[data-facade-photo]")).toBeNull();
    });
    expect(
      screen.queryByRole("button", { name: m.action_remove_photo() }),
    ).toBeNull();
  });

  it("hatches the party walls and names the windows on them", async () => {
    renderDialog();

    const legend = await screen.findByText(
      m.msg_facade_party_walls({ stretches: "4.00–10.00" }),
    );
    const drawing = screen.getByRole("group", { name: /^Facade 1/ });
    expect(drawing).toHaveAccessibleDescription(legend.textContent);

    const hatched = drawing.querySelectorAll("[data-party-wall]");
    expect(hatched).toHaveLength(1);
    // 6 m of a 10 m facade, at 32 view units per metre.
    expect(hatched[0]?.getAttribute("width")).toBe("192");
    expect(hatched[0]?.getAttribute("fill")).toMatch(/^url\(#party-wall-/);

    const attic = screen.getByText("attic").closest("tr") as HTMLElement;
    expect(
      within(attic).getByText(m.msg_window_on_party_wall()),
    ).toBeInTheDocument();
    const bed = screen.getByText("a-bed").closest("tr") as HTMLElement;
    expect(
      within(bed).queryByText(m.msg_window_on_party_wall()),
    ).not.toBeInTheDocument();

    await userEvent.selectOptions(
      screen.getByLabelText(m.label_facade_select()),
      "1",
    );
    expect(
      screen
        .getByRole("group", { name: /^Facade 2/ })
        .querySelector("[data-party-wall]"),
    ).toBeNull();
    expect(
      screen.queryByText(m.msg_facade_party_walls({ stretches: "4.00–10.00" })),
    ).not.toBeInTheDocument();
  });

  it("shows the building's review flags, and each facade's with that facade", async () => {
    renderDialog();

    const flags = await screen.findByRole("region", {
      name: m.heading_facade_review_flags(),
    });
    expect(
      within(flags).getByText(
        m.msg_validation_building_levels_rows({ rows: 3, levels: 2 }),
      ),
    ).toBeInTheDocument();
    expect(
      within(flags).queryByText("facade.windows.no_candidate"),
    ).not.toBeInTheDocument();

    await userEvent.selectOptions(
      screen.getByLabelText(m.label_facade_select()),
      "1",
    );

    const second = screen.getByRole("region", {
      name: m.heading_facade_review_flags(),
    });
    expect(
      within(second).getByText(m.msg_validation_facade_windows_no_candidate()),
    ).toBeInTheDocument();
    expect(
      within(second).getByText("building.levels.disagrees"),
    ).toBeInTheDocument();
  });

  it("lists windows on no facade apart", async () => {
    renderDialog();

    await screen.findByText(m.heading_facade_detached());
    expect(screen.getByText("moved")).toBeInTheDocument();
    expect(screen.getByText("window.facade.moved")).toBeInTheDocument();
  });

  it("words a window's findings in the reader's language", async () => {
    // The kernel's finding carries English prose built by the Go validator;
    // the dialog shows the code's sentence from the catalogue instead, with a
    // wrapped reason below it marked as English, and a finding whose values
    // did not arrive as a plain finding, never the prose.
    overwriteGetLocale(() => "de");
    kernel.answer = () =>
      Promise.resolve({
        ...house,
        detached: [
          win("moved", {
            findings: [
              {
                level: "warning",
                code: "window.facade.moved",
                feature_id: "moved",
                params: { building_ref: "house", part: 0, ring: 0, edge: 9 },
                message: "its facade moved",
              },
              {
                level: "error",
                code: "window.invalid",
                feature_id: "moved",
                params: {
                  field: "evidence",
                  reason: "evidence [0] must be an object, got string",
                },
                message:
                  'window "moved": evidence [0] must be an object, got string',
              },
              {
                level: "error",
                code: "window.invalid",
                feature_id: "moved",
                message:
                  'window "moved": sensitive "yes" must be true or false',
              },
            ],
          }),
        ],
      });
    renderDialog();

    await screen.findByText(m.heading_facade_detached());
    const row = screen.getByText("moved").closest("tr") as HTMLElement;
    expect(
      within(row).getByText(
        m.msg_validation_window_facade_moved({ buildingRef: "house" }),
      ),
    ).toBeInTheDocument();
    expect(
      within(row).getByText(m.msg_facade_finding_unnamed()),
    ).toBeInTheDocument();
    expect(within(row).getAllByText("window.invalid")).toHaveLength(2);
    expect(
      within(row).getByText(
        m.msg_validation_window_invalid({ field: "evidence" }),
      ),
    ).toBeInTheDocument();
    expect(
      within(row).getByText("evidence [0] must be an object, got string"),
    ).toHaveAttribute("lang", "en");
    expect(row.textContent).not.toContain("its facade moved");
    expect(row.textContent).not.toContain("must be true or false");

    const attic = screen.getByText("attic").closest("tr") as HTMLElement;
    expect(
      within(attic).getByText(
        m.msg_validation_window_frame_above_building({
          head: "10,000",
          height: "9,000",
        }),
      ),
    ).toBeInTheDocument();
  });

  it("says why the facades could not be measured", async () => {
    kernel.answer = () =>
      Promise.reject(new Error('building "house" is not in the model'));
    renderDialog();

    await waitFor(() => {
      expect(
        screen.getByText(
          m.msg_facade_elevation_failed({
            error: 'building "house" is not in the model',
          }),
        ),
      ).toBeInTheDocument();
    });
  });
});

it("says in plain words when the kernel could not be loaded", async () => {
  kernel.answer = () => Promise.reject(kernelNotLoaded());
  renderDialog();
  expect(
    await screen.findByText(
      m.msg_facade_elevation_failed({ error: m.error_kernel_not_loaded() }),
    ),
  ).toBeVisible();
});

describe("compassLabel", () => {
  it("names the eighth of the compass a bearing falls in", () => {
    expect(compassLabel(0)).toBe(m.label_compass_n());
    expect(compassLabel(359)).toBe(m.label_compass_n());
    expect(compassLabel(90)).toBe(m.label_compass_e());
    expect(compassLabel(135)).toBe(m.label_compass_se());
    expect(compassLabel(180)).toBe(m.label_compass_s());
    expect(compassLabel(292)).toBe(m.label_compass_w());
    expect(compassLabel(300)).toBe(m.label_compass_nw());
  });
});
