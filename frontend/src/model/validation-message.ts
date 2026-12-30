import { m } from "@/i18n/messages";
import { formatNumber } from "@/ui/format";
import type {
  CrossedRingParams,
  FacadeMovedParams,
  IssueContent,
} from "./types";

/**
 * The one place a validation finding becomes a sentence.
 *
 * `validate.ts` produces a code and its parameters and no prose at all, so
 * everything that shows a finding — the workspace panel, the docked feature
 * editor, both halves of the import wizard — reads its text from here and the
 * German user sees German. So do the Go validator's findings, once
 * `backend-finding.ts` has read them: a code both validators produce has one
 * branch and one sentence. Before this, four call sites rendered
 * `issue.message`, which was English built by template literal inside the
 * validator, under a heading the catalogue had already translated.
 *
 * A `switch` rather than a lookup table keyed by code. TypeScript narrows
 * `issue.params` to exactly the shape the branch's code declares in
 * `ValidationIssueParams`, which an index into a `Record` cannot do without a
 * cast; and the `never` default makes an added code a compile error here
 * rather than a blank row on screen. The cost is thirty one-line branches,
 * which is the shape of the problem.
 *
 * Names are passed through unformatted on purpose. They are
 * property keys (`traffic_day_lkw1`), enum members (`asphalt`) and the joined
 * vocabularies a reader has to type back — Phase C's rule that the raw name
 * stays on screen because it is what `--param` takes. Counts are neither
 * grouped nor given a unit; measurements, which only the Go validator sends,
 * go through `formatNumber`.
 */
export function validationIssueText(issue: IssueContent): string {
  switch (issue.code) {
    case "model.empty":
      return m.msg_validation_model_empty();
    case "feature.id.duplicate":
      return m.msg_validation_feature_id_duplicate();
    case "receiver.id.duplicate":
      return m.msg_validation_receiver_id_duplicate();

    case "source.type.required":
      return m.msg_validation_source_type_required();
    case "source.geometry.mismatch":
      return m.msg_validation_source_geometry_mismatch(issue.params);

    case "building.height.required":
      return m.msg_validation_building_height_required();
    case "building.height.invalid":
      return m.msg_validation_building_height_invalid();
    case "building.geometry.invalid":
      return m.msg_validation_building_geometry_invalid();

    case "barrier.height.required":
      return m.msg_validation_barrier_height_required();
    case "barrier.height.invalid":
      return m.msg_validation_barrier_height_invalid();
    case "barrier.geometry.invalid":
      return m.msg_validation_barrier_geometry_invalid();

    case "groundzone.factor.required":
      return m.msg_validation_groundzone_factor_required();
    case "groundzone.factor.invalid":
      return m.msg_validation_groundzone_factor_invalid();
    case "groundzone.geometry.invalid":
      return m.msg_validation_groundzone_geometry_invalid();

    case "receiver.coordinates.invalid":
      return m.msg_validation_receiver_coordinates_invalid();
    case "receiver.height.invalid":
      return m.msg_validation_receiver_height_invalid();

    case "window.invalid":
      return m.msg_validation_window_invalid(issue.params);
    case "source.review.invalid":
      return m.msg_validation_source_review_invalid(issue.params);
    case "window.geometry.invalid":
      return m.msg_validation_window_geometry_invalid();
    case "window.facade.unresolved":
      return m.msg_validation_window_facade_unresolved(issue.params);
    case "window.facade.moved":
      return facadeMovedText(issue.params, {
        shifted: m.msg_validation_window_facade_shifted,
        unchecked: m.msg_validation_window_facade_unchecked,
        noEdge: m.msg_validation_window_facade_moved,
      });
    case "window.frame.outside":
      return m.msg_validation_window_frame_outside({
        u: formatNumber(issue.params.uM, 3),
        width: formatNumber(issue.params.widthM, 3),
        length: formatNumber(issue.params.facadeLengthM, 3),
      });
    case "window.frame.above_building":
      return m.msg_validation_window_frame_above_building({
        head: formatNumber(issue.params.headM, 3),
        height: formatNumber(issue.params.buildingHeightM, 3),
      });
    case "building.levels.disagrees":
      if ("rows" in issue.params) {
        return m.msg_validation_building_levels_rows(issue.params);
      }
      return m.msg_validation_building_levels_disagrees({
        height: formatNumber(issue.params.heightM, 2),
        levels: issue.params.levels,
        storey: formatNumber(issue.params.storeyHeightM, 2),
        min: formatNumber(issue.params.minStoreyHeightM, 1),
        max: formatNumber(issue.params.maxStoreyHeightM, 1),
      });
    case "facade.windows.no_candidate":
      return m.msg_validation_facade_windows_no_candidate();

    case "source.rls19.surface_type.invalid":
      return m.msg_validation_source_rls19_surface_type_invalid(issue.params);
    case "source.rls19.junction_type.invalid":
      return m.msg_validation_source_rls19_junction_type_invalid(issue.params);
    case "source.rls19.gradient.invalid":
      return m.msg_validation_source_rls19_gradient_invalid(issue.params);
    case "source.rls19.junction_distance.invalid":
      return m.msg_validation_source_rls19_junction_distance_invalid();
    case "source.rls19.reflection_surcharge.invalid":
      return m.msg_validation_source_rls19_reflection_surcharge_invalid();
    case "source.rls19.road_speed.invalid":
      return m.msg_validation_source_rls19_road_speed_invalid();
    case "source.rls19.speed.invalid":
      return m.msg_validation_source_rls19_speed_invalid(issue.params);
    case "source.rls19.traffic.invalid":
      return m.msg_validation_source_rls19_traffic_invalid(issue.params);
    case "source.rls19.review_required":
      return m.msg_validation_source_rls19_review_required();

    case "source.rls19.parking.geometry.multipart":
      return m.msg_validation_source_rls19_parking_geometry_multipart(
        issue.params,
      );
    case "source.rls19.parking.num_spaces.missing":
      return m.msg_validation_source_rls19_parking_num_spaces_missing(
        issue.params,
      );
    case "source.rls19.parking.num_spaces.invalid":
      return m.msg_validation_source_rls19_parking_num_spaces_invalid(
        issue.params,
      );
    case "source.rls19.parking.parking_type.missing":
      return m.msg_validation_source_rls19_parking_parking_type_missing(
        issue.params,
      );
    case "source.rls19.parking.parking_type.invalid":
      return m.msg_validation_source_rls19_parking_parking_type_invalid(
        issue.params,
      );
    case "source.rls19.parking.facility_type.invalid":
      return m.msg_validation_source_rls19_parking_facility_type_invalid(
        issue.params,
      );
    case "source.rls19.parking.movements.missing":
      return m.msg_validation_source_rls19_parking_movements_missing(
        issue.params,
      );
    case "source.rls19.parking.movements.invalid":
      return m.msg_validation_source_rls19_parking_movements_invalid(
        issue.params,
      );

    // One sentence per severity rather than per geometry type. A reader acts
    // on "this outline crosses itself" or "this line crosses itself"; which of
    // the four GeoJSON spellings carried it changes nothing they would do, and
    // the code is still the backend's so a report stays traceable.
    case "geometry.linestring.self_intersection":
    case "geometry.multilinestring.self_intersection":
      return m.msg_validation_geometry_line_self_intersection();
    case "geometry.polygon.self_intersection":
    case "geometry.multipolygon.self_intersection":
      return crossedRingText(issue.params);

    case "geometry.linestring.self_intersection.skipped":
    case "geometry.multilinestring.self_intersection.skipped":
    case "geometry.polygon.self_intersection.skipped":
    case "geometry.multipolygon.self_intersection.skipped":
      return m.msg_validation_geometry_self_intersection_skipped(issue.params);

    // The Go validator's alone, from here on.
    case "feature.id.required":
      // The backend counts from 0, as the file's array does; a reader does not.
      return m.msg_validation_feature_id_required({
        number: issue.params.index + 1,
      });
    case "feature.kind.invalid":
      return m.msg_validation_feature_kind_invalid(issue.params);
    case "model.calc_area.duplicate":
      return m.msg_validation_calc_area_duplicate(issue.params);
    case "source.type.invalid":
      return m.msg_validation_source_type_invalid();
    case "source.lanes.ignored":
      return m.msg_validation_source_lanes_ignored();
    case "receiver.height.required":
      return m.msg_validation_receiver_height_required();
    case "receiver.geometry.invalid":
      return m.msg_validation_receiver_geometry_invalid();
    case "calcarea.geometry.invalid":
      return m.msg_validation_calc_area_geometry_invalid();
    case "geometry.type.unsupported":
      return m.msg_validation_geometry_type_unsupported(issue.params);

    case "geometry.point.invalid":
    case "geometry.multipoint.invalid":
    case "geometry.linestring.invalid":
    case "geometry.multilinestring.invalid":
    case "geometry.polygon.invalid":
    case "geometry.multipolygon.invalid":
      return m.msg_validation_geometry_coordinates_invalid(issue.params);

    case "crs.no_coordinates":
      return m.msg_validation_crs_no_coordinates();
    case "crs.missing":
      return m.msg_validation_crs_missing();
    case "crs.range.mismatch":
      return m.msg_validation_crs_range_mismatch({
        crs: issue.params.crs,
        minX: formatNumber(issue.params.minX, 3),
        maxX: formatNumber(issue.params.maxX, 3),
        minY: formatNumber(issue.params.minY, 3),
        maxY: formatNumber(issue.params.maxY, 3),
      });
    case "crs.possible_mismatch":
      return m.msg_validation_crs_possible_mismatch(issue.params);

    case "receiver.facade.invalid":
      return m.msg_validation_receiver_facade_invalid(issue.params);
    case "receiver.facade.unresolved":
      return m.msg_validation_receiver_facade_unresolved(issue.params);
    case "receiver.facade.moved":
      return facadeMovedText(issue.params, {
        shifted: m.msg_validation_receiver_facade_shifted,
        unchecked: m.msg_validation_receiver_facade_unchecked,
        noEdge: m.msg_validation_receiver_facade_moved,
      });
  }
}

/** The sentence for the way a facade key no longer agrees with its building. */
function facadeMovedText(
  params: FacadeMovedParams,
  sentences: {
    shifted: typeof m.msg_validation_window_facade_shifted;
    unchecked: typeof m.msg_validation_window_facade_unchecked;
    noEdge: typeof m.msg_validation_window_facade_moved;
  },
): string {
  const { buildingRef } = params;
  if ("fromOffsetM" in params) {
    return sentences.shifted({
      buildingRef,
      fromOffset: formatNumber(params.fromOffsetM, 4),
      toOffset: formatNumber(params.toOffsetM, 4),
      tolerance: formatNumber(params.toleranceM, 3),
    });
  }
  return "unchecked" in params
    ? sentences.unchecked({ buildingRef })
    : sentences.noEdge({ buildingRef });
}

/**
 * An outline that crosses itself, naming the part and the hole when they are
 * known: the save is refused for each one, and a building of twelve parts
 * would otherwise list the same sentence for every broken one. Counted from 1
 * for the reader.
 */
function crossedRingText({ polygon, ring = 0 }: CrossedRingParams): string {
  if (polygon === undefined) {
    return ring === 0
      ? m.msg_validation_geometry_ring_self_intersection()
      : m.msg_validation_geometry_hole_self_intersection({ hole: ring });
  }
  const part = polygon + 1;
  return ring === 0
    ? m.msg_validation_geometry_part_self_intersection({ part })
    : m.msg_validation_geometry_part_hole_self_intersection({
        part,
        hole: ring,
      });
}
