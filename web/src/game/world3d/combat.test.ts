import { describe, expect, it, vi } from 'vitest';

import { Combat } from './combat';
import type { CombatDeps } from './combat';

function combat() {
  const stop = vi.fn();
  const fx = { map: { geometry: {} }, play: vi.fn(() => stop), update: vi.fn() };
  const deps = {
    me: 'me',
    now: () => 0,
    tickMs: 50,
    body: () => undefined,
  } as unknown as CombatDeps;
  const c = new Combat(deps, fx as never, { clear: vi.fn() } as never);
  return { c, stop, fx };
}

describe('Combat', () => {
  it('a player gone from view takes their dive streak with them: the streak is keyed by ref, as the world draws it', () => {
    const { c, stop, fx } = combat();
    c.dive('p:c-bruno', true, { x: 1, y: 2, z: 3 });
    expect(fx.play).toHaveBeenCalledTimes(1);
    c.forget('c-bruno');
    expect(stop).toHaveBeenCalledTimes(1);
    c.dive('p:c-bruno', true, { x: 1, y: 2, z: 3 }); // a new one starts afresh, not as a streak still drawn
    expect(fx.play).toHaveBeenCalledTimes(2);
  });
});
