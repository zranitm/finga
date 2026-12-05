// The dark over what a place below has not uncovered (dungeon-maps.md section 5): its unexplored 2 m cells in one soft-edged layer over the baked ground, so the map reads as uncovered, not cut out; the 3D view is untouched.
import type { Cells } from '@/sim/explore';
import { CELL_M } from '@/sim/explore';

import type { MapBox } from './MapMarks';

const DARK = '#07070b';
const FEATHER_M = 1.2; // the dark fades over a couple of metres
const FEATHER_ID = 'explored-feather';

/** The unexplored cells of `seen` within `view`, a run of each row as one rectangle: the map's metres, x east and y south from its north edge, on a map `sz` metres north. */
export function darkRuns(
  seen: Cells,
  sz: number,
  view: MapBox,
): { x: number; y: number; w: number }[] {
  const out: { x: number; y: number; w: number }[] = [];
  // a cell's row cz covers y from sz - (cz + 1) × CELL_M to sz - cz × CELL_M
  const cz0 = Math.max(Math.floor((sz - view.y - view.h) / CELL_M) - 1, 0);
  const cz1 = Math.min(Math.ceil((sz - view.y) / CELL_M) + 1, seen.h - 1);
  const cx0 = Math.max(Math.floor(view.x / CELL_M) - 1, 0);
  const cx1 = Math.min(Math.ceil((view.x + view.w) / CELL_M) + 1, seen.w - 1);
  for (let cz = cz0; cz <= cz1; cz++) {
    let start = -1;
    for (let cx = cx0; cx <= cx1 + 1; cx++) {
      const dark = cx <= cx1 && !seen.has(cx, cz);
      if (dark && start < 0) {
        start = cx;
      } else if (!dark && start >= 0) {
        out.push({ x: start * CELL_M, y: sz - (cz + 1) * CELL_M, w: (cx - start) * CELL_M });
        start = -1;
      }
    }
  }
  return out;
}

export function ExploredMask({
  seen,
  size: [sx, sz],
  view,
}: {
  readonly seen: Cells;
  readonly size: readonly [number, number];
  readonly view: MapBox;
}) {
  const runs = darkRuns(seen, sz, view);
  return (
    <g className="map-dark" style={{ pointerEvents: 'none' }}>
      <defs>
        <filter id={FEATHER_ID} x="-2%" y="-2%" width="104%" height="104%">
          <feGaussianBlur stdDeviation={FEATHER_M} />
        </filter>
      </defs>
      <g filter={`url(#${FEATHER_ID})`} fill={DARK} fillOpacity={0.94}>
        {/* past the map's edges, so the feather doesn't lighten them */}
        <rect x={-8} y={-8} width={sx + 16} height={8} />
        <rect x={-8} y={sz} width={sx + 16} height={8} />
        <rect x={-8} y={0} width={8} height={sz} />
        <rect x={sx} y={0} width={8} height={sz} />
        {runs.map((r) => (
          <rect key={`${r.x} ${r.y}`} x={r.x} y={r.y} width={r.w} height={CELL_M} />
        ))}
      </g>
    </g>
  );
}
