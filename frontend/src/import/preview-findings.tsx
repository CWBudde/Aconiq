import { AlertTriangle, XCircle } from "lucide-react";
import type { ValidationIssue } from "@/model/types";
import { Callout } from "@/ui/callout";
import { FindingBody } from "@/ui/finding-reason";
import { LoadingLine } from "@/ui/loading-line";
import { ModelUncheckedCallout } from "@/ui/model-check-status";
import { m } from "@/i18n/messages";
import type { PreviewCheck } from "./use-preview-check";

/** How many validation errors the preview lists before it summarises the rest. */
const PREVIEW_ERROR_LIMIT = 5;

interface Findings {
  errors: ValidationIssue[];
  warnings: ValidationIssue[];
}

/**
 * What makes two findings one to the reader. One about the whole model counts
 * by its code and CRS: the bounds it names are the merged model's on one side
 * and the file's on the other.
 */
function identity(issue: ValidationIssue): string {
  return issue.featureId === ""
    ? `${issue.code} ${String(issue.params?.["crs"])}`
    : JSON.stringify(issue);
}

/** The findings of `a` that `b` has, or has not. */
function pick(a: Findings, b: Findings, shared: boolean): Findings {
  const inB = new Set([...b.errors, ...b.warnings].map(identity));
  const keep = (issue: ValidationIssue) => inB.has(identity(issue)) === shared;
  return { errors: a.errors.filter(keep), warnings: a.warnings.filter(keep) };
}

/**
 * What the check found, before the reader chooses.
 *
 * Add and Replace leave different models behind, and where there is a choice
 * each has an answer of its own (`replaceCheck`): a finding both share is listed once, and
 * one that holds for a single action under that action's name.
 */
export function PreviewFindings({
  check,
  replaceCheck,
  onRetry,
}: {
  check: PreviewCheck;
  replaceCheck: PreviewCheck | null;
  onRetry: () => void;
}) {
  if (replaceCheck === null) {
    return <CheckFindings check={check} onRetry={onRetry} />;
  }

  const add = m.action_import_add();
  const replace = m.action_import_replace();
  if (check.status === "checked" && replaceCheck.status === "checked") {
    return (
      <>
        <FindingCallouts
          findings={pick(check.report, replaceCheck.report, true)}
        />
        <FindingCallouts
          findings={pick(check.report, replaceCheck.report, false)}
          action={add}
        />
        <FindingCallouts
          findings={pick(replaceCheck.report, check.report, false)}
          action={replace}
        />
      </>
    );
  }
  if (check.status === replaceCheck.status) {
    return <CheckFindings check={check} onRetry={onRetry} />;
  }
  return (
    <>
      <CheckFindings check={check} action={add} onRetry={onRetry} />
      <CheckFindings check={replaceCheck} action={replace} onRetry={onRetry} />
    </>
  );
}

/** `action` names the one button the findings are about, where it is not both. */
function CheckFindings({
  check,
  action,
  onRetry,
}: {
  check: PreviewCheck;
  action?: string;
  onRetry: () => void;
}) {
  switch (check.status) {
    case "none":
      return null;
    case "checking":
      return (
        <LoadingLine
          role="status"
          text={forAction(m.status_model_checking(), action)}
        />
      );
    case "checked":
      return (
        <FindingCallouts
          findings={check.report}
          {...(action === undefined ? {} : { action })}
        />
      );
    case "unreadable":
    case "failed":
      return (
        <ModelUncheckedCallout
          unreadable={check.status === "unreadable" ? check.reason : null}
          text={forAction(m.msg_model_unchecked(), action)}
          onRetry={onRetry}
        />
      );
  }
}

function forAction(text: string, action: string | undefined): string {
  return action === undefined
    ? text
    : `${m.msg_import_only_for_action({ action })} ${text}`;
}

function FindingCallouts({
  findings: { errors, warnings },
  action,
}: {
  findings: Findings;
  action?: string;
}) {
  return (
    <>
      {errors.length > 0 ? (
        <Callout
          variant="destructive"
          icon={XCircle}
          title={forAction(
            m.status_validation_errors({ count: errors.length }),
            action,
          )}
        >
          <ul className="space-y-1">
            {/* The id is named but not linked. These features are not in the
                store yet — the reader has not chosen Add or Replace — so
                there is nothing for a map selection to open. The done step
                links the findings that survived the import. */}
            {errors.slice(0, PREVIEW_ERROR_LIMIT).map((e, i) => (
              <li key={i}>
                <FindingBody finding={e} />
                {e.featureId === "" ? null : (
                  <span className="font-mono text-xs opacity-80">
                    {e.featureId}
                  </span>
                )}
              </li>
            ))}
            {errors.length > PREVIEW_ERROR_LIMIT ? (
              <li className="text-muted-foreground">
                {m.msg_and_more({ count: errors.length - PREVIEW_ERROR_LIMIT })}
              </li>
            ) : null}
          </ul>
        </Callout>
      ) : null}

      {warnings.length > 0 ? (
        <Callout variant="warning" icon={AlertTriangle}>
          {forAction(
            m.msg_validation_warning_count({ count: warnings.length }),
            action,
          )}
        </Callout>
      ) : null}
    </>
  );
}
