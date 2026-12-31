import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import type { Terrain, TerrainFile } from "@/api/backend";
import { queryClient } from "@/api/query-client";
import { useModelStore } from "@/model/model-store";
import { MAX_TERRAIN_BYTES } from "@/model/terrain";
import { m } from "@/i18n/messages";
import type { TransformRequest } from "@/wasm/types";
import { TerrainImport } from "./terrain-import";

const state = vi.hoisted(() => ({
  terrain: null as Terrain | null,
  imported: [] as TerrainFile[],
  refusal: null as Error | null,
  transformFails: false,
}));

vi.mock("@/api/backend", () => ({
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
  queryClient.clear();
  state.terrain = null;
  state.imported = [];
  state.refusal = null;
  state.transformFails = false;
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

  it("passes on why a file is refused", async () => {
    state.refusal = new Error("not a TIFF");
    const user = userEvent.setup();
    const onError = renderTab();

    await user.upload(screen.getByLabelText(m.label_terrain_file()), tiff());
    await user.click(
      screen.getByRole("button", { name: m.action_import_terrain() }),
    );

    await waitFor(() => {
      expect(onError).toHaveBeenLastCalledWith(
        `${m.error_terrain_failed()}: not a TIFF`,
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
