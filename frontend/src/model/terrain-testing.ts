// Test-only: a terrain file that names a CRS. The parity fixture names none.
//
// Nothing in `src/` may import this module — it exists for tests only.

const GEO_KEY_DIRECTORY = 34735;
const SHORT = 3;
const ENTRY_BYTES = 12;

/**
 * `tiff`, a little-endian classic TIFF without GeoKeys, naming the projected
 * CRS with the EPSG code `code`. The tags are copied behind the file with one
 * more among them; it is the highest, so it comes last.
 */
export function namingCRS(tiff: Uint8Array, code: number): Uint8Array {
  const source = new DataView(tiff.buffer, tiff.byteOffset, tiff.byteLength);
  const from = source.getUint32(4, true);
  const count = source.getUint16(from, true);
  // The header, GTModelType = projected, ProjectedCSType = code.
  const keys = [1, 1, 0, 2, 1024, 0, 1, 1, 3072, 0, 1, code];

  const to = tiff.byteLength + (tiff.byteLength % 2);
  const entries = to + 2;
  const added = entries + count * ENTRY_BYTES;
  const directory = added + ENTRY_BYTES + 4;
  const out = new Uint8Array(directory + keys.length * 2);
  out.set(tiff);
  out.set(tiff.subarray(from + 2, from + 2 + count * ENTRY_BYTES), entries);

  const view = new DataView(out.buffer);
  view.setUint32(4, to, true);
  view.setUint16(to, count + 1, true);
  view.setUint16(added, GEO_KEY_DIRECTORY, true);
  view.setUint16(added + 2, SHORT, true);
  view.setUint32(added + 4, keys.length, true);
  view.setUint32(added + 8, directory, true);
  keys.forEach((key, i) => {
    view.setUint16(directory + i * 2, key, true);
  });
  return out;
}
