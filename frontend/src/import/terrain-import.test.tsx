import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import type { Terrain, TerrainFile } from "@/api/backend";
import { queryClient } from "@/api/query-client";
import { useModelStore } from "@/model/model-store";
import { MAX_TERRAIN_BYTES } from "@/model/terrain";
import { m } from "@/i18n/messages";
import { kernelNotLoaded } from "@/wasm/kernel-worker-testing";
import type { TerrainCRS, TransformRequest } from "@/wasm/types";
import { TerrainImport } from "./terrain-import";

const state = vi.hoisted(() => ({
  terrain: null as Terrain | null,
  imported: [] as TerrainFile[],
  refusal: null as Error | null,
  transformFails: false,
  /** What the kernel is asked, and how each question is answered. */
  asked: [] as {
    data: Uint8Array;
    answer: (crs: TerrainCRS) => void;
    fail: () => void;
  }[],
  /** The answer to every question, or null to leave them to the test. */
  names: null as TerrainCRS | null,
}));

vi.mock("@/wasm/validation-kernel", () => ({
  terrainCRSWithKernel: (data: Uint8Array) =>
    new Promise<TerrainCRS>((resolve, reject) => {
      state.asked.push({
        data,
        answer: resolve,
        fail: () => {
          reject(new Error("no kernel"));
        },
      });
      if (state.names) resolve(state.names);
    }),
}));

vi.mock("@/api/backend", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/api/backend")>()),
  backend: {
    capabilities: { canImportTerrain: true },
    getTerrain: () => Promise.resolve(state.terrain),
    importTerrain: (file: TerrainFile) => {
      state.imported.push(file);
      if (state.refusal) return Promise.reject(state.refusal);
      state.terrain = terrainAt([0, 0, 100, 100], file);
      return Promise.resolve(state.terrain);
    },
    removeTerrain: () => {
      state.terrain = null;
      return Promise.resolve();
    },
    transformCoordinates: ({ coordinates }: TransformRequest) =>
      state.transformFails
        ? Promise.reject(new Error("no kernel"))
        : Promise.resolve({ coordinates }),
  },
}));

function terrainAt(
  bounds: Terrain["info"]["bounds"],
  { fileName, crs } = { fileName: "old.tif", crs: "EPSG:25832" },
): Terrain {
  return {
    fileName,
    crs,
    sha256: bounds.join(),
    importedAt: "2027-01-01T00:00:00Z",
    info: { bounds, pixel_size: [1, 1], grid_size: [100, 80] },
  };
}

function tiff(name = "dgm.tif"): File {
  return new File([new Uint8Array([1, 2, 3])], name, { type: "image/tiff" });
}

function renderTab() {
  const onError = vi.fn();
  render(
    <QueryClientProvider client={queryClient}>
      <TerrainImport onError={onError} />
    </QueryClientProvider>,
  );
  return onError;
}

beforeEach(() => {
  // What Radix's Select asks of an element and jsdom does not have.
  window.HTMLElement.prototype.scrollIntoView = vi.fn();
  window.HTMLElement.prototype.hasPointerCapture = vi.fn(() => false);
  queryClient.clear();
  state.terrain = null;
  state.imported = [];
  state.refusal = null;
  state.transformFails = false;
  state.asked = [];
  state.names = { named: "", choices: [] };
  useModelStore.getState().reset();
  useModelStore.setState({
    crs: "EPSG:25833",
    features: [
      {
        id: "road",
        kind: "source",
        sourceType: "line",
        geometry: {
          type: "LineString",
          coordinates: [
            [10, 10],
            [90, 90],
          ],
        },
      },
    ],
  });
});

describe("TerrainImport", () => {
  it("imports the file in the workspace's metric CRS and shows it", async () => {
    const user = userEvent.setup();
    renderTab();
    const start = screen.getByRole("button", {
      name: m.action_import_terrain(),
    });
    expect(start).toBeDisabled();

    await user.upload(screen.getByLabelText(m.label_terrain_file()), tiff());
    await user.click(start);

    expect(await screen.findByText("dgm.tif")).toBeInTheDocument();
    expect(state.imported).toEqual([
      {
        fileName: "dgm.tif",
        crs: "EPSG:25833",
        data: new Uint8Array([1, 2, 3]),
      },
    ]);
  });

  it("makes the reader name the CRS when the workspace is in degrees", async () => {
    useModelStore.setState({ crs: "EPSG:4326" });
    const user = userEvent.setup();
    renderTab();

    await user.upload(screen.getByLabelText(m.label_terrain_file()), tiff());

    expect(screen.getByText(m.placeholder_terrain_crs())).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: m.action_import_terrain() }),
    ).toBeDisabled();
  });

  it.each([
    ["why a file is refused", new Error("not a TIFF"), () => "not a TIFF"],
    [
      "in plain words that the kernel could not be loaded",
      kernelNotLoaded(),
      m.error_kernel_not_loaded,
    ],
  ])("passes on %s", async (_, refusal, reason) => {
    state.refusal = refusal;
    const user = userEvent.setup();
    const onError = renderTab();

    await user.upload(screen.getByLabelText(m.label_terrain_file()), tiff());
    await user.click(
      screen.getByRole("button", { name: m.action_import_terrain() }),
    );

    await waitFor(() => {
      expect(onError).toHaveBeenLastCalledWith(
        `${m.error_terrain_failed()}: ${reason()}`,
      );
    });
  });

  it("does not read a file that is too large", async () => {
    const user = userEvent.setup();
    const onError = renderTab();
    const file = tiff();
    Object.defineProperty(file, "size", { value: MAX_TERRAIN_BYTES + 1 });

    await user.upload(screen.getByLabelText(m.label_terrain_file()), file);
    await user.click(
      screen.getByRole("button", { name: m.action_import_terrain() }),
    );

    expect(onError).toHaveBeenLastCalledWith(m.error_terrain_too_large());
    expect(state.imported).toEqual([]);
  });

  it.each([
    ["nothing where it lies under the model", [0, 0, 100, 100], null],
    ["that it reaches part of it", [0, 0, 50, 100], "part"],
    ["that it lies elsewhere", [500, 0, 600, 100], "nothing"],
  ] as const)("says %s", async (_name, bounds, covers) => {
    state.terrain = terrainAt([...bounds]);
    renderTab();
    await screen.findByText("old.tif");
    await waitFor(() => {
      expect(
        queryClient.getQueryCache().find({
          queryKey: ["terrain-coverage"],
          exact: false,
        })?.state.status,
      ).toBe("success");
    });

    expect(screen.queryByText(m.msg_terrain_covers_part()) !== null).toBe(
      covers === "part",
    );
    expect(screen.queryByText(m.msg_terrain_covers_nothing()) !== null).toBe(
      covers === "nothing",
    );
  });

  it("counts a placed receiver as part of the model", async () => {
    state.terrain = terrainAt([0, 0, 100, 100]);
    useModelStore.setState({
      receivers: [
        {
          id: "far",
          heightM: 4,
          geometry: { type: "Point", coordinates: [300, 50] },
        },
      ],
    });
    renderTab();

    expect(
      await screen.findByText(m.msg_terrain_covers_part()),
    ).toBeInTheDocument();
  });

  it("claims nothing when the position cannot be checked", async () => {
    state.terrain = terrainAt([0, 0, 100, 100]);
    state.transformFails = true;
    renderTab();

    expect(
      await screen.findByText(m.msg_terrain_coverage_unknown()),
    ).toBeInTheDocument();
    expect(screen.queryByText(m.msg_terrain_covers_nothing())).toBeNull();
  });

  it("removes the terrain and keeps the focus on the page", async () => {
    state.terrain = terrainAt([0, 0, 100, 100]);
    const user = userEvent.setup();
    renderTab();

    await user.click(
      await screen.findByRole("button", { name: m.action_remove_terrain() }),
    );

    await waitFor(() => {
      expect(screen.queryByText("old.tif")).toBeNull();
    });
    expect(state.terrain).toBeNull();
    expect(screen.getByLabelText(m.label_terrain_file())).toHaveFocus();
  });
});

const GK3: TerrainCRS = { named: "EPSG:31467", choices: ["EPSG:31467"] };
const UTM32: TerrainCRS = {
  named: "EPSG:3044",
  choices: ["EPSG:25832", "EPSG:32632"],
};

const fileInput = () => screen.getByLabelText(m.label_terrain_file());
const crsSelect = () => screen.getByLabelText(m.label_terrain_crs());
const importButton = () =>
  screen.getByRole("button", { name: m.action_import_terrain() });

async function pick(user: ReturnType<typeof userEvent.setup>, crs: string) {
  await user.click(crsSelect());
  await user.click(
    await screen.findByRole("option", { name: new RegExp(crs) }),
  );
}

/** Waits until the kernel was asked about `count` files. */
async function asked(count: number): Promise<void> {
  await waitFor(() => {
    expect(state.asked).toHaveLength(count);
  });
}

describe("the CRS a terrain file names", () => {
  it("is preselected over the workspace's, and imported", async () => {
    state.names = GK3;
    const user = userEvent.setup();
    renderTab();
    expect(crsSelect()).toHaveTextContent("EPSG:25833");

    await user.upload(fileInput(), tiff());

    expect(
      await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" })),
    ).toBeInTheDocument();
    expect(crsSelect()).toHaveTextContent("EPSG:31467");
    expect(state.asked[0]?.data).toEqual(new Uint8Array([1, 2, 3]));
    await user.click(importButton());
    await waitFor(() => {
      expect(state.imported).toMatchObject([{ crs: "EPSG:31467" }]);
    });
  });

  it("is preselected under the number the app knows it by", async () => {
    state.names = UTM32;
    const user = userEvent.setup();
    renderTab();

    await user.upload(fileInput(), tiff());

    expect(
      await screen.findByText(
        m.msg_terrain_crs_same({ named: "EPSG:3044", crs: "EPSG:25832" }),
      ),
    ).toBeInTheDocument();
    expect(crsSelect()).toHaveTextContent("EPSG:25832");

    // The other number of the same coordinates is no wrong choice.
    await pick(user, "EPSG:32632");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("leaves the workspace's CRS selected when the coordinates are the same", async () => {
    useModelStore.setState({ crs: "EPSG:25832" });
    state.names = {
      named: "EPSG:32632",
      choices: ["EPSG:32632", "EPSG:25832"],
    };
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());

    await screen.findByText(
      m.msg_terrain_crs_same({ named: "EPSG:32632", crs: "EPSG:25832" }),
    );
    expect(crsSelect()).toHaveTextContent("EPSG:25832");
    await user.click(importButton());
    await waitFor(() => {
      expect(state.imported).toMatchObject([{ crs: "EPSG:25832" }]);
    });
  });

  it("is held against another choice, which stays possible", async () => {
    state.names = GK3;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());
    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));

    await pick(user, "EPSG:25832");

    expect(screen.getByRole("alert")).toHaveTextContent(
      m.msg_terrain_crs_mismatch({ named: "EPSG:31467", crs: "EPSG:25832" }),
    );
    await user.click(importButton());
    await waitFor(() => {
      expect(state.imported).toMatchObject([{ crs: "EPSG:25832" }]);
    });
  });

  it("is said, and nothing selected, when the app cannot transform it", async () => {
    state.names = { named: "EPSG:4647", choices: [] };
    const user = userEvent.setup();
    renderTab();

    await user.upload(fileInput(), tiff());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.msg_terrain_crs_unsupported({ crs: "EPSG:4647" }),
    );
    expect(crsSelect()).toHaveTextContent(m.placeholder_terrain_crs());
    expect(importButton()).toBeDisabled();
  });

  it.each([
    ["names none", m.msg_terrain_crs_none, false],
    ["could not be read", m.msg_terrain_crs_unread, true],
  ])(
    "leaves the workspace's selected when it %s",
    async (_name, message, fails) => {
      state.names = null;
      const user = userEvent.setup();
      renderTab();
      await user.upload(fileInput(), tiff());
      await asked(1);
      if (fails) state.asked[0]?.fail();
      else state.asked[0]?.answer({ named: "", choices: [] });

      expect(await screen.findByText(message())).toBeInTheDocument();
      expect(crsSelect()).toHaveTextContent("EPSG:25833");
      expect(importButton()).toBeEnabled();
    },
  );

  it("of the file before does not stay for one that names none", async () => {
    state.names = GK3;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());
    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));

    state.names = { named: "", choices: [] };
    await user.upload(fileInput(), tiff("next.tif"));

    await screen.findByText(m.msg_terrain_crs_none());
    expect(crsSelect()).toHaveTextContent("EPSG:25833");
  });

  it("is dropped when another file was chosen meanwhile", async () => {
    state.names = null;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff("first.tif"));
    await asked(1);
    await user.upload(fileInput(), tiff("second.tif"));
    await asked(2);

    state.asked[1]?.answer(GK3);
    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));
    await act(async () => {
      state.asked[0]?.answer(UTM32);
      await Promise.resolve();
    });

    expect(crsSelect()).toHaveTextContent("EPSG:31467");
    expect(
      screen.getByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" })),
    ).toBeInTheDocument();
  });

  it("is dropped while the file chosen after it is still read", async () => {
    state.names = null;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff("first.tif"));
    await asked(1);
    await user.upload(fileInput(), tiff("second.tif"));
    await asked(2);

    await act(async () => {
      state.asked[0]?.answer(GK3);
      await Promise.resolve();
    });

    expect(crsSelect()).toHaveTextContent(m.placeholder_terrain_crs());
    expect(screen.getByText(m.status_terrain_crs_reading())).toBeVisible();
    expect(importButton()).toBeDisabled();
  });

  it("is not asked of a file that was replaced before it was read", async () => {
    const user = userEvent.setup();
    renderTab();
    const first = tiff("first.tif");
    let finish: (bytes: ArrayBuffer) => void = () => undefined;
    first.arrayBuffer = () =>
      new Promise((resolve) => {
        finish = resolve;
      });
    await user.upload(fileInput(), first);
    state.names = GK3;
    await user.upload(fileInput(), tiff("second.tif"));
    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));

    await act(async () => {
      finish(new ArrayBuffer(8));
      await Promise.resolve();
    });

    expect(state.asked).toHaveLength(1);
  });

  it("does not overwrite a choice made while it was read", async () => {
    state.names = null;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());
    await asked(1);
    await pick(user, "EPSG:25832");

    state.asked[0]?.answer(GK3);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.msg_terrain_crs_mismatch({ named: "EPSG:31467", crs: "EPSG:25832" }),
    );
    expect(crsSelect()).toHaveTextContent("EPSG:25832");
  });

  it("does not overwrite the workspace's CRS when that was the choice", async () => {
    state.names = null;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());
    await asked(1);
    await pick(user, "EPSG:25833");

    state.asked[0]?.answer(GK3);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.msg_terrain_crs_mismatch({ named: "EPSG:31467", crs: "EPSG:25833" }),
    );
    expect(crsSelect()).toHaveTextContent("EPSG:25833");
  });

  it("wins over a choice made before the file was chosen", async () => {
    state.names = GK3;
    const user = userEvent.setup();
    renderTab();
    await pick(user, "EPSG:25832");

    await user.upload(fileInput(), tiff());

    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));
    expect(crsSelect()).toHaveTextContent("EPSG:31467");
  });

  it("leaves a choice made before the file standing when it names none", async () => {
    const user = userEvent.setup();
    renderTab();
    await pick(user, "EPSG:25832");

    await user.upload(fileInput(), tiff());

    await screen.findByText(m.msg_terrain_crs_none());
    expect(crsSelect()).toHaveTextContent("EPSG:25832");
  });

  it("replaces a choice that was made for the file before", async () => {
    state.names = GK3;
    const user = userEvent.setup();
    renderTab();
    await user.upload(fileInput(), tiff());
    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));
    await pick(user, "EPSG:25832");

    await user.upload(fileInput(), tiff("next.tif"));

    await screen.findByText(m.msg_terrain_crs_named({ crs: "EPSG:31467" }));
    expect(crsSelect()).toHaveTextContent("EPSG:31467");
  });

  it("is not asked of a file that is too large, which is said at once", async () => {
    state.terrain = terrainAt([0, 0, 100, 100]);
    const user = userEvent.setup();
    const onError = renderTab();
    await screen.findByText("old.tif");
    const file = tiff();
    Object.defineProperty(file, "size", { value: MAX_TERRAIN_BYTES + 1 });
    const read = vi.spyOn(file, "arrayBuffer");

    await user.upload(fileInput(), file);

    expect(onError).toHaveBeenLastCalledWith(m.error_terrain_too_large());
    expect(
      screen.getByRole("button", { name: m.action_replace_terrain() }),
    ).toBeDisabled();
    expect(read).not.toHaveBeenCalled();
    expect(state.asked).toEqual([]);

    // Removing the terrain in force does not take the reason away.
    await user.click(
      await screen.findByRole("button", { name: m.action_remove_terrain() }),
    );
    expect(onError).toHaveBeenLastCalledWith(m.error_terrain_too_large());
    await screen.findByRole("button", { name: m.action_import_terrain() });

    // The next file does.
    await user.upload(fileInput(), tiff());
    expect(onError).toHaveBeenLastCalledWith(null);
    expect(importButton()).toBeEnabled();
  });
});
