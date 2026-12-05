import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { Cells } from '@/sim/explore';

import { darkRuns, ExploredMask } from './ExploredMask';

// A place 12 by 8 m is 6 by 4 cells of 2 m; the map's y runs south from its north edge, so the cell row z = 0, the southernmost, lies at y 6 to 8.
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
const WHOLE = { x: 0, y: 0, w: 12, h: 8 };

describe('ExploredMask', () => {
  it('turns each row’s unexplored cells into runs, a run of cells as one rectangle, from the south', () => {
    expect(darkRuns(seen(), 8, WHOLE)).toEqual([
      { x: 0, y: 6, w: 2 }, // row 0 (y 6 to 8): cell 0, then the explored 1 and 2
      { x: 6, y: 6, w: 6 }, // then cells 3 to 5
      { x: 0, y: 4, w: 4 }, // row 1 (y 4 to 6): cells 0 and 1, then the explored 2
      { x: 6, y: 4, w: 6 },
      { x: 0, y: 2, w: 12 }, // rows 2 and 3 untouched
      { x: 0, y: 0, w: 12 },
    ]);
  });

  it('draws only the rows and columns in view, with a margin for the feather', () => {
    const big = new Cells(20, 20); // 40 by 40 m, none explored
    const view = { x: 10, y: 30, w: 4, h: 4 };
    const runs = darkRuns(big, 40, view);
    expect(runs.length).toBeGreaterThan(0);
    expect(runs.length).toBeLessThan(10); // not the 20 rows of a whole map
    expect(runs.every((r) => r.y >= view.y - 6 && r.y <= view.y + view.h + 2)).toBe(true);
    expect(runs.every((r) => r.x >= view.x - 4 && r.x + r.w <= view.x + view.w + 6)).toBe(true);
    expect(darkRuns(big, 40, { x: 0, y: 0, w: 40, h: 40 })).toHaveLength(20); // a whole map's rows
  });

  it('is one soft-edged layer over the map: a blur, the dark runs and a margin past the edges', () => {
    const { container } = render(
      <svg>
        <ExploredMask seen={seen()} size={[12, 8]} view={WHOLE} />
      </svg>,
    );
    expect(container.querySelector('filter feGaussianBlur')).not.toBeNull();
    expect(container.querySelector('g[filter]')!.querySelectorAll('rect').length).toBe(4 + 6);
    expect(container.querySelector('.map-dark')!.getAttribute('style')).toContain(
      'pointer-events: none',
    );
  });
});
