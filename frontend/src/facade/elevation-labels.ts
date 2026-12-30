import { m } from "@/i18n/messages";
import { backendFindingText, type FindingText } from "@/model/backend-finding";
import { formatNumber } from "@/ui/format";
import type {
  ElevationFinding,
  ElevationWindow,
  FacadeElevation,
  FacadeElevationResponse,
} from "@/wasm/types";

/** A window's frame in words, for its tooltip and its accessible name. */
export function windowLabel(w: ElevationWindow): string {
  return m.label_window_frame({
    id: w.id,
    width: formatNumber(w.window.width_m, 2),
    height: formatNumber(w.window.height_m, 2),
    sill: formatNumber(w.window.sill_z_m, 2),
    u: formatNumber(w.window.u_m, 2),
  });
}

/**
 * A window's finding in the reader's language, through the one catalogue every
 * other finding on screen is worded by. A code the catalogue has no sentence
 * for, or a finding whose values did not arrive, reads as a plain finding; the
 * code shown beside it names it. Its English message is never shown in the
 * sentence's place: it would be English under a German heading. The `reason`
 * a finding carries is a detail below the sentence, marked as English.
 */
export function findingText(finding: ElevationFinding): FindingText {
  return (
    backendFindingText(finding) ?? { text: m.msg_facade_finding_unnamed() }
  );
}

/** A facade as the picker names it: its number, the way it faces, its length. */
export function facadeOptionLabel(f: FacadeElevation, n: number): string {
  const values = {
    n,
    facing: compassLabel(f.facing_deg),
    length: formatNumber(f.length_m),
  };
  return f.courtyard
    ? m.label_facade_option_courtyard(values)
    : m.label_facade_option(values);
}

/**
 * What the hatching on a facade means, and where it is: each party wall's
 * stretch in metres along the facade, as the Go code measured it.
 */
export function partyWallsLabel(f: FacadeElevation): string {
  return m.msg_facade_party_walls({
    stretches: f.party_walls
      .map((s) => `${formatNumber(s.from_um, 2)}–${formatNumber(s.to_um, 2)}`)
      .join(", "),
  });
}

/**
 * The eighth of the compass a bearing (degrees from grid north) falls in. It
 * only names the bearing the Go code measured; it measures nothing.
 */
export function compassLabel(facingDeg: number): string {
  switch (Math.round(facingDeg / 45) % 8) {
    case 1:
      return m.label_compass_ne();
    case 2:
      return m.label_compass_e();
    case 3:
      return m.label_compass_se();
    case 4:
      return m.label_compass_s();
    case 5:
      return m.label_compass_sw();
    case 6:
      return m.label_compass_w();
    case 7:
      return m.label_compass_nw();
    default:
      return m.label_compass_n();
  }
}

export function slabSourceLabel(
  source: FacadeElevationResponse["slab_height_source"],
): string {
  switch (source) {
    case "measured":
      return m.label_slab_source_measured();
    case "levels":
      return m.label_slab_source_levels();
    case "assumed":
      return m.label_slab_source_assumed();
  }
}

export function reviewLabel(status: ElevationWindow["review_status"]): string {
  switch (status) {
    case "proposed":
      return m.label_review_proposed();
    case "confirmed":
      return m.label_review_confirmed();
    case "rejected":
      return m.label_review_rejected();
  }
}
