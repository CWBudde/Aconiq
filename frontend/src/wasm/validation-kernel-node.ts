// Test-only stand-in for `validation-kernel.ts`: the same Go code, from the
// module on disk, without a Worker, which jsdom does not have.
//
//   vi.mock("@/wasm/validation-kernel", () =>
//     import("@/wasm/validation-kernel-node"));
//
// Nothing in `src/` may import this module — it exists for `*.test.ts` only.

import type { GeoJSONFeatureCollection } from "@/model/types";
import { getNodeKernel } from "./kernel-node";
import type {
  SourceExtentRequest,
  SourceExtentResponse,
  TerrainCRS,
  ValidateModelResponse,
} from "./types";

export async function validateWithKernel(
  model: GeoJSONFeatureCollection,
  crs: string,
): Promise<ValidateModelResponse> {
  return (await getNodeKernel()).validateModel(model, crs);
}

export async function terrainCRSWithKernel(
  data: Uint8Array,
): Promise<TerrainCRS> {
  return (await getNodeKernel()).terrainCRS(data);
}

export async function rls19SourceExtentWithKernel(
  req: SourceExtentRequest,
): Promise<SourceExtentResponse> {
  return (await getNodeKernel()).rls19SourceExtent(req);
}
