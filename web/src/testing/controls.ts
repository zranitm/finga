import { vi } from 'vitest';

import type { GameControls } from '@/game/view';

/** A game that takes keys and keeps each call. */
export function fakeControls(): {
  [K in keyof GameControls]: ReturnType<typeof vi.fn<GameControls[K]>>;
} {
  return { press: vi.fn(), release: vi.fn(), releaseAll: vi.fn(), act: vi.fn() };
}
