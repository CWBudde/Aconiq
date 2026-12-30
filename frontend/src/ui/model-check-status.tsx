import { AlertTriangle } from "lucide-react";
import { retryModelCheck } from "@/model/model-check";
import { Button } from "@/ui/components/button";
import { Callout, type CalloutVariant } from "@/ui/callout";
import { FindingReason } from "@/ui/finding-reason";
import { m } from "@/i18n/messages";

/**
 * Says that nobody knows whether the model is valid, in place of the findings.
 *
 * With a reason, the Go code answered that it cannot read the model, and only
 * an edit helps. Without one the kernel gave no answer, which may have been one
 * dropped download, so the check can be tried again from here.
 */
export function ModelUncheckedCallout({
  unreadable,
  text = m.msg_model_unchecked(),
  variant = "warning",
  onRetry = retryModelCheck,
}: {
  /** `ModelValidationSummary.unreadable`. */
  unreadable: string | null;
  /** What a kernel without an answer means here. */
  text?: string;
  variant?: CalloutVariant;
  onRetry?: () => void;
}) {
  return (
    <Callout
      variant={variant}
      icon={AlertTriangle}
      data-testid="model-unchecked-callout"
    >
      {unreadable === null ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="flex-1">{text}</span>
          <Button size="sm" variant="outline" onClick={onRetry}>
            {m.action_retry()}
          </Button>
        </div>
      ) : (
        <>
          <p>{m.msg_model_unreadable()}</p>
          <FindingReason reason={unreadable} />
        </>
      )}
    </Callout>
  );
}
