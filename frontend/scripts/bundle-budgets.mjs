/**
 * What a build may weigh, and how a build is measured against it.
 *
 * Every figure is **gzipped** KB, which is what a browser downloads. Raw size
 * measures the wrong thing: maplibre-gl minifies poorly and compresses well.
 *
 * ## Why the limits are per page
 *
 * The sum of all chunks is a number no visitor downloads, because every page
 * and the large dialogs load on demand. Held to a tight sum, the check blocked
 * a feature however well it was split, and could not say which page had grown.
 * So a page is measured by the chunks its first visit fetches: the startup
 * chunks plus everything the page imports statically, each file once. What it
 * loads later (a dialog behind `lazy()`) is not part of it.
 *
 * ## Raising a limit
 *
 * Each limit leaves room above the build it was set on (2026-12-30, sizes in the
 * comments below), at least 10 %. First look for something to load on demand, which now
 * helps; if the page really needs the code, raise its limit in the same pull
 * request and say why.
 */
export const LIMITS = {
  /** The entry and what it imports statically: every page pays it. (195) */
  startup: 225,
  /**
   * A first visit to each page, startup included. The keys are the names of the
   * chunks `src/routes.tsx` loads with `lazy()`. A page missing here fails the
   * check, and so does a name here that is no page any more: a page imported
   * statically by mistake would otherwise just vanish from the report.
   */
  pages: {
    map: 620, // the model page: maplibre-gl and terra-draw (561)
    import: 280, // (219)
    run: 280, // (242)
    results: 280, // (233)
    export: 280, // (216)
    settings: 280, // (216)
    project: 280, // (203)
    "not-found": 280, // (197)
  },
  /** Any single JavaScript file. (338, the map chunk) */
  file: 400,
  /** All JavaScript together, a backstop for what no page limit sees. (650) */
  total: 800,
  /**
   * `aconiq.wasm`, which both modes load to check the model. (1767) A Go
   * upgrade alone can move it: Go 1.27 builds the same code to 2016.
   */
  kernel: 2200,
};

/** The manifest keys of `key` and everything it imports statically. */
function staticImports(manifest, key, seen = new Set()) {
  if (seen.has(key)) return seen;
  const chunk = manifest[key];
  if (chunk === undefined) {
    throw new Error(`the manifest names no chunk "${key}"`);
  }
  seen.add(key);
  for (const next of chunk.imports ?? []) staticImports(manifest, next, seen);
  return seen;
}

/**
 * Measures a build against its limits.
 *
 * @param {object} build
 * @param {Record<string, {file: string, name?: string, isEntry?: boolean, imports?: string[], dynamicImports?: string[]}>} build.manifest
 *   Vite's `.vite/manifest.json`.
 * @param {Record<string, number>} build.sizes gzipped KB of every JavaScript
 *   file, keyed as the manifest's `file`. The Worker is in here and not in the
 *   manifest, so it counts towards the total only.
 * @param {number | null} build.kernel gzipped KB of the kernel, null if the
 *   build has none.
 * @param {typeof LIMITS} limits
 * @returns {{rows: {label: string, size: number, limit: number}[], problems: string[]}}
 */
export function measure({ manifest, sizes, kernel }, limits = LIMITS) {
  const entries = Object.keys(manifest).filter((k) => manifest[k].isEntry);
  if (entries.length !== 1) {
    throw new Error(
      `expected one entry in the manifest, got ${String(entries.length)}`,
    );
  }
  const [entry] = entries;

  const weigh = (keys) => {
    let sum = 0;
    for (const file of new Set([...keys].map((k) => manifest[k].file))) {
      if (sizes[file] === undefined) {
        throw new Error(`${file} is in the manifest and not in the build`);
      }
      sum += sizes[file];
    }
    return sum;
  };

  const problems = [];
  const startup = staticImports(manifest, entry);
  const rows = [
    { label: "startup", size: weigh(startup), limit: limits.startup },
  ];

  const lazyFromStartup = new Set(
    [...startup].flatMap((k) => manifest[k].dynamicImports ?? []),
  );
  const found = new Set();
  for (const key of lazyFromStartup) {
    const name = manifest[key]?.name ?? key;
    found.add(name);
    const limit = Object.hasOwn(limits.pages, name)
      ? limits.pages[name]
      : undefined;
    if (limit === undefined) {
      problems.push(
        `page "${name}" has no limit; add it to LIMITS.pages in scripts/bundle-budgets.mjs`,
      );
      continue;
    }
    const keys = new Set([...startup, ...staticImports(manifest, key)]);
    rows.push({ label: `page ${name}`, size: weigh(keys), limit });
  }
  for (const name of Object.keys(limits.pages)) {
    if (!found.has(name)) {
      problems.push(
        `page "${name}" has a limit but is not loaded on demand; ` +
          "it was removed, renamed or imported statically",
      );
    }
  }

  const files = Object.entries(sizes);
  if (files.length === 0) throw new Error("the build has no JavaScript");
  const [largest, largestSize] = files.reduce((a, b) => (b[1] > a[1] ? b : a));
  rows.push(
    { label: `largest file ${largest}`, size: largestSize, limit: limits.file },
    {
      label: "all JavaScript",
      size: files.reduce((sum, [, size]) => sum + size, 0),
      limit: limits.total,
    },
  );

  if (kernel === null) {
    problems.push("the build has no aconiq.wasm; run `just wasm-build`");
  } else {
    rows.push({ label: "WASM kernel", size: kernel, limit: limits.kernel });
  }

  for (const { label, size, limit } of rows) {
    if (size > limit) {
      problems.push(
        `${label} is ${size.toFixed(1)} KB, ` +
          `${(size - limit).toFixed(1)} KB over its limit of ${String(limit)} KB`,
      );
    }
  }
  return { rows, problems };
}
