import { Info } from "lucide-react";
import { Button } from "@/ui/components/button";
import { Card } from "@/ui/components/card";
import { Callout } from "@/ui/callout";
import { KeyValueList } from "@/ui/key-value-list";
import { PageHeader } from "@/ui/page-header";
import { countModelObjects } from "@/model/model-store";
import type { MergeSkips } from "@/model/model-store";
import type { CalcArea, ModelFeature, ModelReceiver } from "@/model/types";
import { m } from "@/i18n/messages";
import { PreviewFindings } from "./preview-findings";
import type { PreviewCheck } from "./use-preview-check";

/**
 * What confirming an LGLN load will do, planned by `planReplaceBuildings`
 * before the reader chooses — and what the data must be shown with.
 */
export interface LglnPreview {
  /** OSM buildings inside the box that the replacement removes. */
  removed: number;
  /** LGLN buildings that land (ids the workspace already holds are skipped). */
  added: number;
  /** False when the workspace is projected, so nothing could be compared. */
  comparable: boolean;
  tileCount: number;
  attribution: string;
}

/**
 * What the import found, before anything of it reaches the workspace: the
 * counts, the skipped features, and the validation findings.
 *
 * It holds no state. Every decision the reader can take from here — back, or
 * import — is the page's to make.
 */
export function PreviewStep({
  features,
  receivers,
  calcArea,
  skippedCount,
  check,
  replaceCheck = null,
  onRetryCheck,
  workspaceEmpty,
  mergeSkips,
  lgln = null,
  onBack,
  onAdd,
  onReplace,
  onReplaceBuildings,
}: {
  features: ModelFeature[];
  receivers: ModelReceiver[];
  calcArea: CalcArea | null;
  skippedCount: number;
  /** About what Add, or the only button there is, would store. */
  check: PreviewCheck;
  /**
   * About what Replace would store, where that is not the same: the two can
   * label one file's coordinates with different CRS. Null where one answer
   * holds for both.
   */
  replaceCheck?: PreviewCheck | null;
  /** Asks again after a check the kernel gave no answer to. */
  onRetryCheck: () => void;
  /** No workspace to lose: one button, and no confirmation. */
  workspaceEmpty: boolean;
  /** What Add would leave behind, so the reader reads it before choosing. */
  mergeSkips: MergeSkips;
  /**
   * Set when the import came from the LGLN tab. The choice between Add and
   * Replace then gives way to the one thing an LGLN load is for: replacing
   * the OSM buildings in its box, which {@link onReplaceBuildings} does.
   */
  lgln?: LglnPreview | null;
  onBack: () => void;
  onAdd: () => void;
  onReplace: () => void;
  onReplaceBuildings?: () => void;
}) {
  const countByKind = (kind: ModelFeature["kind"]) =>
    String(features.filter((f) => f.kind === kind).length);

  const skippedOnMerge = mergeSkips.features + mergeSkips.receivers;
  const importedCount = countModelObjects({ features, receivers, calcArea });

  // The reader decides on what the check found, so each button waits for its
  // own answer. A check that failed keeps nobody from importing: it says so.
  const checking = check.status === "checking";
  const replaceChecking = (replaceCheck ?? check).status === "checking";

  return (
    <div className="space-y-4">
      <PageHeader title={m.heading_import_preview()} />
      <Card className="space-y-3 p-4 text-sm">
        <p>
          {String(features.length)} {m.msg_features_normalized()}
        </p>
        {skippedCount > 0 ? (
          <p className="text-warning">
            {String(skippedCount)} {m.msg_features_skipped()}
          </p>
        ) : null}
        <KeyValueList
          items={[
            { label: m.label_sources(), value: countByKind("source") },
            {
              label: m.label_buildings(),
              value: countByKind("building"),
            },
            { label: m.label_barriers(), value: countByKind("barrier") },
            {
              label: m.label_ground_zones(),
              value: countByKind("ground-zone"),
            },
            // Receivers and the calculation area are counted because the
            // import now carries them. Listing only source/building/barrier
            // was true of the wizard that dropped the other two.
            {
              label: m.label_receivers(),
              value: String(receivers.length),
            },
            ...(calcArea === null
              ? []
              : [
                  {
                    label: m.label_calc_area(),
                    value: m.msg_calc_area_included(),
                  },
                ]),
          ]}
        />
      </Card>

      <PreviewFindings
        check={check}
        replaceCheck={replaceCheck}
        onRetry={onRetryCheck}
      />

      {lgln === null ? null : (
        <Callout variant="info" icon={Info}>
          <ul className="space-y-1">
            {lgln.comparable ? (
              <>
                <li>{m.msg_lgln_replaces_osm({ count: lgln.removed })}</li>
                <li>{m.msg_lgln_adds({ count: lgln.added })}</li>
              </>
            ) : (
              <li>{m.msg_lgln_workspace_projected()}</li>
            )}
          </ul>
          <p className="mt-2 text-xs text-muted-foreground">
            {m.msg_lgln_tiles_read({ count: lgln.tileCount })}{" "}
            {lgln.attribution}
          </p>
        </Callout>
      )}

      {/* What Add would skip, said here rather than in a dialog: the reader
          decides between Add and Replace on this screen, so this is where the
          consequence has to be readable. */}
      {!workspaceEmpty && (skippedOnMerge > 0 || mergeSkips.calcArea) ? (
        <Callout variant="info" icon={Info}>
          <ul className="space-y-1">
            {skippedOnMerge > 0 ? (
              <li>{m.msg_import_skips_existing({ count: skippedOnMerge })}</li>
            ) : null}
            {mergeSkips.calcArea ? (
              <li>{m.msg_import_skips_calc_area()}</li>
            ) : null}
          </ul>
        </Callout>
      ) : null}

      <div className="flex flex-wrap gap-2">
        <Button variant="ghost" onClick={onBack}>
          {m.action_back()}
        </Button>
        {/* An empty workspace gets one button and no dialog, because there is
            nothing to lose and therefore nothing to choose between: Add and
            Replace would do the same thing. The asymmetry is deliberate — the
            choice appears exactly when it has a consequence. */}
        {lgln !== null ? (
          // Named for what it does: with no OSM building in the box there is
          // nothing to replace, and the button is a plain import.
          // Disabled for a projected workspace: the buildings are in degrees
          // and would be stored as metres.
          <Button
            onClick={onReplaceBuildings}
            disabled={checking || !lgln.comparable}
          >
            {lgln.comparable && lgln.removed > 0
              ? m.action_import_lgln_apply()
              : m.action_import_features({ count: importedCount })}
          </Button>
        ) : workspaceEmpty ? (
          <Button onClick={onAdd} disabled={checking}>
            {m.action_import_features({ count: importedCount })}
          </Button>
        ) : (
          <>
            <Button onClick={onAdd} disabled={checking}>
              {m.action_import_add()}
            </Button>
            <Button
              variant="outline"
              onClick={onReplace}
              disabled={replaceChecking}
            >
              {m.action_import_replace()}
            </Button>
          </>
        )}
      </div>
    </div>
  );
}
