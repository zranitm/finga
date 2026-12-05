import { render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Cells } from '@/sim/explore';
import { drawsImages } from '@/testing/canvas-image';
import type { Drawn } from '@/testing/canvas-image';

import { ExploredMask, maskPixels } from './ExploredMask';

// A place 12 by 8 m is 6 by 4 cells of 2 m; the map's y runs south from its north edge, so the cell row z = 0, the southernmost, is the image's bottom row.
const seen = () => {
  const c = new Cells(6, 4);
  for (const [x, z] of [
    [1, 0],
    [2, 0],
    [2, 1],
  ] as const) {
    c.set(x, z);
  }
  return c;
};
const alpha = (p: { width: number; data: Uint8ClampedArray }, x: number, row: number) =>
  p.data[(row * p.width + x) * 4 + 3];

describe('maskPixels', () => {
  it('is a pixel a cell, dark where the cell is not uncovered, clear where it is, the north row first', () => {
    const p = maskPixels(seen());
    expect([p.width, p.height]).toEqual([6, 4]);
    const south = 3; // cell row 0
    expect([0, 1, 2, 3, 4, 5].map((x) => alpha(p, x, south) !== 0)).toEqual([
      true,
      false,
      false,
      true,
      true,
      true,
    ]);
    expect([0, 1, 2, 3].map((x) => alpha(p, x, 2) !== 0)).toEqual([true, true, false, true]); // cell row 1
    expect([0, 1, 2, 3, 4, 5].every((x) => alpha(p, x, 0) !== 0 && alpha(p, x, 1) !== 0)).toBe(
      true,
    ); // rows 2 and 3
  });
});

describe('ExploredMask', () => {
  let drawn: Drawn[];
  beforeEach(() => {
    drawn = drawsImages();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const mask = (cells: Cells, revision: number) => (
    <svg>
      <ExploredMask seen={cells} revision={revision} size={[12, 8]} />
    </svg>
  );

  it('is one image over the whole map, drawn from the cells', () => {
    const { container } = render(mask(seen(), 1));
    const image = container.querySelector('image.map-dark')!;
    expect(image.getAttribute('href')).toBe(drawn[0]!.url);
    expect([image.getAttribute('width'), image.getAttribute('height')]).toEqual(['12', '8']);
    expect(Array.from(drawn[0]!.data)).toEqual(Array.from(maskPixels(seen()).data));
    expect(container.querySelector('feGaussianBlur, filter, [filter]')).toBeNull(); // no filter to run again
  });

  it('is not drawn again by a render that changes no cell, and is when the cells change', () => {
    const cells = seen();
    const { container, rerender } = render(mask(cells, 1));
    const first = container.querySelector('image')!;
    rerender(mask(cells, 1)); // a position update: the same cells
    rerender(mask(cells, 1));
    expect(drawn).toHaveLength(1);
    expect(container.querySelector('image')).toBe(first);
    cells.set(5, 3); // a step uncovers a cell, and the store's revision moves
    rerender(mask(cells, 2));
    expect(drawn).toHaveLength(2);
    expect(container.querySelector('image')!.getAttribute('href')).toBe(drawn[1]!.url);
    expect(alpha(drawn[1]!, 5, 0)).toBe(0); // the northmost row, cell row 3
  });

  it('lies on the grid of 2 m cells, not stretched to a size that isn’t a whole number of them', () => {
    const { container } = render(
      <svg>
        <ExploredMask seen={seen()} revision={1} size={[11, 7]} />
      </svg>,
    ); // 6 by 4 cells of a 11 by 7 m place: the south row's bottom at the south edge, the north row's top a metre past the north
    const image = container.querySelector('image')!;
    expect(['x', 'y', 'width', 'height'].map((a) => image.getAttribute(a))).toEqual([
      '0',
      '-1',
      '12',
      '8',
    ]);
  });

  it('draws nothing on a page that can’t draw an image', () => {
    vi.unstubAllGlobals();
    const { container } = render(mask(seen(), 1));
    expect(container.querySelector('image')).toBeNull();
  });
});
