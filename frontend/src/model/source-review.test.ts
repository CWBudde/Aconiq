import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { ModelFeature } from "./types";
import {
  LEAVE_OUT_PARAMS,
  leaveOutParams,
  featureBBox,
  proposedSourceCount,
  retracedFromImagery,
  sourceEvidence,
  sourceOptInMissing,
  sourceReviewStatus,
  tracedFromImagery,
  withSourceReviewStatus,
} from "./source-review";

function source(
  id: string,
  properties?: Record<string, unknown>,
): ModelFeature {
  return {
    id,
    kind: "source",
    sourceType: "point",
    geometry: { type: "Point", coordinates: [1, 2] },
    ...(properties !== undefined ? { properties } : {}),
  };
}

const EVIDENCE = { kind: "orthophoto", source_id: "https://wms" };

describe("source review", () => {
  it("reads only a known status, and only on a source", () => {
    expect(sourceReviewStatus(source("a"))).toBeUndefined();
    expect(sourceReviewStatus(source("a", { review_status: "proposed" }))).toBe(
      "proposed",
    );
    expect(
      sourceReviewStatus(source("a", { review_status: "maybe" })),
    ).toBeUndefined();
    expect(
      sourceReviewStatus({
        ...source("a", { review_status: "proposed" }),
        kind: "building",
      }),
    ).toBeUndefined();
  });

  it("counts the proposed sources a normative run would refuse", () => {
    const features = [
      source("a", { review_status: "proposed" }),
      source("b", { review_status: "confirmed" }),
      source("c", { review_status: "rejected" }),
      source("d"),
      source("e", { review_status: "proposed" }),
    ];
    expect(proposedSourceCount(features)).toBe(2);
    expect(sourceOptInMissing(2, true, false)).toBe(true);
    expect(sourceOptInMissing(2, true, true)).toBe(false);
    expect(sourceOptInMissing(2, false, false)).toBe(false);
    expect(sourceOptInMissing(0, true, false)).toBe(false);
  });

  it("marks a traced source proposed with its evidence, keeping its other properties", () => {
    expect(tracedFromImagery({ traffic_day_pkw: 300 }, EVIDENCE)).toEqual({
      traffic_day_pkw: 300,
      review_status: "proposed",
      evidence: [EVIDENCE],
    });
  });

  // An existing road corrected over the orthophoto (P18 E1): proposed again,
  // and the new image joins what it was read from before rather than
  // replacing it.
  it("re-proposes an edited source and appends the new evidence", () => {
    const earlier = { kind: "plan", source_id: "plan-7" };
    const edited = retracedFromImagery(
      source("a", {
        lane_count: 2,
        review_status: "confirmed",
        evidence: [earlier],
      }),
      EVIDENCE,
    );

    expect(sourceReviewStatus(edited)).toBe("proposed");
    expect(sourceEvidence(edited)).toEqual([earlier, EVIDENCE]);
    expect(edited.properties?.["lane_count"]).toBe(2);
    expect(sourceEvidence(retracedFromImagery(source("b"), EVIDENCE))).toEqual([
      EVIDENCE,
    ]);
  });

  it("changes the status and keeps the evidence it was read from", () => {
    const traced = source("a", tracedFromImagery({}, EVIDENCE));
    const confirmed = withSourceReviewStatus(traced, "confirmed");

    expect(sourceReviewStatus(confirmed)).toBe("confirmed");
    expect(sourceEvidence(confirmed)).toEqual([EVIDENCE]);
    expect(sourceEvidence(source("b"))).toEqual([]);
  });

  it("bounds a feature's geometry in its own coordinates", () => {
    expect(
      featureBBox({
        type: "Polygon",
        coordinates: [
          [
            [3, 4],
            [10, 1],
            [7, 9],
            [3, 4],
          ],
        ],
      }),
    ).toEqual([3, 1, 10, 9]);
    expect(featureBBox({ type: "Point", coordinates: [5, 6] })).toEqual([
      5, 6, 5, 6,
    ]);
  });
});

/**
 * The run dialog keys its `reviewSources` question on the parameters the
 * leave-out rule reads, and sends no other. Which those are is the Go code's
 * (`roadrail.LeaveOutParams`), so this reads the list off its source, the
 * way `schall03.test.ts` reads the extractor's property names.
 */
describe("leave-out parameters", () => {
  it("are the ones roadrail.RunLeaveOut reads", () => {
    const source = readFileSync(
      resolve(
        dirname(fileURLToPath(import.meta.url)),
        "../../../backend/internal/roadrail/schall03.go",
      ),
      "utf8",
    );
    const list = /^var leaveOutParams = \[\]string\{([^}]*)\}/m.exec(source);
    expect(list, "no leaveOutParams list in roadrail").not.toBeNull();
    const names = [...(list?.[1] ?? "").matchAll(/"([^"]+)"/g)].map(
      (match) => match[1],
    );

    expect(names.length).toBeGreaterThan(0);
    expect([...LEAVE_OUT_PARAMS]).toEqual(names);
  });

  it("picks those parameters out of a run's, and nothing else", () => {
    expect(
      leaveOutParams({
        grid_resolution_m: "5",
        schall03_engine: "preview",
        segment_length_mode: "distance_scaled",
      }),
    ).toEqual({ schall03_engine: "preview" });
    expect(leaveOutParams({ grid_resolution_m: "5" })).toEqual({});
  });
});
