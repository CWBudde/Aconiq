import { useCallback, useId, useMemo, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { Button } from "@/ui/components/button";
import { Card } from "@/ui/components/card";
import { Input } from "@/ui/components/input";
import { Label } from "@/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/ui/components/select";
import { Callout } from "@/ui/callout";
import { KeyValueList } from "@/ui/key-value-list";
import { PageHeader } from "@/ui/page-header";
import { backend, type Terrain } from "@/api/backend";
import { useImportTerrain, useRemoveTerrain, useTerrain } from "@/api/hooks";
import { useModelStore } from "@/model/model-store";
import { TERRAIN_CRS, terrainCoverage, terrainExtent } from "@/model/terrain";
import { m } from "@/i18n/messages";
import {
  isTerrainTooLarge,
  useTerrainFile,
  type NamedCRS,
} from "./use-terrain-file";

/**
 * The terrain half of the import page: the GeoTIFF whose ground every later run
 * and estimate computes over.
 *
 * It is no part of the wizard's steps, because it brings no model: the file goes
 * to the backend as it is, and what is shown is the terrain in force.
 */
export function TerrainImport({
  onError,
}: {
  onError: (message: string | null) => void;
}) {
  const workspaceCRS = useModelStore((s) => s.crs);
  const terrain = useTerrain();
  const importing = useImportTerrain();
  const removing = useRemoveTerrain();
  const fileRef = useRef<HTMLInputElement>(null);
  const fileId = useId();
  const crsId = useId();
  // For a file that names no CRS, only a workspace in metres makes a guess:
  // such a site's files are mostly in its own.
  const { file, named, crs, choose, pickCRS } = useTerrainFile(
    workspaceCRS !== "EPSG:4326" &&
      TERRAIN_CRS.some(({ id }) => id === workspaceCRS)
      ? workspaceCRS
      : "",
  );
  const pending = importing.isPending || removing.isPending;

  const fail = useCallback(
    (error: unknown) => {
      const reason = error instanceof Error ? error.message : String(error);
      onError(`${m.error_terrain_failed()}: ${reason}`);
    },
    [onError],
  );

  const handleImport = useCallback(async () => {
    if (file === null) return;
    onError(null);
    try {
      const data = new Uint8Array(await file.arrayBuffer());
      await importing.mutateAsync({ fileName: file.name, crs, data });
      choose(null);
      if (fileRef.current !== null) fileRef.current.value = "";
    } catch (error) {
      fail(error);
    }
  }, [file, crs, importing, choose, onError, fail]);

  const handleRemove = useCallback(() => {
    onError(sizeProblem(file));
    removing.mutate(undefined, {
      onSuccess: () => {
        // The button that had the focus is gone.
        fileRef.current?.focus();
      },
      onError: fail,
    });
  }, [file, removing, onError, fail]);

  return (
    <Card className="flex flex-col gap-4 p-6">
      <PageHeader
        title={m.heading_import_terrain()}
        description={m.msg_import_terrain_description()}
      />

      {terrain.isError ? (
        <Callout variant="destructive">{terrain.error.message}</Callout>
      ) : null}
      {terrain.data ? (
        <div className="flex flex-col gap-3">
          <TerrainFacts terrain={terrain.data} />
          <CoverageNote terrain={terrain.data} />
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            disabled={pending}
            onClick={handleRemove}
          >
            <Trash2 aria-hidden="true" />
            {m.action_remove_terrain()}
          </Button>
        </div>
      ) : null}

      <div className="flex flex-col gap-1.5">
        <Label htmlFor={fileId}>{m.label_terrain_file()}</Label>
        <Input
          ref={fileRef}
          id={fileId}
          type="file"
          accept=".tif,.tiff,image/tiff"
          disabled={pending}
          onChange={(event) => {
            const next = event.target.files?.[0] ?? null;
            choose(next);
            onError(sizeProblem(next));
          }}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={crsId}>{m.label_terrain_crs()}</Label>
        <Select value={crs} onValueChange={pickCRS} disabled={pending}>
          <SelectTrigger id={crsId} aria-describedby={`${crsId}-help`}>
            <SelectValue placeholder={m.placeholder_terrain_crs()} />
          </SelectTrigger>
          <SelectContent>
            {TERRAIN_CRS.map(({ id, name }) => (
              <SelectItem key={id} value={id}>
                {`${id} · ${name}`}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p id={`${crsId}-help`} className="text-xs text-muted-foreground">
          {m.msg_terrain_crs_help()}
        </p>
        {named === null ? null : <NamedCRSNote named={named} crs={crs} />}
      </div>
      <Button
        disabled={
          file === null ||
          isTerrainTooLarge(file) ||
          named?.status === "reading" ||
          crs === "" ||
          pending
        }
        onClick={() => void handleImport()}
      >
        {importing.isPending
          ? m.status_terrain_importing()
          : terrain.data
            ? m.action_replace_terrain()
            : m.action_import_terrain()}
      </Button>
    </Card>
  );
}

/** Why a file cannot be imported whatever it holds. */
function sizeProblem(file: File | null): string | null {
  return isTerrainTooLarge(file) ? m.error_terrain_too_large() : null;
}

/** Says which CRS the file names, and warns when another one is selected. */
function NamedCRSNote({ named, crs }: { named: NamedCRS; crs: string }) {
  const problem = namedCRSProblem(named, crs);
  if (problem !== null) return <Callout variant="warning">{problem}</Callout>;
  return (
    <p role="status" className="text-xs text-muted-foreground">
      {namedCRSNote(named, crs)}
    </p>
  );
}

function namedCRSProblem(named: NamedCRS, crs: string): string | null {
  if (named.status !== "read" || named.named === "") return null;
  if (crs === "") return m.msg_terrain_crs_unsupported({ crs: named.named });
  return named.choices.includes(crs)
    ? null
    : m.msg_terrain_crs_mismatch({ named: named.named, crs });
}

function namedCRSNote(named: NamedCRS, crs: string): string {
  if (named.status === "reading") return m.status_terrain_crs_reading();
  if (named.status === "failed") return m.msg_terrain_crs_unread();
  if (named.named === "") return m.msg_terrain_crs_none();
  return named.named === crs
    ? m.msg_terrain_crs_named({ crs })
    : m.msg_terrain_crs_same({ named: named.named, crs });
}

function TerrainFacts({ terrain }: { terrain: Terrain }) {
  const { grid_size: grid, pixel_size: cell } = terrain.info;
  return (
    <div role="status">
      <KeyValueList
        items={[
          { label: m.label_terrain_current(), value: terrain.fileName },
          { label: m.label_crs_field(), value: terrain.crs, mono: true },
          {
            label: m.label_terrain_cells(),
            value: `${String(grid[0])} × ${String(grid[1])}`,
          },
          {
            label: m.label_terrain_cell_size(),
            value: `${formatCell(cell[0])} × ${formatCell(cell[1])}${
              isDegrees(terrain.crs) ? "°" : " m"
            }`,
          },
        ]}
      />
    </div>
  );
}

function isDegrees(crs: string): boolean {
  return crs === "EPSG:4326" || crs === "EPSG:4258";
}

/** Four digits: a cell in degrees has as many zeros first. */
function formatCell(size: number): string {
  return String(Number(size.toPrecision(4)));
}

/** Says when the terrain does not lie under the whole model. */
function CoverageNote({ terrain }: { terrain: Terrain }) {
  const features = useModelStore((s) => s.features);
  const receivers = useModelStore((s) => s.receivers);
  const calcArea = useModelStore((s) => s.calcArea);
  const crs = useModelStore((s) => s.crs);
  const extent = useMemo(
    () => terrainExtent({ features, receivers, calcArea }),
    [features, receivers, calcArea],
  );
  const coverage = useQuery({
    queryKey: ["terrain-coverage", terrain.sha256, terrain.crs, crs, extent],
    queryFn: () =>
      extent
        ? terrainCoverage(
            (req) => backend.transformCoordinates(req),
            { extent, crs },
            { bounds: terrain.info.bounds, crs: terrain.crs },
          )
        : null,
    enabled: Boolean(extent),
    retry: false,
  });

  if (!extent) return null;
  if (coverage.isError) {
    return (
      <Callout variant="warning">{m.msg_terrain_coverage_unknown()}</Callout>
    );
  }
  if (coverage.data === "none") {
    return (
      <Callout variant="warning">{m.msg_terrain_covers_nothing()}</Callout>
    );
  }
  if (coverage.data === "part") {
    return <Callout variant="warning">{m.msg_terrain_covers_part()}</Callout>;
  }
  return null;
}
