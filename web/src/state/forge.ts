// The forge the player has open: the blacksmith whose window it is, how the last try ended, and whether the warning before a try that can break is switched off until the next log-in.
import type { Data } from '@/protocol/messages';

import { defineStore } from './store';

export type ForgeResult = Data<'enhanced'>;

export interface ForgeState {
  /** The blacksmith whose forge is open; null with none. */
  readonly npcId: string | null;
  /** How the latest try ended, as the world told it; null before one. */
  readonly result: ForgeResult | null;
  /** "Don't ask again until I log out": ticked in the warning, it holds until the world is left. */
  readonly skipWarning: boolean;
  open(npcId: string): void;
  /** A try's outcome arrives, whether or not the window is open. */
  applyEnhanced(d: ForgeResult): void;
  /** Clears the shown outcome, as choosing another weapon does. */
  dismiss(): void;
  setSkipWarning(skip: boolean): void;
  /** A map change: the window and the outcome are gone, the warning's tick stays. */
  close(): void;
  /** Leaving the world: the window, the outcome and the warning's tick are gone. */
  clear(): void;
}

export const forge = defineStore<ForgeState>((set) => ({
  npcId: null,
  result: null,
  skipWarning: false,
  open: (npcId) => {
    set({ npcId, result: null });
  },
  applyEnhanced: (d) => {
    set({ result: d });
  },
  dismiss: () => {
    set({ result: null });
  },
  setSkipWarning: (skipWarning) => {
    set({ skipWarning });
  },
  close: () => {
    set({ npcId: null, result: null });
  },
  clear: () => {
    set({ npcId: null, result: null, skipWarning: false });
  },
}));
