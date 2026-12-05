import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';

import { describe, expect, it } from 'vitest';

import { Cells, cellOf, decode, EncodingError, isRock, reveal } from './explore';
import { terrain } from './terrain';

// The vectors server/internal/shared/explore writes, read and replayed as the client runs the rule: every visit must add the same cells and leave the same map as Go's.
const dir = path.resolve(process.cwd(), '..', 'server', 'testdata', 'explore');
const read = <T>(file: string): T => JSON.parse(readFileSync(path.join(dir, file), 'utf8')) as T;
const files = (prefix: string) =>
  readdirSync(dir)
    .filter((f) => f.startsWith(prefix) && f.endsWith('.json'))
    .sort();

interface RevealVector {
  readonly name: string;
  readonly rock: readonly string[];
  readonly visits: readonly {
    readonly cell: readonly [number, number];
    readonly added: number;
    readonly explored: readonly string[];
  }[];
}
interface CellsVector {
  readonly name: string;
  readonly rows: readonly string[];
  readonly format: string;
  readonly data: string;
}
interface InvalidVector {
  readonly w: number;
  readonly h: number;
  readonly bad: readonly { readonly why: string; readonly data: string }[];
}

/** A grid's rows as a set, a '#' being in it. */
function setOf(rows: readonly string[]): Cells {
  const c = new Cells(rows[0]!.length, rows.length);
  rows.forEach((row, z) => [...row].forEach((ch, x) => ch === '#' && c.set(x, z)));
  return c;
}

function drawn(rock: Cells, seen: Cells): string[] {
  return Array.from({ length: seen.h }, (_, z) =>
    Array.from({ length: seen.w }, (_, x) =>
      !seen.has(x, z) ? '~' : rock.has(x, z) ? '#' : '.',
    ).join(''),
  );
}

const bytes = (b64: string) => new Uint8Array(Buffer.from(b64, 'base64'));

describe('the reveal rule, as Go runs it', () => {
  const vectors = files('reveal-').map((f) => read<RevealVector>(f));

  it('has its vectors: the open hall, a wall hiding a tunnel, a bend, the 16 m reach, a re-entered cell', () => {
    expect(vectors.map((v) => v.name)).toEqual(
      expect.arrayContaining([
        'open-hall',
        'wall-hides-tunnel',
        'bend',
        'corridor-reach',
        're-entering',
      ]),
    );
  });

  it.each(vectors.map((v) => [v.name, v] as const))(
    '%s: every visit adds what Go added and leaves the same map',
    (_, v) => {
      const rock = setOf(v.rock);
      const seen = new Cells(rock.w, rock.h);
      for (const visit of v.visits) {
        const added = reveal(rock, seen, visit.cell[0], visit.cell[1]);
        expect(added.length, `visit ${visit.cell.join(',')}`).toBe(visit.added);
        expect(drawn(rock, seen)).toEqual(visit.explored);
        expect(added).toEqual([...added].sort((a, b) => a - b));
      }
    },
  );

  it('is a circle of 8 cells in an open hall (197 cells), adds nothing on re-entering, and finds a point’s cell by flooring', () => {
    const rock = new Cells(41, 41);
    const seen = new Cells(41, 41);
    expect(reveal(rock, seen, 20, 20)).toHaveLength(197);
    expect(seen.count()).toBe(197);
    expect(reveal(rock, seen, 20, 20)).toEqual([]);
    expect(reveal(rock, seen, 21, 20)).toHaveLength(17);
    expect(cellOf(5.99, 6)).toEqual([2, 3]);
    expect(cellOf(-0.1, 0)).toEqual([-1, 0]);
  });
});

describe('the cell set’s encoding, as Go writes it', () => {
  it.each(
    files('cells-')
      .filter((f) => f !== 'cells-invalid.json')
      .map((f) => [f, read<CellsVector>(f)] as const),
  )('%s reads back as the set it was made from', (_, v) => {
    expect(['raw', 'runs']).toContain(v.format);
    const got = decode(bytes(v.data), v.rows[0]!.length, v.rows.length);
    const rows = Array.from({ length: got.h }, (_, z) =>
      Array.from({ length: got.w }, (_, x) => (got.has(x, z) ? '#' : '.')).join(''),
    );
    expect(rows).toEqual(v.rows);
  });

  it('refuses what a grid can’t read', () => {
    const v = read<InvalidVector>('cells-invalid.json');
    expect(v.bad.length).toBeGreaterThan(5);
    for (const bad of v.bad) {
      expect(() => decode(bytes(bad.data), v.w, v.h), bad.why).toThrow(EncodingError);
    }
  });
});

describe('a cell is rock by two of the four points a half-cell in from its corners', () => {
  // Samples a metre apart on a 40 by 40 m ground; the cell (10, 5) spans x 20 to 22 and z 10 to 12.
  const ground = (...barred: [number, number][]) => {
    const t = terrain(1, 41, 41, new Float32Array(41 * 41), 0.7);
    const barrier = new Uint8Array(41 * 41);
    for (const [x, z] of barred) {
      barrier[z * 41 + x] = 1;
    }
    return { ...t, barrier };
  };

  it('is open with one point on a barrier, and rock with two', () => {
    expect(isRock(ground([22, 12]), 10, 5)).toBe(false); // only its north-east point's sample cell holds the barrier
    expect(isRock(ground([22, 11], [22, 12]), 10, 5)).toBe(true); // its two eastern points do
    expect(isRock(ground(), 10, 5)).toBe(false);
  });

  it('is rock with all four, a cell wholly in a wall', () => {
    expect(
      isRock(
        ground(
          [20, 10],
          [21, 10],
          [20, 11],
          [21, 11],
          [22, 10],
          [22, 11],
          [20, 12],
          [21, 12],
          [22, 12],
        ),
        10,
        5,
      ),
    ).toBe(true);
  });
});
