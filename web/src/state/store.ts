// Vanilla store for the game (getState/subscribe) plus a selector hook for React.
import { useStore } from 'zustand/react';
import { createStore } from 'zustand/vanilla';
import type { StoreApi } from 'zustand/vanilla';

export interface Store<S> {
  readonly api: StoreApi<S>;
  readonly getState: () => S;
  readonly subscribe: StoreApi<S>['subscribe'];
  readonly reset: () => void;
  readonly use: <T>(selector: (s: S) => T) => T;
}

/**
 * How long a store's state lasts. A scope ends the scopes inside it:
 * session (an account's login) holds character (one character's play), which holds map (the map the player is on).
 * `app` state belongs to no login and is never reset in play.
 */
export type Scope = 'app' | 'session' | 'character' | 'map';

const NESTED: readonly Scope[] = ['session', 'character', 'map'];

export interface StoreOptions<S> {
  readonly scope: Scope;
  /** What a reset keeps or does beyond restoring the initial state; `before` is the state it replaced. */
  readonly onReset?: (before: S, set: StoreApi<S>['setState']) => void;
}

const registry = new Map<Scope, (() => void)[]>();

export function defineStore<S extends object>(
  init: (set: StoreApi<S>['setState'], get: StoreApi<S>['getState']) => S,
  { scope, onReset }: StoreOptions<S>,
): Store<S> {
  const api = createStore<S>((set, get) => init(set, get));
  const initial = api.getState();
  const reset = () => {
    const before = api.getState();
    api.setState(initial, true);
    onReset?.(before, api.setState);
  };
  registry.set(scope, [...(registry.get(scope) ?? []), reset]);
  return {
    api,
    getState: api.getState,
    subscribe: api.subscribe,
    reset,
    use: (selector) => useStore(api, selector),
  };
}

/** Resets every store that lives as long as `scope` or less; the app's own state stays. */
export function resetScope(scope: Exclude<Scope, 'app'>): void {
  for (const s of NESTED.slice(NESTED.indexOf(scope))) {
    registry.get(s)?.forEach((reset) => {
      reset();
    });
  }
}

/** Every store, the app's included: a test starts from nothing. */
export function resetAllStores(): void {
  for (const reset of registry.values()) {
    reset.forEach((r) => {
      r();
    });
  }
}
