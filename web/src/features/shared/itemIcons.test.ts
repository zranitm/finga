import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';

import { describe, expect, it } from 'vitest';

import { items } from '@/gamedata/items';

import { itemIcon } from './itemIcons';

const icons = path.resolve(process.cwd(), 'public/icons');
const licensed = readFileSync(path.join(icons, 'LICENSES.md'), 'utf8');

describe('item icons', () => {
  it('every template has an icon file that ships and is licensed', () => {
    for (const t of items) {
      const icon = itemIcon(t.id);
      expect([t.id, icon]).toEqual([t.id, expect.any(String)]);
      expect([t.id, existsSync(path.join(icons, 'items', `${icon}.svg`))]).toEqual([t.id, true]);
      expect([t.id, licensed.includes(`| items/${icon}.svg `)]).toEqual([t.id, true]);
    }
  });

  it('equipment shares one icon per kind, a weapon by its class; use and etc items have their own', () => {
    const of = (tab: string) =>
      items.filter((t) => t.tab === tab && !t.id.startsWith('piece.')).map((t) => itemIcon(t.id));
    expect(new Set(of('use')).size).toBe(of('use').length);
    expect(new Set(of('etc')).size).toBe(of('etc').length);
    expect(itemIcon('iron_sword')).toBe(itemIcon('wooden_sword'));
    expect(itemIcon('iron_sword')).not.toBe(itemIcon('short_bow'));
    expect(itemIcon('wooden_club')).not.toBe(itemIcon('oak_wand'));
    expect(itemIcon('gold_ring')).toBe(itemIcon('silver_ring'));
  });

  it('every shipped file is used by some template', () => {
    const used = new Set(items.map((t) => `items/${itemIcon(t.id)}.svg`));
    const listed = [...licensed.matchAll(/^\| (items\/\S+\.svg) /gm)].map((m) => m[1]!);
    expect(listed.filter((f) => !used.has(f))).toEqual([]);
  });

  it('gives the two wings an item holds their icons: the bat’s own, and the feathered wing for the raven', () => {
    expect(itemIcon('piece.bat_wings')).toBe('lorc/bat-wing');
    expect(itemIcon('piece.raven_wings')).toBe('lorc/feathered-wing');
  });
});
