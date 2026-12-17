import { readFileSync } from 'node:fs';
import path from 'node:path';

import { describe, expect, it } from 'vitest';

import { classes } from '@/gamedata/classes';
import { mapLinks } from '@/gamedata/map-links';
import { maps } from '@/gamedata/maps';
import { mobs } from '@/gamedata/mobs';
import { skills } from '@/gamedata/skills';

describe('generated gamedata', () => {
  it('a block skill carries its guard’s time, and its counter its window after a block (C21)', () => {
    const guard = skills.find((s) => s.id === 'guard')!;
    expect([
      guard.effect,
      guard.granted,
      guard.stages[0].block_ms,
      guard.stages[0].length_ms,
    ]).toEqual(['block', true, 600, 600]);
    expect(skills.find((s) => s.id === 'strike')!.stages[0].block_ms).toBe(0);
    const chain = classes.find((c) => c.id === 'beginner')!.chains.find((c) => c.root === 'guard')!;
    expect(chain.follow).toEqual([
      {
        skill: 'strike',
        when: {
          after_ms: null,
          controlled: null,
          far: null,
          dodged_ms: null,
          blocked_ms: 1500,
          controlled_self: false,
        },
      },
    ]);
  });

  it('each active skill that takes points has a default that changes nothing and an extra resolved as the server resolves it', () => {
    const golden = JSON.parse(
      readFileSync(
        path.resolve(process.cwd(), '..', 'server', 'testdata', 'traits', 'extras.json'),
        'utf8',
      ),
    ) as unknown;
    const nonZero = (o: object) =>
      Object.fromEntries(
        Object.entries(o).filter(([, v]) =>
          typeof v === 'number' ? v !== 0 : JSON.stringify(v) !== '{"base":0,"per_point":0}',
        ),
      );
    const extras: Record<string, unknown> = {};
    for (const s of skills) {
      const takes = s.kind === 'active' && !s.granted;
      expect(s.traits, s.id).toHaveLength(takes ? 2 : 0);
      if (!takes) continue;
      const [first, extra] = s.traits;
      expect(first.stage, s.id).toBeNull();
      const stage = extra.stage;
      extras[s.id] = {
        [extra.id]: {
          ...stage,
          shape: stage.shape && nonZero(stage.shape),
          bonus: nonZero(stage.bonus),
        },
      };
    }
    expect(extras).toEqual(golden);
  });

  it("a mob's attacks are the table's with its changes, times in milliseconds, values its kind doesn't use 0, a status in milliseconds or none, and whether a block can't stop it", () => {
    const hop = {
      name: 'hop',
      kind: 'leap',
      windup_ms: 600,
      travel_ms: 400,
      recover_ms: 300,
      cooldown_ms: 2500,
      power: 1,
      reach: 0,
      distance: 2.25,
      spread: 0.375,
      range: 0,
      speed: 0,
      size: 0,
      unblockable: false,
      status: null,
    };
    expect(mobs.find((m) => m.id === 'green_slime')!.attacks).toEqual([hop]);
    expect(mobs.find((m) => m.id === 'king_slime')!.attacks).toEqual([
      { ...hop, distance: 5, spread: 1, cooldown_ms: 4750 },
      {
        name: 'slam',
        kind: 'around',
        windup_ms: 1000,
        travel_ms: 0,
        recover_ms: 600,
        cooldown_ms: 9250,
        power: 1.5,
        reach: 0,
        distance: 0,
        spread: 1.5,
        range: 0,
        speed: 0,
        size: 0,
        unblockable: true, // a boss's slam: red
        status: { status: 'stun', time_ms: 1000, power: 0 },
      },
    ]);
  });

  it('maps carry their kind and art keys, a region its town', () => {
    expect(maps.find((m) => m.id === 'hoarfell')).toMatchObject({
      kind: 'region',
      start: false,
    });
    expect(maps.find((m) => m.id === 'willowmere')).toMatchObject({
      kind: 'region',
      start: true,
    });
  });

  it('a match’s map has no spawns, portals, chart place or areas', () => {
    for (const m of maps.filter((x) => x.kind === 'pvp')) {
      expect(m).toMatchObject({ id: m.id, spawns: [], portals: [], place: null, areas: [] });
    }
  });

  it('links each pair of maps a portal joins once, both ways', () => {
    const joined = new Set(
      maps.flatMap((m) => m.portals.map((p) => [m.id, p.to].sort().join(' '))),
    );
    const charted = new Set<string>(maps.filter((m) => m.place !== null).map((m) => m.id));
    const lines = [...joined].filter((l) => l.split(' ').every((id) => charted.has(id)));
    expect(mapLinks.map((l) => l.join(' '))).toEqual(lines.sort());
    expect(mapLinks.every(([a, b]) => a < b)).toBe(true);
    expect(mapLinks.every(([a, b]) => charted.has(a) && charted.has(b))).toBe(true); // no line runs to a place the chart lacks
    expect([...joined].filter((l) => !lines.includes(l))).toContain('greyfang_cave willowmere');
  });
});
