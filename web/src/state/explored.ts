// What the player has uncovered of the place below they are in (dungeon-maps.md sections 3 and 5): the server's map when they enter, then the same reveal rule run on their own moves, so nothing comes while they walk. The map views draw through it.
import { mapName } from '@/progression/names';
import {
  CELL_M,
  Cells,
  EncodingError,
  REACH_M,
  cellOf,
  decode,
  gridOf,
  isRock,
  reveal,
} from '@/sim/explore';
import type { Terrain } from '@/sim/terrain';
import { mapView } from '@/state/map-view';
import { toasts } from '@/state/toasts';

import { defineStore } from './store';

/** Cells round the player whose rock the reveal reads: its flood, and the rock touching the last open cell. */
const WINDOW = REACH_M / CELL_M + 1;

/** The map of one place: what is uncovered, the rock the reveal has had to read so far (worked out from the baked ground as it is near), and the cell the player was last in. */
interface Held {
  readonly place: string;
  readonly seen: Cells;
  readonly rock: Cells;
  readonly known: Cells;
  cell: readonly [number, number];
}

/** What the server sent, until the place's size is known to cut it into a grid: the Explored can come before the scene has drawn the map, or after. */
interface Pending {
  readonly place: string;
  readonly cells: Uint8Array;
  readonly explored: number;
  readonly reachable: number;
}

export interface ExploredState {
  readonly held: Held | null;
  readonly pending: Pending | null;
  /** Bumped at every change, so a view redraws. */
  readonly revision: number;
  /** The reachable cells uncovered, and how many a player can reach from the gates: the percentage's two. */
  readonly explored: number;
  readonly reachable: number;
  /** The server's map of the place the player entered: read at once when the scene has drawn that place, else when it does (`settle`). */
  applyExplored(d: Pending): void;
  /** The scene drew `place`, of this size in metres east and north: reads the server's map of it, if it has come. */
  settle(place: string, size: readonly [number, number]): void;
  /** The player stands at (x, z) of `place`, whose ground is `ground`: uncovers what their cell sees when it is a new one. */
  walk(place: string, x: number, z: number, ground: Terrain): void;
}

export const explored = defineStore<ExploredState>(
  (set, get) => ({
    held: null,
    pending: null,
    revision: 0,
    explored: 0,
    reachable: 0,
    applyExplored: (d) => {
      set({ pending: d, held: null, explored: 0, reachable: 0, revision: get().revision + 1 });
      const { mapId, size } = mapView.getState();
      if (mapId === d.place && size[0] > 0) {
        get().settle(d.place, size);
      }
    },
    settle: (place, [sx, sz]) => {
      const { pending: d } = get();
      if (d?.place !== place) {
        return;
      }
      const [w, h] = gridOf(sx, sz);
      let seen: Cells;
      try {
        seen = decode(d.cells, w, h);
      } catch (err) {
        if (!(err instanceof EncodingError)) {
          throw err;
        }
        set({ pending: null }); // a map this client can't read stays dark rather than wrong
        return;
      }
      set({
        pending: null,
        held: { place, seen, rock: new Cells(w, h), known: new Cells(w, h), cell: [-1, -1] },
        explored: d.explored,
        reachable: d.reachable,
        revision: get().revision + 1,
      });
    },
    walk: (place, x, z, ground) => {
      const { held } = get();
      if (held?.place !== place) {
        return;
      }
      const [cx, cz] = cellOf(x, z);
      if (held.cell[0] === cx && held.cell[1] === cz) {
        return;
      }
      held.cell = [cx, cz];
      for (let rz = cz - WINDOW; rz <= cz + WINDOW; rz++) {
        for (let rx = cx - WINDOW; rx <= cx + WINDOW; rx++) {
          if (!held.known.has(rx, rz) && held.known.set(rx, rz) && isRock(ground, rx, rz)) {
            held.rock.set(rx, rz);
          }
        }
      }
      const added = reveal(held.rock, held.seen, cx, cz);
      if (added.length === 0) {
        return;
      }
      const opened = added.filter(
        (i) => !held.rock.has(i % held.seen.w, Math.floor(i / held.seen.w)),
      ).length; // every open cell a flood reaches is one the gates reach, as the server counts them
      const { explored: before, reachable } = get();
      const now = Math.min(before + opened, reachable);
      set({ explored: now, revision: get().revision + 1 });
      if (reachable > 0 && before < reachable && now >= reachable) {
        toasts.getState().push(`${mapName(place)} fully explored`, 'info');
      }
    },
  }),
  {
    scope: 'map',
    onReset: (before, set) => {
      set({ revision: before.revision + 1 });
    },
  },
);

/** Whether the spot at (x, z) metres of `place` is uncovered; every spot is where no map is kept. */
export function litAt(held: Held | null, place: string | null, x: number, z: number): boolean {
  if (held?.place !== place) {
    return true;
  }
  const [cx, cz] = cellOf(x, z);
  return held.seen.has(cx, cz);
}
