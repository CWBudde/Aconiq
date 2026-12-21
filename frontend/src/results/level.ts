/**
 * Whether a receiver value is a level, or the silence sentinel a standard
 * writes where a receiver has no contribution.
 *
 * A receiver table carries finite numbers only, so "no acoustic energy here"
 * cannot be written as `-Infinity` or left out: every standard writes -999 dB
 * instead (`acoustics.SilenceDB`, and the module-local `silenceDB` copies in
 * `rls19/road`, `schall03`, `cnossos/*`, `bub/*`). A Schall 03 yard run writes
 * it for every Strecke or Rangier share that does not reach a receiver, and
 * any standard writes it for a silent total. Read as a number it is a level
 * nobody computed: the bottom of every colour ramp, the minimum of every
 * summary and the first row of every ascending sort.
 *
 * The rule is the backend's own, not a comparison against -999: the energetic
 * sum reads any value at or below `acoustics.SilenceThresholdDB` as silence,
 * so that a sentinel attenuated on its way through a path is still silence.
 * This module is the one place the frontend spells that number.
 *
 * A record that does not carry an indicator at all reads the same way: no
 * level, not 0 dB. The results table prints it as the missing-value dash,
 * sorts it last and leaves it out of the summary cards, exactly as it does a
 * silent value, so the two can never be told apart by a different rule.
 */

/**
 * `acoustics.SilenceThresholdDB`: a value at or below it is silence, not a
 * level. Inclusive, as it is in Go.
 */
export const SILENCE_THRESHOLD_DB = -900;

/**
 * True for a value that is a computed level: finite and above the silence
 * threshold. A missing, non-finite or silent value is not one.
 */
export function isComputedLevel(value: number | undefined): value is number {
  return (
    value !== undefined &&
    Number.isFinite(value) &&
    value > SILENCE_THRESHOLD_DB
  );
}
