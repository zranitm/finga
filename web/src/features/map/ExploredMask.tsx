// The dark over what a place below has not uncovered (dungeon-maps.md section 5): one pixel a 2 m cell, drawn once into an image when the cells change and stretched over the map, so the browser's smooth scaling gives the soft edge and a position update, ten a second while walking, draws nothing new. The 3D view is untouched.
import { useMemo } from 'react';

import { CELL_M } from '@/sim/explore';
import type { Cells } from '@/sim/explore';

const DARK = [7, 7, 11] as const;
const DARK_ALPHA = 240; // a little of the ground still shows through, as dark

/** The mask as pixels, a cell a pixel, its north row first as the map's y runs south: dark where `seen` has not uncovered the cell, clear where it has. */
export function maskPixels(seen: Cells): {
  width: number;
  height: number;
  data: Uint8ClampedArray<ArrayBuffer>;
} {
  const { w, h } = seen;
  const data = new Uint8ClampedArray(new ArrayBuffer(w * h * 4));
  for (let cz = 0; cz < h; cz++) {
    const row = h - 1 - cz;
    for (let cx = 0; cx < w; cx++) {
      if (!seen.has(cx, cz)) {
        const at = (row * w + cx) * 4;
        data[at] = DARK[0];
        data[at + 1] = DARK[1];
        data[at + 2] = DARK[2];
        data[at + 3] = DARK_ALPHA;
      }
    }
  }
  return { width: w, height: h, data };
}

/** The mask as an image's URL, or '' on a page that can't draw one. */
export function maskUrl(seen: Cells): string {
  if (typeof ImageData === 'undefined') {
    return '';
  }
  const p = maskPixels(seen);
  const canvas = document.createElement('canvas');
  canvas.width = p.width;
  canvas.height = p.height;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    return '';
  }
  ctx.putImageData(new ImageData(p.data, p.width, p.height), 0, 0);
  return canvas.toDataURL();
}

/** The dark over a map of `size` metres east and north, laid on the grid of 2 m cells it was drawn from, which a size that isn't a whole number of them overhangs on the north: its north row's top at the map's north edge, as the cells' metres have it; redrawn only when `revision`, which the cells' changes bump, or the cells themselves change. */
export function ExploredMask({
  seen,
  revision,
  size: [, sz],
}: {
  readonly seen: Cells;
  readonly revision: number;
  readonly size: readonly [number, number];
}) {
  // `seen` is changed in place, so its revision is what says it changed
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const url = useMemo(() => maskUrl(seen), [seen, revision]);
  if (!url) {
    return null;
  }
  return (
    <image
      className="map-dark"
      href={url}
      x={0}
      y={sz - seen.h * CELL_M}
      width={seen.w * CELL_M}
      height={seen.h * CELL_M}
      preserveAspectRatio="none"
      style={{ pointerEvents: 'none' }}
    />
  );
}
