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

/** Coordinates the Go parser could not read. */
export type CoordinatesIssueParams = { geometry: string };

/**
 * Which ring of an outline crosses itself, counted from 0 as GeoJSON does:
 * ring 0 is the outline, the others are its holes, and `polygon` is the part
 * of a MultiPolygon.
 */
export type CrossedRingParams = { ring: number; polygon?: number };

/** The facade a key names, by its building and canonical indices. */
export type FacadeKeyParams = {
  buildingRef: string;
  part: number;
  ring: number;
  edge: number;
};

/**
 * How a facade key no longer agrees with its building, in the three ways the
 * validator tells apart: the edge is elsewhere, by these distances; the key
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
 * Every finding the Go validator can produce, and the values its sentence
 * takes. The rules are `modelgeojson.Validate`'s and, for `source.rls19.*`,
 * `modelcheck`'s; nothing here decides one.
 *
 * This map is the vocabulary. A finding is a code plus parameters and carries
 * no translated prose: `validation-message.ts` turns the pair into a sentence
 * and is the only place that does, and `backend-finding.ts` reads a finding's
 * snake_case `params` into these. A code missing from either is a compile
 * error, and `backend-finding.test.ts` holds this list to the codes and values
 * the Go packages' own fixtures record.
 *
 * A name the user must type back — a property key like `traffic_day_lkw1`, an
 * enum member like `SMA` — is carried raw and rendered raw, because it is what
 * the model file and `--param` take.
 */
export interface ValidationIssueParams {
  "model.empty": NoIssueParams;
  "model.calc_area.duplicate": { firstId: string };

  "feature.id.required": { index: number };
  "feature.id.duplicate": NoIssueParams;
  "feature.kind.invalid": { expected: string };

  "source.type.required": NoIssueParams;
  "source.type.invalid": NoIssueParams;
  "source.geometry.mismatch": { geometry: string; sourceType: string };
  /** `field` is the malformed review field: `review_status` or `evidence`. */
  "source.review.invalid": { field: string };
  "source.lanes.ignored": NoIssueParams;

  "building.height.required": NoIssueParams;
  "building.height.invalid": NoIssueParams;
  "building.geometry.invalid": NoIssueParams;

  "barrier.height.required": NoIssueParams;
  "barrier.height.invalid": NoIssueParams;
  "barrier.geometry.invalid": NoIssueParams;

  "groundzone.factor.required": NoIssueParams;
  "groundzone.factor.invalid": NoIssueParams;
  "groundzone.geometry.invalid": NoIssueParams;

  "receiver.height.required": NoIssueParams;
  "receiver.height.invalid": NoIssueParams;
  "receiver.geometry.invalid": NoIssueParams;
  "calcarea.geometry.invalid": NoIssueParams;

  "geometry.type.unsupported": { geometry: string };
  "geometry.point.invalid": CoordinatesIssueParams;
  "geometry.multipoint.invalid": CoordinatesIssueParams;
  "geometry.linestring.invalid": CoordinatesIssueParams;
  "geometry.multilinestring.invalid": CoordinatesIssueParams;
  "geometry.polygon.invalid": CoordinatesIssueParams;
  "geometry.multipolygon.invalid": CoordinatesIssueParams;

  /*
   * A ring that crosses itself is an error and a line that does a warning: a
   * ring's winding is read by point-in-polygon and by the screening crossing
   * counts, a line's by nothing, and a road drawn as one way that touches
   * itself is a roundabout.
   */
  "geometry.linestring.self_intersection": NoIssueParams;
  "geometry.multilinestring.self_intersection": NoIssueParams;
  "geometry.polygon.self_intersection": CrossedRingParams;
  "geometry.multipolygon.self_intersection": CrossedRingParams;

  "geometry.linestring.self_intersection.skipped": SkippedCheckParams;
  "geometry.multilinestring.self_intersection.skipped": SkippedCheckParams;
  "geometry.polygon.self_intersection.skipped": SkippedCheckParams;
  "geometry.multipolygon.self_intersection.skipped": SkippedCheckParams;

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

  /** `field` is the missing or malformed property, one finding for each. */
  "window.invalid": { field: string };
  "window.geometry.invalid": NoIssueParams;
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

  /* The RLS-19 inputs of a road, which only the editor checks. */
  "source.rls19.surface_type.invalid": { value: string };
  "source.rls19.junction_type.invalid": { value: string };
  "source.rls19.gradient.invalid": { min: number; max: number };
  "source.rls19.junction_distance.invalid": NoIssueParams;
  "source.rls19.road_speed.invalid": NoIssueParams;
  "source.rls19.speed.invalid": { field: string };
  "source.rls19.traffic.invalid": { field: string };
  "source.rls19.number.invalid": { field: string; value: string };
  "source.rls19.value.invalid": {
    field: string;
    value: string;
    expected: string;
  };
  "source.rls19.heights.partial": NoIssueParams;
  "source.rls19.heights.count": { heights: number; vertices: number };
  "source.rls19.reflection_surcharge.unread": NoIssueParams;
  "source.rls19.review_required": NoIssueParams;

  /* And of a Parkplatz (§3.4). */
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

/** The codes `ValidationIssueParams` declares, as a type. */
export type ValidationCode = keyof ValidationIssueParams;

/**
 * What a finding's sentence is made of: a code and its parameters. A union
 * over the codes, so that a `switch` over `code` narrows `params`.
 */
export type IssueContent = {
  [Code in ValidationCode]: {
    code: Code;
    params: ValidationIssueParams[Code];
  };
}[ValidationCode];

/**
 * One finding as the Go validator sent it, whatever its code: `findingText`
 * words it, and falls back to `message`, the validator's English, for one the
 * catalogue does not know.
 */
export interface ValidationIssue {
  level: IssueSeverity;
  code: string;
  /** Empty for a finding about the model as a whole. */
  featureId: string;
  params?: Record<string, string | number | boolean>;
  message: string;
}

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

/**
 * The source type a geometry has, as `inferSourceTypeFromGeometry` in
 * `geo/modelgeojson/normalize.go` infers it for a source that names none.
 */
export function sourceTypeOfGeometry(geometryType: GeometryType): SourceType {
  switch (geometryType) {
    case "Point":
    case "MultiPoint":
      return "point";
    case "LineString":
    case "MultiLineString":
      return "line";
    case "Polygon":
    case "MultiPolygon":
      return "area";
  }
}

/**
 * The type a source is computed as. The Go code infers a missing one, and so
 * finds nothing wrong with the source, so the browser's run must not leave it
 * out for lacking one.
 */
export function effectiveSourceType(feature: ModelFeature): SourceType {
  return feature.sourceType ?? sourceTypeOfGeometry(feature.geometry.type);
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
