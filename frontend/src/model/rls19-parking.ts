// The RLS-19 §3.4 Parkplatz vocabulary the feature editor offers.
//
// Reading a Parkplatz into a source is the Go code's
// (backend/internal/standards/modules/extract_rls19_parking.go), in both modes;
// src/wasm/parking-vocabulary.test.ts pins these names against it.

import type {
  ParkingFacilityType,
  ParkingLotType,
} from "./rls19-parking-types";

// Property keys. Mirrors the const block in extract_rls19_parking.go.
export const PROP_PARKING_NUM_SPACES = "rls19_parking_num_spaces";
export const PROP_PARKING_TYPE = "rls19_parking_type";
export const PROP_PARKING_FACILITY_TYPE = "rls19_parking_facility_type";
export const PROP_PARKING_MOVEMENTS_DAY =
  "rls19_parking_movements_per_space_day";
export const PROP_PARKING_MOVEMENTS_NIGHT =
  "rls19_parking_movements_per_space_night";

// Tabelle 6 Parkplatztypen, by name. The ordinal is a row position.
export const RLS19_PARKING_LOT_TYPES: readonly ParkingLotType[] = [
  "pkw",
  "motorrad",
  "lkw-omnibus",
];

// Tabelle 7 Parkplatztypen and their standard movement rates N per space and
// hour, day before night. The table has exactly these two rows, which is why an
// ordinary public car park has no standard rate to fall back to.
export const RLS19_PARKING_FACILITY_RATES: ReadonlyArray<{
  type: ParkingFacilityType;
  day: number;
  night: number;
}> = [
  { type: "park-and-ride", day: 0.3, night: 0.06 },
  { type: "tank-rastanlage", day: 1.5, night: 0.8 },
];

export const RLS19_PARKING_FACILITY_TYPES: readonly ParkingFacilityType[] =
  RLS19_PARKING_FACILITY_RATES.map((row) => row.type);
