import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReviewSourcesRequest, ReviewSourcesResponse } from "@/wasm/types";
import { SourceReviewRefusal } from "@/api/api-error";
import { useModelStore } from "@/model/model-store";
import type { ModelFeature } from "@/model/types";
import { SOURCE_REVIEW_RETRIES, useSourceReview } from "./use-source-review";

/**
 * Which of the run's sources it computes, as the dialog asks it. The decision
 * itself is the Go code's; what this file pins is what the hook makes of an
 * answer, of the run's refusal, and of a failure that is neither.
 */
const review = vi.hoisted(() => {
  const value: {
    requests: ReviewSourcesRequest[];
    respond: (req: ReviewSourcesRequest) => Promise<ReviewSourcesResponse>;
  } = {
    requests: [],
    respond: () => Promise.reject(new Error("unset")),
  };
  return value;
});

vi.mock("@/api/backend", () => ({
  backend: {
    reviewSources: (req: ReviewSourcesRequest) => {
      review.requests.push(req);
      return review.respond(req);
    },
  },
}));

const TRACED_RAIL: ModelFeature = {
  id: "traced-rail",
  kind: "source",
  sourceType: "point",
  geometry: { type: "Point", coordinates: [10, 51] },
  properties: { railway: "rail", review_status: "proposed" },
};

function answer(
  overrides: Partial<ReviewSourcesResponse> = {},
): ReviewSourcesResponse {
  return {
    excluded_ids: [],
    left_out_ids: [],
    proposed_count: 0,
    left_out_proposed_count: 0,
    rejected_count: 0,
    metadata: {},
    ...overrides,
  };
}

beforeEach(() => {
  useModelStore.getState().reset();
  act(() => {
    useModelStore.setState({ features: [TRACED_RAIL] });
  });
  review.requests = [];
});

describe("useSourceReview", () => {
  it("answers with the run's count, and the sources it leaves out", async () => {
    review.respond = () =>
      Promise.resolve(
        answer({
          left_out_ids: ["traced-rail"],
          left_out_proposed_count: 1,
          excluded_ids: ["gone"],
        }),
      );
    const { result } = renderHook(() => useSourceReview("rls19-road", {}));

    expect(result.current.status).toBe("pending");
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ready",
        proposedCount: 0,
        leftOutProposedCount: 1,
        excludedIds: ["gone"],
        leftOutIds: ["traced-rail"],
      });
    });
    expect(review.requests[0]).toMatchObject({
      standard_id: "rls19-road",
      allow_unconfirmed: true,
    });
  });

  it("settles on the run's refusal, in its words", async () => {
    review.respond = () =>
      Promise.reject(new SourceReviewRefusal("sources: run.sources: refused"));
    const { result } = renderHook(() => useSourceReview("rls19-road", {}));

    await waitFor(() => {
      expect(result.current).toEqual({
        status: "refused",
        message: "sources: run.sources: refused",
      });
    });
  });

  it("stays pending on a failure that is not the run's refusal, and asks again", async () => {
    review.respond = () => Promise.reject(new TypeError("Failed to fetch"));
    const { result, rerender } = renderHook(
      ({ params }) => useSourceReview("schall03", params),
      { initialProps: { params: { schall03_engine: "auto" } } },
    );

    await waitFor(() => {
      expect(review.requests.length).toBeGreaterThan(0);
    });
    expect(result.current.status).toBe("pending");

    // The next question is asked, and its answer counts.
    review.respond = () => Promise.resolve(answer({ proposed_count: 1 }));
    rerender({ params: { schall03_engine: "normative" } });

    await waitFor(() => {
      expect(result.current).toMatchObject({
        status: "ready",
        proposedCount: 1,
      });
    });
  });

  it("retries a failure on its own, a bounded number of times", async () => {
    let calls = 0;
    review.respond = () => {
      calls += 1;
      return calls === 1
        ? Promise.reject(new TypeError("Failed to fetch"))
        : Promise.resolve(answer());
    };
    const { result } = renderHook(() => useSourceReview("rls19-road", {}));

    await waitFor(
      () => {
        expect(result.current.status).toBe("ready");
      },
      { timeout: 3000 },
    );
    expect(calls).toBe(2);
  });

  it("gives up after a bounded number of retries, and stays pending", async () => {
    vi.useFakeTimers();
    try {
      review.respond = () => Promise.reject(new TypeError("Failed to fetch"));
      const { result } = renderHook(() => useSourceReview("rls19-road", {}));

      await act(async () => {
        await vi.advanceTimersByTimeAsync(60_000);
      });

      expect(review.requests).toHaveLength(1 + SOURCE_REVIEW_RETRIES);
      expect(result.current.status).toBe("pending");
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps its answer while a parameter the leave-out rule does not read changes", async () => {
    review.respond = () =>
      Promise.resolve(answer({ left_out_ids: ["traced-rail"] }));
    const { result, rerender } = renderHook(
      ({ params }) => useSourceReview("rls19-road", params),
      { initialProps: { params: { grid_resolution_m: "10" } } },
    );

    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    const settled = result.current;

    rerender({ params: { grid_resolution_m: "1" } });
    expect(result.current).toBe(settled);
    rerender({ params: { grid_resolution_m: "15" } });
    expect(result.current).toBe(settled);

    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(review.requests).toHaveLength(1);
    // Only the parameters the rule reads are sent.
    expect(review.requests[0]?.params).toEqual({});
  });

  it("asks nothing without a standard, or without a source", async () => {
    const { result, rerender } = renderHook(
      ({ id }) => useSourceReview(id, {}),
      { initialProps: { id: null as string | null } },
    );
    expect(result.current.status).toBe("idle");

    act(() => {
      useModelStore.setState({ features: [] });
    });
    rerender({ id: "rls19-road" });
    expect(result.current.status).toBe("idle");

    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(review.requests).toEqual([]);
  });
});
