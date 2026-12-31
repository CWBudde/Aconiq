// Which CRS a terrain file names, asked of the real kernel.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { TERRAIN_CRS } from "@/model/terrain";
import { namingCRS } from "@/model/terrain-testing";
import { getNodeKernel, kernelSkipReason } from "./kernel-node";

const HILL = resolve(
  import.meta.dirname,
  "../../../backend/internal/standards/modules/testdata/parity/road_terrain.tif",
);
const hill = () => new Uint8Array(readFileSync(HILL));

describe.skipIf(kernelSkipReason() !== null)("terrainCRS", () => {
  it.each([
    [31467, ["EPSG:31467"]],
    [3044, ["EPSG:25832", "EPSG:32632"]],
    [4647, []],
  ])(
    "answers what a file that names EPSG:%i can be imported as",
    async (code, choices) => {
      const kernel = await getNodeKernel();

      await expect(kernel.terrainCRS(namingCRS(hill(), code))).resolves.toEqual(
        { named: `EPSG:${String(code)}`, choices },
      );
    },
  );

  it("answers that a file names none, whatever the file is", async () => {
    const kernel = await getNodeKernel();
    const none = { named: "", choices: [] };

    await expect(kernel.terrainCRS(hill())).resolves.toEqual(none);
    await expect(kernel.terrainCRS(new Uint8Array([1, 2]))).resolves.toEqual(
      none,
    );
    await expect(kernel.terrainCRS(new Uint8Array())).resolves.toEqual(none);
  });

  it("answers each CRS the form offers with itself first", async () => {
    const kernel = await getNodeKernel();

    for (const { id } of TERRAIN_CRS) {
      if (id === "EPSG:4326" || id === "EPSG:4258") continue; // no projected CRS
      const code = Number(id.slice("EPSG:".length));
      const { choices } = await kernel.terrainCRS(namingCRS(hill(), code));
      expect(choices[0]).toBe(id);
      const offered: string[] = TERRAIN_CRS.map((crs) => crs.id);
      expect(offered).toEqual(expect.arrayContaining(choices));
    }
  });

  it("names the CRS of a file the kernel then loads like the plain one", async () => {
    const kernel = await getNodeKernel();
    const plain = await kernel.loadTerrain(hill(), "EPSG:31467");

    await expect(
      kernel.loadTerrain(namingCRS(hill(), 31467), "EPSG:31467"),
    ).resolves.toEqual(plain);
    await kernel.clearTerrain();
  });
});
