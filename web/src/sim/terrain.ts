// Mirrors server/internal/shared/sim/terrain.go op for op: the ground's height grid and each cell's steep marks.

/** The ground's height grid, `cell` metres apart, with each cell's steep marks; `terrain` builds it. */
export interface Terrain {
  readonly cell: number;
  readonly nx: number; // samples along x
  readonly nz: number; // samples along z
  readonly heights: readonly number[] | Float32Array; // row by row from z = 0, each row from x = 0
  readonly barrier?: Uint8Array; // per sample, as heights, 1 for water too deep to wade, a cave's rock or the ring of mountains, a wall at any height; none on a map with none of them
  readonly face?: Uint8Array; // per sample, as heights, 1 for a raised cliff's face, which a body in the air that may fly passes into from above; never on a barrier sample
  readonly steepX: Uint8Array; // per cell, 1 where a rise across either of its x edges exceeds max_slope × cell
  readonly steepZ: Uint8Array; // likewise across its z edges
}

/** The grid with its steep marks for maxSlope, a rise per metre. */
export function terrain(
  cell: number,
  nx: number,
  nz: number,
  heights: readonly number[] | Float32Array,
  maxSlope: number,
): Terrain {
  const steepX = new Uint8Array((nx - 1) * (nz - 1));
  const steepZ = new Uint8Array((nx - 1) * (nz - 1));
  markSteep(heights, nx, maxSlope * cell, steepX, steepZ, 0, nx - 2, 0, nz - 2);
  return { cell, nx, nz, heights, steepX, steepZ };
}

/** Marks cells ix0 to ix1 by iz0 to iz1 of an nx-sample-wide grid steep along x or z where a rise across an edge that way exceeds limit, max_slope × cell. */
export function markSteep(
  heights: ArrayLike<number>,
  nx: number,
  limit: number,
  steepX: Uint8Array,
  steepZ: Uint8Array,
  ix0: number,
  ix1: number,
  iz0: number,
  iz1: number,
): void {
  for (let iz = iz0; iz <= iz1; iz++) {
    for (let ix = ix0; ix <= ix1; ix++) {
      const h00 = heights[iz * nx + ix]!;
      const h10 = heights[iz * nx + ix + 1]!;
      const h01 = heights[(iz + 1) * nx + ix]!;
      const h11 = heights[(iz + 1) * nx + ix + 1]!;
      const c = iz * (nx - 1) + ix;
      steepX[c] = Math.abs(h10 - h00) > limit || Math.abs(h11 - h01) > limit ? 1 : 0;
      steepZ[c] = Math.abs(h01 - h00) > limit || Math.abs(h11 - h10) > limit ? 1 : 0;
    }
  }
}

/** The cell holding coordinate v along an axis of n samples, and how far into it v lies, 0 to 1. */
function at(t: Terrain, v: number, n: number): [number, number] {
  const f = v / t.cell;
  const i = Math.min(Math.max(Math.floor(f), 0), n - 2); // Math.max turns a -0 floor into +0, as Go's int() has no -0
  return [i, f - i];
}

/** The bilinear height at (x, z). */
export function height(t: Terrain, x: number, z: number): number {
  const [ix, fx] = at(t, x, t.nx);
  const [iz, fz] = at(t, z, t.nz);
  const h00 = t.heights[iz * t.nx + ix]!;
  const h10 = t.heights[iz * t.nx + ix + 1]!;
  const h01 = t.heights[(iz + 1) * t.nx + ix]!;
  const h11 = t.heights[(iz + 1) * t.nx + ix + 1]!;
  const near = h00 + (h10 - h00) * fx;
  const far = h01 + (h11 - h01) * fx;
  return near + (far - near) * fz;
}

/** The highest of the four samples of the cell holding (x, z). */
export function top(t: Terrain, x: number, z: number): number {
  const [ix] = at(t, x, t.nx);
  const [iz] = at(t, z, t.nz);
  const i = iz * t.nx + ix;
  return Math.max(t.heights[i]!, t.heights[i + 1]!, t.heights[i + t.nx]!, t.heights[i + t.nx + 1]!);
}

/** Whether any sample of the cell holding (x, z) is a barrier or a cliff's face, which no body moves into from outside it, but a flier into a face from above. */
export function barred(t: Terrain, x: number, z: number): boolean {
  return marked(t, t.barrier, x, z) || marked(t, t.face, x, z);
}

/** Whether any sample of the cell holding (x, z) is a barrier: deep water, a cave's rock or the ring, which no body moves into from outside it at any height. */
export function walled(t: Terrain, x: number, z: number): boolean {
  return marked(t, t.barrier, x, z);
}

/** Whether any sample of the cell holding (x, z) is a cliff's face. */
export function faced(t: Terrain, x: number, z: number): boolean {
  return marked(t, t.face, x, z);
}

/** Whether any sample of the cell holding (x, z) is set in marks, none when marks is absent. */
function marked(t: Terrain, marks: Uint8Array | undefined, x: number, z: number): boolean {
  if (!marks) {
    return false;
  }
  const [ix] = at(t, x, t.nx);
  const [iz] = at(t, z, t.nz);
  const i = iz * t.nx + ix;
  return marks[i] === 1 || marks[i + 1] === 1 || marks[i + t.nx] === 1 || marks[i + t.nx + 1] === 1;
}

/** Whether the cell holding (x, z) is steep along x, or along z when alongZ. */
export function steep(t: Terrain, x: number, z: number, alongZ: boolean): boolean {
  const [ix] = at(t, x, t.nx);
  const [iz] = at(t, z, t.nz);
  return (alongZ ? t.steepZ : t.steepX)[iz * (t.nx - 1) + ix] === 1;
}
