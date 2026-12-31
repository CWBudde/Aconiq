// The coverage check against the real kernel's transform, because what it must
// allow for is that transform's own size: between EPSG:25832 and 32632, whose
// coordinates are the same to within 0.1 mm, it moves a northing by some 0.02 mm.
// The run asks such a terrain directly (`terrain.InComputeCRS`), so a model that
// ends on its edge is covered.

import { describe, expect, it } from "vitest";

import { getNodeKernel, kernelSkipReason } from "@/wasm/kernel-node";
import { terrainCoverage } from "./terrain";

const skipReason = kernelSkipReason();

const METRIC = { minX: 566000, minY: 5933900, maxX: 566500, maxY: 5934400 };
const DEGREES = { minX: 9.99, minY: 53.54, maxX: 10.01, maxY: 53.56 };

describe.skipIf(skipReason !== null)("terrainCoverage over a twin CRS", () => {
  it.each([
    ["EPSG:25832", "EPSG:32632", METRIC, 0.001],
    ["EPSG:32632", "EPSG:25832", METRIC, 0.001],
    ["EPSG:4326", "EPSG:4258", DEGREES, 1e-8],
    ["EPSG:4258", "EPSG:4326", DEGREES, 1e-8],
  ])(
    "takes a model in %s that ends on the edge of a terrain in %s as covered",
    async (crs, terrainCRS, extent, millimetre) => {
      const kernel = await getNodeKernel();
      const { minX, minY, maxX, maxY } = extent;
      const coverage = (over: number) =>
        terrainCoverage(
          (req) => kernel.transform(req),
          { extent: { ...extent, maxY: maxY + over, minY: minY - over }, crs },
          { bounds: [minX, minY, maxX, maxY], crs: terrainCRS },
        );

      expect(await coverage(0)).toBe("all");
      // No more than the transform needs: a millimetre outside is outside.
      expect(await coverage(millimetre)).toBe("part");
    },
  );
});
