import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { ValidationPanel } from "./validation-panel";
import { clearModelCheck } from "@/model/model-check";
import {
  settleModelCheck,
  settleModelCheckWith,
} from "@/model/model-check-testing";
import { useModelStore } from "@/model/model-store";
import type { ModelFeature, ModelReceiver, Position } from "@/model/types";
import { m } from "@/i18n/messages";

/**
 * The panel reads `useModelValidation` and renders it; no map, no WebGL. It is
 * driven here through the real store and the real validator rather than a
 * stubbed report, because the states it switches on are exactly the distinction
 * that hook exists to make, and a stub would let the panel and the hook
 * disagree about which is which.
 *
 * `pages/map.test.tsx` mocks this component out, so none of it had a test.
 */

vi.mock(
  "@/wasm/validation-kernel",
  () => import("@/wasm/validation-kernel-node"),
);

/** Valid on its own: a line source with matching geometry. */
const road: ModelFeature = {
  id: "road-1",
  kind: "source",
  sourceType: "line",
  geometry: {
    type: "LineString",
    coordinates: [
      [10, 51],
      [10.01, 51.01],
    ],
  },
};

/** One warning: imported acoustics flagged for review before an RLS-19 run. */
const roadNeedingReview: ModelFeature = {
  ...road,
  properties: { source_acoustics_review_required: true },
};

/** One error: a building must carry a positive height. */
const buildingWithoutHeight: ModelFeature = {
  id: "bld-1",
  kind: "building",
  geometry: {
    type: "Polygon",
    coordinates: [
      [
        [10, 51],
        [10.01, 51],
        [10.01, 51.01],
        [10, 51],
      ],
    ],
  },
};

const receiver: ModelReceiver = {
  id: "rcv-1",
  heightM: 4,
  geometry: { type: "Point", coordinates: [10.02, 51.02] },
};

function renderPanel() {
  const onSelectFeature = vi.fn<(featureId: string) => void>();
  const onSignOffGroup = vi.fn<(featureIds: string[]) => void>();
  render(
    <ValidationPanel
      onSelectFeature={onSelectFeature}
      onSignOffGroup={onSignOffGroup}
    />,
  );
  return onSelectFeature;
}

/** The same render, for the tests that are about the bulk sign-off. */
function renderPanelWithSignOff() {
  const onSelectFeature = vi.fn<(featureId: string) => void>();
  const onSignOffGroup = vi.fn<(featureIds: string[]) => void>();
  render(
    <ValidationPanel
      onSelectFeature={onSelectFeature}
      onSignOffGroup={onSignOffGroup}
    />,
  );
  return onSignOffGroup;
}

beforeEach(() => {
  useModelStore.getState().reset();
  clearModelCheck();
});

describe("ValidationPanel on an empty model", () => {
  it("says there is nothing to check yet, not that there is an error", () => {
    // The validator answers an empty model with a synthetic `model.empty`
    // error. Showing it would greet a fresh project with "1 error" for having
    // nothing in it yet, and the map is now mounted from the start, so this is
    // the first thing seen.
    renderPanel();

    expect(
      screen.getByText(m.msg_validation_nothing_yet()),
    ).toBeInTheDocument();
    expect(screen.queryByRole("list")).not.toBeInTheDocument();
  });

  it("counts a receiver-only model as something to check", async () => {
    // The hook validates receivers too; a model whose only content is a
    // receiver is not empty and must not read as "nothing yet".
    useModelStore.getState().addReceiver(receiver);
    renderPanel();
    await settleModelCheck();

    expect(
      screen.queryByText(m.msg_validation_nothing_yet()),
    ).not.toBeInTheDocument();
  });
});

describe("ValidationPanel on a clean model", () => {
  it("says so rather than showing an empty list", async () => {
    useModelStore.getState().addFeature(road);
    renderPanel();
    await settleModelCheck();

    expect(screen.getByText(m.msg_model_valid())).toBeInTheDocument();
    expect(screen.queryByRole("list")).not.toBeInTheDocument();
  });
});

describe("ValidationPanel without an answer", () => {
  it("says it is checking rather than that the model is valid", () => {
    useModelStore.getState().addFeature(road);
    renderPanel();

    expect(screen.getByRole("status")).toHaveTextContent(
      m.status_model_checking(),
    );
    expect(screen.queryByText(m.msg_model_valid())).not.toBeInTheDocument();
  });

  it("says the model could not be checked, and tries again when asked", async () => {
    useModelStore.getState().addFeature(road);
    renderPanel();
    settleModelCheckWith({ status: "failed" });

    expect(screen.getByRole("alert")).toHaveTextContent(
      m.msg_model_unchecked(),
    );
    expect(screen.queryByText(m.msg_model_valid())).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: m.action_retry() }));
    expect(await screen.findByText(m.msg_model_valid())).toBeInTheDocument();
  });

  it("shows why a model cannot be read, with nothing to retry", () => {
    useModelStore.getState().addFeature(road);
    renderPanel();
    settleModelCheckWith({ status: "unreadable", reason: "feature[0]: bad" });

    expect(screen.getByText("feature[0]: bad")).toHaveAttribute("lang", "en");
    expect(
      screen.queryByRole("button", { name: m.action_retry() }),
    ).not.toBeInTheDocument();
  });
});

describe("ValidationPanel on a model with findings", () => {
  it("lists one row per finding, with its code", async () => {
    // The code is what a user quotes when asking about a finding, and it is
    // the only part of the row that is stable across message changes.
    useModelStore.getState().addFeature(buildingWithoutHeight);
    renderPanel();
    await settleModelCheck();

    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("building.height.required");
  });

  it("counts one error in the singular", async () => {
    useModelStore.getState().addFeature(buildingWithoutHeight);
    renderPanel();
    await settleModelCheck();

    expect(
      screen.getByText(m.msg_validation_error_count({ count: 1 })),
    ).toBeInTheDocument();
  });

  it("counts several errors in the plural", async () => {
    // English pluralizes; German does not. Picking the form by count rather
    // than by appending an "s" is what keeps both catalogues honest.
    useModelStore.getState().addFeature(buildingWithoutHeight);
    useModelStore.getState().addFeature({
      ...buildingWithoutHeight,
      id: "bld-2",
    });
    renderPanel();
    await settleModelCheck();

    expect(
      screen.getByText(m.msg_validation_error_count({ count: 2 })),
    ).toBeInTheDocument();
  });

  it("names warnings separately from errors", async () => {
    useModelStore.getState().addFeature(roadNeedingReview);
    renderPanel();
    await settleModelCheck();

    expect(
      screen.getByText(m.msg_validation_warning_count({ count: 1 })),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
  });

  it("joins the two counts when a model has both", async () => {
    // Without the separator the header reads "1 error1 warning".
    useModelStore.getState().addFeature(buildingWithoutHeight);
    useModelStore.getState().addFeature(roadNeedingReview);
    renderPanel();
    await settleModelCheck();

    const header = `${m.msg_validation_error_count({ count: 1 })}, ${m.msg_validation_warning_count({ count: 1 })}`;
    expect(screen.getByText(header)).toBeInTheDocument();
  });

  it("lists errors above warnings", async () => {
    // Errors block a run and warnings do not, so a list that interleaved them
    // would bury the blocking finding.
    useModelStore.getState().addFeature(roadNeedingReview);
    useModelStore.getState().addFeature(buildingWithoutHeight);
    renderPanel();
    await settleModelCheck();

    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("building.height.required");
    expect(rows[1]).toHaveTextContent("source.rls19.review_required");
  });

  it("hands the offending feature's id back when the row is followed", async () => {
    // The panel is the only route from a finding to the feature that caused
    // it; passing the wrong id sends the user to some other object.
    useModelStore.getState().addFeature(buildingWithoutHeight);
    const onSelectFeature = renderPanel();
    await settleModelCheck();

    fireEvent.click(screen.getByRole("button", { name: m.action_go_to() }));

    expect(onSelectFeature).toHaveBeenCalledWith("bld-1");
  });

  it("follows a warning to its feature as well as an error", async () => {
    useModelStore.getState().addFeature(roadNeedingReview);
    const onSelectFeature = renderPanel();
    await settleModelCheck();

    fireEvent.click(screen.getByRole("button", { name: m.action_go_to() }));

    expect(onSelectFeature).toHaveBeenCalledWith("road-1");
  });

  it("drops back to the clean message once the model is fixed", async () => {
    // The panel stays mounted while the model is edited, so it has to follow
    // the store out of the issues state, not only into it.
    useModelStore.getState().addFeature(buildingWithoutHeight);
    renderPanel();
    await settleModelCheck();
    expect(screen.getAllByRole("listitem")).toHaveLength(1);

    act(() => {
      useModelStore
        .getState()
        .updateFeature({ ...buildingWithoutHeight, heightM: 8 });
    });
    // Not clean before the answer: the old row stays, and says it is old.
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.getByRole("status")).toHaveTextContent(
      m.msg_model_findings_stale(),
    );
    await settleModelCheck();

    expect(screen.getByText(m.msg_model_valid())).toBeInTheDocument();
    expect(screen.queryByRole("list")).not.toBeInTheDocument();
  });
});

describe("ValidationPanel groups findings that say the same thing", () => {
  /** What an OSM import of a city district produces, in miniature. */
  function manyRoadsNeedingReview(count: number): ModelFeature[] {
    return Array.from({ length: count }, (_, i) => ({
      ...roadNeedingReview,
      id: `road-${String(i)}`,
    }));
  }

  it("collapses 30 identical warnings into one row with a count", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(30) });
    });
    renderPanel();
    await settleModelCheck();

    // One sentence, one code, one "go to" — not thirty rows of the same text.
    expect(
      screen.getAllByText(m.msg_validation_source_rls19_review_required()),
    ).toHaveLength(1);
    expect(
      screen.getAllByRole("button", { name: m.action_go_to() }),
    ).toHaveLength(1);
    expect(
      screen.getByLabelText(m.msg_validation_warning_count({ count: 30 })),
    ).toHaveTextContent("30");
  });

  it("goes to the first feature of a collapsed group", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(30) });
    });
    const onSelectFeature = renderPanel();
    await settleModelCheck();

    fireEvent.click(screen.getByRole("button", { name: m.action_go_to() }));

    expect(onSelectFeature).toHaveBeenCalledWith("road-0");
  });

  it("keeps two findings apart when they read differently", async () => {
    // Same code, different `params`: grouping by the code alone would put one
    // headline over rows it is only half true for.
    act(() => {
      useModelStore.setState({
        features: [
          {
            ...road,
            id: "road-a",
            properties: { speed_pkw_kph: -1 },
          },
          {
            ...road,
            id: "road-b",
            properties: { speed_lkw1_kph: -1 },
          },
        ],
      });
    });
    renderPanel();
    await settleModelCheck();

    const codes = screen.getAllByText("source.rls19.speed.invalid");
    expect(codes).toHaveLength(2);
  });

  it("merges two codes that render the same sentence, and names both", async () => {
    // `geometry.linestring.self_intersection` and its `multilinestring` twin
    // both come out of `validation-message.ts` as one sentence, so splitting
    // them leaves two rows a reader cannot tell apart — the complaint this
    // panel exists to answer, at smaller scale. The codes are still shown,
    // because the code is what a reader greps for.
    const bowtie: Position[] = [
      [10, 51],
      [10.01, 51.01],
      [10.01, 51],
      [10, 51.01],
    ];
    act(() => {
      useModelStore.setState({
        features: [
          {
            ...road,
            id: "line-1",
            geometry: { type: "LineString", coordinates: bowtie },
          },
          {
            ...road,
            id: "multi-1",
            geometry: { type: "MultiLineString", coordinates: [bowtie] },
          },
        ],
      });
    });
    renderPanel();
    await settleModelCheck();

    expect(
      screen.getAllByText(m.msg_validation_geometry_line_self_intersection()),
    ).toHaveLength(1);
    expect(
      screen.getByText(
        "geometry.linestring.self_intersection, geometry.multilinestring.self_intersection",
      ),
    ).toBeInTheDocument();
  });

  it("lists a finding about the calculation area without a way to go there", async () => {
    const ring = buildingWithoutHeight.geometry.coordinates as Position[][];
    const open = [(ring[0] ?? []).slice(0, 3)];
    const broken: ModelFeature = {
      ...buildingWithoutHeight,
      heightM: 8,
      geometry: { type: "Polygon", coordinates: open },
    };
    const calcArea = {
      geometry: { type: "Polygon" as const, coordinates: open },
    };
    useModelStore.setState({ features: [road], calcArea });
    const onSelectFeature = renderPanel();
    await settleModelCheck();

    expect(screen.getByText("geometry.polygon.invalid")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.action_go_to() })).toBeNull();

    // In a group with a building, only the building can be gone to.
    act(() => {
      useModelStore.setState({ features: [road, broken] });
    });
    await settleModelCheck();
    fireEvent.click(screen.getByRole("button", { name: m.action_show_all() }));
    expect(screen.getByText("calc-area")).toBeInTheDocument();
    const goTo = screen.getAllByRole("button", { name: m.action_go_to() });
    expect(goTo).toHaveLength(2);
    for (const button of goTo) fireEvent.click(button);
    expect(onSelectFeature.mock.calls).toEqual([["bld-1"], ["bld-1"]]);
  });

  it("keeps two reasons apart under one sentence", async () => {
    // Both outlines have malformed coordinates, for different reasons, and the
    // reason is what tells the reader what to correct.
    const ring = buildingWithoutHeight.geometry.coordinates as Position[][];
    const outline = (id: string, positions: Position[]): ModelFeature => ({
      ...buildingWithoutHeight,
      id,
      heightM: 8,
      geometry: { type: "Polygon", coordinates: [positions] },
    });
    act(() => {
      useModelStore.setState({
        features: [
          outline("open", [...(ring[0] ?? []).slice(0, 3), [10.02, 51]]),
          outline("short", (ring[0] ?? []).slice(0, 3)),
          road,
        ],
      });
    });
    renderPanel();
    await settleModelCheck();

    expect(screen.getByText("ring 0 is not closed")).toHaveAttribute(
      "lang",
      "en",
    );
    expect(
      screen.getByText("ring 0 must contain at least 4 coordinates"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("geometry.polygon.invalid")).toHaveLength(2);
  });

  it("caps an expanded group and says how many it did not list", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(30) });
    });
    renderPanel();
    await settleModelCheck();

    fireEvent.click(screen.getByRole("button", { name: m.action_show_all() }));

    // 20 member rows, each with its own "go to", plus the group's own.
    expect(
      screen.getAllByRole("button", { name: m.action_go_to() }),
    ).toHaveLength(21);
    expect(
      screen.getByText(m.msg_validation_more_findings({ count: 10 })),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: m.action_show_less() }));
    expect(
      screen.getAllByRole("button", { name: m.action_go_to() }),
    ).toHaveLength(1);
  });

  it("goes to a named member of an expanded group", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(30) });
    });
    const onSelectFeature = renderPanel();
    await settleModelCheck();

    fireEvent.click(screen.getByRole("button", { name: m.action_show_all() }));
    const rows = screen.getAllByRole("button", { name: m.action_go_to() });
    // The first is the group's own; the next is the first member row.
    fireEvent.click(rows[1] as HTMLElement);

    expect(onSelectFeature).toHaveBeenCalledWith("road-0");
  });
});

describe("ValidationPanel signs a whole group of review findings off", () => {
  function manyRoadsNeedingReview(count: number): ModelFeature[] {
    return Array.from({ length: count }, (_, i) => ({
      ...roadNeedingReview,
      id: `road-${String(i)}`,
    }));
  }

  it("hands every member of the group back, not only the first", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(3) });
    });
    const onSignOffGroup = renderPanelWithSignOff();
    await settleModelCheck();

    fireEvent.click(
      screen.getByRole("button", {
        name: m.action_mark_all_acoustics_reviewed(),
      }),
    );
    // Confirmed first: at 608 sources this is the one action on the panel with
    // a blast radius, so it goes through the dialog rather than the click.
    expect(onSignOffGroup).not.toHaveBeenCalled();
    fireEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: m.action_mark_all_acoustics_reviewed(),
      }),
    );

    expect(onSignOffGroup).toHaveBeenCalledWith(["road-0", "road-1", "road-2"]);
  });

  it("says how many sources the confirmation covers", async () => {
    act(() => {
      useModelStore.setState({ features: manyRoadsNeedingReview(30) });
    });
    renderPanelWithSignOff();
    await settleModelCheck();

    fireEvent.click(
      screen.getByRole("button", {
        name: m.action_mark_all_acoustics_reviewed(),
      }),
    );

    expect(
      screen.getByText(m.msg_confirm_mark_all_reviewed({ count: 30 })),
    ).toBeInTheDocument();
  });

  it("offers no sign-off on a finding that names a defect", async () => {
    // Every other row is something to fix. A bulk "accept" over those would be
    // a button that hides findings rather than one that retires them.
    useModelStore.getState().addFeature(buildingWithoutHeight);
    renderPanelWithSignOff();
    await settleModelCheck();

    expect(
      screen.queryByRole("button", {
        name: m.action_mark_all_acoustics_reviewed(),
      }),
    ).not.toBeInTheDocument();
  });
});
