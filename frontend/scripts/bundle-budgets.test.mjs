import { describe, expect, it } from "vitest";

import { LIMITS, measure } from "./bundle-budgets.mjs";

/** Two pages sharing a chunk, one of them with a dialog behind `lazy()`. */
function build() {
  return {
    manifest: {
      "index.html": {
        file: "assets/index.js",
        isEntry: true,
        imports: ["_vendor.js"],
        dynamicImports: ["_map.js", "src/pages/run.tsx"],
      },
      "_vendor.js": { file: "assets/vendor.js", name: "vendor" },
      // Rollup may merge a page into a shared chunk, which leaves it no `src`.
      "_map.js": {
        file: "assets/map.js",
        name: "map",
        imports: ["index.html", "_card.js", "_label.js"],
        dynamicImports: ["src/dialog.tsx"],
      },
      "src/pages/run.tsx": {
        file: "assets/run.js",
        name: "run",
        imports: ["index.html", "_label.js"],
      },
      "_card.js": {
        file: "assets/card.js",
        name: "card",
        imports: ["_label.js", "_vendor.js"],
      },
      "_label.js": { file: "assets/label.js", name: "label" },
      "src/dialog.tsx": {
        file: "assets/dialog.js",
        name: "dialog",
        imports: ["_map.js"],
      },
    },
    sizes: {
      "assets/index.js": 100,
      "assets/vendor.js": 50,
      "assets/map.js": 300,
      "assets/run.js": 20,
      "assets/card.js": 5,
      "assets/label.js": 1,
      "assets/dialog.js": 30,
      "assets/worker.js": 2,
    },
    kernel: 1000,
  };
}

const roomy = {
  startup: 1000,
  pages: { map: 1000, run: 1000 },
  file: 1000,
  total: 1000,
  kernel: 1000,
};

function sizeOf(label, input = build()) {
  const { rows } = measure(input, roomy);
  return rows.find((row) => row.label.startsWith(label))?.size;
}

describe("measure", () => {
  it("weighs a page with the startup chunks, each shared file once", () => {
    expect(sizeOf("startup")).toBe(150);
    expect(sizeOf("page run")).toBe(150 + 20 + 1);
    expect(sizeOf("page map")).toBe(150 + 300 + 5 + 1);
  });

  it("leaves a dialog loaded on demand out of its page", () => {
    const input = build();
    input.sizes["assets/dialog.js"] = 400;
    expect(sizeOf("page map", input)).toBe(456);
    input.manifest["_map.js"].imports.push("src/dialog.tsx");
    expect(sizeOf("page map", input)).toBe(856);
  });

  it("finds the largest file and counts the Worker in the total", () => {
    expect(sizeOf("largest file assets/map.js")).toBe(300);
    expect(sizeOf("all JavaScript")).toBe(508);
  });

  it("passes a build that sits exactly on its limits", () => {
    const limits = {
      startup: 150,
      pages: { map: 456, run: 171 },
      file: 300,
      total: 508,
      kernel: 1000,
    };
    expect(measure(build(), limits).problems).toEqual([]);
  });

  it.each([
    ["startup", { startup: 149 }],
    ["page map", { pages: { map: 455, run: 1000 } }],
    ["page run", { pages: { map: 1000, run: 170 } }],
    ["largest file assets/map.js", { file: 299 }],
    ["all JavaScript", { total: 507 }],
    ["WASM kernel", { kernel: 999 }],
  ])("names %s when it alone is over", (label, limits) => {
    const { problems } = measure(build(), { ...roomy, ...limits });
    expect(problems).toHaveLength(1);
    expect(problems[0]).toContain(`${label} is `);
    expect(problems[0]).toContain("1.0 KB over");
  });

  it("refuses a page without a limit", () => {
    const { problems } = measure(build(), { ...roomy, pages: { map: 1000 } });
    expect(problems).toEqual([
      expect.stringContaining('page "run" has no limit'),
    ]);
  });

  it("refuses a limit whose page is no longer loaded on demand", () => {
    const input = build();
    const entry = input.manifest["index.html"];
    entry.dynamicImports = ["_map.js"];
    entry.imports.push("src/pages/run.tsx");
    const { problems } = measure(input, roomy);
    expect(problems).toEqual([
      expect.stringContaining('page "run" has a limit but is not loaded'),
    ]);
  });

  it("refuses a build without the kernel", () => {
    const { problems } = measure({ ...build(), kernel: null }, roomy);
    // `just wasm-build` alone would not do: it writes public/, not dist/.
    expect(problems).toEqual([
      "the build has no aconiq.wasm; run `just fe-build`",
    ]);
  });

  it("does not guess about a build that contradicts its manifest", () => {
    const missingFile = build();
    delete missingFile.sizes["assets/card.js"];
    expect(() => measure(missingFile, roomy)).toThrow("assets/card.js");
    const missingChunk = build();
    delete missingChunk.manifest["_card.js"];
    expect(() => measure(missingChunk, roomy)).toThrow("_card.js");
    expect(() => measure({ ...build(), manifest: {} }, roomy)).toThrow(
      "expected one entry",
    );
  });

  it("keeps every page limit between the startup limit and the total", () => {
    for (const limit of Object.values(LIMITS.pages)) {
      expect(limit).toBeGreaterThan(LIMITS.startup);
      expect(limit).toBeLessThan(LIMITS.total);
    }
  });
});
