import { XCircle } from "lucide-react";
import { Link } from "react-router";
import { SELECT_PARAM } from "@/map/map-params";
import { useModelStore } from "@/model/model-store";
import { useModelValidation } from "@/model/use-model-validation";
import { Callout } from "@/ui/callout";
import { Button } from "@/ui/components/button";
import { FindingBody } from "@/ui/finding-reason";
import { LoadingLine } from "@/ui/loading-line";
import { ModelUncheckedCallout } from "@/ui/model-check-status";
import { m } from "@/i18n/messages";
import { landedFindings, type Landed } from "./landed";

/**
 * The errors left in the workspace after an import, by the workspace's own
 * check: the import is in the store by now, so each one that names a feature
 * links to the editor that can fix it.
 *
 * Only the import's own are listed (`landedFindings`). An error the workspace
 * had before is not this step's to report. A calculation area has no link:
 * the map has no editor for one.
 */
export function DoneFindings({ landed }: { landed: Landed }) {
  const { state, report, unreadable } = useModelValidation();
  const model = useModelStore();

  if (state === "checking") {
    return <LoadingLine role="status" text={m.status_model_checking()} />;
  }
  if (state === "unchecked") {
    return <ModelUncheckedCallout unreadable={unreadable} />;
  }

  if (report === null) return null;
  const { errors } = landedFindings(report, model, landed);
  if (errors.length === 0) return null;

  return (
    <Callout
      variant="destructive"
      icon={XCircle}
      className="text-left"
      title={m.status_validation_errors({ count: errors.length })}
    >
      <p>{m.msg_import_errors_remain()}</p>
      <ul className="mt-2 space-y-1">
        {errors.map((issue, i) => (
          <li key={i}>
            <FindingBody finding={issue} />
            {!landed.ids.has(issue.featureId) ? null : (
              <Button asChild variant="link" size="sm" className="h-auto p-0">
                <Link
                  to={`/model?${SELECT_PARAM}=${encodeURIComponent(issue.featureId)}`}
                >
                  {m.action_show_feature_on_map({ id: issue.featureId })}
                </Link>
              </Button>
            )}
          </li>
        ))}
      </ul>
    </Callout>
  );
}
