// A server for the tests of how long an answer is waited for: it takes every
// request, and answers when the test says so.

import { projected } from "./reshape-testing";
import type { TransformRequest } from "@/wasm/types";

export interface HeldRequest {
  signal: AbortSignal | undefined;
  /** Answers a projection as `holdProjection` does. */
  answer: () => void;
  /** Sends the head of an answer, and nothing after it. */
  stall: (status?: number) => void;
  /** Ends the connection. */
  fail: () => void;
}

/**
 * Stands in for `fetch`. It goes on after the request was aborted, which a real
 * one does not, so that what comes late does come.
 */
export function holdFetch(
  take: (request: HeldRequest) => void,
): (url: string, init?: RequestInit) => Promise<Response> {
  return (_, init) =>
    new Promise((resolve, reject) => {
      take({
        signal: init?.signal ?? undefined,
        answer: () => {
          const req = JSON.parse(init?.body as string) as TransformRequest;
          const coordinates = req.coordinates.map(projected);
          resolve(Response.json({ ...req, applied: true, coordinates }));
        },
        stall: (status = 200) => {
          resolve(new Response(new ReadableStream(), { status }));
        },
        fail: () => {
          reject(new TypeError("Failed to fetch"));
        },
      });
    });
}
