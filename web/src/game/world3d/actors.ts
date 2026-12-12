// The bodies drawn on a map, by kind: the player's own, the other players, the mobs, those dying, and the NPCs.
import { movement } from '@/gamedata/movement';
import { mobById } from '@/progression/mobs';
import type { Npc } from '@/progression/quests';

import type { Ref } from '../systems/combat-view';

/** What the registry asks of a drawn view: to be let go of. */
export interface View {
  dispose(): void;
}

/** What kind of body a drawn view is. */
export type ActorKind = 'me' | 'player' | 'mob' | 'dying' | 'npc';

/** A mob lying where it was killed, till it goes. */
export interface Dying<V extends View> {
  readonly id: number;
  readonly type: string | undefined;
  readonly view: V;
  readonly until: number;
}

/** An NPC and where it stands. */
export interface NpcActor<V extends View> {
  readonly view: V;
  readonly npc: Npc;
  y: number;
}

/** How far a body's round shadow reaches: a mob's own radius, else a player's. */
export function radiusOf(type: string | undefined): number {
  return mobById(type)?.radius ?? movement.radius;
}

export class Actors<V extends View> {
  /** The player's own, dressed by its first frame. */
  me: V | null = null;
  /** The other players, by character id. */
  readonly players = new Map<string, V>();
  /** The mobs, by id, with the type each was drawn as and its HP as last drawn. */
  readonly mobs = new Map<number, V>();
  readonly mobTypes = new Map<number, string>();
  readonly mobHurt = new Map<number, { hp: number; at: number }>();
  readonly dying: Dying<V>[] = [];
  /** The NPCs of the map, by id. */
  readonly npcs = new Map<string, NpcActor<V>>();

  /** The view a ref names: a mob's, the player's own when its id is `me`, or another player's. */
  viewOf(r: Ref, me: string): V | null | undefined {
    if (r.kind === 'mob') {
      return this.mobs.get(r.id);
    }
    return r.id === me ? this.me : this.players.get(r.id);
  }

  /**
   * Visits every body drawn, kind by kind in the order the player, the others, the mobs, those dying and the NPCs; one walk
   * serves each thing a frame does to all of them (round shadows, bubbles). Made once, so it allocates nothing per frame.
   */
  each(visit: (kind: ActorKind, view: V, radius: number) => void): void {
    if (this.me) {
      visit('me', this.me, movement.radius);
    }
    for (const view of this.players.values()) {
      visit('player', view, movement.radius);
    }
    for (const [id, view] of this.mobs) {
      visit('mob', view, radiusOf(this.mobTypes.get(id)));
    }
    for (const d of this.dying) {
      visit('dying', d.view, radiusOf(d.type));
    }
    for (const { view } of this.npcs.values()) {
      visit('npc', view, movement.radius);
    }
  }

  /** Lets go of everyone drawn from the frames, the NPCs and the player's own aside, as on a rejoin; says which players went. */
  clearOthers(onPlayerGone: (id: string) => void): void {
    for (const [id, view] of this.players) {
      view.dispose();
      onPlayerGone(id);
    }
    this.players.clear();
    for (const view of this.mobs.values()) {
      view.dispose();
    }
    this.mobs.clear();
    this.mobTypes.clear();
    this.mobHurt.clear();
    for (const d of this.dying) {
      d.view.dispose();
    }
    this.dying.length = 0;
  }

  /** Lets go of the NPCs and the player's own. */
  clearOwn(): void {
    for (const { view } of this.npcs.values()) {
      view.dispose();
    }
    this.npcs.clear();
    this.me?.dispose();
    this.me = null;
  }
}
