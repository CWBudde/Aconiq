import { useCallback, useRef, useState } from "react";
import { MAX_TERRAIN_BYTES } from "@/model/terrain";
import type { TerrainCRS } from "@/wasm/types";
import { terrainCRSWithKernel } from "@/wasm/validation-kernel";

/** Asked before a file is read: a tile of a state's survey can be gigabytes. */
export function isTerrainTooLarge(file: File | null): boolean {
  return file !== null && file.size > MAX_TERRAIN_BYTES;
}

/** What is known of the CRS the chosen file names. */
export type NamedCRS =
  | { status: "reading" }
  | ({ status: "read" } & TerrainCRS)
  | { status: "failed" };

interface Pick {
  crs: string;
  /** Made with a file chosen, and so about that file. */
  forFile: boolean;
}

/**
 * The file of the terrain form and the CRS it is imported in.
 *
 * The file's own CRS is selected, but the user decides: a CRS picked for this
 * file stands. One picked before is what `presetCRS` is, the choice for a file
 * that names none.
 */
export function useTerrainFile(presetCRS: string) {
  const [file, setFile] = useState<File | null>(null);
  const [named, setNamed] = useState<NamedCRS | null>(null);
  const [pick, setPick] = useState<Pick | null>(null);
  // Counts the files chosen. An answer about any but the last one is dropped.
  const chosen = useRef(0);

  const choose = useCallback((next: File | null) => {
    const turn = ++chosen.current;
    const readable = next !== null && !isTerrainTooLarge(next);
    setFile(next);
    setNamed(readable ? { status: "reading" } : null);
    setPick((before) => (before?.forFile ? null : before));
    if (!readable) return;
    const isLast = () => chosen.current === turn;
    void readNamedCRS(next, isLast).then((answer) => {
      if (answer !== null && isLast()) setNamed(answer);
    });
  }, []);

  const pickCRS = useCallback(
    (crs: string) => {
      setPick({ crs, forFile: file !== null });
    },
    [file],
  );

  return {
    file,
    named,
    crs: selectedCRS(pick, named, presetCRS),
    choose,
    pickCRS,
  };
}

function selectedCRS(
  pick: Pick | null,
  named: NamedCRS | null,
  presetCRS: string,
): string {
  if (pick?.forFile) return pick.crs;
  // None while the file is read: a list that shows one reports no pick of it.
  if (named?.status === "reading") return "";
  const preset = pick?.crs ?? presetCRS;
  if (named?.status === "read" && named.named !== "") {
    // The same coordinates under another number, EPSG:32632 for 25832, do not
    // move the choice off the workspace's CRS: a run would then transform every
    // height it asks for, to the same place.
    return named.choices.includes(preset) ? preset : (named.choices[0] ?? "");
  }
  return preset;
}

/** Null for a file that another replaced before it was read: nobody is asked. */
async function readNamedCRS(
  file: File,
  isLast: () => boolean,
): Promise<NamedCRS | null> {
  try {
    const data = new Uint8Array(await file.arrayBuffer());
    if (!isLast()) return null;
    return { status: "read", ...(await terrainCRSWithKernel(data)) };
  } catch {
    // The import says what is wrong with the file, or with the kernel.
    return { status: "failed" };
  }
}
