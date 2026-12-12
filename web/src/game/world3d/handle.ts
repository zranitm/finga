// The 3D world behind the game's handle (3d-world.md section 10): Babylon loads only once a world is entered, and the map's messages are held from the moment it is.
import type { GameSocket } from '@/net/socket';
import { toasts } from '@/state/toasts';
import type { Portrait } from '@/state/wardrobe';

import type { GameHost } from '../host';
import { Arrival } from '../systems/arrival';
import type { GameControls, GameView, WorldEntry } from '../view';

import type { Running } from './run';

/** A portrait asked for with no world open, which draws nothing. */
const UNDRAWN: Portrait = { show: () => undefined, turn: () => undefined, close: () => undefined };

export class World3DHandle implements GameView {
  private parent: HTMLElement | null = null;
  private entry: WorldEntry | null = null;
  private arriving: Arrival | null = null; // the entered map's messages, held until a world takes them
  private running: Running | null = null;
  private visit = 0; // each open and close starts the next; code that loads for an old one opens nothing

  /** Hands each key to the world open now; a world not open yet or any more takes none. */
  readonly controls: GameControls = {
    press: (a, again) => this.running?.controls.press(a, again),
    release: (a) => this.running?.controls.release(a),
    releaseAll: () => this.running?.controls.releaseAll(),
    act: (a) => this.running?.controls.act(a),
  };

  constructor(
    private readonly socket: GameSocket,
    private readonly host: GameHost,
  ) {}

  attach(parent: HTMLElement): () => void {
    this.parent = parent;
    this.open();
    return () => {
      this.shut();
      if (this.parent === parent) {
        this.parent = null;
      }
    };
  }

  enter(entry: WorldEntry): void {
    this.arriving?.take();
    this.arriving = new Arrival(this.socket, entry.mapId, entry.tickRateHz);
    this.entry = entry;
    this.open();
  }

  portrait(canvas: HTMLCanvasElement): Portrait {
    return this.running?.portrait(canvas) ?? UNDRAWN;
  }

  leave(): void {
    this.arriving?.take();
    this.arriving = null;
    this.entry = null;
    this.shut();
  }

  /** Opens the world on the entry; a world opened again starts holding the map's messages afresh. */
  private open(): void {
    this.shut();
    const { parent, entry } = this;
    if (!parent || !entry) {
      return;
    }
    const arriving = this.arriving ?? new Arrival(this.socket, entry.mapId, entry.tickRateHz);
    this.arriving = null;
    const visit = this.visit;
    import('./run').then(
      ({ run }) => {
        if (visit !== this.visit) {
          arriving.take(); // left before the code came
          return;
        }
        this.running = run(parent, entry, arriving, this.socket, this.host);
      },
      (err: unknown) => {
        arriving.take();
        console.info(
          `finga: the 3D world didn't load: ${err instanceof Error ? err.message : String(err)}`,
        );
        toasts.getState().push('The game didn’t load. Reload the page to try again.');
      },
    );
  }

  private shut(): void {
    this.visit++;
    this.running?.close();
    this.running = null;
  }
}
