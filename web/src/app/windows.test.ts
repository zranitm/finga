import { describe, expect, it } from 'vitest';

import { actions } from '@/input/actions';
import { isKeyWindow, mapWindows, windowNames } from '@/state/ui';

describe('the windows a key toggles', () => {
  it('are actions a key can be bound to, and none is tied to the map', () => {
    const keyed = windowNames.filter((w) => isKeyWindow(w));
    expect(keyed.length).toBeGreaterThan(0);
    expect(keyed.filter((w) => !(actions as readonly string[]).includes(w))).toEqual([]);
    expect(mapWindows.filter((w) => isKeyWindow(w))).toEqual([]);
  });
});
