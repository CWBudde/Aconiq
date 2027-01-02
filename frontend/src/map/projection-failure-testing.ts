// The failures of a projection that have a sentence of their own, each made by
// the backend that runs into it, for the tests of the notices that show them.

import { vi } from "vitest";
import { browserBackend } from "@/api/browser-backend";
import { httpBackend } from "@/api/http-backend";
import { FakeKernelWorker } from "@/wasm/kernel-worker-testing";
import { cancelKernel, getKernel } from "@/wasm/kernel";
import type { TransformRequest } from "@/wasm/types";

interface ProjectionFailure {
  what: string;
  /** Needs `vi.unstubAllGlobals()` afterwards. */
  ask: (req: TransformRequest) => Promise<never>;
  en: string;
  de: string;
}

const failing = async (answer: Promise<unknown>): Promise<never> => {
  await answer;
  throw new Error("it was answered");
};

export const PROJECTION_FAILURES: ProjectionFailure[] = [
  {
    what: "the server cannot be reached",
    ask: (req) => {
      vi.stubGlobal("fetch", () =>
        Promise.reject(new TypeError("Failed to fetch")),
      );
      return failing(httpBackend.transformCoordinates(req));
    },
    en: "The server cannot be reached.",
    de: "Der Server ist nicht erreichbar.",
  },
  {
    what: "a cancelled run took the kernel with it",
    ask: async (req) => {
      vi.stubGlobal("Worker", FakeKernelWorker);
      FakeKernelWorker.loads = true;
      const answer = failing(browserBackend.transformCoordinates(req));
      await vi.waitFor(() => {
        if (!FakeKernelWorker.asked.includes("transform")) {
          throw new Error("the kernel was not asked");
        }
      });
      cancelKernel();
      // The one started in its place would be the next test's.
      await getKernel();
      FakeKernelWorker.latest?.emit("error", {});
      return answer;
    },
    en: "The cancelled calculation ended the projection as well.",
    de: "Die abgebrochene Berechnung hat die Umrechnung mit beendet.",
  },
  {
    what: "the kernel cannot be loaded",
    ask: (req) => {
      vi.stubGlobal("Worker", FakeKernelWorker);
      FakeKernelWorker.loads = false;
      return failing(browserBackend.transformCoordinates(req));
    },
    en: "The calculation kernel could not be loaded. Try again, or reload the page.",
    de: "Der Rechenkern konnte nicht geladen werden. Versuchen Sie es noch einmal, oder laden Sie die Seite neu.",
  },
];
