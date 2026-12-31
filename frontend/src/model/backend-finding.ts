import type {
  FacadeMovedParams,
  IssueContent,
  NoIssueParams,
  ValidationCode,
  ValidationIssueParams,
} from "./types";
import { validationIssueText } from "./validation-message";

/**
 * A finding of the Go validator as it arrives: with the workspace's report,
 * from a refused save, or in the facade elevation.
 */
export interface BackendFinding {
  code: string;
  params?: Record<string, string | number | boolean>;
}

/** A finding in the reader's language. */
export interface FindingText {
  text: string;
  /**
   * What the Go code says is wrong, in its own English: a coordinate parser's
   * or a facade key's refusal, which nothing enumerates or translates. It is
   * shown below the sentence, marked as English.
   */
  reason?: string;
}

/**
 * Reads a finding's params by their wire names and remembers whether one was
 * missing or of the wrong type, so that the finding as a whole is given up
 * rather than worded with a hole in it.
 */
class ParamReader {
  complete = true;
  reason: string | undefined;

  constructor(
    private readonly params: Readonly<
      Record<string, string | number | boolean>
    >,
  ) {}

  has(name: string): boolean {
    return Object.hasOwn(this.params, name);
  }

  text(name: string): string {
    const value = this.has(name) ? this.params[name] : undefined;
    if (typeof value === "string") return value;
    this.complete = false;
    return "";
  }

  number(name: string): number {
    const value = this.has(name) ? this.params[name] : undefined;
    if (typeof value === "number") return value;
    this.complete = false;
    return 0;
  }

  /** Requires the English reason, which travels beside the sentence. */
  takeReason(): void {
    this.reason = this.text("reason");
  }
}

const nothing = (): NoIssueParams => ({});

const coordinates = (r: ParamReader) => {
  r.takeReason();
  return { geometry: r.text("geometry") };
};

const malformedField = (r: ParamReader) => {
  r.takeReason();
  return { field: r.text("field") };
};

const namedField = (r: ParamReader) => ({ field: r.text("field") });

const skippedCheck = (r: ParamReader) => ({
  points: r.number("points"),
  limit: r.number("limit"),
});

const facadeMoved = (r: ParamReader): FacadeMovedParams => {
  const key = {
    buildingRef: r.text("building_ref"),
    part: r.number("part"),
    ring: r.number("ring"),
    edge: r.number("edge"),
  };
  if (r.has("reason")) {
    r.takeReason();
    return { ...key, unchecked: true };
  }
  if (r.has("tolerance_m")) {
    return {
      ...key,
      fromOffsetM: r.number("from_offset_m"),
      toOffsetM: r.number("to_offset_m"),
      toleranceM: r.number("tolerance_m"),
    };
  }
  return { ...key, noEdge: true };
};

/**
 * Every code the Go validator produces, and its params under the names the
 * sentences use: the one place the API's snake_case becomes the frontend's
 * camelCase. `backend-finding.test.ts` reads the fixtures the Go packages
 * write and fails for a code missing here or a value the Go code does not
 * send.
 */
const READERS: {
  [Code in ValidationCode]: (r: ParamReader) => ValidationIssueParams[Code];
} = {
  "model.empty": nothing,
  "model.calc_area.duplicate": (r) => ({ firstId: r.text("first_id") }),
  "feature.id.required": (r) => ({ index: r.number("index") }),
  "feature.id.duplicate": nothing,
  "feature.kind.invalid": (r) => ({ expected: r.text("expected") }),

  "source.type.required": nothing,
  "source.type.invalid": nothing,
  "source.geometry.mismatch": (r) => ({
    geometry: r.text("geometry"),
    sourceType: r.text("source_type"),
  }),
  "source.review.invalid": malformedField,
  "source.lanes.ignored": nothing,

  "building.height.required": nothing,
  "building.height.invalid": nothing,
  "building.geometry.invalid": nothing,
  "barrier.height.required": nothing,
  "barrier.height.invalid": nothing,
  "barrier.geometry.invalid": nothing,
  "receiver.height.required": nothing,
  "receiver.height.invalid": nothing,
  "receiver.geometry.invalid": nothing,
  "groundzone.factor.required": nothing,
  "groundzone.factor.invalid": nothing,
  "groundzone.geometry.invalid": nothing,
  "calcarea.geometry.invalid": nothing,

  "geometry.type.unsupported": (r) => ({ geometry: r.text("geometry") }),
  "geometry.point.invalid": coordinates,
  "geometry.multipoint.invalid": coordinates,
  "geometry.linestring.invalid": coordinates,
  "geometry.multilinestring.invalid": coordinates,
  "geometry.polygon.invalid": coordinates,
  "geometry.multipolygon.invalid": coordinates,
  "geometry.linestring.self_intersection": nothing,
  "geometry.multilinestring.self_intersection": nothing,
  "geometry.polygon.self_intersection": (r) => ({ ring: r.number("ring") }),
  "geometry.multipolygon.self_intersection": (r) => ({
    polygon: r.number("polygon"),
    ring: r.number("ring"),
  }),
  "geometry.linestring.self_intersection.skipped": skippedCheck,
  "geometry.multilinestring.self_intersection.skipped": skippedCheck,
  "geometry.polygon.self_intersection.skipped": skippedCheck,
  "geometry.multipolygon.self_intersection.skipped": skippedCheck,

  "crs.no_coordinates": nothing,
  "crs.missing": nothing,
  "crs.range.mismatch": (r) => ({
    crs: r.text("crs"),
    minX: r.number("min_x"),
    maxX: r.number("max_x"),
    minY: r.number("min_y"),
    maxY: r.number("max_y"),
  }),
  "crs.possible_mismatch": (r) => ({ crs: r.text("crs") }),

  "receiver.facade.invalid": malformedField,
  "receiver.facade.unresolved": (r) => ({
    buildingRef: r.text("building_ref"),
  }),
  "receiver.facade.moved": facadeMoved,

  "window.invalid": malformedField,
  "window.geometry.invalid": nothing,
  "window.facade.unresolved": (r) => ({ buildingRef: r.text("building_ref") }),
  "window.facade.moved": facadeMoved,
  "window.frame.outside": (r) => ({
    uM: r.number("u_m"),
    widthM: r.number("width_m"),
    facadeLengthM: r.number("facade_length_m"),
  }),
  "window.frame.above_building": (r) => ({
    headM: r.number("head_m"),
    buildingHeightM: r.number("building_height_m"),
  }),

  "building.levels.disagrees": (r) =>
    r.has("rows")
      ? { rows: r.number("rows"), levels: r.number("levels") }
      : {
          heightM: r.number("height_m"),
          levels: r.number("levels"),
          storeyHeightM: r.number("storey_height_m"),
          minStoreyHeightM: r.number("min_storey_height_m"),
          maxStoreyHeightM: r.number("max_storey_height_m"),
        },
  "facade.windows.no_candidate": nothing,

  "source.rls19.surface_type.invalid": (r) => ({ value: r.text("value") }),
  "source.rls19.junction_type.invalid": (r) => ({ value: r.text("value") }),
  "source.rls19.gradient.invalid": (r) => ({
    min: r.number("min"),
    max: r.number("max"),
  }),
  "source.rls19.junction_distance.invalid": nothing,
  "source.rls19.road_speed.invalid": nothing,
  "source.rls19.speed.invalid": namedField,
  "source.rls19.traffic.invalid": namedField,
  "source.rls19.number.invalid": (r) => ({
    field: r.text("field"),
    value: r.text("value"),
  }),
  "source.rls19.value.invalid": (r) => ({
    field: r.text("field"),
    value: r.text("value"),
    expected: r.text("expected"),
  }),
  "source.rls19.heights.partial": nothing,
  "source.rls19.heights.count": (r) => ({
    heights: r.number("heights"),
    vertices: r.number("vertices"),
  }),
  "source.rls19.reflection_surcharge.unread": nothing,
  "source.rls19.review_required": nothing,
  "source.rls19.parking.geometry.multipart": (r) => ({
    parts: r.number("parts"),
    field: r.text("field"),
  }),
  "source.rls19.parking.num_spaces.missing": namedField,
  "source.rls19.parking.num_spaces.invalid": namedField,
  "source.rls19.parking.parking_type.missing": (r) => ({
    field: r.text("field"),
    expected: r.text("expected"),
  }),
  "source.rls19.parking.parking_type.invalid": (r) => ({
    value: r.text("value"),
  }),
  "source.rls19.parking.facility_type.invalid": (r) => ({
    field: r.text("field"),
    value: r.text("value"),
    expected: r.text("expected"),
  }),
  "source.rls19.parking.movements.missing": (r) => ({
    field: r.text("field"),
    facilityField: r.text("facility_field"),
  }),
  "source.rls19.parking.movements.invalid": namedField,
};

/** The codes this file can read. For the test that holds them to the Go code. */
export const BACKEND_FINDING_CODES: readonly string[] = Object.keys(READERS);

function isValidationCode(code: string): code is ValidationCode {
  return Object.hasOwn(READERS, code);
}

/**
 * A Go validator's finding in the reader's language, or `null` when the
 * catalogue has no sentence for its code or a value the sentence needs is
 * missing or of the wrong type. What to show then is the caller's: a list of
 * findings has the English message ({@link findingText}), and the facade
 * elevation names the finding without it.
 */
export function backendFindingText(
  finding: BackendFinding,
): FindingText | null {
  const { code } = finding;
  if (!isValidationCode(code)) return null;

  const reader = new ParamReader(finding.params ?? {});
  // The table pairs each code with its own parameters, which TypeScript
  // cannot carry through a lookup by a union of codes.
  const content = { code, params: READERS[code](reader) } as IssueContent;
  if (!reader.complete) return null;

  const text = validationIssueText(content);
  return reader.reason === undefined
    ? { text }
    : { text, reason: reader.reason };
}

/**
 * What a list of findings shows for one: its sentence, or the validator's own
 * English message where the catalogue has none, because a finding that refuses
 * a save or a run must not disappear.
 */
export function findingText(
  finding: BackendFinding & { message: string },
): FindingText & { english: boolean } {
  const worded = backendFindingText(finding);
  return worded === null
    ? { text: finding.message, english: true }
    : { ...worded, english: false };
}
