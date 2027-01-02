import { useEffect, useId, useRef, useState } from "react";
import { backend } from "@/api/backend";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/ui/components/dialog";
import { Button } from "@/ui/components/button";
import { Input } from "@/ui/components/input";
import { Label } from "@/ui/components/label";
import { UnitInput } from "@/ui/components/unit-input";
import { failureText } from "@/ui/failure-text";
import { UNIT_PERCENT } from "@/standards/units";
import { useModelStore } from "@/model/model-store";
import { featureBBox, tracedFromImagery } from "@/model/source-review";
import {
  isTaggedOneway,
  splitLanePrefill,
  splitRoadFeature,
} from "@/model/split-road";
import { m } from "@/i18n/messages";
import { TracedFromOrthophotoField } from "./traced-evidence";
import { useOrthophotoShown, useTracedEvidence } from "./use-traced-evidence";

/**
 * "Split into directions" for one line road (P18 E1). The two roads are
 * `roadsplit`'s answer (`splitRoadFeature`); this dialog only asks for the
 * lanes of each direction group and the forward share of the traffic, and
 * puts the answer in place of the road as one undo step.
 *
 * Its own chunk: opened for one road at a time, so the map page does not
 * carry it until someone does.
 */
export default function SplitRoadDialog({
  featureId,
  open,
  onOpenChange,
  onSplit,
}: {
  featureId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Called with the forward road's id once the split is in the model. */
  onSplit?: (id: string) => void;
}) {
  const fieldId = useId();
  const feature = useModelStore((s) => s.getFeatureById(featureId));
  const replaceFeature = useModelStore((s) => s.replaceFeature);
  const orthophotoShown = useOrthophotoShown();
  const evidence = useTracedEvidence();
  const abortEvidence = evidence.abort;

  const prefill = feature ? splitLanePrefill(feature) : undefined;
  const [forward, setForward] = useState(String(prefill?.forward ?? 1));
  const [backward, setBackward] = useState(String(prefill?.backward ?? 1));
  const [sharePct, setSharePct] = useState("50");
  const [traced, setTraced] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // The split a person is still waiting for. Closing the dialog, by any route,
  // aborts it: neither the projection nor the kernel can be interrupted, so
  // what they answer later is dropped instead.
  const pending = useRef<AbortController | null>(null);
  useEffect(() => {
    if (open) {
      return () => {
        pending.current?.abort();
        pending.current = null;
      };
    }
    abortEvidence();
    setBusy(false);
    return undefined;
  }, [open, abortEvidence]);

  const forwardLanes = Number(forward);
  const backwardLanes = Number(backward);
  const share = Number(sharePct) / 100;
  const valid =
    Number.isInteger(forwardLanes) &&
    forwardLanes >= 1 &&
    Number.isInteger(backwardLanes) &&
    backwardLanes >= 1 &&
    sharePct.trim() !== "" &&
    share > 0 &&
    share < 1;
  const working = busy || evidence.recording;
  const oneway = feature?.properties?.["osm_oneway"];

  async function split() {
    if (!valid || working || feature === undefined) return;
    const controller = new AbortController();
    pending.current = controller;
    const { signal } = controller;
    setBusy(true);
    setError(null);
    const s = useModelStore.getState();
    try {
      let roads = await splitRoadFeature(
        backend,
        {
          features: s.features,
          receivers: s.receivers,
          calcArea: s.calcArea,
          crs: s.crs,
        },
        feature.id,
        { forwardLanes, backwardLanes, forwardShare: share },
      );
      if (signal.aborted) return;
      if (orthophotoShown && traced) {
        const entry = await evidence.record(
          s.crs,
          featureBBox(feature.geometry),
        );
        // Closed while LGLN answered: `useTracedEvidence` cancelled it.
        if (entry === null) return;
        roads = roads.map((road) => ({
          ...road,
          properties: tracedFromImagery(road.properties ?? {}, entry),
        }));
      }
      // An undo or an edit of the road while the split was in flight makes
      // the answer one for a road that is no longer there.
      if (useModelStore.getState().getFeatureById(feature.id) !== feature) {
        setBusy(false);
        return;
      }
      replaceFeature(feature.id, roads);
      setBusy(false);
      onOpenChange(false);
      const first = roads[0];
      if (first !== undefined) onSplit?.(first.id);
    } catch (caught) {
      if (signal.aborted) return;
      setBusy(false);
      setError(failureText(caught));
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-sm">
        <DialogHeader>
          <DialogTitle>{m.title_split_road()}</DialogTitle>
          <DialogDescription className="text-xs">
            {m.msg_split_road_desc()}
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3 py-2">
          {feature !== undefined && isTaggedOneway(feature) ? (
            <p role="note" className="text-2xs leading-relaxed text-warning">
              {m.msg_split_road_oneway({ oneway: String(oneway) })}
            </p>
          ) : null}
          <div className="grid grid-cols-2 gap-2">
            <div className="grid gap-1">
              <Label htmlFor={`${fieldId}-forward`} className="text-2xs">
                {m.label_forward_lanes()}
              </Label>
              <Input
                id={`${fieldId}-forward`}
                type="number"
                min="1"
                step="1"
                className="h-8 text-xs"
                value={forward}
                onChange={(e) => {
                  setForward(e.target.value);
                }}
              />
            </div>
            <div className="grid gap-1">
              <Label htmlFor={`${fieldId}-backward`} className="text-2xs">
                {m.label_backward_lanes()}
              </Label>
              <Input
                id={`${fieldId}-backward`}
                type="number"
                min="1"
                step="1"
                className="h-8 text-xs"
                value={backward}
                onChange={(e) => {
                  setBackward(e.target.value);
                }}
              />
            </div>
          </div>
          <div className="grid gap-1">
            <Label htmlFor={`${fieldId}-share`} className="text-2xs">
              {m.label_forward_share()}
            </Label>
            <UnitInput
              id={`${fieldId}-share`}
              type="number"
              min="1"
              max="99"
              step="1"
              unit={UNIT_PERCENT}
              unitId={`${fieldId}-share-unit`}
              aria-describedby={`${fieldId}-share-unit`}
              className="h-8 text-xs"
              value={sharePct}
              onChange={(e) => {
                setSharePct(e.target.value);
              }}
            />
          </div>
          {orthophotoShown ? (
            <TracedFromOrthophotoField
              id={`${fieldId}-traced`}
              checked={traced}
              onCheckedChange={setTraced}
            />
          ) : null}
          {error !== null ? (
            <p role="alert" className="text-2xs text-destructive">
              {m.msg_split_road_failed({ error })}
            </p>
          ) : null}
        </div>
        <DialogFooter>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {m.action_cancel()}
          </Button>
          <Button
            size="sm"
            disabled={!valid || working}
            onClick={() => {
              void split();
            }}
          >
            {working ? m.status_splitting_road() : m.action_split()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
