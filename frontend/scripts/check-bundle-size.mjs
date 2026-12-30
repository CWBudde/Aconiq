#!/usr/bin/env node
/**
 * Holds the build in dist/ to the limits in bundle-budgets.mjs, which also says
 * what is measured and why.
 *
 * Level-6 gzip via node's zlib matches the figures Vite prints after a build.
 *
 * Usage: node scripts/check-bundle-size.mjs
 * Or via justfile: just fe-bundle-check
 */
import { existsSync, readdirSync, readFileSync } from "fs";
import { join } from "path";
import { fileURLToPath } from "url";
import { gzipSync } from "zlib";

import { measure } from "./bundle-budgets.mjs";

const DIST_DIR = fileURLToPath(new URL("../dist", import.meta.url));
const MANIFEST = join(DIST_DIR, ".vite", "manifest.json");
const KERNEL = join(DIST_DIR, "aconiq.wasm");

function gzipKb(file) {
  return gzipSync(readFileSync(file)).length / 1024;
}

if (!existsSync(MANIFEST)) {
  console.error(
    "dist/.vite/manifest.json not found. Run `just fe-build` before checking bundle size.",
  );
  process.exit(1);
}

const sizes = Object.fromEntries(
  readdirSync(join(DIST_DIR, "assets"))
    .filter((name) => name.endsWith(".js"))
    .map((name) => [`assets/${name}`, gzipKb(join(DIST_DIR, "assets", name))]),
);

const { rows, problems } = measure({
  manifest: JSON.parse(readFileSync(MANIFEST, "utf8")),
  sizes,
  kernel: existsSync(KERNEL) ? gzipKb(KERNEL) : null,
});

console.log("Gzipped KB; a page includes the startup chunks.\n");
for (const { label, size, limit } of rows) {
  console.log(
    `  ${(size > limit ? "OVER LIMIT" : "ok").padEnd(10)} ` +
      `${size.toFixed(1).padStart(8)} of ${String(limit).padStart(4)}  ${label}`,
  );
}

if (problems.length > 0) {
  console.error("\nBundle size check failed:");
  for (const problem of problems) console.error(`  - ${problem}`);
  process.exit(1);
}

console.log("\nBundle size check passed.");
