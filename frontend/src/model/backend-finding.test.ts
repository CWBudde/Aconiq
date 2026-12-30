/**
 * Every finding the Go validator can produce has a sentence in both locales,
 * made only of values it sends.
 *
 * The list is not kept here. The tests of `modelgeojson` and `modelcheck` write
 * it: every code in each package's source, with the names and JSON types of the
 * params each finding carried when it was triggered. A code or a param added
 * there and not worded here fails this file.
 */

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { setLocale } from "@/i18n/runtime";
import {
  BACKEND_FINDING_CODES,
  backendFindingText,
  findingText,
  type BackendFinding,
} from "./backend-finding";

type ParamType = "string" | "number" | "boolean";
type Shape = Record<string, ParamType>;

// Resolved against the test runner's root (frontend/), as
// `standards/units.test.ts` resolves the Go sources it reads.
const FIXTURE = Object.assign(
  {},
  ...["geo/modelgeojson", "modelcheck"].map((pkg): unknown =>
    JSON.parse(
      readFileSync(
        join(
          process.cwd(),
          "../backend/internal",
          pkg,
          "testdata/validation-issue-params.golden.json",
        ),
        "utf8",
      ),
    ),
  ),
) as Record<string, Shape[]>;

const SHAPES = Object.entries(FIXTURE).flatMap(([code, shapes]) =>
  shapes.map((shape) => ({ code, shape })),
);

function sample(name: string, type: ParamType): string | number | boolean {
  if (type === "string") return `<${name}>`;
  return type === "number" ? 1234.5 : true;
}

function findingOf(code: string, shape: Shape): BackendFinding {
  return {
    code,
    params: Object.fromEntries(
      Object.entries(shape).map(([name, type]) => [name, sample(name, type)]),
    ),
  };
}

function withLocale(locale: "en" | "de"): void {
  void setLocale(locale, { reload: false });
}

function catalogue(locale: "en" | "de"): Record<string, unknown> {
  return JSON.parse(
    readFileSync(join(process.cwd(), "messages", `${locale}.json`), "utf8"),
  ) as Record<string, unknown>;
}

afterEach(() => {
  withLocale("en");
});

describe("backendFindingText", () => {
  it("reads exactly the codes the Go packages produce", () => {
    expect([...BACKEND_FINDING_CODES].sort()).toEqual(
      Object.keys(FIXTURE).sort(),
    );
  });

  it.each(SHAPES)("words $code from $shape", ({ code, shape }) => {
    const finding = findingOf(code, shape);

    withLocale("en");
    const en = backendFindingText(finding);
    withLocale("de");
    const de = backendFindingText(finding);

    // `null` is a sentence that wants a value the Go code does not send.
    expect(en).not.toBeNull();
    expect(de).not.toBeNull();
    for (const text of [en?.text ?? "", de?.text ?? ""]) {
      expect(text.trim()).not.toBe("");
      expect(text).not.toMatch(/undefined|NaN|\{\w+\}/);
    }
    // A key missing from de.json falls back to the English sentence.
    expect(de?.text).not.toBe(en?.text);
    // The English reason is never dropped.
    expect(de?.reason).toBe("reason" in shape ? "<reason>" : undefined);
  });

  it("keeps every finding sentence in both catalogues", () => {
    const keys = (locale: "en" | "de") =>
      Object.keys(catalogue(locale)).filter((k) =>
        k.startsWith("msg_validation_"),
      );
    expect(keys("de")).toEqual(keys("en"));
  });

  it("gives up a finding whose value is missing or of the wrong type", () => {
    const withValues = SHAPES.filter(({ code, shape }) => {
      const without = backendFindingText({ code });
      return Object.keys(shape).length > 0 && without === null;
    });
    // Guards the filter: sentences that take values must be in it.
    expect(withValues.length).toBeGreaterThan(20);

    for (const { code, shape } of withValues) {
      const wrong = Object.fromEntries(
        Object.keys(shape).map((name) => [name, true]),
      );
      expect(backendFindingText({ code, params: wrong }), code).toBeNull();
    }
  });

  it("has no sentence for a code it does not know", () => {
    expect(backendFindingText({ code: "model.haunted" })).toBeNull();
    expect(backendFindingText({ code: "toString" })).toBeNull();
    expect(backendFindingText({ code: "__proto__" })).toBeNull();
  });

  it("formats measurements for the reader's locale", () => {
    const finding: BackendFinding = {
      code: "window.facade.moved",
      params: {
        building_ref: "haus",
        part: 0,
        ring: 0,
        edge: 2,
        from_offset_m: 0.25,
        to_offset_m: 1.5,
        tolerance_m: 0.001,
      },
    };

    withLocale("de");
    expect(backendFindingText(finding)?.text).toContain(
      "0,2500 m und 1,5000 m",
    );
    withLocale("en");
    expect(backendFindingText(finding)?.text).toContain(
      "0.2500 m and 1.5000 m",
    );
  });

  it("names the part and the hole of an outline that crosses itself", () => {
    const text = (code: string, params: Record<string, number>) =>
      backendFindingText({ code, params })?.text;
    const polygon = "geometry.polygon.self_intersection";
    const multi = "geometry.multipolygon.self_intersection";

    withLocale("de");
    expect(text(polygon, { ring: 0 })).toBe("Umriss schneidet sich selbst");
    expect(text(polygon, { ring: 1 })).toBe(
      "Aussparung 1 im Umriss schneidet sich selbst",
    );
    // Two broken parts of one building must not read the same.
    expect(text(multi, { polygon: 8, ring: 0 })).toBe(
      "Umriss der Teilfläche 9 schneidet sich selbst",
    );
    expect(text(multi, { polygon: 6, ring: 1 })).toBe(
      "Aussparung 1 in Teilfläche 7 schneidet sich selbst",
    );
  });

  it("counts features from one", () => {
    withLocale("de");
    expect(
      backendFindingText({ code: "feature.id.required", params: { index: 0 } }),
    ).toEqual({ text: "Objekt Nr. 1 hat keine ID" });
  });
});

describe("findingText", () => {
  it("keeps the raw property name in both languages", () => {
    // The name is what the model file and `--param` take, so it is not
    // translated on either side; the sentence around it is.
    for (const locale of ["en", "de"] as const) {
      withLocale(locale);
      const { text } = findingText({
        code: "source.rls19.traffic.invalid",
        params: { field: "traffic_day_lkw1" },
        message: "",
      });
      expect(text).toContain("traffic_day_lkw1");
    }
  });

  it("shows the bounds the Go code checked against", () => {
    const { text } = findingText({
      code: "source.rls19.gradient.invalid",
      params: { min: -12, max: 12 },
      message: "",
    });
    expect(text).toContain("-12");
    expect(text).toContain("12");
  });

  it("keeps the English message of a finding it cannot word", () => {
    withLocale("de");
    expect(
      findingText({ code: "model.haunted", message: "the model is haunted" }),
    ).toEqual({ text: "the model is haunted", english: true });
    expect(
      findingText({ code: "model.empty", message: "ignored" }),
    ).toMatchObject({ english: false });
  });
});
