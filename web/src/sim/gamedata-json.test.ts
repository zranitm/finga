import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const dir = join(__dirname, '..', 'gamedata');
const domains = readdirSync(join(dir, 'json'))
  .filter((f) => f.endsWith('.json'))
  .map((f) => f.slice(0, -'.json'.length));

/** The modules the Go loader's JSON makes are that JSON, whole: the client resolves none of it. */
describe('the game data from Go', () => {
  it('has the domains the server writes', () => {
    expect(domains).toEqual([
      'actions',
      'classes',
      'economy',
      'enhance',
      'equip-slots',
      'exp-curve',
      'grounds',
      'interest',
      'items',
      'limits',
      'loot',
      'map-links',
      'maps',
      'mobs',
      'movement',
      'npcs',
      'outfits',
      'pvp',
      'quests',
      'skills',
      'stats',
      'statuses',
    ]);
  });
  for (const name of domains) {
    it(`${name} is the JSON the server wrote`, async () => {
      const exportName = name.replace(/-(\w)/g, (_, c: string) => c.toUpperCase());
      const mod = (await import(`../gamedata/${name}.ts`)) as Record<string, unknown>;
      const json: unknown = JSON.parse(readFileSync(join(dir, 'json', `${name}.json`), 'utf8'));
      expect(mod[exportName]).toEqual(json);
    });
  }
});
