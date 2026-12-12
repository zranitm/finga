import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { combatLog } from '@/state/combat-log';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { resetStores } from '@/testing/reset-stores';

import { storesHost } from './game-host';

describe('the game’s port over the stores', () => {
  const stops: (() => void)[] = [];
  beforeEach(() => {
    resetStores();
  });
  afterEach(() => {
    for (const stop of stops.splice(0)) {
      stop();
    }
  });

  it('tells a teleport channel when it starts and ends, and where to, not other changes', () => {
    const host = storesHost();
    const heard = vi.fn();
    stops.push(host.onChannel(heard));
    teleport.getState().start({ channel: 2 });
    host.endChannel();
    toasts.getState().push('unrelated');
    expect(heard.mock.calls).toEqual([[{ channel: 2 }], [null]]);
  });

  it('tells a potion drunk with what it restored, once, and nothing of other lines', () => {
    const host = storesHost();
    const heard = vi.fn();
    stops.push(host.onDrank(heard));
    combatLog.getState().questReady('slime_cleanup');
    host.drank('hp_potion', 40);
    expect(heard.mock.calls).toEqual([[40]]);
  });

  it('keeps the toast, the quest log and the window list where the world asks for them', () => {
    const host = storesHost();
    host.toast('hello');
    host.windows.openWindow('map');
    expect([toasts.getState().toasts.map((t) => t.text), host.windows.open()]).toEqual([
      ['hello'],
      ['map'],
    ]);
  });
});
