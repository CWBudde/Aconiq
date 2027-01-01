import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type MouseEvent as ReactMouseEvent,
} from "react";
import { AlertTriangle, Trash2, XCircle } from "lucide-react";
import { Link } from "react-router";
import type { RunSummary } from "@/api/client";
import { useReceiverTable } from "@/api/hooks";
import { RECEIVER_PARAM } from "@/results/results-params";
import { Button } from "@/ui/components/button";
import { ConfirmDialog } from "@/ui/confirm-dialog";
import { FindingBody } from "@/ui/finding-reason";
import { LoadingLine } from "@/ui/loading-line";
import { focusMainContent } from "@/ui/main-content";
import { Label } from "@/ui/components/label";
import { UnitInput } from "@/ui/components/unit-input";
import {
  UNIT_KILOMETERS_PER_HOUR,
  UNIT_METER,
  UNIT_PERCENT,
  UNIT_PER_HOUR,
} from "@/standards/units";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/ui/components/select";
import { Switch } from "@/ui/components/switch";
import { useModelStore } from "@/model/model-store";
import { useModelValidation } from "@/model/use-model-validation";
import type {
  GeometryType,
  ModelFeature,
  SourceType,
  ValidationIssue,
} from "@/model/types";
import { sourceTypeOfGeometry } from "@/model/types";
import {
  getFeatureBoolean,
  getFeatureNumber,
  getFeatureString,
  getInferredFlag,
  getReceiverString,
  getAcousticsReviewed,
  getStoredProperty,
  getRLS19ReviewRequired,
  markAcousticsReviewed,
  needsAcousticsReview,
  RLS19_JUNCTION_TYPES,
  RLS19_SURFACE_TYPES,
  setFeatureProperty,
  setReceiverProperty,
} from "@/model/source-acoustics";
import {
  hasDirectionalLines,
  linesLeftBehind,
} from "@/model/directional-sources";
import {
  BIMSCHV16_AREA_CATEGORIES,
  bimschv16AreaCategoryLabel,
  PROP_BIMSCHV16_AREA_CATEGORY,
} from "@/model/bimschv16";
import { useGlobalShortcut } from "@/ui/hooks/use-global-shortcut";
import {
  PROP_PARKING_FACILITY_TYPE,
  PROP_PARKING_MOVEMENTS_DAY,
  PROP_PARKING_MOVEMENTS_NIGHT,
  PROP_PARKING_NUM_SPACES,
  PROP_PARKING_TYPE,
  RLS19_PARKING_FACILITY_TYPES,
  RLS19_PARKING_LOT_TYPES,
} from "@/model/rls19-parking";
import {
  arrayPropertyLength,
  PROP_ELEVATION_M,
  PROP_SCHALL03_BASE_HEIGHT_M,
  PROP_SCHALL03_BRIDGE_MITIGATION,
  PROP_SCHALL03_BRIDGE_TYPE,
  PROP_SCHALL03_CURVE_RADIUS_M,
  PROP_SCHALL03_FAHRBAHN,
  PROP_SCHALL03_IS_STATION,
  PROP_SCHALL03_OPERATIONS,
  PROP_SCHALL03_PARALLEL_EDGES,
  PROP_SCHALL03_PERMANENTLY_SLOW,
  PROP_SCHALL03_REFLECTING_WALL,
  PROP_SCHALL03_REFLECTIVE,
  PROP_SCHALL03_S_FAHRBAHN,
  PROP_SCHALL03_STRECKE_MAX_KPH,
  PROP_SCHALL03_SURFACE,
  PROP_SCHALL03_THICKNESS_M,
  PROP_SCHALL03_TRACK_FEATURES,
  PROP_SCHALL03_WALL_SURFACE,
  PROP_SCHALL03_WATER_BODY_FRACTION,
  SCHALL03_FAHRBAHN_TYPES,
  SCHALL03_S_FAHRBAHN_TYPES,
  SCHALL03_SURFACE_TYPES,
  SCHALL03_WALL_SURFACES,
  isRailSource,
} from "@/model/schall03";
import {
  featureBBox,
  retracedFromImagery,
  sourceEvidence,
  sourceReviewStatus,
  withSourceReviewStatus,
  type SourceReviewStatus,
} from "@/model/source-review";
import { kindLabel } from "./kind-label";
import { MapPanel } from "./map-panel";
import { TracedFromOrthophotoField } from "./traced-evidence";
import type { ReshapeNote } from "./use-geometry-edit";
import { useOrthophotoShown, useTracedEvidence } from "./use-traced-evidence";
import { m } from "@/i18n/messages";

// Message functions are resolved against the *current* locale, so they must be
// called during render. Calling them here at module scope froze both label sets
// to whatever locale was active at import time: switching to German relabelled
// the rest of the app and left this editor in English until a full reload.
// `draw-toolbar.tsx` has the pattern these follow, and it is also why every
// field table below holds a label *function* rather than a string.
function vehicleClassLabel(
  vehicleClass: "pkw" | "lkw1" | "lkw2" | "krad",
): string {
  switch (vehicleClass) {
    case "pkw":
      return m.label_vehicle_class_pkw();
    case "lkw1":
      return m.label_vehicle_class_lkw1();
    case "lkw2":
      return m.label_vehicle_class_lkw2();
    case "krad":
      return m.label_vehicle_class_krad();
  }
}

function sourceTypeLabel(sourceType: SourceType): string {
  switch (sourceType) {
    case "point":
      return m.option_source_type_point();
    case "line":
      return m.option_source_type_line();
    case "area":
      return m.option_source_type_area();
  }
}

interface FeatureEditorProps {
  featureId: string | null;
  onClose: () => void;
  /**
   * The run whose levels the map is currently drawing, or `null`.
   *
   * Only the receiver branch uses it, and only to offer the way on to that
   * receiver's row. It is a prop rather than something this file resolves
   * because the fallback to the newest completed run is `ResultLayers`'s
   * decision — two components answering "which run is on screen" separately
   * is how the editor would come to link to a run the map is not drawing.
   */
  resultRun?: RunSummary | null;
  /**
   * Selects another feature — the forward road after a split into
   * directions, which replaces the one this panel was opened for.
   */
  onSelect?: (featureId: string) => void;
  /**
   * Why select mode, which is armed, cannot reshape this feature or holds its
   * corners back, or null. The click that shows no handles on the map is the one
   * that opens this panel.
   */
  reshapeNote?: ReshapeNote | null;
}

function reshapeNoteText(note: ReshapeNote): string {
  switch (note) {
    case "parts":
      return m.msg_reshape_obstacle_parts();
    case "hole":
      return m.msg_reshape_obstacle_hole();
    case "facade":
      return m.msg_reshape_obstacle_facade();
    case "refused":
      return m.msg_reshape_obstacle_refused();
    case "crossing":
      return m.msg_reshape_crossing();
  }
}

export function FeatureEditor({
  featureId,
  onClose,
  resultRun = null,
  onSelect,
  reshapeNote = null,
}: FeatureEditorProps) {
  const feature = useModelStore((s) =>
    featureId ? s.getFeatureById(featureId) : undefined,
  );
  const receiver = useModelStore((s) =>
    featureId && !feature ? s.getReceiverById(featureId) : undefined,
  );
  const removeFeature = useModelStore((s) => s.removeFeature);

  const handleDelete = useCallback(() => {
    if (!feature) return;
    removeFeature(feature.id);
    onClose();
  }, [feature, removeFeature, onClose]);

  if (receiver) {
    return (
      <ReceiverEditor
        receiverId={receiver.id}
        resultRun={resultRun}
        reshapeNote={reshapeNote}
        onClose={onClose}
      />
    );
  }

  if (!feature) return null;

  return (
    <EditorPanel title={kindLabel(feature.kind)} onClose={onClose}>
      <IdentityFields
        id={feature.id}
        geometry={feature.geometry.type}
        reshapeNote={reshapeNote}
      />
      <FeatureIssues featureId={feature.id} />
      <FeatureFields feature={feature} onSelect={onSelect} />
      <DeleteButton
        title={m.confirm_delete_feature_title()}
        description={m.confirm_delete_feature_desc({
          kind: kindLabel(feature.kind),
          id: feature.id,
        })}
        onDelete={handleDelete}
      />
    </EditorPanel>
  );
}

function ReceiverEditor({
  receiverId,
  resultRun,
  reshapeNote,
  onClose,
}: {
  receiverId: string;
  resultRun: RunSummary | null;
  reshapeNote: ReshapeNote | null;
  onClose: () => void;
}) {
  const receiver = useModelStore((s) => s.getReceiverById(receiverId));
  const updateReceiver = useModelStore((s) => s.updateReceiver);
  const removeReceiver = useModelStore((s) => s.removeReceiver);

  const [heightValue, setHeightValue] = useState(
    String(receiver?.heightM ?? "4"),
  );

  useEffect(() => {
    if (receiver) {
      setHeightValue(String(receiver.heightM));
    }
  }, [receiver, receiver?.heightM]);

  const handleHeightBlur = useCallback(() => {
    if (!receiver) return;
    const num = parseFloat(heightValue);
    if (Number.isFinite(num) && num > 0) {
      updateReceiver({ ...receiver, heightM: num });
    }
  }, [receiver, heightValue, updateReceiver]);

  const handleDelete = useCallback(() => {
    removeReceiver(receiverId);
    onClose();
  }, [receiverId, removeReceiver, onClose]);

  // `updateReceiver` is a full-object replace through the command stack, so
  // the write is the whole receiver with one property changed — one undoable
  // edit, the same as a feature's.
  const handleAreaCategory = useCallback(
    (value: string | undefined) => {
      if (!receiver) return;
      updateReceiver(
        setReceiverProperty(receiver, PROP_BIMSCHV16_AREA_CATEGORY, value),
      );
    },
    [receiver, updateReceiver],
  );

  if (!receiver) return null;

  return (
    <EditorPanel title={m.label_receiver()} onClose={onClose}>
      <IdentityFields
        id={receiver.id}
        geometry={receiver.geometry.type}
        reshapeNote={reshapeNote}
      />
      <FeatureIssues featureId={receiver.id} />
      <div className="grid gap-1.5">
        <Label htmlFor="receiver-height" className="text-xs">
          {m.label_height_m()}
        </Label>
        <UnitInput
          id="receiver-height"
          type="number"
          step="0.1"
          min="0.1"
          className="h-8 text-xs"
          unit={UNIT_METER}
          unitId="receiver-height-unit"
          aria-describedby="receiver-height-unit"
          value={heightValue}
          onChange={(e) => {
            setHeightValue(e.target.value);
          }}
          onBlur={handleHeightBlur}
        />
      </div>
      <PropertySelectField
        fieldId={`${receiver.id}-${PROP_BIMSCHV16_AREA_CATEGORY}`}
        spec={RECEIVER_AREA_CATEGORY_FIELD}
        value={getReceiverString(receiver, PROP_BIMSCHV16_AREA_CATEGORY)}
        helper={m.msg_bimschv16_area_category_absent()}
        onCommit={handleAreaCategory}
      />
      {/* Mounted only when a run is on screen, which is also what keeps the
          table request from being made on a map with no results drawn. */}
      {resultRun === null ? null : (
        <ShowInResultsLink receiverId={receiver.id} run={resultRun} />
      )}
      <DeleteButton
        title={m.confirm_delete_receiver_title()}
        description={m.confirm_delete_receiver_desc({ id: receiver.id })}
        onDelete={handleDelete}
      />
    </EditorPanel>
  );
}

/**
 * The way from a receiver on the map to its row in the results table.
 *
 * The editor is where this lives because a click on a model receiver opens the
 * editor rather than navigating — that is the map's one precedence rule, and
 * it is the right way round: the editor is the only thing that can change the
 * receiver, and most of a run's rows are `auto-grid` receivers that reach the
 * table by the click itself, having no model object to open.
 *
 * **A real `<a>`, never a button that navigates.** `/model` and `/results` are
 * separate routes, so this is a navigation, and a button has no href to copy,
 * no middle-click, no context menu and no entry in a screen reader's links
 * rotor. No axe rule catches the substitution — `receiver-table.tsx` makes the
 * same argument for the link going the other way, and it holds in both
 * directions or in neither.
 *
 * **Offered only for an id the run's table holds**, which is the mirror of
 * `useSelectableIds` in `results/receiver-table.tsx`, and the same honesty
 * rule read from the other end. A receiver drawn after the run,
 * or one outside its calculation area, has no row: the link would navigate,
 * strip its parameter and mark nothing — a promise the page cannot keep. The
 * whole table is read to answer that, which sounds heavy for a membership
 * test, but `ResultLayers` is already drawing this run's levels from the same
 * artifact through the same query cache, so the answer is in memory by the
 * time the editor can be open at all.
 */
function ShowInResultsLink({
  receiverId,
  run,
}: {
  receiverId: string;
  run: RunSummary;
}) {
  const artifact = run.artifacts.find(
    (candidate) => candidate.kind === "run.result.receiver_table_json",
  );
  const { data } = useReceiverTable(artifact?.id ?? null);

  // Absent while the table is still loading, and absent for good for a run
  // that never wrote one. Both are "no row to point at" and neither is worth a
  // sentence in a panel this narrow.
  if (!data?.records.some((record) => record.id === receiverId)) return null;

  const params = new URLSearchParams({ [RECEIVER_PARAM]: receiverId });

  return (
    <Link
      to={`/results/${encodeURIComponent(run.id)}?${params.toString()}`}
      className="rounded-sm text-xs underline decoration-dotted underline-offset-2 hover:decoration-solid focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {m.action_show_receiver_in_results({ id: receiverId })}
    </Link>
  );
}

/**
 * The docked editor shell: one `MapPanel` for the feature and the receiver
 * branch alike.
 *
 * **Docked, not floating over the controls.** It used to be anchored to the
 * top-right corner, which is where MapLibre's navigation control and the layer
 * control already are — opening the editor buried both. It now fills what the
 * notices leave of a column down the left of the canvas (`pages/map.tsx`),
 * clear of the validation panel below, and scrolls on its own: the source field
 * groups are long, and a panel that grows past the viewport cannot reach its own
 * delete button.
 *
 * **`role="dialog"` with a focus trap and Escape**, because it behaves as one:
 * it opens on a selection, it is the only thing that can edit that selection,
 * and it closes. The trap is a React `onKeyDown` on the panel rather than a
 * document listener, which is what keeps the delete confirmation working — the
 * `AlertDialog` portals its content outside this subtree, so the `contains`
 * guard below skips a key pressed inside it and Radix keeps its own trap and
 * its own Escape.
 *
 * The notices above it are part of the round Tab makes, because one of them is
 * about the reshape that closing the editor would end.
 *
 * It is deliberately *not* `aria-modal`: the map behind it stays pannable and
 * the toolbar reachable, and claiming modality would tell a screen reader the
 * rest of the page had gone away when it has not.
 */
function EditorPanel({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  const headingId = useId();

  // Focus lands on the panel itself rather than on the first field: the panel
  // opens from a click on the map, and dropping the caret into a number input
  // would make the next keystroke an edit.
  useEffect(() => {
    panelRef.current?.focus();
  }, []);

  const handleKeyDown = useCallback(
    (event: ReactKeyboardEvent<HTMLDivElement>) => {
      const panel = panelRef.current;
      if (!panel) return;
      // React bubbles synthetic events through portals, so without this a key
      // pressed in the delete confirmation would also reach the trap below.
      if (!panel.contains(event.target as Node)) return;

      if (event.key === "Escape") {
        event.stopPropagation();
        onClose();
        focusMainContent();
        return;
      }

      if (event.key !== "Tab") return;

      const focusable = focusableWithin(panel);
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (!first || !last) {
        event.preventDefault();
        panel.focus();
        return;
      }

      // They come before the panel, so the browser leads from them into it.
      const notices =
        panel.parentElement?.querySelector<HTMLElement>("[data-map-notices]");
      const above = notices ? focusableWithin(notices) : [];

      const active = document.activeElement;
      if (event.shiftKey && (active === first || active === panel)) {
        event.preventDefault();
        (above.at(-1) ?? last).focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        (above[0] ?? first).focus();
      }
    },
    [onClose],
  );

  return (
    <MapPanel
      ref={panelRef}
      position="top-left"
      inset="static"
      className="pointer-events-auto flex min-h-[min(12rem,50%)] w-80 max-w-full flex-1 flex-col overflow-y-auto p-4"
      role="dialog"
      aria-labelledby={headingId}
      tabIndex={-1}
      onKeyDown={handleKeyDown}
    >
      <div className="mb-3 flex items-center justify-between">
        <h3 id={headingId} className="text-sm font-semibold capitalize">
          {title}
        </h3>
        <Button
          variant="ghost"
          size="sm"
          onClick={onClose}
          aria-label={m.tooltip_close_editor()}
        >
          &times;
        </Button>
      </div>
      <div className="space-y-3">{children}</div>
    </MapPanel>
  );
}

const FOCUSABLE_SELECTOR = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  '[tabindex]:not([tabindex="-1"])',
].join(",");

/** Tab stops inside the element, in document order. */
function focusableWithin(panel: HTMLElement): HTMLElement[] {
  return [...panel.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)].filter(
    (element) =>
      element.getAttribute("aria-hidden") !== "true" && !element.hidden,
  );
}

function IdentityFields({
  id,
  geometry,
  reshapeNote,
}: {
  id: string;
  geometry: GeometryType | "Point";
  reshapeNote: ReshapeNote | null;
}) {
  return (
    <>
      <div>
        <Label className="text-xs text-muted-foreground">{m.label_id()}</Label>
        <p className="font-mono text-xs">{id}</p>
      </div>
      <div>
        <Label className="text-xs text-muted-foreground">
          {m.label_geometry()}
        </Label>
        <p className="text-xs">{geometry}</p>
        {/* The live region is there before its text, so that it is announced. */}
        <div role="status">
          {reshapeNote !== null ? (
            <p className="mt-1 rounded-md border bg-muted/30 p-2 text-2xs leading-relaxed">
              {reshapeNoteText(reshapeNote)}
            </p>
          ) : null}
        </div>
      </div>
    </>
  );
}

/**
 * What the validator says about *this* feature, on the panel that can fix it.
 *
 * The workspace's validation panel lists every finding in the model and offers
 * a "go to" that opens this editor — so the reader arrives here knowing there
 * is a problem and with nothing on the panel repeating what it was. A Parkplatz
 * missing its `rls19_parking_num_spaces` is the case that made this
 * unavoidable: the field is now here, and so is the sentence asking for it.
 *
 * The sentences come from the catalogue the workspace panel reads, so the two
 * cannot word one finding differently. Findings from before the last edit stay
 * until the new answer is in, and say that they are.
 */
function FeatureIssues({ featureId }: { featureId: string }) {
  const { state, report } = useModelValidation();
  if (report === null) return null;

  const issues: ValidationIssue[] = [...report.errors, ...report.warnings]
    .filter((issue) => issue.featureId === featureId)
    .sort((a, b) => a.code.localeCompare(b.code));
  if (issues.length === 0) return null;

  return (
    <section
      aria-label={m.label_validation()}
      className="space-y-2 rounded-md border bg-muted/30 p-2"
    >
      {state === "checking" ? (
        <LoadingLine
          role="status"
          text={m.status_model_checking()}
          className="text-2xs"
        />
      ) : null}
      {/* The code is not a key: a Parkplatz missing both movement rates carries
          `parking.movements.missing` twice, once per period, and keying on the
          code alone made React drop one of the two — so the panel asked for
          half of what the run needs. */}
      {issues.map((issue, index) => (
        <div
          key={`${issue.code}-${String(index)}`}
          className="flex items-start gap-2"
        >
          {issue.level === "error" ? (
            <XCircle
              aria-hidden="true"
              className="mt-0.5 size-3.5 shrink-0 text-destructive"
            />
          ) : (
            <AlertTriangle
              aria-hidden="true"
              className="mt-0.5 size-3.5 shrink-0 text-warning"
            />
          )}
          <div className="min-w-0">
            <FindingBody className="text-2xs leading-relaxed" finding={issue} />
            <p className="break-all font-mono text-2xs text-muted-foreground">
              {issue.code}
            </p>
          </div>
        </div>
      ))}
    </section>
  );
}

interface FeatureFieldsProps {
  feature: ModelFeature;
  onSelect?: ((featureId: string) => void) | undefined;
}

function FeatureFields({ feature, onSelect }: FeatureFieldsProps) {
  switch (feature.kind) {
    case "source":
      return <SourceFields feature={feature} onSelect={onSelect} />;
    case "building":
      return (
        <>
          <HeightField feature={feature} />
          <Schall03BuildingFields feature={feature} />
          <FacadeElevationButton buildingId={feature.id} />
        </>
      );
    case "barrier":
      return (
        <>
          <HeightField feature={feature} />
          <Schall03BarrierFields feature={feature} />
        </>
      );
    case "ground-zone":
      // No height: a ground zone is a footprint on the ground, not an object
      // sound travels around. Its whole payload is the one factor.
      return <NumberFieldGrid feature={feature} fields={[GROUND_ZONE_FIELD]} />;
  }
}

function SourceFields({ feature, onSelect }: FeatureFieldsProps) {
  // Derived rather than chosen: a `LineString` is a line source and can be
  // nothing else. The select this replaces could be set to `area` on one, which
  // produced a model the map drew happily and `aconiq run` refused with
  // `source.geometry.mismatch`.
  const derived = sourceTypeOfGeometry(feature.geometry.type);

  return (
    <div className="space-y-3">
      <DerivedSourceType feature={feature} derived={derived} />
      <DirectionalLinesNote feature={feature} />
      {sourceReviewStatus(feature) !== undefined ? (
        <SourceReviewFields feature={feature} />
      ) : null}
      {derived === "line" ? (
        <>
          <RLS19RoadFields feature={feature} onSelect={onSelect} />
          <Schall03TrackFields feature={feature} />
        </>
      ) : null}
      {derived === "area" ? <RLS19ParkingFields feature={feature} /> : null}
    </div>
  );
}

/**
 * What a road with directional lines is owed: that an RLS-19 run computes those
 * and not the line the map lets the reader move, and, once they have moved it,
 * that the others did not follow.
 *
 * The live region is there before its text, and the text does not change while
 * a drag goes on, so a screen reader hears it once.
 */
function DirectionalLinesNote({ feature }: { feature: ModelFeature }) {
  if (!hasDirectionalLines(feature)) return null;

  return (
    <div className="space-y-1 rounded-md border bg-muted/30 p-2 text-2xs leading-relaxed">
      <p>{m.msg_directional_lines_note()}</p>
      <div role="status">
        {linesLeftBehind(feature) ? (
          <p className="text-warning">
            {m.msg_directional_lines_left_behind()}
          </p>
        ) : null}
      </div>
    </div>
  );
}

/**
 * The derived source type, and the one repair the derivation makes possible.
 *
 * Reading it from the geometry is not enough on its own: a model imported with
 * `source_type: area` on a `LineString` still carries that property, and
 * without a way to write the derived value the panel would show the
 * contradiction and leave the reader unable to resolve it. So the mismatch
 * offers the correction explicitly rather than applying it on open — a silent
 * write would make the project dirty for a panel that was merely looked at.
 */
function DerivedSourceType({
  feature,
  derived,
}: {
  feature: ModelFeature;
  derived: SourceType;
}) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const declared = feature.sourceType;
  const mismatch = declared !== derived;

  const applyDerived = useCallback(() => {
    updateFeature({ ...feature, sourceType: derived });
  }, [derived, feature, updateFeature]);

  // The value names itself after the label: a read-only value with a loose
  // `<Label>` beside it is announced as bare text, and "Point" on this panel is
  // also the geometry type one row above.
  const labelId = `${feature.id}-source-type-label`;

  return (
    <div className="grid gap-1">
      <Label id={labelId} className="text-xs">
        {m.label_source_type()}
      </Label>
      <p
        id={`${feature.id}-source-type`}
        aria-labelledby={labelId}
        className="text-xs"
      >
        {sourceTypeLabel(derived)}
      </p>
      <p className="text-2xs text-muted-foreground">
        {m.msg_source_type_derived()}
      </p>
      {mismatch ? (
        <Button
          variant="outline"
          size="sm"
          className="mt-1 h-7 text-2xs"
          onClick={applyDerived}
        >
          {m.action_apply_derived_source_type()}
        </Button>
      ) : null}
    </div>
  );
}

// --- Field tables -----------------------------------------------------------
//
// The fields are data, not markup. Sixteen hand-written `PropertyNumberField`
// blocks is how `speed_krad_kph` ends up with the `min` of a traffic count and
// nobody sees it in the diff; a row in a table is read against its neighbours.
// Every label is a function so it resolves in the locale that is active when
// the panel renders.

interface NumberFieldSpec {
  propertyKey: string;
  /** Older spellings the same value arrives under; replaced on write. */
  aliases?: string[];
  label: () => string;
  /**
   * The unit symbol, rendered on the control by `UnitInput` rather than in the
   * label. Spelled as `framework.Unit*` spells it — `1/h`, not `Fz/h` — because
   * the backend owns that vocabulary and two spellings of one unit reaching a
   * reader is the defect the shared constants exist to prevent.
   */
  unit?: string;
  min?: number;
  max?: number;
  step?: number;
  /**
   * True where only whole numbers are legal — a Tabelle row index, a count of
   * Stellplätze. Deliberately not inferred from `step`, which is the stepper
   * increment and nothing more: `schall03_strecke_max_kph` steps by 1 from a
   * `min` of 0.1, and reading `step` as a constraint would refuse 0.1 itself.
   */
  integer?: boolean;
  /**
   * What the field says below itself when the value is neither set nor
   * inferred. The default is "the run's default applies"; a property that has
   * no default states its own rule here.
   */
  helper?: () => string;
  /** False where an empty field is not "use the run default". */
  defaultable?: boolean;
}

interface SelectFieldSpec {
  propertyKey: string;
  aliases?: string[];
  label: () => string;
  options: readonly string[];
  /**
   * What an option reads as, where the stored value is not itself readable.
   * The default is the value — `schwellengleis`, `park-and-ride` — which is
   * what a Schall 03 or RLS-19 vocabulary is already written as.
   */
  optionLabel?: (option: string) => string;
  /** The option that clears the property. */
  emptyLabel?: () => string;
  helper?: () => string;
}

interface BooleanFieldSpec {
  propertyKey: string;
  label: () => string;
  helper?: () => string;
}

const VEHICLE_CLASSES = ["pkw", "lkw1", "lkw2", "krad"] as const;

const SPEED_FIELDS: NumberFieldSpec[] = VEHICLE_CLASSES.map((vehicleClass) => ({
  propertyKey: `speed_${vehicleClass}_kph`,
  label: () => vehicleClassLabel(vehicleClass),
  unit: UNIT_KILOMETERS_PER_HOUR,
  min: 0.1,
  step: 1,
}));

const TRAFFIC_DAY_FIELDS: NumberFieldSpec[] = VEHICLE_CLASSES.map(
  (vehicleClass) => ({
    propertyKey: `traffic_day_${vehicleClass}`,
    label: () => vehicleClassLabel(vehicleClass),
    unit: UNIT_PER_HOUR,
    min: 0,
    step: 1,
  }),
);

const TRAFFIC_NIGHT_FIELDS: NumberFieldSpec[] = VEHICLE_CLASSES.map(
  (vehicleClass) => ({
    propertyKey: `traffic_night_${vehicleClass}`,
    label: () => vehicleClassLabel(vehicleClass),
    unit: UNIT_PER_HOUR,
    min: 0,
    step: 1,
  }),
);

const ROAD_UNIFORM_SPEED_FIELD: NumberFieldSpec = {
  propertyKey: "road_speed_kph",
  label: m.label_uniform_speed_kph,
  unit: UNIT_KILOMETERS_PER_HOUR,
  min: 0.1,
  step: 1,
};

// ±12 % is the range Tabelle 3 tabulates. Outside it RLS-19 has no correction
// to apply, so a larger value is a unit error rather than a steeper road.
const ROAD_GRADIENT_FIELD: NumberFieldSpec = {
  propertyKey: "gradient_percent",
  aliases: ["road_gradient_percent"],
  label: m.label_gradient_percent,
  unit: UNIT_PERCENT,
  min: -12,
  max: 12,
  step: 0.1,
};

const ROAD_JUNCTION_DISTANCE_FIELD: NumberFieldSpec = {
  propertyKey: "junction_distance_m",
  aliases: ["road_junction_distance_m"],
  label: m.label_junction_distance_m,
  unit: UNIT_METER,
  min: 0,
  step: 1,
};

// What `road.MultipleReflectionSurcharge` reads. No run has a default for
// either: a road without both has no surcharge.
const ROAD_REFLECTION_FIELDS: NumberFieldSpec[] = [
  {
    propertyKey: "building_height_m",
    label: m.label_road_building_height_m,
    unit: UNIT_METER,
    min: 0,
    step: 0.1,
    defaultable: false,
    helper: m.msg_road_building_height_helper,
  },
  {
    propertyKey: "street_width_m",
    label: m.label_street_width_m,
    unit: UNIT_METER,
    min: 0,
    step: 0.1,
    defaultable: false,
    helper: m.msg_street_width_helper,
  },
];

/**
 * The surcharge in dB this editor used to offer. No run has read it since the
 * surcharge is computed from the two lengths above, so it has no field any more;
 * a model that carries it keeps it until the reader removes it, which is what
 * answers `source.rls19.reflection_surcharge.unread`.
 */
const PROP_UNREAD_REFLECTION_SURCHARGE = "reflection_surcharge_db";

const ROAD_SURFACE_FIELD: SelectFieldSpec = {
  propertyKey: "surface_type",
  aliases: ["road_surface_type"],
  label: m.label_surface_type,
  options: RLS19_SURFACE_TYPES,
};

// The lanes of the line's own direction group, never of the whole road:
// `resolveRLS19LaneCount` reads it so, and offsets the source line by it.
// Empty is unset — the line is the source line.
const ROAD_LANE_COUNT_FIELD: NumberFieldSpec = {
  propertyKey: "lane_count",
  label: m.label_lane_count,
  min: 1,
  step: 1,
  integer: true,
  helper: m.msg_lane_count_helper,
};

const ROAD_JUNCTION_TYPE_FIELD: SelectFieldSpec = {
  propertyKey: "junction_type",
  aliases: ["road_junction_type"],
  label: m.label_junction_type,
  options: RLS19_JUNCTION_TYPES,
};

/**
 * The reader's sign-off on acoustics an import had to guess.
 *
 * A button and not one more switch among the fields, because "I have looked at
 * this" is a judgement about the section rather than a value in it — and
 * because the thing it answers is the warning directly above it.
 *
 * It is offered whenever the import left its mark, signed off or not, so the
 * decision stays visible and reversible. The alternative — hiding the control
 * once the warning goes — would make an accidental click on 608 sources
 * something only the undo stack could explain.
 */
function AcousticsReviewNotice({ feature }: { feature: ModelFeature }) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const reviewed = getAcousticsReviewed(feature);

  const handleClick = useCallback(() => {
    updateFeature(markAcousticsReviewed(feature, !reviewed));
  }, [feature, reviewed, updateFeature]);

  return (
    <div className="flex items-start justify-between gap-2 pt-1">
      {reviewed ? (
        <p className="text-2xs leading-relaxed text-muted-foreground">
          {m.msg_source_acoustics_reviewed()}
        </p>
      ) : null}
      <Button
        variant={reviewed ? "ghost" : "outline"}
        size="sm"
        className="h-6 shrink-0 px-2 text-2xs"
        onClick={handleClick}
      >
        {reviewed
          ? m.action_unmark_acoustics_reviewed()
          : m.action_mark_acoustics_reviewed()}
      </Button>
    </div>
  );
}

const REVIEW_OPTIONS: { status: SourceReviewStatus; label: () => string }[] = [
  { status: "proposed", label: m.option_review_proposed },
  { status: "confirmed", label: m.option_review_confirmed },
  { status: "rejected", label: m.option_review_rejected },
];

/**
 * A source traced from imagery (P18 E2): its review state, which a person sets
 * here, and the evidence it was read from, which nobody edits. Three pressed
 * buttons rather than a select, like the basemap picker: the states are few,
 * exclusive, and each is one click.
 */
function SourceReviewFields({ feature }: { feature: ModelFeature }) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const status = sourceReviewStatus(feature);
  const evidence = sourceEvidence(feature);

  return (
    <FieldSection
      title={m.label_source_review()}
      note={m.msg_source_review_note()}
    >
      <div
        role="group"
        aria-label={m.label_source_review()}
        className="grid grid-cols-3 gap-0.5"
      >
        {REVIEW_OPTIONS.map((option) => {
          const active = status === option.status;
          return (
            <Button
              key={option.status}
              variant={active ? "default" : "outline"}
              size="sm"
              className="h-7 px-2 text-xs"
              aria-pressed={active}
              onClick={() => {
                if (!active) {
                  updateFeature(withSourceReviewStatus(feature, option.status));
                }
              }}
            >
              {option.label()}
            </Button>
          );
        })}
      </div>
      {evidence.length > 0 ? (
        <FieldGroup label={m.label_source_evidence()}>
          <ul className="space-y-1.5">
            {evidence.map((entry, index) => (
              <EvidenceEntry key={index} entry={entry} />
            ))}
          </ul>
        </FieldGroup>
      ) : null}
    </FieldSection>
  );
}

function EvidenceEntry({ entry }: { entry: Record<string, unknown> }) {
  const text = (key: string): string | undefined => {
    const value = entry[key];
    return typeof value === "string" && value !== "" ? value : undefined;
  };
  const sourceId = text("source_id");
  const hash = text("content_sha256");
  const note = text("note");

  return (
    <li className="space-y-0.5 text-2xs leading-relaxed text-muted-foreground">
      <p>
        <span className="font-medium text-foreground">
          {text("kind") ?? "?"}
        </span>
        {text("retrieved_at") !== undefined
          ? ` · ${text("retrieved_at") ?? ""}`
          : ""}
      </p>
      {text("attribution") !== undefined ? <p>{text("attribution")}</p> : null}
      {sourceId?.startsWith("https://") === true ? (
        <a
          href={sourceId}
          target="_blank"
          rel="noreferrer"
          className="block truncate underline"
        >
          {sourceId}
        </a>
      ) : null}
      {hash !== undefined ? (
        <p className="font-mono">{`sha256 ${hash.slice(0, 16)}…`}</p>
      ) : null}
      {hash === undefined && note !== undefined ? (
        <p className="text-warning">{m.msg_evidence_no_hash({ note })}</p>
      ) : null}
    </li>
  );
}

function RLS19RoadFields({ feature, onSelect }: FeatureFieldsProps) {
  const imported = getRLS19ReviewRequired(feature);
  return (
    <FieldSection
      title={m.label_section_source_acoustics()}
      note={m.msg_source_acoustics_defaults()}
      warning={
        needsAcousticsReview(feature)
          ? m.msg_source_acoustics_review_required()
          : undefined
      }
      action={
        imported ? <AcousticsReviewNotice feature={feature} /> : undefined
      }
    >
      {/* A rail line is a line source too, and has no road's lanes. */}
      {isRailSource(feature) ? null : (
        <>
          <PropertyNumberField feature={feature} spec={ROAD_LANE_COUNT_FIELD} />
          <SplitRoadButton featureId={feature.id} onSelect={onSelect} />
          <RoadTraceOffer key={feature.id} feature={feature} />
        </>
      )}
      <FeatureSelectField feature={feature} spec={ROAD_SURFACE_FIELD} />
      <PropertyNumberField feature={feature} spec={ROAD_UNIFORM_SPEED_FIELD} />
      <NumberFieldGrid feature={feature} fields={SPEED_FIELDS} columns={2} />
      <PropertyNumberField feature={feature} spec={ROAD_GRADIENT_FIELD} />
      <FeatureSelectField feature={feature} spec={ROAD_JUNCTION_TYPE_FIELD} />
      <PropertyNumberField
        feature={feature}
        spec={ROAD_JUNCTION_DISTANCE_FIELD}
      />
      <RoadReflectionFields feature={feature} />
      <FieldGroup label={m.param_group_traffic_day()}>
        <NumberFieldGrid
          feature={feature}
          fields={TRAFFIC_DAY_FIELDS}
          columns={2}
        />
      </FieldGroup>
      <FieldGroup label={m.param_group_traffic_night()}>
        <NumberFieldGrid
          feature={feature}
          fields={TRAFFIC_NIGHT_FIELDS}
          columns={2}
        />
      </FieldGroup>
    </FieldSection>
  );
}

/**
 * The inputs of the Mehrfachreflexionszuschlag.
 *
 * A rail line has none, and `street_width_m` written on one makes an RLS-19 run
 * refuse it as both road and rail. So a rail line is offered no field, except
 * for a value it already carries: clearing that one is the repair.
 */
function RoadReflectionFields({ feature }: { feature: ModelFeature }) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const titleId = useId();
  const ruleId = useId();
  const unreadId = useId();

  const fields = isRailSource(feature)
    ? ROAD_REFLECTION_FIELDS.filter(
        ({ propertyKey }) =>
          getStoredProperty(feature, propertyKey) !== undefined,
      )
    : ROAD_REFLECTION_FIELDS;
  const unread = getStoredProperty(feature, PROP_UNREAD_REFLECTION_SURCHARGE);

  const removeUnread = useCallback(
    (event: ReactMouseEvent<HTMLButtonElement>) => {
      // The button goes with the value. Focus left on it would fall to
      // `<body>`, out of reach of the panel's Escape and Tab trap.
      event.currentTarget
        .closest<HTMLElement>('[role="dialog"]')
        ?.focus({ preventScroll: true });
      updateFeature(
        setFeatureProperty(
          feature,
          PROP_UNREAD_REFLECTION_SURCHARGE,
          undefined,
        ),
      );
    },
    [feature, updateFeature],
  );

  if (fields.length === 0 && unread === undefined) return null;

  return (
    <div
      role="group"
      aria-labelledby={titleId}
      aria-describedby={fields.length > 0 ? ruleId : undefined}
      className="space-y-2"
    >
      <p
        id={titleId}
        className="text-2xs font-medium uppercase tracking-wide text-muted-foreground"
      >
        {m.label_group_reflection_surcharge()}
      </p>
      {fields.length > 0 ? (
        <>
          <p
            id={ruleId}
            className="text-2xs leading-relaxed text-muted-foreground"
          >
            {m.msg_reflection_surcharge_rule()}
          </p>
          <NumberFieldGrid feature={feature} fields={fields} columns={2} />
        </>
      ) : null}
      {unread !== undefined ? (
        <div className="space-y-1">
          <p
            id={unreadId}
            className="break-words text-2xs leading-relaxed text-warning"
          >
            {m.msg_reflection_surcharge_db_stored({
              value:
                typeof unread === "string" ? unread : JSON.stringify(unread),
            })}
          </p>
          <Button
            variant="outline"
            size="sm"
            className="h-7 text-2xs"
            aria-describedby={unreadId}
            onClick={removeUnread}
          >
            {m.action_remove_reflection_surcharge_db()}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

// --- RLS-19 Parkplatz (Nr. 3.4) ---------------------------------------------
//
// An area source under rls19-road is a Parkplatz. Every property here is one
// the validator reports a half-filled lot over, so a finding never names a
// field this panel cannot set. There is deliberately no `rls19_parking_area_m2`: Eq. 10's
// −10·lg[P/1 m²] cancels when the lot is propagated as a total-power point
// source, so it would be a required value that provably changes no output. The
// Stellplatzfläche and the centroid both come from the polygon.

const PARKING_NUMBER_FIELDS: NumberFieldSpec[] = [
  {
    propertyKey: PROP_PARKING_NUM_SPACES,
    label: m.label_parking_num_spaces,
    min: 1,
    step: 1,
    integer: true,
    defaultable: false,
    helper: m.msg_field_required_no_default,
  },
];

const PARKING_MOVEMENT_FIELDS: NumberFieldSpec[] = [
  {
    propertyKey: PROP_PARKING_MOVEMENTS_DAY,
    label: m.label_parking_movements_day,
    unit: UNIT_PER_HOUR,
    min: 0,
    step: 0.01,
    defaultable: false,
    helper: m.msg_parking_movements_required,
  },
  {
    propertyKey: PROP_PARKING_MOVEMENTS_NIGHT,
    label: m.label_parking_movements_night,
    unit: UNIT_PER_HOUR,
    min: 0,
    step: 0.01,
    defaultable: false,
    helper: m.msg_parking_movements_required,
  },
];

const PARKING_ELEVATION_FIELD: NumberFieldSpec = {
  propertyKey: PROP_ELEVATION_M,
  label: m.label_elevation_m,
  unit: UNIT_METER,
  step: 0.1,
  defaultable: false,
  helper: m.msg_field_default_zero,
};

const PARKING_TYPE_FIELD: SelectFieldSpec = {
  propertyKey: PROP_PARKING_TYPE,
  label: m.label_parking_type,
  options: RLS19_PARKING_LOT_TYPES,
  emptyLabel: m.option_not_set,
  helper: m.msg_field_required_no_default,
};

const PARKING_FACILITY_FIELD: SelectFieldSpec = {
  propertyKey: PROP_PARKING_FACILITY_TYPE,
  label: m.label_parking_facility_type,
  options: RLS19_PARKING_FACILITY_TYPES,
  emptyLabel: m.option_not_set,
  helper: m.msg_parking_facility_seeds_rates,
};

function RLS19ParkingFields({ feature }: { feature: ModelFeature }) {
  return (
    <FieldSection
      title={m.label_section_parking()}
      note={m.msg_parking_section_note()}
    >
      <NumberFieldGrid feature={feature} fields={PARKING_NUMBER_FIELDS} />
      <FeatureSelectField feature={feature} spec={PARKING_TYPE_FIELD} />
      <FeatureSelectField feature={feature} spec={PARKING_FACILITY_FIELD} />
      <NumberFieldGrid feature={feature} fields={PARKING_MOVEMENT_FIELDS} />
      <PropertyNumberField feature={feature} spec={PARKING_ELEVATION_FIELD} />
    </FieldSection>
  );
}

// --- Schall 03 (Anlage 2) ---------------------------------------------------

const RAIL_TRACK_NUMBER_FIELDS: NumberFieldSpec[] = [
  {
    propertyKey: PROP_SCHALL03_STRECKE_MAX_KPH,
    label: m.label_rail_strecke_max_kph,
    unit: UNIT_KILOMETERS_PER_HOUR,
    min: 0.1,
    step: 1,
    defaultable: false,
    helper: m.msg_field_required_no_default,
  },
  {
    propertyKey: PROP_SCHALL03_BRIDGE_TYPE,
    label: m.label_rail_bridge_type,
    min: 0,
    max: 4,
    step: 1,
    integer: true,
    defaultable: false,
    helper: m.msg_field_default_zero,
  },
  {
    propertyKey: PROP_SCHALL03_CURVE_RADIUS_M,
    label: m.label_rail_curve_radius_m,
    unit: UNIT_METER,
    min: 0,
    step: 1,
    defaultable: false,
    helper: m.msg_rail_curve_radius_straight,
  },
  {
    propertyKey: PROP_SCHALL03_WATER_BODY_FRACTION,
    label: m.label_rail_water_body_fraction,
    min: 0,
    max: 1,
    step: 0.01,
    defaultable: false,
    helper: m.msg_field_default_zero,
  },
  {
    propertyKey: PROP_ELEVATION_M,
    label: m.label_elevation_m,
    unit: UNIT_METER,
    step: 0.1,
    defaultable: false,
    helper: m.msg_field_default_zero,
  },
];

const RAIL_TRACK_SELECT_FIELDS: SelectFieldSpec[] = [
  {
    propertyKey: PROP_SCHALL03_FAHRBAHN,
    label: m.label_rail_fahrbahn,
    options: SCHALL03_FAHRBAHN_TYPES,
    emptyLabel: m.option_not_set,
    helper: m.msg_rail_reference_row,
  },
  {
    propertyKey: PROP_SCHALL03_S_FAHRBAHN,
    label: m.label_rail_s_fahrbahn,
    options: SCHALL03_S_FAHRBAHN_TYPES,
    emptyLabel: m.option_not_set,
    helper: m.msg_rail_reference_row,
  },
  {
    propertyKey: PROP_SCHALL03_SURFACE,
    label: m.label_rail_surface,
    options: SCHALL03_SURFACE_TYPES,
    emptyLabel: m.option_not_set,
    helper: m.msg_rail_reference_row,
  },
];

const RAIL_TRACK_BOOLEAN_FIELDS: BooleanFieldSpec[] = [
  {
    propertyKey: PROP_SCHALL03_BRIDGE_MITIGATION,
    label: m.label_rail_bridge_mitigation,
  },
  { propertyKey: PROP_SCHALL03_IS_STATION, label: m.label_rail_is_station },
  {
    propertyKey: PROP_SCHALL03_PERMANENTLY_SLOW,
    label: m.label_rail_permanently_slow,
  },
];

const RAIL_BARRIER_NUMBER_FIELDS: NumberFieldSpec[] = [
  {
    propertyKey: PROP_SCHALL03_BASE_HEIGHT_M,
    label: m.label_rail_base_height_m,
    unit: UNIT_METER,
    min: 0,
    step: 0.1,
    defaultable: false,
    helper: m.msg_field_default_zero,
  },
  {
    propertyKey: PROP_SCHALL03_THICKNESS_M,
    label: m.label_rail_thickness_m,
    unit: UNIT_METER,
    min: 0,
    step: 0.1,
    defaultable: false,
    helper: m.msg_field_default_zero,
  },
];

const RAIL_BARRIER_BOOLEAN_FIELDS: BooleanFieldSpec[] = [
  { propertyKey: PROP_SCHALL03_REFLECTIVE, label: m.label_rail_reflective },
  {
    propertyKey: PROP_SCHALL03_PARALLEL_EDGES,
    label: m.label_rail_parallel_edges,
  },
];

// ISO 9613-2 Abschnitt 7.3: G is 0 for acoustically hard ground and 1 for
// porous ground, and the run resolves it per region from the zones a path
// crosses. `defaultable: false` because an empty field is not "use the run
// default" — the validator refuses a zone without a factor, so that a typo does
// not read as hard ground.
const GROUND_ZONE_FIELD: NumberFieldSpec = {
  propertyKey: "ground_factor",
  label: () => m.label_ground_factor(),
  helper: () => m.msg_ground_factor_hint(),
  min: 0,
  max: 1,
  step: 0.05,
  defaultable: false,
};

const RAIL_WALL_SURFACE_FIELD: SelectFieldSpec = {
  propertyKey: PROP_SCHALL03_WALL_SURFACE,
  label: m.label_rail_wall_surface,
  options: SCHALL03_WALL_SURFACES,
  emptyLabel: m.option_not_set,
  helper: m.msg_rail_reference_row,
};

const RAIL_BUILDING_BOOLEAN_FIELDS: BooleanFieldSpec[] = [
  {
    propertyKey: PROP_SCHALL03_REFLECTING_WALL,
    label: m.label_rail_reflecting_wall,
    helper: m.msg_rail_reflecting_wall_opt_in,
  },
];

/**
 * The one property a receiver carries beyond its height.
 *
 * `emptyLabel` is "not set" rather than "use run default" because there is no
 * run default to use: an absent category is not a quieter or louder one, it is
 * a receiver `assessment/bimschv16` refuses — `assessReceiverFeature` reports
 * "missing 16. BImSchV area category property" and the receiver lands in
 * `ExportEnvelope.Skipped`. The helper says exactly that.
 */
const RECEIVER_AREA_CATEGORY_FIELD: SelectFieldSpec = {
  propertyKey: PROP_BIMSCHV16_AREA_CATEGORY,
  label: m.label_bimschv16_area_category,
  options: BIMSCHV16_AREA_CATEGORIES,
  optionLabel: bimschv16AreaCategoryLabel,
  emptyLabel: m.option_not_set,
  helper: m.msg_bimschv16_area_category_absent,
};

function Schall03TrackFields({ feature }: { feature: ModelFeature }) {
  const operations = arrayPropertyLength(
    feature.properties,
    PROP_SCHALL03_OPERATIONS,
  );
  const trackFeatures = arrayPropertyLength(
    feature.properties,
    PROP_SCHALL03_TRACK_FEATURES,
  );

  return (
    <FieldSection
      title={m.label_section_rail()}
      note={m.msg_rail_section_note()}
    >
      <div className="grid gap-1">
        <Label className="text-2xs">{m.label_rail_operations()}</Label>
        <p className="text-xs tabular-nums">{String(operations ?? 0)}</p>
        <p className="text-2xs text-muted-foreground">
          {m.msg_rail_arrays_read_only()}
        </p>
      </div>
      {trackFeatures !== null ? (
        <div className="grid gap-1">
          <Label className="text-2xs">{m.label_rail_track_features()}</Label>
          <p className="text-xs tabular-nums">{String(trackFeatures)}</p>
        </div>
      ) : null}
      <NumberFieldGrid feature={feature} fields={RAIL_TRACK_NUMBER_FIELDS} />
      {RAIL_TRACK_SELECT_FIELDS.map((spec) => (
        <FeatureSelectField
          key={spec.propertyKey}
          feature={feature}
          spec={spec}
        />
      ))}
      <BooleanFieldList feature={feature} fields={RAIL_TRACK_BOOLEAN_FIELDS} />
    </FieldSection>
  );
}

function Schall03BarrierFields({ feature }: { feature: ModelFeature }) {
  return (
    <FieldSection
      title={m.label_section_rail()}
      note={m.msg_rail_barrier_note()}
    >
      <BooleanFieldList
        feature={feature}
        fields={RAIL_BARRIER_BOOLEAN_FIELDS}
      />
      <NumberFieldGrid feature={feature} fields={RAIL_BARRIER_NUMBER_FIELDS} />
      <FeatureSelectField feature={feature} spec={RAIL_WALL_SURFACE_FIELD} />
    </FieldSection>
  );
}

function Schall03BuildingFields({ feature }: { feature: ModelFeature }) {
  return (
    <FieldSection
      title={m.label_section_rail()}
      note={m.msg_rail_building_note()}
    >
      <BooleanFieldList
        feature={feature}
        fields={RAIL_BUILDING_BOOLEAN_FIELDS}
      />
      <FeatureSelectField feature={feature} spec={RAIL_WALL_SURFACE_FIELD} />
    </FieldSection>
  );
}

// --- Field renderers --------------------------------------------------------

function FieldSection({
  title,
  note,
  warning,
  action,
  children,
}: {
  title: string;
  note: string;
  warning?: string | undefined;
  /**
   * A control that acts on the section as a whole, rendered under the prose it
   * answers. Kept in the header rather than passed as a child so that a button
   * which responds to the warning cannot drift away from it down the form.
   */
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section
      aria-label={title}
      className="space-y-3 rounded-md border bg-muted/30 p-3"
    >
      <div className="space-y-1">
        <p className="text-xs font-medium">{title}</p>
        <p className="text-2xs leading-relaxed text-muted-foreground">{note}</p>
        {warning !== undefined ? (
          <p className="text-2xs leading-relaxed text-warning">{warning}</p>
        ) : null}
        {action}
      </div>
      {children}
    </section>
  );
}

function FieldGroup({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-2">
      <p className="text-2xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </p>
      {children}
    </div>
  );
}

function NumberFieldGrid({
  feature,
  fields,
  columns = 1,
}: {
  feature: ModelFeature;
  fields: NumberFieldSpec[];
  columns?: 1 | 2;
}) {
  return (
    // `items-start`: a cell stretched to a neighbour with a longer note spreads
    // its own rows, and the two inputs no longer line up.
    <div
      className={
        columns === 2 ? "grid grid-cols-2 items-start gap-2" : "grid gap-2"
      }
    >
      {fields.map((spec) => (
        <PropertyNumberField
          key={spec.propertyKey}
          feature={feature}
          spec={spec}
        />
      ))}
    </div>
  );
}

function BooleanFieldList({
  feature,
  fields,
}: {
  feature: ModelFeature;
  fields: BooleanFieldSpec[];
}) {
  return (
    <div className="grid gap-2">
      {fields.map((spec) => (
        <PropertyBooleanField
          key={spec.propertyKey}
          feature={feature}
          spec={spec}
        />
      ))}
    </div>
  );
}

/**
 * The helper line under a field: what the value's absence means here.
 *
 * "The run's default applies" is the answer for the RLS-19 road properties and
 * the wrong one everywhere else — an omitted `rls19_parking_num_spaces` is a
 * refusal, an omitted `schall03_fahrbahn` is Schwellengleis. So a spec that has
 * no run default carries its own sentence, and an inferred value overrides both
 * because provenance is the more important thing to say.
 */
function fieldHelper(
  feature: ModelFeature,
  spec: { propertyKey: string; helper?: () => string },
): string {
  if (getInferredFlag(feature, spec.propertyKey)) {
    return m.msg_source_acoustics_inferred();
  }
  return spec.helper?.() ?? m.msg_source_acoustics_default_fallback();
}

/**
 * Why the field refuses a value, or null where it takes it.
 *
 * `min`, `max` and `step` on an `<input type="number">` mark it `:invalid` and
 * stop there — constraint validation gates a form submission, and this panel
 * submits nothing, so without this check a Brückentyp of 5 or a water-body
 * fraction of 2 is written to the model as typed. The validator has no
 * Schall 03 rules, so the workspace stays green until the Go extractor refuses the run.
 *
 * Only `min`, `max` and `integer` are read. `step` is the stepper increment and
 * never a constraint here — `schall03_strecke_max_kph` steps by 1 from a `min`
 * of 0.1, so reading it as one would refuse the smallest legal speed.
 */
function fieldViolation(spec: NumberFieldSpec, value: number): string | null {
  if (spec.integer === true && !Number.isInteger(value)) {
    return m.msg_field_integer_only();
  }

  const { min, max } = spec;
  if (min != null && max != null) {
    return value < min || value > max ? m.msg_field_range({ min, max }) : null;
  }
  if (min != null && value < min) return m.msg_field_min({ min });
  if (max != null && value > max) return m.msg_field_max({ max });
  return null;
}

function PropertyNumberField({
  feature,
  spec,
}: {
  feature: ModelFeature;
  spec: NumberFieldSpec;
}) {
  const { propertyKey, aliases = [], min, max, step, unit } = spec;
  const updateFeature = useModelStore((s) => s.updateFeature);
  const current = getFeatureNumber(feature, propertyKey, ...aliases);
  const [value, setValue] = useState(current == null ? "" : String(current));
  // Set by a blur that refused to write, and cleared by the next one that
  // writes — or by the model changing underneath, which is how an undo takes
  // the message away with the value it complained about.
  const [violation, setViolation] = useState<string | null>(null);

  useEffect(() => {
    setValue(current == null ? "" : String(current));
    setViolation(null);
  }, [current]);

  const handleBlur = useCallback(() => {
    const trimmed = value.trim();
    if (trimmed === "") {
      setViolation(null);
      updateFeature(
        setFeatureProperty(feature, propertyKey, undefined, ...aliases),
      );
      return;
    }

    const numeric = Number.parseFloat(trimmed);
    if (!Number.isFinite(numeric)) {
      return;
    }

    // The refused text stays in the field rather than snapping back to the
    // stored value: the reader has to see what is being refused to correct it,
    // and the model is the thing that must not take it.
    const refusal = fieldViolation(spec, numeric);
    if (refusal !== null) {
      setViolation(refusal);
      return;
    }

    setViolation(null);
    updateFeature(
      setFeatureProperty(feature, propertyKey, numeric, ...aliases),
    );
  }, [aliases, feature, propertyKey, spec, updateFeature, value]);

  const noteId = `${feature.id}-${propertyKey}-note`;
  const unitId = `${feature.id}-${propertyKey}-unit`;

  return (
    <div className="grid gap-1">
      <Label htmlFor={`${feature.id}-${propertyKey}`} className="text-2xs">
        {spec.label()}
      </Label>
      {/* No placeholder. It read "Use run default" — word for word what the
          note below the field already says, and in a panel this narrow the
          duplicate did not fit beside the unit anyway. The select further down
          this file keeps its placeholder, because a closed select has no note
          of its own to say it with. */}
      <UnitInput
        id={`${feature.id}-${propertyKey}`}
        type="number"
        min={min != null ? String(min) : undefined}
        max={max != null ? String(max) : undefined}
        step={step != null ? String(step) : undefined}
        className="h-8 text-xs"
        unit={unit}
        unitId={unitId}
        value={value}
        aria-invalid={violation !== null}
        aria-describedby={unit === undefined ? noteId : `${unitId} ${noteId}`}
        onChange={(e) => {
          setValue(e.target.value);
        }}
        onBlur={handleBlur}
      />
      {/* One line, not two: the refusal replaces the "what an absent value
          means" helper rather than joining it, because the helper answers a
          question the reader is no longer asking. */}
      <p
        id={noteId}
        role={violation === null ? undefined : "alert"}
        className={
          violation === null
            ? "text-2xs text-muted-foreground"
            : "text-2xs text-destructive"
        }
      >
        {violation ?? fieldHelper(feature, spec)}
      </p>
    </div>
  );
}

/** The sentinel the empty option carries; never written to the model. */
const UNSET_OPTION = "__default__";

/**
 * One vocabulary select, over a value and a commit rather than over a feature.
 *
 * It started out typed on `ModelFeature` + `updateFeature`, which is the one
 * thing a receiver is not: `ModelReceiver` carries the same property bag but
 * no `kind`, and it is written through `updateReceiver`. Splitting it into a
 * twin would have given the two panels two sets of commit-on-change and
 * empty-option semantics to keep in step, so the value and the write are
 * parameters and both panels render this.
 */
function PropertySelectField({
  fieldId,
  spec,
  value,
  helper,
  onCommit,
}: {
  /**
   * The id the label points at, and the id the trigger takes. Without the
   * pairing the only accessible name a Radix trigger has is its own current
   * value, so three selects in a row read as "SMA", "none", "none" and a test
   * can address them by position alone.
   */
  fieldId: string;
  spec: SelectFieldSpec;
  value: string | undefined;
  /** What an absent value means here — see {@link fieldHelper}. */
  helper: string;
  onCommit: (value: string | undefined) => void;
}) {
  const handleChange = useCallback(
    (next: string) => {
      onCommit(next === UNSET_OPTION ? undefined : next);
    },
    [onCommit],
  );

  // A stored value the vocabulary does not list gets an item of its own.
  // Radix matches the trigger's text to an item, so without one an imported
  // spelling the backend still reads — `ParseAreaCategory` accepts
  // "allgemeines Wohngebiet", `normalizeCategory` folds it to `residential` —
  // would render as the placeholder, and a set receiver would read as unset.
  // Showing it is also the only thing that calls `optionLabel`'s fallback.
  const strayValue =
    value !== undefined && value !== "" && !spec.options.includes(value)
      ? value
      : undefined;

  return (
    <div className="grid gap-1">
      <Label htmlFor={fieldId} className="text-2xs">
        {spec.label()}
      </Label>
      <Select value={value ?? UNSET_OPTION} onValueChange={handleChange}>
        <SelectTrigger id={fieldId} className="h-8 text-xs">
          <SelectValue placeholder={m.placeholder_use_run_default()} />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={UNSET_OPTION}>
            {spec.emptyLabel?.() ?? m.option_use_run_default()}
          </SelectItem>
          {spec.options.map((option) => (
            <SelectItem key={option} value={option}>
              {spec.optionLabel?.(option) ?? option}
            </SelectItem>
          ))}
          {strayValue !== undefined && (
            <SelectItem value={strayValue}>
              {spec.optionLabel?.(strayValue) ?? strayValue}
            </SelectItem>
          )}
        </SelectContent>
      </Select>
      <p className="text-2xs text-muted-foreground">{helper}</p>
    </div>
  );
}

/** The select bound to a feature property, which is most of them. */
function FeatureSelectField({
  feature,
  spec,
}: {
  feature: ModelFeature;
  spec: SelectFieldSpec;
}) {
  const { propertyKey, aliases = [] } = spec;
  const updateFeature = useModelStore((s) => s.updateFeature);

  const handleCommit = useCallback(
    (value: string | undefined) => {
      updateFeature(
        setFeatureProperty(feature, propertyKey, value, ...aliases),
      );
    },
    [aliases, feature, propertyKey, updateFeature],
  );

  return (
    <PropertySelectField
      fieldId={`${feature.id}-${propertyKey}`}
      spec={spec}
      value={getFeatureString(feature, propertyKey, ...aliases)}
      helper={fieldHelper(feature, spec)}
      onCommit={handleCommit}
    />
  );
}

/**
 * A boolean property, where "off" removes the key rather than writing `false`.
 *
 * Every boolean the schema defines defaults to false, so `false` and absent
 * mean the same thing to every reader — and absent is the spelling that keeps
 * a drawn feature's properties to what was actually chosen instead of a row of
 * `false`s in every model diff.
 */
function PropertyBooleanField({
  feature,
  spec,
}: {
  feature: ModelFeature;
  spec: BooleanFieldSpec;
}) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const checked = getFeatureBoolean(feature, spec.propertyKey) === true;
  const fieldId = `${feature.id}-${spec.propertyKey}`;

  const handleChange = useCallback(
    (next: boolean) => {
      updateFeature(
        setFeatureProperty(feature, spec.propertyKey, next ? true : undefined),
      );
    },
    [feature, spec.propertyKey, updateFeature],
  );

  return (
    <div className="grid gap-1">
      <div className="flex items-center justify-between gap-2">
        <Label htmlFor={fieldId} className="text-2xs">
          {spec.label()}
        </Label>
        <Switch
          id={fieldId}
          checked={checked}
          onCheckedChange={handleChange}
          className="h-5 w-9"
        />
      </div>
      <p className="text-2xs text-muted-foreground">
        {spec.helper?.() ?? m.msg_field_default_off()}
      </p>
    </div>
  );
}

// Its own chunk: the elevation view is opened for one building at a time,
// and the map page should not carry it until someone does.
const FacadeElevationDialog = lazy(
  () => import("@/facade/facade-elevation-dialog"),
);

// Its own chunk, like the elevation view: opened for one road at a time.
const SplitRoadDialog = lazy(() => import("./split-road-dialog"));

/**
 * "Split into directions" (P18 E1): opens the dialog that replaces the road
 * by its two direction groups, `roadsplit`'s answer. Mounted only while open.
 */
function SplitRoadButton({
  featureId,
  onSelect,
}: {
  featureId: string;
  onSelect?: ((featureId: string) => void) | undefined;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-8 text-xs"
        onClick={() => {
          setOpen(true);
        }}
      >
        {m.action_split_road()}
      </Button>
      {open && (
        <Suspense fallback={null}>
          <SplitRoadDialog
            featureId={featureId}
            open={open}
            onOpenChange={setOpen}
            {...(onSelect !== undefined && { onSplit: onSelect })}
          />
        </Suspense>
      )}
    </>
  );
}

/** What a lane-count or line edit of a road changes, as one comparable key. */
function roadEditKey(feature: ModelFeature): string {
  return JSON.stringify([
    feature.geometry.coordinates,
    feature.properties?.["lane_count"] ?? null,
  ]);
}

/**
 * The "traced from orthophoto" tick for an existing road (P18 E1): offered
 * once its lanes or its line were changed while the overlay is shown, and
 * never applied unasked. Ticking it records the image as a new source does
 * (`useTracedEvidence`), marks the road proposed and appends the entry to its
 * evidence (`retracedFromImagery`). Keyed by the feature, so the edit it
 * watches for is one made since this road was opened.
 */
function RoadTraceOffer({ feature }: { feature: ModelFeature }) {
  const fieldId = useId();
  const shown = useOrthophotoShown();
  const crs = useModelStore((s) => s.crs);
  const updateFeature = useModelStore((s) => s.updateFeature);
  const { recording, record } = useTracedEvidence();
  const [baseline, setBaseline] = useState(() => roadEditKey(feature));
  const edited = roadEditKey(feature) !== baseline;

  if (!shown || !(edited || recording)) return null;

  const trace = async () => {
    const asked = roadEditKey(feature);
    const entry = await record(crs, featureBBox(feature.geometry));
    if (entry === null) return;
    const current = useModelStore.getState().getFeatureById(feature.id);
    if (current === undefined) return;
    // Edited again while LGLN answered: the image shows where the road was,
    // so it is evidence of nothing now, and the offer stands for the new line.
    if (roadEditKey(current) !== asked) return;
    const traced = retracedFromImagery(current, entry);
    updateFeature(traced);
    setBaseline(roadEditKey(traced));
  };

  return (
    <div className="space-y-2 rounded-md border border-dashed p-2">
      <p className="text-2xs leading-relaxed text-muted-foreground">
        {m.msg_road_edit_traced_offer()}
      </p>
      <TracedFromOrthophotoField
        id={`${fieldId}-traced`}
        checked={recording}
        disabled={recording}
        onCheckedChange={(checked) => {
          if (checked) void trace();
        }}
      />
    </div>
  );
}

/**
 * Opens the building's facade elevation (P18 C2). The dialog is mounted only
 * while open, so a closed one neither loads its chunk nor measures anything.
 */
function FacadeElevationButton({ buildingId }: { buildingId: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-8 text-xs"
        onClick={() => {
          setOpen(true);
        }}
      >
        {m.action_facade_elevation()}
      </Button>
      {open && (
        <Suspense fallback={null}>
          <FacadeElevationDialog
            buildingId={buildingId}
            open={open}
            onOpenChange={setOpen}
          />
        </Suspense>
      )}
    </>
  );
}

function HeightField({ feature }: { feature: ModelFeature }) {
  const updateFeature = useModelStore((s) => s.updateFeature);
  const [value, setValue] = useState(String(feature.heightM ?? ""));

  useEffect(() => {
    setValue(String(feature.heightM ?? ""));
  }, [feature.heightM]);

  const handleBlur = useCallback(() => {
    const num = parseFloat(value);
    if (Number.isFinite(num) && num > 0) {
      updateFeature({ ...feature, heightM: num });
    }
  }, [feature, value, updateFeature]);

  return (
    <div className="grid gap-1.5">
      <Label htmlFor="height" className="text-xs">
        {m.label_height_m()}
      </Label>
      <UnitInput
        id="height"
        type="number"
        step="0.1"
        min="0.1"
        className="h-8 text-xs"
        unit={UNIT_METER}
        unitId="height-unit"
        aria-describedby="height-unit"
        value={value}
        onChange={(e) => {
          setValue(e.target.value);
        }}
        onBlur={handleBlur}
      />
    </div>
  );
}

/**
 * The one delete control in the editor, for a feature or a receiver.
 *
 * It asks first even though `removeFeature` and `removeReceiver` both go
 * through the command stack and are undoable. Nothing on this panel says so:
 * the undo bar is at the other end of the workspace, and its own tooltips do
 * not open in the state they describe. So the confirmation carries that
 * sentence, which is the cheapest way to make it true.
 *
 * Del reaches the same confirmation rather than deleting outright. This button
 * only exists while the editor has a feature or a receiver open, so the binding
 * is armed exactly when there is something for "the edited feature" to mean —
 * and routing the key through the dialog keeps one delete path instead of a
 * quiet second one that skips the sentence the button's own path insists on.
 * `useGlobalShortcut` bows out of text controls, so Del in the height field
 * still edits the number.
 */
function DeleteButton({
  title,
  description,
  onDelete,
}: {
  title: string;
  description: string;
  onDelete: () => void;
}) {
  const [confirming, setConfirming] = useState(false);

  useGlobalShortcut({ key: "Delete", enabled: !confirming }, () => {
    setConfirming(true);
  });
  // Read while the dialog closes, which is before the next render, so a ref
  // rather than state.
  const deleted = useRef(false);

  return (
    <>
      <Button
        variant="destructive"
        size="sm"
        className="mt-2 w-full"
        onClick={() => {
          setConfirming(true);
        }}
      >
        <Trash2 className="mr-1.5 h-3.5 w-3.5" />
        {m.action_delete_feature()}
      </Button>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        tone="destructive"
        title={title}
        description={description}
        confirmLabel={m.action_delete_feature()}
        onConfirm={() => {
          deleted.current = true;
          onDelete();
        }}
        // Both call sites close the panel on delete, taking this button with
        // it, so there is nothing for Radix to restore focus to. Cancelling
        // leaves the panel standing and keeps the ordinary restoration.
        onCloseAutoFocus={(event) => {
          if (!deleted.current) return;
          event.preventDefault();
          focusMainContent();
        }}
      />
    </>
  );
}
