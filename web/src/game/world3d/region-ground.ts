// A region's ground as the client's sim walks it (large-regions.md section 10): built from the bake's chunks as they come, the same numbers the server's sim reads.
import { fileBox, fileCylinder, solidBuckets } from '@/sim/solids';
import type { FilledSolids } from '@/sim/solids';
import type { Box, Cylinder, Geometry } from '@/sim/step';
import { markSteep } from '@/sim/terrain';

import type { Chunk, Region } from './region-bake';

/** What the sim takes from a chunk. */
export type ChunkGround = Pick<
  Chunk,
  'cx' | 'cz' | 'n' | 'heights' | 'barrier' | 'cylinders' | 'boxes'
>;

/** One height grid for the whole region, its steep, wall and face marks, and its solids at the server's indices in its buckets, each chunk's filled as it comes; ground not in yet reads flat at 0, which the world keeps the player off. */
export class RegionGround {
  readonly geometry: Geometry;
  private readonly terrain: {
    readonly cell: number;
    readonly nx: number;
    readonly nz: number;
    readonly heights: Float32Array;
    readonly barrier: Uint8Array;
    readonly face: Uint8Array;
    readonly steepX: Uint8Array;
    readonly steepZ: Uint8Array;
  };
  private readonly cylinders: Cylinder[];
  private readonly boxes: Box[];
  private readonly buckets: FilledSolids;
  private readonly limit: number;
  private readonly per: number; // samples along a chunk's side, less its shared edge
  private readonly side: number;
  private readonly ncx: number;
  private readonly ncz: number;
  private readonly filled: Uint8Array; // per chunk, 1 once in

  constructor(region: Region, maxSlope: number) {
    const [sx, sz] = region.size;
    const nx = Math.round(sx / region.cell) + 1;
    const nz = Math.round(sz / region.cell) + 1;
    this.terrain = {
      cell: region.cell,
      nx,
      nz,
      heights: new Float32Array(nx * nz),
      barrier: new Uint8Array(nx * nz),
      face: new Uint8Array(nx * nz),
      steepX: new Uint8Array((nx - 1) * (nz - 1)),
      steepZ: new Uint8Array((nx - 1) * (nz - 1)),
    };
    this.cylinders = new Array<Cylinder>(region.solids.cylinders);
    this.boxes = new Array<Box>(region.solids.boxes);
    this.buckets = solidBuckets(sx, sz);
    this.limit = maxSlope * region.cell;
    this.per = Math.round(region.chunk / region.cell);
    this.side = region.chunk;
    [this.ncx, this.ncz] = region.chunks;
    this.filled = new Uint8Array(this.ncx * this.ncz);
    this.geometry = {
      size_x: sx,
      size_z: sz,
      terrain: this.terrain,
      boxes: this.boxes,
      cylinders: this.cylinders,
      buckets: this.buckets,
    };
  }

  /** Fills chunk c's samples, the cells between them and the solids it holds; a chunk in already is left, and one that doesn't fit the region throws before it changes anything. */
  add(c: ChunkGround): void {
    const name = `chunk ${c.cx}_${c.cz}`;
    if (c.cx >= this.ncx || c.cz >= this.ncz) {
      throw new Error(`${name} is outside the region's ${this.ncx} by ${this.ncz}`);
    }
    if (c.n !== this.per + 1) {
      throw new Error(`${name} has ${c.n} samples a side; the region's have ${this.per + 1}`);
    }
    const k = c.cz * this.ncx + c.cx;
    if (this.filled[k]) {
      return;
    }
    unheld(`${name}'s cylinder`, c.cylinders.index, this.cylinders);
    unheld(`${name}'s box`, c.boxes.index, this.boxes);
    const t = this.terrain;
    const x0 = c.cx * this.per;
    const z0 = c.cz * this.per;
    for (let iz = 0; iz < c.n; iz++) {
      for (let ix = 0; ix < c.n; ix++) {
        const s = (z0 + iz) * t.nx + x0 + ix;
        t.heights[s] = c.heights[(iz + 1) * (c.n + 2) + ix + 1]!;
        const mark = c.barrier[iz * c.n + ix]!; // 1 for a wall, 2 for a cliff's face
        t.barrier[s] = mark === 1 ? 1 : 0;
        t.face[s] = mark === 2 ? 1 : 0;
      }
    }
    markSteep(t.heights, t.nx, this.limit, t.steepX, t.steepZ, x0, x0 + c.n - 2, z0, z0 + c.n - 2);
    c.cylinders.index.forEach((i, j) => {
      const [x, z, radius, top, climb] = c.cylinders.at.subarray(5 * j, 5 * j + 5);
      this.cylinders[i] = {
        x: x!,
        z: z!,
        radius: radius!,
        top: top!,
        ...(climb === 1 && { climb: true }),
      };
      fileCylinder(this.buckets, i, this.cylinders[i]);
    });
    c.boxes.index.forEach((i, j) => {
      const [x, z, half_w, half_d, ux, uz, top, climb, eaves, roof] = c.boxes.at.subarray(
        10 * j,
        10 * j + 10,
      );
      this.boxes[i] = {
        x: x!,
        z: z!,
        half_w: half_w!,
        half_d: half_d!,
        ux: ux!,
        uz: uz!,
        top: top!,
        ...(climb === 1 && { climb: true }),
        ...(roof === 1 && { roof: true, eaves: eaves! }),
      };
      fileBox(this.buckets, i, this.boxes[i]);
    });
    this.filled[k] = 1;
  }

  /** Whether every chunk within reach metres of (x, z) is in: the ground a body there could read. */
  covers(x: number, z: number, reach: number): boolean {
    const span = (v: number, n: number) => [
      Math.max(Math.floor((v - reach) / this.side), 0),
      Math.min(Math.floor((v + reach) / this.side), n - 1),
    ];
    const [cx0, cx1] = span(x, this.ncx);
    const [cz0, cz1] = span(z, this.ncz);
    for (let cz = cz0!; cz <= cz1!; cz++) {
      for (let cx = cx0!; cx <= cx1!; cx++) {
        if (!this.filled[cz * this.ncx + cx]) {
          return false;
        }
      }
    }
    return true;
  }
}

/** Throws unless each of indices is within the region's list had, held by no chunk yet, and named once. */
function unheld(what: string, indices: Uint32Array, had: readonly unknown[]): void {
  const seen = new Set<number>();
  for (const i of indices) {
    if (i >= had.length || had[i] !== undefined || seen.has(i)) {
      throw new Error(`${what} ${i} is past the region's ${had.length}, or held twice`);
    }
    seen.add(i);
  }
}
