import { useCallback, useId, useMemo, useRef, useState } from "react";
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
import {
  MAX_TERRAIN_BYTES,
  TERRAIN_CRS,
  terrainCoverage,
  terrainExtent,
} from "@/model/terrain";
import { m } from "@/i18n/messages";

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
  const [file, setFile] = useState<File | null>(null);
  // The reader is not told the file's CRS, so it has to be named. Only a
  // workspace in metres makes a guess: such a site's files are mostly in one.
  const [crs, setCRS] = useState(() =>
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
    // Before it is read: a tile of a state's survey can be gigabytes.
    if (file.size > MAX_TERRAIN_BYTES) {
      onError(m.error_terrain_too_large());
      return;
    }
    try {
      const data = new Uint8Array(await file.arrayBuffer());
      await importing.mutateAsync({ fileName: file.name, crs, data });
      setFile(null);
      if (fileRef.current !== null) fileRef.current.value = "";
    } catch (error) {
      fail(error);
    }
  }, [file, crs, importing, onError, fail]);

  const handleRemove = useCallback(() => {
    onError(null);
    removing.mutate(undefined, {
      onSuccess: () => {
        // The button that had the focus is gone.
        fileRef.current?.focus();
      },
      onError: fail,
    });
  }, [removing, onError, fail]);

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
            setFile(event.target.files?.[0] ?? null);
          }}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={crsId}>{m.label_terrain_crs()}</Label>
        <Select value={crs} onValueChange={setCRS} disabled={pending}>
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
      </div>
      <Button
        disabled={file === null || crs === "" || pending}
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
