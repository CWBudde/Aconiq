import { describe, expect, it } from "vitest";
import { SILENCE_THRESHOLD_DB, isComputedLevel } from "./level";

describe("isComputedLevel", () => {
  it("accepts an ordinary level, a quiet one and zero", () => {
    expect(isComputedLevel(55.1)).toBe(true);
    expect(isComputedLevel(-12)).toBe(true);
    expect(isComputedLevel(0)).toBe(true);
  });

  it("reads the silence sentinel the standards write as no level", () => {
    // `acoustics.SilenceDB` and every module-local `silenceDB` are -999.
    expect(isComputedLevel(-999)).toBe(false);
  });

  it("reads the whole range the backend recognises as silence as no level", () => {
    // `acoustics.SilenceThresholdDB` is inclusive: -900 itself is silence, and
    // so is a sentinel attenuated further on its way through a path.
    expect(isComputedLevel(SILENCE_THRESHOLD_DB)).toBe(false);
    expect(isComputedLevel(-1012.5)).toBe(false);
    expect(isComputedLevel(SILENCE_THRESHOLD_DB + 0.001)).toBe(true);
  });

  it("reads a missing or non-finite value as no level", () => {
    expect(isComputedLevel(undefined)).toBe(false);
    expect(isComputedLevel(Number.NaN)).toBe(false);
    expect(isComputedLevel(Number.NEGATIVE_INFINITY)).toBe(false);
    expect(isComputedLevel(Number.POSITIVE_INFINITY)).toBe(false);
  });
});
