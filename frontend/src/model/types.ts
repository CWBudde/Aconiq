/** Feature kind — matches Go backend's normalized model */
export type FeatureKind =
  | "source"
  | "building"
  | "barrier"
  | "ground-zone"
  | "window";

/** Source geometry subtype */
export type SourceType = "point" | "line" | "area";

/** GeoJSON geometry types we support */
export type GeometryType =
  | "Point"
  | "MultiPoint"
  | "LineString"
  | "MultiLineString"
  | "Polygon"
  | "MultiPolygon";

/** A position is [lng, lat] or [x, y] */
export type Position = [number, number];

/** GeoJSON geometry object */
export interface Geometry {
  type: GeometryType;
  coordinates: Position | Position[] | Position[][] | Position[][][];
}

/** A normalized model feature (mirrors Go Feature struct) */
export interface ModelFeature {
  id: string;
  kind: FeatureKind;
  sourceType?: SourceType;
  heightM?: number;
  properties?: Record<string, unknown>;
  geometry: Geometry;
}

/** Validation issue severity */
export type IssueSeverity = "error" | "warning";

/** A finding that interpolates nothing. */
export type NoIssueParams = Record<string, never>;

/** A check that was not run because the geometry exceeded its cost bound. */
export type SkippedCheckParams = { points: number; limit: number };

/**
 * Every finding `validate.ts` can produce, and the values its sentence needs.
 *
 * This map is the vocabulary. A finding is a code plus parameters and carries
 * no prose, because prose is a locale's business: `validation-message.ts`
 * turns the pair into a sentence and is the only place that knows any. The map
 * is what makes both halves total — a code missing from here cannot be pushed,
 * and a code missing from the renderer's `switch` is a compile error.
 *
 * The parameter values are deliberately narrow. A name the user must type back
 * — a property key like `traffic_day_lkw1`, an enum member like `asphalt` — is
 * carried raw and rendered raw, which is the rule Phase C settled for parameter
 * labels: the raw name stays on screen because it is what `--param` takes.
 * Nothing here is a number the reader would expect formatted for their locale;
 * `parts` is a count of polygon rings in a refusal, not a measurement.
 */
/**
 * Which ring of an outline crosses itself, counted from 0 as GeoJSON does:
 * ring 0 is the outline, the others are its holes, and `polygon` is the part
 * of a MultiPolygon. The Go validator sends them; `validate.ts` reports the
 * feature alone.
 */
export interface CrossedRingParams {
  polygon?: number;
  ring?: number;
}

export interface ValidationIssueParams {
  "model.empty": NoIssueParams;

  "feature.id.duplicate": NoIssueParams;
  "receiver.id.duplicate": NoIssueParams;

  "source.type.required": NoIssueParams;
  "source.geometry.mismatch": { geometry: string; sourceType: string };

  "building.height.required": NoIssueParams;
  "building.height.invalid": NoIssueParams;
  "building.geometry.invalid": NoIssueParams;

  "barrier.height.required": NoIssueParams;
  "barrier.height.invalid": NoIssueParams;
  "barrier.geometry.invalid": NoIssueParams;

  "groundzone.factor.required": NoIssueParams;
  "groundzone.factor.invalid": NoIssueParams;
  "groundzone.geometry.invalid": NoIssueParams;

  "receiver.coordinates.invalid": NoIssueParams;
  "receiver.height.invalid": NoIssueParams;

  /*
   * A window's own properties, mirroring `modelgeojson`'s `window.invalid`
   * and `window.geometry.invalid`. `field` is the property that is missing or
   * malformed (`id`, `facade`, `window`, `sensitive`, `review_status`,
   * `evidence`),
   * one finding per property as the backend reports them.
   */
  "window.invalid": { field: string };
  "window.geometry.invalid": NoIssueParams;

  /*
   * A source's review fields (`review_status`, `evidence`), which a source
   * mapped from imagery carries, mirroring `modelgeojson`'s
   * `source.review.invalid`: `field` names the malformed one.
   */
  "source.review.invalid": { field: string };

  /*
   * Self-intersection, mirroring `modelgeojson.checkSelfIntersection` — the
   * spellings are the backend's, deliberately, because two lists that mean the
   * same thing and say it differently are how this drifted in the first place.
   *
   * They exist here because the backend's existed without them: the save
   * refused a model the preview had called clean, and the reader found out one
   * screen later with nothing earlier to explain it.
   *
   * The severities are the backend's too. A ring's winding is read — by
   * point-in-polygon and by the screening crossing counts — so a footprint
   * that crosses itself has no reliable inside and the model is refused. A
   * line's winding is read by nothing, and a road drawn as one way that
   * touches itself is a roundabout, so it is reported and kept.
   *
   * The `.skipped` pair reports the cost bound rather than an answer: above
   * `SELF_INTERSECTION_POINT_LIMIT` the quadratic walk is not attempted, and
   * saying so beats both hanging and a silent pass. `points` and `limit` are
   * vertex counts, not measurements.
   */
  "geometry.linestring.self_intersection": NoIssueParams;
  "geometry.multilinestring.self_intersection": NoIssueParams;
  "geometry.polygon.self_intersection": CrossedRingParams;
  "geometry.multipolygon.self_intersection": CrossedRingParams;

  "geometry.linestring.self_intersection.skipped": SkippedCheckParams;
  "geometry.multilinestring.self_intersection.skipped": SkippedCheckParams;
  "geometry.polygon.self_intersection.skipped": SkippedCheckParams;
  "geometry.multipolygon.self_intersection.skipped": SkippedCheckParams;

  "source.rls19.surface_type.invalid": { value: string };
  "source.rls19.junction_type.invalid": { value: string };
  "source.rls19.gradient.invalid": { min: number; max: number };
  "source.rls19.junction_distance.invalid": NoIssueParams;
  "source.rls19.reflection_surcharge.invalid": NoIssueParams;
  "source.rls19.road_speed.invalid": NoIssueParams;
  "source.rls19.speed.invalid": { field: string };
  "source.rls19.traffic.invalid": { field: string };
  "source.rls19.review_required": NoIssueParams;

  "source.rls19.parking.geometry.multipart": { parts: number; field: string };
  "source.rls19.parking.num_spaces.missing": { field: string };
  "source.rls19.parking.num_spaces.invalid": { field: string };
  "source.rls19.parking.parking_type.missing": {
    field: string;
    expected: string;
  };
  "source.rls19.parking.parking_type.invalid": { value: string };
  "source.rls19.parking.facility_type.invalid": {
    field: string;
    value: string;
    expected: string;
  };
  "source.rls19.parking.movements.missing": {
    field: string;
    facilityField: string;
  };
  "source.rls19.parking.movements.invalid": { field: string };
}

/** A finding wrapping coordinates the Go parser could not read. */
export type CoordinatesIssueParams = { geometry: string };

/** The facade a key names, by its building and canonical indices. */
export type FacadeKeyParams = {
  buildingRef: string;
  part: number;
  ring: number;
  edge: number;
};

/**
 * How a facade key no longer agrees with its building, in the three ways the
 * Go validator tells apart: the edge is elsewhere, by these distances; the key
 * could not be checked, for a `reason` that travels beside the finding; or it
 * names no edge.
 */
export type FacadeMovedParams = FacadeKeyParams &
  (
    | { fromOffsetM: number; toOffsetM: number; toleranceM: number }
    | { unchecked: true }
    | { noEdge: true }
  );

/**
 * The findings only the Go validator produces, and the values their sentences
 * take: rules `validate.ts` has no part in, because the answer needs the
 * canonical footprint in the metric frame, the raw GeoJSON, or the project's
 * CRS. They reach the reader with a refused save and in the facade elevation,
 * through `backend-finding.ts`, which is where a finding's snake_case `params`
 * become these.
 *
 * A code both validators produce stands in `ValidationIssueParams` alone and
 * has one sentence. `backend-finding.test.ts` holds both lists to the codes
 * and values the Go package's own fixture records.
 */
export interface BackendIssueParams {
  "feature.id.required": { index: number };
  "feature.kind.invalid": { expected: string };
  "model.calc_area.duplicate": { firstId: string };

  "source.type.invalid": NoIssueParams;
  "source.lanes.ignored": NoIssueParams;

  "receiver.height.required": NoIssueParams;
  "receiver.geometry.invalid": NoIssueParams;
  "calcarea.geometry.invalid": NoIssueParams;

  "geometry.type.unsupported": { geometry: string };
  "geometry.point.invalid": CoordinatesIssueParams;
  "geometry.multipoint.invalid": CoordinatesIssueParams;
  "geometry.linestring.invalid": CoordinatesIssueParams;
  "geometry.multilinestring.invalid": CoordinatesIssueParams;
  "geometry.polygon.invalid": CoordinatesIssueParams;
  "geometry.multipolygon.invalid": CoordinatesIssueParams;

  "crs.no_coordinates": NoIssueParams;
  "crs.missing": NoIssueParams;
  "crs.range.mismatch": {
    crs: string;
    minX: number;
    maxX: number;
    minY: number;
    maxY: number;
  };
  "crs.possible_mismatch": { crs: string };

  "receiver.facade.invalid": { field: string };
  "receiver.facade.unresolved": { buildingRef: string };
  "receiver.facade.moved": FacadeMovedParams;

  /*
   * The warnings that measure a window against its building. Browser mode
   * meets them through the kernel's facade elevation.
   */
  "window.facade.unresolved": { buildingRef: string };
  "window.facade.moved": FacadeMovedParams;
  "window.frame.outside": { uM: number; widthM: number; facadeLengthM: number };
  "window.frame.above_building": { headM: number; buildingHeightM: number };

  /*
   * The review flags that cross-check a building's windows against its
   * geometry (P18 D3): a storey count its height or its windows disagree
   * with, and windows on a facade a neighbour stands against from end to end.
   * Warnings that never refuse.
   */
  "building.levels.disagrees":
    | {
        heightM: number;
        levels: number;
        storeyHeightM: number;
        minStoreyHeightM: number;
        maxStoreyHeightM: number;
      }
    | { rows: number; levels: number };
  "facade.windows.no_candidate": NoIssueParams;
}

/** The codes `ValidationIssueParams` declares, as a type. */
export type ValidationCode = keyof ValidationIssueParams;

/**
 * A single validation finding.
 *
 * A union over the codes rather than one shape with a loose `params` bag, so
 * that a construction site naming the wrong parameter — or forgetting one —
 * does not compile. `params` is always present; a finding that interpolates
 * nothing carries `{}`.
 */
export type ValidationIssue = {
  [Code in ValidationCode]: {
    level: IssueSeverity;
    code: Code;
    featureId: string;
    params: ValidationIssueParams[Code];
  };
}[ValidationCode];

/** The codes only the Go validator produces, as a type. */
export type BackendIssueCode = keyof BackendIssueParams;

/**
 * What a finding's sentence is made of, whichever validator produced it: a
 * code and its parameters. A `ValidationIssue` is one.
 */
export type IssueContent =
  | ValidationIssue
  | {
      [Code in ValidationCode]: {
        code: Code;
        params: ValidationIssueParams[Code];
      };
    }[ValidationCode]
  | {
      [Code in BackendIssueCode]: {
        code: Code;
        params: BackendIssueParams[Code];
      };
    }[BackendIssueCode];

/** Full validation report */
export interface ValidationReport {
  valid: boolean;
  errors: ValidationIssue[];
  warnings: ValidationIssue[];
  checkedAt: string;
}

/** GeoJSON FeatureCollection for import/export */
export interface GeoJSONFeatureCollection {
  type: "FeatureCollection";
  features: GeoJSONFeature[];
  crs?: Record<string, unknown>;
}

export interface GeoJSONFeature {
  type: "Feature";
  id?: string | number;
  properties: Record<string, unknown>;
  geometry: {
    type: string;
    coordinates: unknown;
  };
}

/** Create a new feature ID */
export function createFeatureId(): string {
  return crypto.randomUUID();
}

/** Check if a geometry type is compatible with a source type */
export function isGeometryCompatible(
  geometryType: GeometryType,
  sourceType: SourceType,
): boolean {
  switch (sourceType) {
    case "point":
      return geometryType === "Point" || geometryType === "MultiPoint";
    case "line":
      return (
        geometryType === "LineString" || geometryType === "MultiLineString"
      );
    case "area":
      return geometryType === "Polygon" || geometryType === "MultiPolygon";
  }
}

/** An explicit receiver point for noise calculation */
export interface ModelReceiver {
  id: string;
  heightM: number;
  /**
   * The properties the receiver arrived with, kept the way {@link ModelFeature}
   * keeps a feature's.
   *
   * A receiver is not only a point: `docs/geojson-schema-v1.md` gives it
   * `bimschv16_area_category`, and `assessment/bimschv16` refuses to assess a
   * receiver that carries none. Holding id, height and geometry alone meant an
   * import read the category and dropped it, and the next save wrote a receiver
   * the assessment then skipped as missing its area category.
   */
  properties?: Record<string, unknown>;
  geometry: { type: "Point"; coordinates: Position };
}

/**
 * The height the UI gives a receiver when nothing else says. It is the new
 * feature dialog's fallback, and it is also what the model normalizer defaults
 * a receiver to when a file carries no usable `height_m` — dropping a receiver
 * someone placed on the map over a missing property is the worse answer.
 */
export const DEFAULT_RECEIVER_HEIGHT_M = 4;

/** Create a new receiver ID */
export function createReceiverId(): string {
  return crypto.randomUUID();
}

/** Calculation area polygon that constrains the receiver grid extent */
export interface CalcArea {
  /**
   * The id the project already stores for this area, when it has one.
   *
   * Absent for an area the user just drew — `to-geojson.ts` mints a stable one
   * at emit time. Present for one read back out of the project, so that saving
   * a hydrated model does not rename a feature the project already named.
   */
  id?: string;
  /**
   * The properties the area arrived with, kept the way {@link ModelFeature}
   * and {@link ModelReceiver} keep theirs.
   *
   * An area is more than its outline to whatever wrote it. `aconiq import
   * --soundplan` puts `soundplan_base_elevation_m` here, read off the first
   * vertex of the bundle's `CalcArea.geo`; holding id and geometry alone meant
   * the first save from the map wrote an area without it, silently and with no
   * recovery short of re-importing.
   */
  properties?: Record<string, unknown>;
  geometry: { type: "Polygon"; coordinates: Position[][] };
}
