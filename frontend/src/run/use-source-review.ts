/**
 * Which of the model's sources the run the dialog describes would compute,
 * asked of the backend while the reader is still choosing.
 *
 * A normative run refuses proposed sources without `--allow-unconfirmed` —
 * but only the ones it computes. An RLS-19 run leaves a rail line out, a
 * normative Schall 03 run a road, and a proposed one among them is neither
 * refused nor counted. Which sources those are is the Go code's
 * (`roadrail.RunLeaveOut`), so the dialog asks `reviewSources` — the WASM
 * kernel in browser mode, `POST /api/v1/sources/review` in API mode — with the
 * standard, the run parameters that decide what it leaves out
 * (`LEAVE_OUT_PARAMS`) and the opt-in set. With the opt-in set the
 * answer is a count rather than the gate's refusal; the only refusal left is
 * one the run would make whatever the user ticks, such as a source marked as
 * both road and rail, and that is shown in the run's words.
 *
 * The question is debounced, as the estimate is, because a parameter field
 * moves it on every keystroke; an answer to a question the dialog has moved
 * on from is dropped on arrival, as in `useGridExtent`. Until the answer for
 * the current question is in, the state is `pending`, and the dialog counts
 * every proposed source — so nothing becomes startable before the backend has
 * said so.
 *
 * Only the run's own refusal settles the question (`SourceReviewRefusal`). A
 * failure to ask — the local server restarting, a dropped connection, a
 * kernel that would not load — says nothing about the run: the state stays
 * `pending`, the question is asked again a bounded number of times, and the
 * next change asks afresh, so one blip cannot hold every run until the model
 * changes.
 */

import { useEffect, useRef, useState } from "react";
import { isSourceReviewRefusal } from "@/api/api-error";
import { backend } from "@/api/backend";
import { useModelStore } from "@/model/model-store";
import { leaveOutParams } from "@/model/source-review";
import { featuresToGeoJSON } from "@/model/to-geojson";
import type { ModelFeature } from "@/model/types";

/** How long the question has to sit still before it is asked. */
export const SOURCE_REVIEW_DEBOUNCE_MS = 250;

/** How often a failure to ask is asked again, and how long apart. */
export const SOURCE_REVIEW_RETRIES = 2;
export const SOURCE_REVIEW_RETRY_MS = 1000;

export type SourceReviewState =
  /** Nobody asked: no normative standard, or no source to review. */
  | { status: "idle" }
  /** The answer for the current question is not in yet. */
  | { status: "pending" }
  /**
   * How many proposed sources the run would compute, how many it leaves out
   * as another standard's, and the sources it leaves out: the rejected ones
   * and those it leaves out as another standard's — the ones its automatic
   * grid is not laid over.
   */
  | {
      status: "ready";
      proposedCount: number;
      leftOutProposedCount: number;
      excludedIds: string[];
      leftOutIds: string[];
    }
  /** The run would refuse the sources, in these words. */
  | { status: "refused"; message: string };

/** What a review answers; an answer is current only for the same question. */
interface Question {
  features: ModelFeature[];
  crs: string;
  standardId: string;
  paramsKey: string;
}

type Settled = Extract<SourceReviewState, { status: "ready" | "refused" }>;

function sameQuestion(a: Question, b: Question): boolean {
  return (
    a.features === b.features &&
    a.crs === b.crs &&
    a.standardId === b.standardId &&
    a.paramsKey === b.paramsKey
  );
}

/**
 * The review of the store's sources under `standardId` with `params`, or
 * idle when `standardId` is null — the dialog asks only where the answer
 * gates a run.
 */
export function useSourceReview(
  standardId: string | null,
  params: Record<string, string>,
): SourceReviewState {
  const features = useModelStore((s) => s.features);
  const crs = useModelStore((s) => s.crs);
  // Keyed on the parameters the leave-out rule reads, and on nothing else the
  // run takes: a grid resolution typed digit by digit changes no source the
  // run computes, so it must neither ask again nor drop the answer in hand —
  // that flipped the gate and re-projected the grid preview per keystroke.
  // Serialised, so an object rebuilt without a value changing asks nothing.
  const paramsKey = JSON.stringify(leaveOutParams(params));
  const hasSources = features.some((feature) => feature.kind === "source");

  const [answer, setAnswer] = useState<{
    question: Question;
    state: Settled;
  } | null>(null);

  // Monotonic and compared on arrival: an answer to an earlier question must
  // not land on top of a later one.
  const requestRef = useRef(0);

  useEffect(() => {
    const request = (requestRef.current += 1);
    if (standardId === null || !hasSources) return;

    const question: Question = { features, crs, standardId, paramsKey };
    let timer: ReturnType<typeof setTimeout> | undefined;

    const ask = (retriesLeft: number) => {
      void backend
        .reviewSources({
          crs,
          // Only the sources: the review reads nothing else, and their
          // properties are all it reads, so the store's CRS will do.
          model: featuresToGeoJSON(
            features.filter((feature) => feature.kind === "source"),
          ),
          standard_id: standardId,
          params: JSON.parse(paramsKey) as Record<string, string>,
          allow_unconfirmed: true,
        })
        .then(
          (resp) => {
            if (requestRef.current !== request) return;
            setAnswer({
              question,
              state: {
                status: "ready",
                proposedCount: resp.proposed_count,
                leftOutProposedCount: resp.left_out_proposed_count,
                excludedIds: resp.excluded_ids,
                leftOutIds: resp.left_out_ids,
              },
            });
          },
          (error: unknown) => {
            if (requestRef.current !== request) return;
            if (isSourceReviewRefusal(error)) {
              setAnswer({
                question,
                state: { status: "refused", message: error.message },
              });
              return;
            }
            // Not the run's answer: nothing is settled, and the question
            // stays pending until it is asked again.
            if (retriesLeft > 0) {
              timer = setTimeout(() => {
                ask(retriesLeft - 1);
              }, SOURCE_REVIEW_RETRY_MS);
            }
          },
        );
    };

    timer = setTimeout(() => {
      ask(SOURCE_REVIEW_RETRIES);
    }, SOURCE_REVIEW_DEBOUNCE_MS);

    return () => {
      clearTimeout(timer);
    };
  }, [standardId, hasSources, features, crs, paramsKey]);

  if (standardId === null || !hasSources) return { status: "idle" };
  if (
    answer !== null &&
    sameQuestion(answer.question, { features, crs, standardId, paramsKey })
  ) {
    return answer.state;
  }
  return { status: "pending" };
}
