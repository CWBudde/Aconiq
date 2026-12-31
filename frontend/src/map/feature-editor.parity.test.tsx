// Every RLS-19 field the road editor offers against the kernel that reads the
// model for a run.
//
// The editor once offered a reflection surcharge in dB that no Go code read: it
// was typed, stored, saved, and changed no level. Nothing in either tree could
// see that, because the editor's tests asked whether the property was written
// and the Go tests whether the properties a run reads are read. So this one
// types into the real panel, sends the model as a run does, and asks the real
// kernel whether the scene it computes is another one.
//
// Skipped, not failed, when the kernel is not built — `kernelSkipReason()`
// turns that into a failure under ACONIQ_REQUIRE_WASM, which CI sets.

import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";

import { m } from "@/i18n/messages";
import { useModelStore } from "@/model/model-store";
import { featuresToGeoJSON } from "@/model/to-geojson";
import type { ModelFeature } from "@/model/types";
import { getNodeKernel, kernelSkipReason } from "@/wasm/kernel-node";
import type { RoadScene } from "@/wasm/types";
import { FeatureEditor } from "./feature-editor";

vi.mock(
  "@/wasm/validation-kernel",
  () => import("@/wasm/validation-kernel-node"),
);

const CRS = "EPSG:25832";

const road: ModelFeature = {
  id: "road",
  kind: "source",
  sourceType: "line",
  geometry: {
    type: "LineString",
    coordinates: [
      [550000, 5800000],
      [550200, 5800000],
    ],
  },
};

const skipReason = kernelSkipReason();

/** The editor's RLS-19 section, open on a road that carries nothing. */
function openRoad(): HTMLElement {
  cleanup();
  useModelStore.getState().reset();
  useModelStore.setState({ crs: CRS });
  useModelStore.getState().addFeature(road);
  render(<FeatureEditor featureId={road.id} onClose={vi.fn()} />);
  return screen.getByRole("region", {
    name: m.label_section_source_acoustics(),
  });
}

function typeInto(propertyKey: string, value: number) {
  const field = document.getElementById(`${road.id}-${propertyKey}`);
  if (field === null) throw new Error(`the editor offers no ${propertyKey}`);
  fireEvent.change(field, { target: { value: String(value) } });
  fireEvent.blur(field);
}

/** The scene a run computes over the model as the editor left it. */
async function sceneOfTheModel(): Promise<RoadScene> {
  const kernel = await getNodeKernel();
  return kernel.rls19RoadScene({
    crs: CRS,
    model: featuresToGeoJSON(useModelStore.getState().features),
  });
}

async function levelOfTheModel(): Promise<{ day: number; night: number }> {
  const kernel = await getNodeKernel();
  const { sources, barriers, config } = await sceneOfTheModel();
  const [output] = await kernel.rls19Road({
    receivers: [{ id: "r", point: { x: 550100, y: 5800025 }, height_m: 4 }],
    sources,
    barriers,
    config,
  });
  if (output === undefined) throw new Error("the kernel answered no receiver");
  return {
    day: output.Indicators.lr_day,
    night: output.Indicators.lr_night,
  };
}

describe.skipIf(skipReason !== null)("road editor vs. the run", () => {
  beforeEach(() => {
    useModelStore.getState().reset();
  });

  it("offers no road number the run does not read", async () => {
    const fields = within(openRoad())
      .getAllByRole<HTMLInputElement>("spinbutton")
      .map((field) => ({
        key: field.id.slice(`${road.id}-`.length),
        // Legal for each field. A value that is the run's default would be
        // reported as unread, so a collision fails rather than hides.
        value: Number(field.min === "" ? 0 : field.min) + 7,
      }));
    expect(fields.map((field) => field.key)).toEqual(
      expect.arrayContaining(["building_height_m", "street_width_m"]),
    );
    const bare = await sceneOfTheModel();

    const unread: string[] = [];
    for (const { key, value } of fields) {
      openRoad();
      typeInto(key, value);
      expect(
        useModelStore.getState().getFeatureById(road.id)?.properties,
      ).toEqual({ [key]: value });
      const scene = await sceneOfTheModel();
      if (JSON.stringify(scene.sources) === JSON.stringify(bare.sources)) {
        unread.push(key);
      }
    }
    expect(unread).toEqual([]);
  });

  it("offers no road choice the run does not read", async () => {
    const keys = within(openRoad())
      .getAllByRole("combobox")
      .map((field) => field.id.slice(`${road.id}-`.length));
    expect(keys).not.toEqual([]);
    const bare = await sceneOfTheModel();

    const unread: string[] = [];
    for (const key of keys) {
      openRoad();
      const field = document.getElementById(`${road.id}-${key}`);
      if (field === null) throw new Error(`the editor offers no ${key}`);
      fireEvent.click(field);
      const last = screen.getAllByRole("option").at(-1);
      if (last === undefined) throw new Error(`${key} has no option`);
      fireEvent.click(last);
      const scene = await sceneOfTheModel();
      if (JSON.stringify(scene.sources) === JSON.stringify(bare.sources)) {
        unread.push(key);
      }
    }
    expect(unread).toEqual([]);
  });

  it("raises the level by the surcharge once both lengths are typed", async () => {
    openRoad();
    const bare = await levelOfTheModel();

    typeInto("building_height_m", 6);
    expect(await levelOfTheModel()).toEqual(bare);

    typeInto("street_width_m", 20);
    const { sources } = await sceneOfTheModel();
    expect(sources[0]).toMatchObject({
      building_height_m: 6,
      street_width_m: 20,
    });

    // 2 · 6 m / 20 m, below the 1.6 dB the surcharge is capped at.
    const raised = await levelOfTheModel();
    expect(raised.day - bare.day).toBeCloseTo(0.6, 9);
    expect(raised.night - bare.night).toBeCloseTo(0.6, 9);
  });
});

if (skipReason !== null) {
  describe("road editor vs. the run", () => {
    it.skip(`skipped: ${skipReason}`, () => {
      // Nothing to run.
    });
  });
}
