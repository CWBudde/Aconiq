import { describe, expect, it } from "vitest";
import { normalizeModelGeoJSON, readCollectionCRS } from "./normalize";
import { DEFAULT_RECEIVER_HEIGHT_M } from "./types";
import type { GeoJSONFeatureCollection } from "./types";

const validCollection: GeoJSONFeatureCollection = {
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      properties: { kind: "source", source_type: "point" },
      geometry: { type: "Point", coordinates: [10, 51] },
    },
    {
      type: "Feature",
      properties: { kind: "building", height_m: 12 },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [0, 0],
            [1, 0],
            [1, 1],
            [0, 1],
            [0, 0],
          ],
        ],
      },
    },
    {
      type: "Feature",
      properties: { kind: "barrier", height_m: 3.5 },
      geometry: {
        type: "LineString",
        coordinates: [
          [0, 0],
          [1, 1],
        ],
      },
    },
  ],
};

/**
 * The one reader of a v1 FeatureCollection. Receivers and the calculation area
 * survive it; the feature-only reader that folded them into `skipped` is gone,
 * along with the workspaces it would have emptied.
 */
describe("normalizeModelGeoJSON", () => {
  const receiverFeature = {
    type: "Feature" as const,
    properties: { id: "r1", kind: "receiver", height_m: 4 },
    geometry: { type: "Point", coordinates: [10, 51] },
  };

  const areaFeature = {
    type: "Feature" as const,
    properties: { id: "calc-area", kind: "calc-area" },
    geometry: {
      type: "Polygon",
      coordinates: [
        [
          [10, 51],
          [10.1, 51],
          [10.1, 51.1],
          [10, 51],
        ],
      ],
    },
  };

  it("normalizes a valid FeatureCollection", () => {
    const result = normalizeModelGeoJSON(validCollection);
    expect(result.features).toHaveLength(3);
    expect(result.features[0]?.kind).toBe("source");
    expect(result.features[0]?.sourceType).toBe("point");
    expect(result.features[0]?.properties?.["kind"]).toBe("source");
    expect(result.features[1]?.kind).toBe("building");
    expect(result.features[1]?.heightM).toBe(12);
    expect(result.features[2]?.kind).toBe("barrier");
  });

  it("assigns unique IDs to features without IDs", () => {
    const result = normalizeModelGeoJSON(validCollection);
    const ids = result.features.map((f) => f.id);
    expect(new Set(ids).size).toBe(3);
  });

  it("preserves existing feature IDs", () => {
    const collection: GeoJSONFeatureCollection = {
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          id: "my-id",
          properties: { kind: "source", source_type: "point" },
          geometry: { type: "Point", coordinates: [10, 51] },
        },
      ],
    };
    const result = normalizeModelGeoJSON(collection);
    expect(result.features[0]?.id).toBe("my-id");
  });

  it("returns empty array for empty collection", () => {
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [],
    });
    expect(result.features).toEqual([]);
  });

  it("skips features with unknown kind", () => {
    const collection: GeoJSONFeatureCollection = {
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          properties: { kind: "unknown" },
          geometry: { type: "Point", coordinates: [10, 51] },
        },
      ],
    };
    const result = normalizeModelGeoJSON(collection);
    expect(result.features).toEqual([]);
    expect(result.skipped).toHaveLength(1);
  });

  it("gives a source that names no type the one its geometry has", () => {
    // As the Go code does. Without it the validator, which infers the type,
    // finds nothing wrong with a road the browser's run would leave out.
    const road = (source_type?: string) => ({
      type: "Feature" as const,
      properties: { kind: "source", ...(source_type && { source_type }) },
      geometry: {
        type: "LineString",
        coordinates: [
          [10, 51],
          [10.1, 51],
        ],
      },
    });
    const { features } = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [road(), road("volume")],
    });

    expect(features[0]?.sourceType).toBe("line");
    // An unknown type is the validator's to report, not this file's to guess.
    expect(features[1]?.sourceType).toBeUndefined();
    expect(features[1]?.properties?.["source_type"]).toBe("volume");
  });

  it("preserves standard-specific source properties", () => {
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          id: "road-1",
          properties: {
            kind: "source",
            source_type: "line",
            surface_type: "SMA",
            speed_pkw_kph: 70,
            traffic_day_pkw: 900,
          },
          geometry: {
            type: "LineString",
            coordinates: [
              [0, 0],
              [10, 0],
            ],
          },
        },
      ],
    });

    expect(result.features[0]?.properties?.["surface_type"]).toBe("SMA");
    expect(result.features[0]?.properties?.["speed_pkw_kph"]).toBe(70);
    expect(result.features[0]?.properties?.["traffic_day_pkw"]).toBe(900);
  });

  it("keeps receivers and the calculation area", () => {
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [...validCollection.features, receiverFeature, areaFeature],
    });

    expect(result.features).toHaveLength(3);
    expect(result.receivers).toHaveLength(1);
    expect(result.receivers[0]?.id).toBe("r1");
    expect(result.receivers[0]?.heightM).toBe(4);
    expect(result.calcArea?.geometry.coordinates).toEqual(
      areaFeature.geometry.coordinates,
    );
    expect(result.skipped).toEqual([]);
  });

  // A window the CLI imported (`aconiq import --windows`) is a model feature
  // the map does not draw: dropping it here would let the next save delete it
  // from the project.
  it("keeps a window and every property it carries", () => {
    const properties = {
      kind: "window",
      facade: {
        building_ref: "house",
        part: 0,
        ring: 0,
        edge: 0,
        from: [0, 0],
        to: [10, 0],
      },
      window: { u_m: 2, sill_z_m: 3.9, width_m: 1.2, height_m: 1.5 },
      sensitive: true,
      review_status: "confirmed",
    };
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          id: "w1",
          properties,
          geometry: { type: "Point", coordinates: [2.6, 0] },
        },
      ],
    });

    expect(result.skipped).toEqual([]);
    expect(result.features).toHaveLength(1);
    expect(result.features[0]).toMatchObject({
      id: "w1",
      kind: "window",
      properties,
      geometry: { type: "Point", coordinates: [2.6, 0] },
    });
    expect(result.features[0]).not.toHaveProperty("heightM");
  });

  it("keeps a receiver's properties, not only its point", () => {
    // `bimschv16_area_category` is what makes a receiver assessable at all:
    // `assessment/bimschv16` skips a receiver that carries none. Reading the
    // receiver as id, height and geometry dropped it on the next save.
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          ...receiverFeature,
          properties: {
            ...receiverFeature.properties,
            bimschv16_area_category: "allgemeines Wohngebiet",
          },
        },
      ],
    });

    expect(result.receivers[0]?.properties?.["bimschv16_area_category"]).toBe(
      "allgemeines Wohngebiet",
    );
  });

  it("keeps the stored id of the calculation area, and mints none", () => {
    // Kept, so a save does not rename an area the project already named; and
    // never minted, so an area the user drew stays anonymous and picks up the
    // derived id at emit time instead of a fresh UUID on every hydration.
    const named = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        { ...areaFeature, properties: { id: "extent", kind: "calc-area" } },
      ],
    });
    expect(named.calcArea?.id).toBe("extent");

    const anonymous = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [{ ...areaFeature, properties: { kind: "calc-area" } }],
    });
    expect(anonymous.calcArea).not.toBeNull();
    expect(anonymous.calcArea?.id).toBeUndefined();
  });

  it("keeps the properties the calculation area carries", () => {
    // `aconiq import --soundplan` writes `soundplan_base_elevation_m` here off
    // the first vertex of the bundle's `CalcArea.geo`. Reading the area into a
    // bare polygon lost it, and the next save wrote that loss into the project.
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          ...areaFeature,
          properties: {
            id: "extent",
            kind: "calc-area",
            soundplan_base_elevation_m: 117.5,
          },
        },
      ],
    });

    expect(result.calcArea?.properties).toEqual({
      id: "extent",
      kind: "calc-area",
      soundplan_base_elevation_m: 117.5,
    });
  });

  it("reads ids from properties.id, the way the backend writes them", () => {
    // `Model.ToFeatureCollection` puts the id in `properties.id` and leaves
    // the GeoJSON `id` member unset, and Go's `featureID` reads it back from
    // there. Reading only the member minted a fresh UUID for every hydrated
    // feature, and the next save rewrote every id in the project.
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          properties: { id: "road-7", kind: "source", source_type: "line" },
          geometry: {
            type: "LineString",
            coordinates: [
              [0, 0],
              [1, 1],
            ],
          },
        },
      ],
    });

    expect(result.features[0]?.id).toBe("road-7");
  });

  it("prefers properties.id over the GeoJSON id member", () => {
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          id: "member-id",
          properties: { id: "property-id", kind: "building", height_m: 3 },
          geometry: {
            type: "Polygon",
            coordinates: [
              [
                [0, 0],
                [1, 0],
                [1, 1],
                [0, 0],
              ],
            ],
          },
        },
      ],
    });

    expect(result.features[0]?.id).toBe("property-id");
  });

  it("defaults a receiver with no usable height instead of dropping it", () => {
    // Dropping is the loss this reader exists to prevent: a receiver someone
    // placed on the map is not something to discard over a missing property.
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          properties: { id: "r2", kind: "receiver" },
          geometry: { type: "Point", coordinates: [10, 51] },
        },
      ],
    });

    expect(result.receivers).toHaveLength(1);
    expect(result.receivers[0]?.heightM).toBe(DEFAULT_RECEIVER_HEIGHT_M);
  });

  it("refuses a receiver that is not a Point", () => {
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          properties: { id: "r3", kind: "receiver" },
          geometry: {
            type: "LineString",
            coordinates: [
              [0, 0],
              [1, 1],
            ],
          },
        },
      ],
    });

    expect(result.receivers).toEqual([]);
    expect(result.skipped).toHaveLength(1);
  });

  it("refuses a MultiPolygon calculation area", () => {
    // The backend refuses one rather than reducing it to its envelope: a
    // disjoint area would become a single bbox over ground the user drew
    // around. Accepting one here would draw an area no run could honour.
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [
        {
          type: "Feature",
          properties: { kind: "calc-area" },
          geometry: {
            type: "MultiPolygon",
            coordinates: [areaFeature.geometry.coordinates],
          },
        },
      ],
    });

    expect(result.calcArea).toBeNull();
    expect(result.skipped).toHaveLength(1);
  });

  it("keeps only the first calculation area", () => {
    const second = {
      ...areaFeature,
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [20, 41],
            [20.1, 41],
            [20.1, 41.1],
            [20, 41],
          ],
        ],
      },
    };
    const result = normalizeModelGeoJSON({
      type: "FeatureCollection",
      features: [areaFeature, second],
    });

    expect(result.calcArea?.geometry.coordinates).toEqual(
      areaFeature.geometry.coordinates,
    );
    expect(result.skipped).toHaveLength(1);
  });
});

/**
 * The declared CRS has to survive the normalizer, or a projected file is
 * relabelled EPSG:4326 and its metric eastings are handed to `transform` as
 * longitudes.
 */
describe("readCollectionCRS", () => {
  const withCRS = (crs: unknown): GeoJSONFeatureCollection =>
    ({
      ...validCollection,
      crs,
    }) as GeoJSONFeatureCollection;

  it("reads the OGC named-CRS member `aconiq import` writes", () => {
    expect(
      readCollectionCRS(
        withCRS({ type: "name", properties: { name: "EPSG:25832" } }),
      ),
    ).toBe("EPSG:25832");
  });

  it("reads the URN spelling other GIS tools emit", () => {
    expect(
      readCollectionCRS(
        withCRS({
          type: "name",
          properties: { name: "urn:ogc:def:crs:EPSG::25832" },
        }),
      ),
    ).toBe("EPSG:25832");
  });

  it("is case-insensitive and tolerates surrounding space", () => {
    expect(
      readCollectionCRS(
        withCRS({ type: "name", properties: { name: "  epsg:4326 " } }),
      ),
    ).toBe("EPSG:4326");
  });

  it.each([
    ["no member at all", undefined],
    ["no properties", { type: "name" }],
    ["a non-string name", { type: "name", properties: { name: 25832 } }],
    [
      "an authority we cannot resolve",
      { type: "name", properties: { name: "OGC:CRS84" } },
    ],
    [
      "a proj string rather than a code",
      { type: "name", properties: { name: "+proj=tmerc +lat_0=0" } },
    ],
  ])("returns null for %s rather than guessing", (_label, crs) => {
    expect(readCollectionCRS(withCRS(crs))).toBeNull();
  });

  it("carries the parsed CRS out of the normalizer", () => {
    const result = normalizeModelGeoJSON(
      withCRS({ type: "name", properties: { name: "EPSG:25832" } }),
    );
    expect(result.crs).toBe("EPSG:25832");
  });

  it("reports null, not a default, for a file that declares nothing", () => {
    expect(normalizeModelGeoJSON(validCollection).crs).toBeNull();
  });
});

/**
 * A height is read or it is absent — it is never invented here.
 *
 * A bare `building` tag used to become 9 m and a bare `barrier` 2 m. Both were
 * assumptions, and a building's height is a screening input: it reaches the
 * line-of-sight test and changes computed dB. They also disagreed with the
 * backend, which refuses a building with no height, so the preview called a
 * model clean that the save then rejected. `osmimport` now answers once, on
 * the record (`height_source`), and anything else gets `*.height.required`.
 */
describe("height inference", () => {
  const featureWith = (
    properties: Record<string, unknown>,
    geometry: GeoJSONFeatureCollection["features"][number]["geometry"],
  ): GeoJSONFeatureCollection => ({
    type: "FeatureCollection",
    features: [{ type: "Feature", properties, geometry }],
  });

  const square = {
    type: "Polygon" as const,
    coordinates: [
      [
        [0, 0],
        [1, 0],
        [1, 1],
        [0, 1],
        [0, 0],
      ],
    ],
  };

  const line = {
    type: "LineString" as const,
    coordinates: [
      [0, 0],
      [1, 1],
    ],
  };

  it("leaves a building with only a building tag without a height", () => {
    const result = normalizeModelGeoJSON(
      featureWith({ kind: "building", building: "yes" }, square),
    );

    expect(result.features[0]?.heightM).toBeUndefined();
  });

  it("leaves a barrier with only a barrier tag without a height", () => {
    const result = normalizeModelGeoJSON(
      featureWith({ kind: "barrier", barrier: "wall" }, line),
    );

    expect(result.features[0]?.heightM).toBeUndefined();
  });

  it("still reads building:levels, which is a measurement and not a guess", () => {
    const result = normalizeModelGeoJSON(
      featureWith(
        { kind: "building", building: "yes", "building:levels": 4 },
        square,
      ),
    );

    expect(result.features[0]?.heightM).toBe(12);
  });

  it("still reads an explicit height_m", () => {
    const result = normalizeModelGeoJSON(
      featureWith({ kind: "building", building: "yes", height_m: 7.5 }, square),
    );

    expect(result.features[0]?.heightM).toBe(7.5);
  });
});
