import { useReshapeFailures } from "@/model/reshapes-on-their-way";
import type { ReshapeFailure } from "@/model/reshapes-on-their-way";
import { Button } from "@/ui/components/button";
import { kindLabel } from "./kind-label";
import { MapPanel } from "./map-panel";
import { projectionFailureReason } from "./use-inverse-projection";
import { m } from "@/i18n/messages";

/**
 * Names the features whose last drag the model did not take, because it could
 * not be projected into the model's CRS. A line goes when it is no longer true
 * (`reshape-queue.ts`), and all of them when the notice is closed. The header of
 * the other pages and the run dialog read the same list.
 *
 * A server that is gone fails every drag, so the list scrolls within a fixed
 * height and the button stays below it. Where no scroll bar shows, the count is
 * what says that there are more.
 */
export function ReshapeFailureNotice() {
  const failures = useReshapeFailures((s) => s.failures);

  return (
    // The live region is there before its text, so that the first one is
    // announced. Empty, it takes no place among the notices.
    <div
      role="status"
      // A new line is read out, and not every other one with it.
      aria-atomic={false}
      aria-label={m.label_reshape_failures()}
      className={failures.length === 0 ? "absolute" : undefined}
    >
      {failures.length === 0 ? null : <Failures failures={failures} />}
    </div>
  );
}

function Failures({ failures }: { failures: readonly ReshapeFailure[] }) {
  return (
    <MapPanel
      position="top-left"
      inset="static"
      translucent
      className="pointer-events-auto space-y-1 text-xs leading-relaxed"
    >
      {failures.length > 1 ? (
        <p className="font-medium">
          {m.label_reshape_failures()}{" "}
          <span className="rounded-full bg-secondary px-1.5 py-0.5 text-2xs tabular-nums">
            {String(failures.length)}
          </span>
        </p>
      ) : null}
      <ul
        // Focusable, so that the keyboard can scroll it.
        tabIndex={0}
        aria-label={m.label_reshape_failures()}
        className="max-h-40 space-y-1 overflow-y-auto wrap-anywhere"
      >
        {failures.map(({ id, kind, error }) => (
          <li key={`${kind} ${id}`}>
            {m.msg_reshape_failed({
              kind: kindLabel(kind),
              id,
              reason: projectionFailureReason(error),
            })}
          </li>
        ))}
      </ul>
      <Button
        variant="outline"
        size="sm"
        className="h-7 text-xs"
        onClick={() => {
          useReshapeFailures.setState({ failures: [] });
        }}
      >
        {m.action_close()}
      </Button>
    </MapPanel>
  );
}
