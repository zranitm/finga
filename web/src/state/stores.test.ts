import { beforeEach, describe, expect, it } from 'vitest';

import { actions } from '@/input/actions';
import { KickReason } from '@/protocol/messages';
import { resetStores } from '@/testing/reset-stores';

import { connection } from './connection';
import { session } from './session';
import { defineStore, resetAllStores, resetScope } from './store';
import type { Scope } from './store';
import { isKeyWindow, mapWindows, ui, windowNames } from './ui';

describe('session, connection and ui stores', () => {
  beforeEach(() => {
    resetStores();
  });

  it('session logs in and out', () => {
    expect(session.getState().loggedIn).toBe(false);
    session.getState().logIn({ id: 'a1', username: 'alice' });
    expect(session.getState()).toMatchObject({ loggedIn: true, account: { username: 'alice' } });
    session.getState().logOut();
    expect(session.getState()).toMatchObject({ loggedIn: false, account: null });
  });

  it('connection keeps the attempt while reconnecting and the reason when kicked', () => {
    connection.getState().setConnection('connecting');
    connection.getState().setConnection('reconnecting', { attempt: 3 });
    expect(connection.getState()).toMatchObject({ status: 'reconnecting', attempt: 3, kick: null });
    connection.getState().setConnection('kicked', { kick: KickReason.LOGGED_IN_ELSEWHERE });
    expect(connection.getState()).toMatchObject({
      status: 'kicked',
      attempt: 0,
      kick: KickReason.LOGGED_IN_ELSEWHERE,
    });
    connection.getState().setConnection('connected', { kick: KickReason.ABUSE });
    expect(connection.getState().kick).toBeNull(); // a kick reason only makes sense when kicked
    connection.getState().setRtt(42);
    expect(connection.getState().rtt).toBe(42);
  });

  it('ui keeps the open windows in order, the top-most last', () => {
    const windows = () => ui.getState().windows;
    ui.getState().toggleWindow('inventory');
    ui.getState().toggleWindow('party');
    ui.getState().toggleWindow('character');
    expect(windows()).toEqual(['inventory', 'party', 'character']);
    ui.getState().toggleWindow('party');
    expect(windows()).toEqual(['inventory', 'character']);
    ui.getState().openWindow('inventory'); // pressed: to the top
    expect(windows()).toEqual(['character', 'inventory']);
    const before = windows();
    ui.getState().openWindow('inventory'); // already on top: no change for subscribers
    expect(windows()).toBe(before);
    ui.getState().closeTopWindow();
    expect(windows()).toEqual(['character']);
    ui.getState().closeWindow('party'); // not open: nothing
    ui.getState().closeTopWindow();
    ui.getState().closeTopWindow(); // none open: nothing
    expect(windows()).toEqual([]);
  });

  it('a subscriber hears a change and reset brings the initial state back', () => {
    const seen: boolean[] = [];
    const off = session.subscribe((s) => seen.push(s.loggedIn));
    session.getState().logIn({ id: 'a1', username: 'alice' });
    off();
    session.getState().logOut();
    expect(seen).toEqual([true]);
    session.getState().logIn({ id: 'a1', username: 'alice' });
    session.reset();
    expect(session.getState().loggedIn).toBe(false);
  });
});

describe('windows', () => {
  it('each window a key toggles is an action a key can be bound to, and each one tied to the map is no key\u2019s', () => {
    const keyed = windowNames.filter((w) => isKeyWindow(w));
    expect(keyed.length).toBeGreaterThan(0);
    expect(keyed.filter((w) => !actions.includes(w))).toEqual([]);
    expect(mapWindows.filter((w) => isKeyWindow(w))).toEqual([]);
  });
});

describe('store scopes', () => {
  const made = (scope: Scope) => defineStore<{ n: number }>(() => ({ n: 0 }), { scope });
  const stores = {
    session: made('session'),
    character: made('character'),
    map: made('map'),
    app: made('app'),
  };
  const bump = () => {
    for (const s of Object.values(stores)) {
      s.api.setState({ n: 1 });
    }
  };
  const counts = () => Object.values(stores).map((s) => s.getState().n);

  it('a scope ends itself and the scopes inside it, and leaves the ones around it', () => {
    bump();
    resetScope('map');
    expect(counts()).toEqual([1, 1, 0, 1]);
    bump();
    resetScope('character');
    expect(counts()).toEqual([1, 0, 0, 1]);
    bump();
    resetScope('session');
    expect(counts()).toEqual([0, 0, 0, 1]);
  });

  it('a test starts from nothing: every scope, the app’s too', () => {
    bump();
    resetAllStores();
    expect(counts()).toEqual([0, 0, 0, 0]);
  });

  it('a store says what else its reset does, and with what it replaced', () => {
    const ends: number[] = [];
    const kept = defineStore<{ n: number; last: number }>(() => ({ n: 0, last: 0 }), {
      scope: 'map',
      onReset: (before, set) => {
        ends.push(before.n);
        set({ last: before.last + 1 });
      },
    });
    kept.api.setState({ n: 7 });
    resetScope('map');
    resetScope('map');
    expect(ends).toEqual([7, 0]);
    expect(kept.getState()).toMatchObject({ n: 0, last: 2 });
  });
});
