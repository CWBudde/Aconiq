import { extentOfCoordinates } from "@/model/grid-estimate";
import type { GeoJSONFeatureCollection } from "@/model/types";
import type { RoadScene, RoadSceneRequest, RoadSource } from "@/wasm/types";

/**
 * What a stubbed kernel answers `rls19RoadScene` with: one bare source per
 * source feature of the request, and the extent of their geometry.
 *
 * How the model is read is the Go code's, held by its own tests and by
 * `browser-parity.test.ts`, which runs the real kernel. The tests that stub the
 * kernel need a scene to exist, not to be right.
 */
export function stubbedRoadScene(req: RoadSceneRequest): RoadScene {
  const model = req.model as GeoJSONFeatureCollection;
  const traffic = {
    pkw_per_hour: 1,
    lkw1_per_hour: 0,
    lkw2_per_hour: 0,
    krad_per_hour: 0,
  };
  const features = model.features.filter(
    (feature) => feature.properties.kind === "source",
  );
  const extent = extentOfCoordinates(
    features.map((feature) => feature.geometry.coordinates),
  );
  return {
    sources: features.map(
      (feature): RoadSource => ({
        id: String(feature.id),
        centerline: [],
        surface_type: "SMA",
        speeds: { pkw_kph: 50, lkw1_kph: 50, lkw2_kph: 50, krad_kph: 50 },
        traffic_day: traffic,
        traffic_night: traffic,
      }),
    ),
    source_extent: extent && {
      min_x: extent.minX,
      min_y: extent.minY,
      max_x: extent.maxX,
      max_y: extent.maxY,
    },
    barriers: [],
    warnings: [],
    config: {
      SegmentLengthM: 1,
      MinDistanceM: 3,
      ReceiverHeightM: 4,
      Buildings: [],
      ParkingSources: [],
    },
  };
}
