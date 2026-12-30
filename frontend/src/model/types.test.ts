import { describe, expect, it } from "vitest";
import {
  createFeatureId,
  effectiveSourceType,
  type GeometryType,
  type ModelFeature,
  type SourceType,
} from "./types";

describe("createFeatureId", () => {
  it("returns a non-empty string", () => {
    const id = createFeatureId();
    expect(id).toBeTruthy();
    expect(typeof id).toBe("string");
  });

  it("returns unique ids", () => {
    const ids = new Set(Array.from({ length: 100 }, () => createFeatureId()));
    expect(ids.size).toBe(100);
  });
});

describe("effectiveSourceType", () => {
  const source = (
    type: GeometryType,
    sourceType?: SourceType,
  ): ModelFeature => ({
    id: "s",
    kind: "source",
    ...(sourceType === undefined ? {} : { sourceType }),
    geometry: { type, coordinates: [] },
  });

  it.each([
    ["Point", "point"],
    ["MultiPoint", "point"],
    ["LineString", "line"],
    ["MultiLineString", "line"],
    ["Polygon", "area"],
    ["MultiPolygon", "area"],
  ] as const)("computes a %s that names no type as %s", (geometry, type) => {
    expect(effectiveSourceType(source(geometry))).toBe(type);
  });

  it("keeps the type a source names", () => {
    expect(effectiveSourceType(source("LineString", "area"))).toBe("area");
  });
});
