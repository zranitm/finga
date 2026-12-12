// What the app holds of the game, so it never imports a renderer.
import type { Action } from '@/input/actions';
import type { Portrait } from '@/state/wardrobe';

/** The world a character enters: its map and tick rate, and who plays. */
export interface WorldEntry {
  readonly mapId: string;
  readonly characterId: string;
  readonly cls: string;
  readonly name: string;
  /** The world's ticks per second. */
  readonly tickRateHz: number;
}

/** The keys the game takes: the app binds the keyboard once and hands these over. */
export interface GameControls {
  /** A held action went down; again: it was already down, held again by its repeat after a release-all let it go. */
  press(action: Action, again: boolean): void;
  release(action: Action): void;
  releaseAll(): void;
  /** A one-shot action the game answers: a skill key, the potion, talk, loot, the next target, a zoom. */
  act(action: Action): void;
}

/** A canvas mounted in parent, a world entered and left. */
export interface GameView {
  attach(parent: HTMLElement): () => void;
  enter(entry: WorldEntry): void;
  leave(): void;
  /** A portrait drawn into canvas while a world is open; one asked for with none draws nothing. */
  portrait(canvas: HTMLCanvasElement): Portrait;
  /** The keys, for the world open now; none do nothing with none. */
  readonly controls: GameControls;
}
