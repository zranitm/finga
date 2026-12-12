import { describe, expect, it } from 'vitest';

import { mobs as mobData } from '@/gamedata/mobs';
import { movement } from '@/gamedata/movement';

import { Actors } from './actors';
import type { ActorKind } from './actors';

const view = (name: string) => ({
  name,
  gone: false,
  dispose() {
    this.gone = true;
  },
});
type V = ReturnType<typeof view>;

/** One of each kind: the player, two others, a mob of a type with its own radius, one dying, an NPC. */
function populated() {
  const a = new Actors<V>();
  const mobType = mobData[0].id;
  a.me = view('me');
  a.players.set('c-robin', view('robin'));
  a.players.set('c-jade', view('jade'));
  a.mobs.set(7, view('slime'));
  a.mobTypes.set(7, mobType);
  a.mobHurt.set(7, { hp: 3, at: 10 });
  a.dying.push({ id: 8, type: mobType, view: view('dying'), until: 100 });
  a.npcs.set('guide', { view: view('guide'), npc: { id: 'guide' } as never, y: 0 });
  return { a, mobType };
}

describe('Actors', () => {
  it('visits every body once, kind by kind, with the radius it casts its shadow by', () => {
    const { a, mobType } = populated();
    const seen: [ActorKind, string, number][] = [];
    a.each((kind, v, radius) => seen.push([kind, v.name, radius]));
    const mobRadius = mobData[0].radius;
    expect(mobRadius).not.toBe(movement.radius); // else the mob's own radius would show nothing
    expect(seen).toEqual([
      ['me', 'me', movement.radius],
      ['player', 'robin', movement.radius],
      ['player', 'jade', movement.radius],
      ['mob', 'slime', mobRadius],
      ['dying', 'dying', mobRadius],
      ['npc', 'guide', movement.radius],
    ]);
    expect(mobType).toBeTruthy();
  });

  it('lets go of everyone drawn from the frames, and of the NPCs and the player apart, saying which players went', () => {
    const { a } = populated();
    const players = [...a.players.values()];
    const mob = a.mobs.get(7)!;
    const dying = a.dying[0]!.view;
    const gone: string[] = [];
    a.clearOthers((id) => gone.push(id));
    expect(gone).toEqual(['c-robin', 'c-jade']);
    expect([...players, mob, dying].every((v) => v.gone)).toBe(true);
    expect([a.players.size, a.mobs.size, a.mobTypes.size, a.mobHurt.size, a.dying.length]).toEqual([
      0, 0, 0, 0, 0,
    ]);
    expect([a.me?.gone, a.npcs.size]).toEqual([false, 1]); // the player and the NPCs stay with the map
    const guide = a.npcs.get('guide')!.view;
    const me = a.me!;
    a.clearOwn();
    expect([guide.gone, me.gone, a.npcs.size, a.me]).toEqual([true, true, 0, null]);
  });

  it('finds the view a ref names: a mob, the player by its character id, another player', () => {
    const { a } = populated();
    expect(a.viewOf({ kind: 'mob', id: 7 }, 'c-ayla')?.name).toBe('slime');
    expect(a.viewOf({ kind: 'player', id: 'c-ayla' }, 'c-ayla')?.name).toBe('me');
    expect(a.viewOf({ kind: 'player', id: 'c-robin' }, 'c-ayla')?.name).toBe('robin');
    expect(a.viewOf({ kind: 'mob', id: 99 }, 'c-ayla')).toBeUndefined();
  });
});
