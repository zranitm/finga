import { readFileSync } from 'node:fs';
import path from 'node:path';

import { beforeEach, describe, expect, it } from 'vitest';

import type { Cells } from '@/sim/explore';
import { CELL_M, cellOf, gridOf, rockOf } from '@/sim/explore';
import { terrain } from '@/sim/terrain';
import type { Terrain } from '@/sim/terrain';
import { resetStores } from '@/testing/reset-stores';

import { explored, litAt } from './explored';
import { toasts } from './toasts';

// The place the server's explore package writes: its ground's barrier marks, the rock and reachable count PlaceOf cuts from them, and a walk with what it uncovers after each step.
interface PlaceVector {
  readonly cell: number;
  readonly nx: number;
  readonly nz: number;
  readonly barrier: readonly string[];
  readonly rock: readonly string[];
  readonly total: number;
  readonly walk: readonly (readonly [number, number])[];
  readonly explored: readonly number[];
  readonly seen: readonly string[];
}

const file = path.resolve(
  process.cwd(),
  '..',
  'server',
  'testdata',
  'explore',
  'place-long-hall.json',
);
const vector = JSON.parse(readFileSync(file, 'utf8')) as PlaceVector;

const ground = (): Terrain => {
  const t = terrain(
    vector.cell,
    vector.nx,
    vector.nz,
    new Float32Array(vector.nx * vector.nz),
    0.7,
  );
  const barrier = new Uint8Array(vector.nx * vector.nz);
  vector.barrier.forEach((row, z) =>
    [...row].forEach((c, x) => (barrier[z * vector.nx + x] = c === '#' ? 1 : 0)),
  );
  return { ...t, barrier };
};
const size = [(vector.nx - 1) * vector.cell, (vector.nz - 1) * vector.cell] as const;
const [w, h] = gridOf(size[0], size[1]);

/** An empty map as the server sends it: the run format, a run of every cell unset. */
const empty = () => {
  const bytes: number[] = [1];
  for (let n = w * h; ; n >>= 7) {
    bytes.push(n > 127 ? (n & 0x7f) | 0x80 : n);
    if (n <= 127) {
      return new Uint8Array(bytes);
    }
  }
};

const rows = (rock: Cells | null, seen: Cells): string[] =>
  Array.from({ length: seen.h }, (_, z) =>
    Array.from({ length: seen.w }, (_, x) =>
      !seen.has(x, z) ? '~' : rock?.has(x, z) ? '#' : '.',
    ).join(''),
  );

describe('explored', () => {
  beforeEach(() => resetStores());

  const open = () => {
    explored
      .getState()
      .applyExplored({ place: 'cave', cells: empty(), explored: 0, reachable: vector.total });
    explored.getState().settle('cave', size);
  };

  it('reads the place’s rock from the baked barrier marks exactly as the server cuts it', () => {
    const rock = rockOf(ground(), w, h);
    const got = Array.from({ length: h }, (_, z) =>
      Array.from({ length: w }, (_, x) => (rock.has(x, z) ? '#' : '.')).join(''),
    );
    expect(got.join('\n')).toBe(vector.rock.join('\n'));
  });

  it('after a scripted walk, its reveal and its count are the server’s, step by step', () => {
    open();
    const t = ground();
    vector.walk.forEach(([x, z], i) => {
      explored.getState().walk('cave', x, z, t);
      expect(explored.getState().explored, `step ${i}`).toBe(vector.explored[i]);
    });
    const { held } = explored.getState();
    expect(rows(rockOf(t, w, h), held!.seen)).toEqual(vector.seen);
    expect(explored.getState().reachable).toBe(vector.total);
  });

  it('a map that comes before the scene has drawn the place waits for its size, then reads', () => {
    explored.getState().applyExplored({ place: 'cave', cells: empty(), explored: 3, reachable: 9 });
    expect(explored.getState().held).toBeNull();
    explored.getState().settle('hollow', size);
    expect(explored.getState().held).toBeNull();
    explored.getState().settle('cave', size);
    expect(explored.getState().held?.place).toBe('cave');
    expect(explored.getState().explored).toBe(3);
  });

  it('a spot is lit once its cell is uncovered, and every spot is where no map is kept', () => {
    open();
    const t = ground();
    const { held: before } = explored.getState();
    expect(litAt(before, 'cave', 5, 9)).toBe(false);
    explored.getState().walk('cave', 3, 9, t);
    const { held } = explored.getState();
    expect(litAt(held, 'cave', 5, 9)).toBe(true);
    expect(litAt(held, 'cave', 55, 9)).toBe(false); // the pocket behind the second wall
    expect(litAt(held, 'willowmere', 55, 9)).toBe(true);
    expect(litAt(null, 'cave', 55, 9)).toBe(true);
    expect(cellOf(5, 9)).toEqual([2, 4]);
    expect(CELL_M).toBe(2);
  });

  it('says once that the place is fully explored, as the count reaches the reachable cells', () => {
    explored.getState().applyExplored({
      place: 'cave',
      cells: empty(),
      explored: vector.total - 5,
      reachable: vector.total,
    });
    explored.getState().settle('cave', size);
    const t = ground();
    for (const [x, z] of vector.walk) {
      explored.getState().walk('cave', x, z, t);
    }
    expect(explored.getState().explored).toBe(vector.total);
    expect(toasts.getState().toasts.map((n) => n.text)).toEqual(['cave fully explored']);
    explored.getState().walk('cave', 30, 11, t);
    expect(toasts.getState().toasts).toHaveLength(1);
  });

  it('a place that joins already fully explored says nothing', () => {
    explored.getState().applyExplored({
      place: 'cave',
      cells: empty(),
      explored: vector.total,
      reachable: vector.total,
    });
    explored.getState().settle('cave', size);
    const t = ground();
    for (const [x, z] of vector.walk) {
      explored.getState().walk('cave', x, z, t);
    }
    expect(toasts.getState().toasts).toHaveLength(0);
  });
});
