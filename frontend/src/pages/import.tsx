import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { Button } from "@/ui/components/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/ui/components/tabs";
import { Callout } from "@/ui/callout";
import { ConfirmDialog } from "@/ui/confirm-dialog";
import { PageHeader } from "@/ui/page-header";
import { FileImport } from "@/import/file-import";
import { OsmImport } from "@/import/osm-import";
import type { OsmQuery } from "@/import/osm-import";
import { LglnImport } from "@/import/lgln-import";
import { TerrainImport } from "@/import/terrain-import";
import { backend } from "@/api/backend";
import type { LglnImportResponse } from "@/api/client";
import type { LonLatBBox } from "@/model/footprint";
import { DoneFindings } from "@/import/done-findings";
import { landedFindings, modelWideCodes, type Landed } from "@/import/landed";
import { PreviewStep } from "@/import/preview-step";
import { usePreviewCheck, type PreviewCheck } from "@/import/use-preview-check";
import { retryModelCheck, type CheckedModel } from "@/model/model-check";
import {
  countModelObjects,
  DEFAULT_MODEL_CRS,
  planMerge,
  planReplaceBuildings,
  useModelStore,
} from "@/model/model-store";
import { normalizeModelGeoJSON } from "@/model/normalize";
import { idsOf } from "@/model/to-geojson";
import { useModelValidation } from "@/model/use-model-validation";
import type {
  CalcArea,
  GeoJSONFeatureCollection,
  ModelFeature,
  ModelReceiver,
} from "@/model/types";
import { CheckCircle2 } from "lucide-react";
import { m } from "@/i18n/messages";

type ImportStep = "upload" | "preview" | "done";
type ImportSource = "file" | "osm" | "lgln" | "terrain";

const IMPORT_SOURCES: readonly ImportSource[] = [
  "file",
  "osm",
  "lgln",
  "terrain",
];

/**
 * What an LGLN load brought besides its features: the box it was asked for,
 * which the replacement needs again at confirm time, and what the preview has
 * to show with the data.
 */
interface LglnLoad {
  bbox: LonLatBBox;
  tileCount: number;
  attribution: string;
}

function isImportSource(value: string): value is ImportSource {
  return (IMPORT_SOURCES as readonly string[]).includes(value);
}

/**
 * The import wizard's step machine.
 *
 * The two sources sit in `src/import/` beside it — the same shape `pages/map.tsx`
 * and `src/map/` already have — and hand a `FeatureCollection` back. This file
 * owns what happens to one: normalize, validate, preview, and the replacement
 * the reader confirms.
 */
export default function ImportPage() {
  // The Overpass query lives here rather than in `OsmImport`, because the tab
  // strip unmounts an inactive panel: a box typed — or geolocated — into the
  // OSM tab would be gone the moment the reader glanced at the file tab.
  //
  // The LGLN tab reads and writes the same box. Its buildings are meant to
  // replace the ones an OSM fetch brought, so the box they are loaded for is
  // the one the OSM fetch used unless the reader changes it.
  const [osmQuery, setOsmQuery] = useState<OsmQuery>({
    south: "",
    west: "",
    north: "",
    east: "",
    endpoint: "",
  });
  const [step, setStep] = useState<ImportStep>("upload");
  const [source, setSource] = useState<ImportSource>("file");
  const [features, setFeatures] = useState<ModelFeature[]>([]);
  const [receivers, setReceivers] = useState<ModelReceiver[]>([]);
  const [calcArea, setCalcArea] = useState<CalcArea | null>(null);
  // What the file declared, or null when it declared nothing. Held rather than
  // defaulted here: `loadModel` and `mergeModel` answer "nothing declared"
  // differently, and only they know what the workspace already holds.
  const [importCRS, setImportCRS] = useState<string | null>(null);
  const [skippedCount, setSkippedCount] = useState(0);
  // Set only while the import in hand came from the LGLN tab: it switches the
  // preview from Add/Replace to replacing the OSM buildings in its box.
  const [lglnLoad, setLglnLoad] = useState<LglnLoad | null>(null);
  const [error, setError] = useState<string | null>(null);
  const loadModel = useModelStore((s) => s.loadModel);
  const mergeModel = useModelStore((s) => s.mergeModel);
  const replaceBuildingsInBBox = useModelStore((s) => s.replaceBuildingsInBBox);
  const workspaceCRS = useModelStore((s) => s.crs);
  const workspaceFeatures = useModelStore((s) => s.features);
  const workspaceReceivers = useModelStore((s) => s.receivers);
  const workspaceCalcArea = useModelStore((s) => s.calcArea);
  const navigate = useNavigate();
  const lglnAvailable = backend.capabilities.canImportLGLN;
  const terrainAvailable = backend.capabilities.canImportTerrain;

  /** Everything the import brings, receivers and calculation area included. */
  const importedCount = countModelObjects({ features, receivers, calcArea });
  /** What the done step reports — an Add that skipped some lands fewer. */
  const [doneCount, setDoneCount] = useState(0);

  const workspaceEmpty =
    workspaceFeatures.length === 0 &&
    workspaceReceivers.length === 0 &&
    workspaceCalcArea === null;

  // Computed here, at preview time, and not inside the merge: the reader has
  // to see what Add will leave behind *before* choosing it. A dialog that
  // reports it afterwards is where the surprise lives.
  //
  // An LGLN load is planned the same way, with the OSM buildings it removes
  // counted first, so the preview can say "removes n, adds m" before the
  // reader commits to it.
  const workspace = useMemo(
    () => ({
      features: workspaceFeatures,
      receivers: workspaceReceivers,
      calcArea: workspaceCalcArea,
      crs: workspaceCRS,
    }),
    [workspaceFeatures, workspaceReceivers, workspaceCalcArea, workspaceCRS],
  );
  const incoming = useMemo(
    () => ({
      features,
      receivers,
      calcArea,
      ...(importCRS !== null && { crs: importCRS }),
    }),
    [features, receivers, calcArea, importCRS],
  );
  const replacePlan = useMemo(
    () =>
      lglnLoad === null
        ? null
        : planReplaceBuildings(workspace, incoming, lglnLoad.bbox),
    [lglnLoad, workspace, incoming],
  );
  const addPlan = useMemo(
    () => replacePlan?.merge ?? planMerge(workspace, incoming),
    [replacePlan, workspace, incoming],
  );

  // The reader is shown what each action would leave behind, so each is asked
  // about the model it would leave: the file for a Replace, and the workspace
  // with what lands for an Add, where a window may be in a building of the
  // workspace. Into an empty workspace the file is checked as it is, so an id
  // it holds twice is reported before one of the two is skipped.
  const filed = useMemo<CheckedModel | null>(
    () =>
      step !== "preview" || lglnLoad !== null
        ? null
        : { ...incoming, crs: importCRS ?? DEFAULT_MODEL_CRS },
    [step, lglnLoad, incoming, importCRS],
  );
  const merged = useMemo<CheckedModel | null>(() => {
    if (step !== "preview" || replacePlan?.comparable === false) return null;
    if (workspaceEmpty) return { ...incoming, crs: addPlan.crs };
    const removed = new Set(replacePlan?.removed);
    return {
      features: [
        ...workspace.features.filter((f) => !removed.has(f)),
        ...addPlan.features,
      ],
      receivers: [...workspace.receivers, ...addPlan.receivers],
      calcArea: addPlan.calcArea,
      crs: addPlan.crs,
    };
  }, [step, replacePlan, workspaceEmpty, workspace, incoming, addPlan]);

  const before = useModelValidation();
  const priorCodes = useMemo(
    () => modelWideCodes(before.report),
    [before.report],
  );
  const added = useMemo<Landed>(
    () => ({
      ids: idsOf(addPlan),
      area: calcArea !== null && workspaceCalcArea === null,
      priorCodes,
    }),
    [addPlan, calcArea, workspaceCalcArea, priorCodes],
  );

  const [checkAttempt, setCheckAttempt] = useState(0);
  const mergedCheck = usePreviewCheck(merged, checkAttempt);
  const replaceCheck = usePreviewCheck(
    workspaceEmpty ? null : filed,
    checkAttempt,
  );
  const check = useMemo<PreviewCheck>(() => {
    if (merged === null || mergedCheck.status !== "checked") return mergedCheck;
    // Until the workspace's own answer is in, what the import causes cannot be
    // told from what was there.
    if (before.state === "checking") return { status: "checking" };
    return {
      status: "checked",
      report: landedFindings(mergedCheck.report, merged, added),
    };
  }, [merged, mergedCheck, before.state, added]);

  // The whole v1 schema, not the three kinds the map draws as features.
  // The feature-only reader this page used to call reported `kind: "receiver"`
  // as an unknown kind, so a file `aconiq import` had written came in without
  // its receivers and the first save afterwards wrote that loss back into the
  // project.
  //
  // "Nothing to import" is answered here, above the validator, as
  // `useModelValidation` answers "empty".
  const handleNormalizeAndPreview = useCallback(
    (collection: GeoJSONFeatureCollection) => {
      const result = normalizeModelGeoJSON(collection);
      if (
        result.features.length === 0 &&
        result.receivers.length === 0 &&
        result.calcArea === null
      ) {
        setError(m.msg_import_nothing());
        return;
      }
      setFeatures(result.features);
      setReceivers(result.receivers);
      setCalcArea(result.calcArea);
      setImportCRS(result.crs);
      setSkippedCount(result.skipped.length);
      setStep("preview");
    },
    [],
  );

  // Every source but LGLN clears the LGLN context, so a file picked after an
  // LGLN load is previewed as the file it is.
  const handleCollection = useCallback(
    (collection: GeoJSONFeatureCollection) => {
      setLglnLoad(null);
      handleNormalizeAndPreview(collection);
    },
    [handleNormalizeAndPreview],
  );

  const handleLglnCollection = useCallback(
    (collection: LglnImportResponse, bbox: LonLatBBox) => {
      setLglnLoad({
        bbox,
        tileCount: collection.tiles.length,
        attribution: collection.attribution,
      });
      handleNormalizeAndPreview(collection);
    },
    [handleNormalizeAndPreview],
  );

  // Replace goes through `loadModel`, which drops the workspace outright and
  // resets the command stack rather than extending it, so no undo covers it —
  // hence the confirmation. Add is the opposite on both counts: it loses
  // nothing and it is a single undo, so asking would be an obstacle rather
  // than a safeguard.
  const [confirmingReplace, setConfirmingReplace] = useState(false);
  // Read while the dialog closes, which is before the next render, so a ref
  // rather than state.
  const replaced = useRef(false);
  const goToMapRef = useRef<HTMLButtonElement>(null);

  // What the import landed, for the done step to tell its findings from the
  // workspace's own.
  const [landed, setLanded] = useState<Landed>(added);

  const finish = useCallback((count: number, what: Landed) => {
    setDoneCount(count);
    setLanded(what);
    setStep("done");
  }, []);

  const handleConfirm = useCallback(() => {
    loadModel(incoming);
    replaced.current = true;
    setConfirmingReplace(false);
    finish(importedCount, {
      ids: idsOf(incoming),
      area: calcArea !== null,
      priorCodes: new Set(),
    });
  }, [incoming, calcArea, importedCount, loadModel, finish]);

  // The LGLN confirm: one undoable step that removes the OSM buildings in the
  // box and merges the rest, planned by the same function the preview read.
  const handleReplaceBuildings = useCallback(() => {
    if (lglnLoad === null || replacePlan?.comparable !== true) return;
    replaceBuildingsInBBox(incoming, lglnLoad.bbox);
    finish(added.ids.size + (added.area ? 1 : 0), added);
  }, [lglnLoad, replacePlan, incoming, replaceBuildingsInBBox, added, finish]);

  const handleAdd = useCallback(() => {
    mergeModel(incoming);
    finish(added.ids.size + (added.area ? 1 : 0), added);
  }, [incoming, mergeModel, added, finish]);

  // Confirming removes the Import button the dialog was opened from, so Radix
  // has nothing to restore focus to and it would fall to `<body>`. The done
  // step's one action is where the reader is going next, and an effect is what
  // reaches it: Radix restores focus while the old content is being torn down,
  // before this button's ref is attached.
  useEffect(() => {
    if (step === "done") goToMapRef.current?.focus();
  }, [step]);

  const handleGoToMap = useCallback(() => {
    void navigate("/model");
  }, [navigate]);

  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <div className="w-full max-w-lg">
        {step === "upload" ? (
          <div className="flex flex-col gap-4">
            <Tabs
              value={source}
              onValueChange={(value) => {
                if (!isImportSource(value)) return;
                setSource(value);
                setError(null);
              }}
            >
              <TabsList>
                <TabsTrigger value="file">
                  {m.action_import_from_file()}
                </TabsTrigger>
                <TabsTrigger value="osm">
                  {m.action_import_from_osm()}
                </TabsTrigger>
                <TabsTrigger value="lgln" disabled={!lglnAvailable}>
                  {m.action_import_from_lgln()}
                </TabsTrigger>
                <TabsTrigger value="terrain" disabled={!terrainAvailable}>
                  {m.label_terrain_current()}
                </TabsTrigger>
              </TabsList>
              {/* A disabled tab cannot be opened to read why, so the reason
                  stands under the tab strip instead. */}
              {lglnAvailable || source === "terrain" ? null : (
                <p className="mt-2 text-xs text-muted-foreground">
                  {m.msg_lgln_needs_server()}
                </p>
              )}
              {terrainAvailable ? null : (
                <p className="mt-2 text-xs text-muted-foreground">
                  {m.msg_terrain_needs_cli()}
                </p>
              )}

              <TabsContent value="file">
                <FileImport
                  onCollection={handleCollection}
                  onError={setError}
                />
              </TabsContent>

              <TabsContent value="osm">
                <OsmImport
                  query={osmQuery}
                  onQueryChange={setOsmQuery}
                  onCollection={handleCollection}
                  onError={setError}
                />
              </TabsContent>

              <TabsContent value="lgln">
                <LglnImport
                  bbox={osmQuery}
                  onBBoxChange={setOsmQuery}
                  onCollection={handleLglnCollection}
                  onError={setError}
                />
              </TabsContent>

              <TabsContent value="terrain">
                <TerrainImport onError={setError} />
              </TabsContent>
            </Tabs>

            {error ? <Callout variant="destructive">{error}</Callout> : null}
          </div>
        ) : null}

        {step === "preview" ? (
          <PreviewStep
            features={features}
            receivers={receivers}
            calcArea={calcArea}
            skippedCount={skippedCount}
            check={check}
            replaceCheck={
              workspaceEmpty || lglnLoad !== null ? null : replaceCheck
            }
            onRetryCheck={() => {
              if (before.state === "unchecked") retryModelCheck();
              setCheckAttempt((attempt) => attempt + 1);
            }}
            workspaceEmpty={workspaceEmpty}
            mergeSkips={addPlan.skipped}
            lgln={
              lglnLoad === null || replacePlan === null
                ? null
                : {
                    removed: replacePlan.removed.length,
                    added: replacePlan.merge.features.length,
                    comparable: replacePlan.comparable,
                    tileCount: lglnLoad.tileCount,
                    attribution: lglnLoad.attribution,
                  }
            }
            onReplaceBuildings={handleReplaceBuildings}
            onBack={() => {
              setStep("upload");
            }}
            onAdd={handleAdd}
            onReplace={() => {
              setConfirmingReplace(true);
            }}
          />
        ) : null}

        {step === "done" ? (
          <div className="flex flex-col items-center gap-4 text-center">
            <CheckCircle2 className="size-10 text-success" aria-hidden="true" />
            <PageHeader
              className="justify-center text-center"
              title={m.status_import_complete()}
              description={`${String(doneCount)} ${m.msg_import_complete_description()}`}
            />
            <Button ref={goToMapRef} onClick={handleGoToMap}>
              {m.action_go_to_map()}
            </Button>

            <DoneFindings landed={landed} />
          </div>
        ) : null}
      </div>

      <ConfirmDialog
        open={confirmingReplace}
        onOpenChange={setConfirmingReplace}
        tone="destructive"
        title={m.confirm_import_replace_title()}
        description={m.confirm_import_replace_desc({
          count: importedCount,
        })}
        confirmLabel={m.action_import_features({ count: importedCount })}
        onConfirm={handleConfirm}
        // The effect above owns where focus goes; this only stops Radix
        // sending it to a button that is no longer there first. Cancelling
        // keeps the ordinary restoration.
        onCloseAutoFocus={(event) => {
          if (!replaced.current) return;
          event.preventDefault();
        }}
      />
    </div>
  );
}
