import { walled } from './terrain';
import type { Terrain } from './terrain';

// The dungeon maps' reveal rule (dungeon-maps.md section 3), as server/internal/shared/explore runs it: a place's ground is cut into 2 m cells, and a body that moves into a cell uncovers every cell it can reach from there within 16 m, never through cave rock, with the rock cells that touch them to draw the walls. The client runs it on its own predicted moves to draw the map as the player walks; server/testdata/explore holds the vectors both replay.

/** Metres a cell is across. */
export const CELL_M = 2;
/** How far a body uncovers round it, in a straight line from the cell it stands in. */
export const REACH_M = 16;

const REACH = REACH_M / CELL_M; // cells
const REACH_SQ = REACH * REACH;

/** A set of cells of a place's grid, `w` cells across and `h` down; a cell is (x, z) at index z * w + x, and a cell off the grid is never in the set. */
export class Cells {
  /** Cell i is bit i % 8 of byte i / 8, as the wire's raw encoding lays them. */
  readonly bits: Uint8Array;

  constructor(
    readonly w: number,
    readonly h: number,
  ) {
    this.bits = new Uint8Array(Math.ceil((w * h) / 8));
  }

  private inside(x: number, z: number): boolean {
    return x >= 0 && x < this.w && z >= 0 && z < this.h;
  }

  has(x: number, z: number): boolean {
    if (!this.inside(x, z)) {
      return false;
    }
    const i = z * this.w + x;
    return (this.bits[i >> 3]! & (1 << (i & 7))) !== 0;
  }

  /** Puts (x, z) in the set and says whether it wasn't there; a cell off the grid is ignored. */
  set(x: number, z: number): boolean {
    if (!this.inside(x, z) || this.has(x, z)) {
      return false;
    }
    const i = z * this.w + x;
    this.bits[i >> 3]! |= 1 << (i & 7);
    return true;
  }

  /** How many cells are in the set. */
  count(): number {
    let n = 0;
    for (const byte of this.bits) {
      for (let b = byte; b !== 0; b >>= 1) {
        n += b & 1;
      }
    }
    return n;
  }
}

/** The cell a point (x, z) metres from the place's corner stands in. */
export function cellOf(x: number, z: number): [number, number] {
  return [Math.floor(x / CELL_M), Math.floor(z / CELL_M)];
}

/** Uncovers, in `seen`, what a body standing in cell (cx, cz) sees: the cells it can walk to from there within REACH_M in a straight line, over cells that aren't rock, and the rock cells that touch them. Returns the cells it added as indices z * w + x, ascending, none when all were uncovered already, so a body re-entering a cell adds nothing. The body's own cell counts as open whatever the grid says. `rock` and `seen` are over the same grid. */
export function reveal(rock: Cells, seen: Cells, cx: number, cz: number): number[] {
  if (cx < 0 || cx >= seen.w || cz < 0 || cz >= seen.h) {
    return []; // a body off the grid uncovers nothing
  }
  const span = 2 * REACH + 1;
  const near = new Uint8Array(span * span); // the flood's window, round the start
  const slot = (x: number, z: number) => (z - cz + REACH) * span + x - cx + REACH;
  const queue: [number, number][] = [[cx, cz]];
  near[slot(cx, cz)] = 1;
  for (const [x0, z0] of queue) {
    // the queue grows as the flood spreads, and a for-of reads on to its end
    for (const [dx, dz] of [
      [1, 0],
      [-1, 0],
      [0, 1],
      [0, -1],
    ] as const) {
      const x = x0 + dx;
      const z = z0 + dz;
      const ox = x - cx;
      const oz = z - cz;
      const onGrid = x >= 0 && x < seen.w && z >= 0 && z < seen.h;
      if (!onGrid || ox * ox + oz * oz > REACH_SQ || near[slot(x, z)] === 1 || rock.has(x, z)) {
        continue;
      }
      near[slot(x, z)] = 1;
      queue.push([x, z]);
    }
  }
  const added: number[] = [];
  const add = (x: number, z: number) => {
    if (seen.set(x, z)) {
      added.push(z * seen.w + x);
    }
  };
  for (const [x0, z0] of queue) {
    add(x0, z0);
    for (let dz = -1; dz <= 1; dz++) {
      for (let dx = -1; dx <= 1; dx++) {
        if (rock.has(x0 + dx, z0 + dz)) {
          add(x0 + dx, z0 + dz);
        }
      }
    }
  }
  return added.sort((a, b) => a - b);
}

/** A byte string `decode` can't read as a set over its grid. */
export class EncodingError extends Error {}

/** Reads what the server's `explore.Encode` wrote (Explored.cells), over a grid of w by h cells: the raw bits behind a 0, or alternating run lengths as uvarints behind a 1, a run of unset cells first. Anything else is an EncodingError. */
export function decode(b: Uint8Array, w: number, h: number): Cells {
  const c = new Cells(w, h);
  const total = w * h;
  if (b.length === 0) {
    throw new EncodingError('empty');
  }
  if (b[0] === 0) {
    if (b.length - 1 !== c.bits.length) {
      throw new EncodingError(`${b.length - 1} bytes for ${total} cells`);
    }
    c.bits.set(b.subarray(1));
    const tail = total % 8;
    if (tail !== 0 && c.bits[c.bits.length - 1]! >> tail !== 0) {
      throw new EncodingError('cells set past the grid');
    }
    return c;
  }
  if (b[0] !== 1) {
    throw new EncodingError(`format ${b[0]}`);
  }
  let at = 1;
  let i = 0;
  let on = false;
  while (at < b.length) {
    let run = 0;
    let shift = 0;
    for (;;) {
      const byte = b[at++];
      if (byte === undefined || shift > 28) {
        throw new EncodingError('run out of range');
      }
      run += (byte & 0x7f) * 2 ** shift;
      shift += 7;
      if ((byte & 0x80) === 0) {
        break;
      }
    }
    if (run > total - i) {
      throw new EncodingError('run out of range');
    }
    if (on) {
      for (let k = 0; k < run; k++) {
        c.bits[(i + k) >> 3]! |= 1 << ((i + k) & 7);
      }
    }
    i += run;
    on = !on;
  }
  if (i !== total) {
    throw new EncodingError(`runs cover ${i} of ${total} cells`);
  }
  return c;
}

/** A place's grid in cells, as the server cuts it: its metres over a cell's, rounded up. */
export function gridOf(sizeX: number, sizeZ: number): [number, number] {
  return [Math.ceil(sizeX / CELL_M), Math.ceil(sizeZ / CELL_M)];
}

const Q = CELL_M / 4;
const INSET = [
  [Q, Q],
  [3 * Q, Q],
  [Q, 3 * Q],
  [3 * Q, 3 * Q],
] as const;

/** Whether cell (cx, cz) is rock, as explore.PlaceOf cuts it: two or more of the four points a half-cell in from its corners are a barrier on the baked ground. */
export function isRock(t: Terrain, cx: number, cz: number): boolean {
  const x0 = cx * CELL_M;
  const z0 = cz * CELL_M;
  let n = 0;
  for (const [ox, oz] of INSET) {
    if (walled(t, x0 + ox, z0 + oz)) {
      n++;
    }
  }
  return n >= 2;
}

/** The rock of a whole place of w by h cells. */
export function rockOf(t: Terrain, w: number, h: number): Cells {
  const rock = new Cells(w, h);
  for (let cz = 0; cz < h; cz++) {
    for (let cx = 0; cx < w; cx++) {
      if (isRock(t, cx, cz)) {
        rock.set(cx, cz);
      }
    }
  }
  return rock;
}
