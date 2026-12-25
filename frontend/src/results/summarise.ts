/**
 * The min/max/mean the receiver table prints above itself, counted in one pass.
 *
 * The obvious spelling — `Math.min(...records.map(…))` — is not merely slow, it
 * is a hard ceiling. A spread call places one argument per stack slot, so past
 * roughly 125 000 elements V8 answers `RangeError: Maximum call stack size
 * exceeded` and the whole tab renders its error state instead of a table. The
 * auto receiver grid is capped at 250 000 (`standards/modules/options.go`) and the browser
 * kernel's own grid builder is capped at nothing at all, so that ceiling sits
 * well inside the range this app is expected to produce.
 *
 * One loop over the records, with the accumulators held per indicator, has no
 * argument list and therefore no ceiling.
 */

import { isComputedLevel } from "./level";

/** The part of a receiver record a summary reads. */
export interface SummarisableRecord {
  values: Record<string, number>;
}

/** One card's worth of numbers. */
export interface IndicatorSummary {
  ind: string;
  min: number;
  max: number;
  mean: number;
}

/**
 * Summarise each indicator across every record, in the order the indicators
 * are given.
 *
 * A value that is no level is left out, by the one rule in `level.ts` the
 * table cells and the sort comparator apply too — the three have to agree, or
 * a card describes a column the user cannot see. That is a silent receiver,
 * the -999 dB sentinel a standard writes where nothing reaches it: counted, it
 * would be every such column's minimum and drag the mean hundreds of decibels
 * down. It is equally a record that does not carry the indicator: read as 0,
 * it would be a 0 dB minimum nobody computed and a mean pulled down with it.
 * An indicator with no level at any receiver has no figures at all: its min,
 * max and mean are NaN, which the level formatter prints as the missing-value
 * dash.
 *
 * An empty table gives every indicator a zeroed card rather than no card, so
 * the row of cards keeps its shape while a filter is being typed.
 *
 * The mean is a plain left-to-right sum, as it was before: these are display
 * figures for one screen, not a normative reduction, and a compensated sum
 * here would change the digits shown without changing what they say.
 */
export function summariseIndicators(
  records: readonly SummarisableRecord[],
  indicators: readonly string[],
): IndicatorSummary[] {
  const acc = indicators.map((ind) => ({
    ind,
    min: Number.POSITIVE_INFINITY,
    max: Number.NEGATIVE_INFINITY,
    sum: 0,
    count: 0,
  }));

  for (const record of records) {
    for (const a of acc) {
      const value = record.values[a.ind];
      if (!isComputedLevel(value)) continue;
      if (value < a.min) a.min = value;
      if (value > a.max) a.max = value;
      a.sum += value;
      a.count += 1;
    }
  }

  return acc.map(({ ind, min, max, sum, count }) => {
    if (records.length === 0) return { ind, min: 0, max: 0, mean: 0 };
    if (count === 0) {
      return { ind, min: Number.NaN, max: Number.NaN, mean: Number.NaN };
    }
    return { ind, min, max, mean: sum / count };
  });
}
