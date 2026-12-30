// Test-only: puts the answer about the store's model where the app's own check
// puts it, so a component test can render findings without waiting for a
// Worker and a debounce. `model-check.test.ts` covers that path itself.
//
// Nothing in `src/` may import this module — it exists for `*.test.tsx` only.

import { act } from "@testing-library/react";
import {
  checkModel,
  useSettledCheck,
  type CheckedModel,
  type CheckOutcome,
} from "./model-check";
import { useModelStore } from "./model-store";

function storedModel(): CheckedModel {
  const { features, receivers, calcArea, crs } = useModelStore.getState();
  return { features, receivers, calcArea, crs };
}

/** Says what the check of the store's model came to. */
export function settleModelCheckWith(outcome: CheckOutcome): void {
  const model = storedModel();
  act(() => {
    useSettledCheck.setState({ settled: { model, outcome } });
  });
}

/** Says that the store's model has no findings. */
export function settleModelCheckAsValid(): void {
  settleModelCheckWith({
    status: "checked",
    report: {
      valid: true,
      errors: [],
      warnings: [],
      checkedAt: "2026-01-01T00:00:00Z",
    },
  });
}

/**
 * Asks the Go validator about the store's model and waits for the answer. The
 * test file has to mock `@/wasm/validation-kernel` with
 * `@/wasm/validation-kernel-node`.
 */
export async function settleModelCheck(): Promise<void> {
  const outcome = await checkModel(storedModel());
  if (outcome.status === "failed") {
    throw new Error("the kernel gave no answer; run `just wasm-build`");
  }
  settleModelCheckWith(outcome);
}
