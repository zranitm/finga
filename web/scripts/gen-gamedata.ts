// Node runs this file directly (type stripping), so it may use only erasable TypeScript.
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { parse } from 'yaml';

import type * as Domain from '../src/gamedata/types.ts';

const here = dirname(fileURLToPath(import.meta.url));
const dataDir = join(here, '..', '..', 'server', 'data');
const codesFile = join(here, '..', '..', 'server', 'testdata', 'errors', 'codes.json');
const outDir = join(here, '..', 'src', 'gamedata');

function load(name: string): unknown {
  return parse(readFileSync(join(dataDir, name), 'utf8'));
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function must<T>(value: unknown, check: (v: unknown) => v is T, what: string): T {
  if (!check(value)) {
    throw new Error(`gamedata: ${what} has an unexpected shape`);
  }
  return value;
}

function isArray(value: unknown): value is unknown[] {
  return Array.isArray(value);
}

function isString(value: unknown): value is string {
  return typeof value === 'string';
}

function isNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

function isBoolean(value: unknown): value is boolean {
  return typeof value === 'boolean';
}

/** "600ms", "1.5s" or "2m" to whole milliseconds, as Go's time.Duration parses them. */
function durationMs(value: unknown, what: string): number {
  if (typeof value !== 'string') {
    throw new Error(`gamedata: ${what} must be a duration string like 600ms`);
  }
  const m = /^(\d+(?:\.\d+)?)(ms|s|m)$/.exec(value);
  if (!m) {
    throw new Error(`gamedata: ${what}: cannot parse duration ${value}`);
  }
  return Math.round(Number(m[1]) * { ms: 1, s: 1000, m: 60_000 }[m[2] as 'ms' | 's' | 'm']);
}

// The domains the Go loader resolves are read from the JSON the gamedatajson tool wrote (npm run gamedata), typed by the interfaces tygo made of its views.
const goDir = join(outDir, 'json');
function fromGo<T>(name: string): T {
  return JSON.parse(readFileSync(join(goDir, `${name}.json`), 'utf8')) as T;
}
const expCurve = fromGo<Domain.ExpCurve>('exp-curve');
const items = fromGo<Domain.Item[]>('items');
const equipSlots = fromGo<Domain.EquipSlot[]>('equip-slots');
const outfits = fromGo<Domain.Outfits>('outfits');
const pvp = fromGo<Domain.Pvp>('pvp');
const classes = fromGo<Domain.Class[]>('classes');
const skills = fromGo<Domain.Skill[]>('skills');
const statuses = fromGo<Domain.Status[]>('statuses');
const economy = fromGo<Domain.Economy>('economy');
const enhance = fromGo<Domain.Enhance>('enhance');
const actions = fromGo<Domain.Actions>('actions');
const limits = fromGo<Domain.Limits>('limits');
const interest = fromGo<Domain.Interest>('interest');

// movement.yaml: every key, as the sim reads it.
const movement = must(load('movement.yaml'), isRecord, 'movement.yaml');

// mobs.yaml: each mob's resolved attacks, times in ms, distances in metres and unused values 0, and what each inflicts or null; an attack's index is MobAttacked's.
const mobsFile = must(load('mobs.yaml'), isRecord, 'mobs.yaml');
const attackTable = must(mobsFile.attacks, isRecord, 'mobs.yaml attacks');
const attackOf = (raw: unknown, what: string) => {
  const use = must(raw, isRecord, `a ${what} attack`);
  const name = must(use.use, isString, `${what} use`);
  const v = { ...must(attackTable[name], isRecord, `attack ${name}`), ...use };
  const time = (key: string) =>
    v[key] === undefined ? 0 : durationMs(v[key], `${what} ${name} ${key}`);
  const value = (key: string) =>
    v[key] === undefined ? 0 : must(v[key], isNumber, `${what} ${name} ${key}`);
  const status = v.status === undefined ? null : must(v.status, isRecord, `${what} ${name} status`);
  return {
    name,
    kind: must(v.kind, isString, `attack ${name} kind`),
    windup_ms: time('windup'),
    travel_ms: time('travel'),
    recover_ms: time('recover'),
    cooldown_ms: time('cooldown'),
    power: value('power'),
    reach: value('reach'),
    distance: value('distance'),
    spread: value('spread'),
    range: value('range'),
    speed: value('speed'),
    size: value('size'),
    // a boss's attack a block doesn't stop: its area shows red, a blockable one's yellow
    unblockable:
      v.unblockable === undefined
        ? false
        : must(v.unblockable, isBoolean, `${what} ${name} unblockable`),
    status: status && {
      status: must(status.id, isString, `${what} ${name} status id`),
      time_ms:
        status.time === undefined ? 0 : durationMs(status.time, `${what} ${name} status time`),
      power:
        status.power === undefined
          ? 0
          : must(status.power, isNumber, `${what} ${name} status power`),
    },
  };
};
const mobs = must(mobsFile.mobs, isArray, 'mobs.yaml mobs').map((raw) => {
  const m = must(raw, isRecord, 'a mob');
  const look = must(m.look, isRecord, `${String(m.id)} look`);
  return {
    ...m,
    attacks: must(m.attacks, isArray, `${String(m.id)} attacks`).map((a) =>
      attackOf(a, String(m.id)),
    ),
    elite: m.elite === true,
    boss: m.boss === true,
    super_armor: m.super_armor === true,
    look: {
      model: must(look.model, isString, `${String(m.id)} look.model`),
      tint: look.tint === undefined ? null : must(look.tint, isNumber, `${String(m.id)} look.tint`),
      scale:
        look.scale === undefined ? 1 : must(look.scale, isNumber, `${String(m.id)} look.scale`),
    },
  };
});

// stats.yaml: what each point gives, the curves, the limits and each class's bases, for the character window's preview.
const stats = must(load('stats.yaml'), isRecord, 'stats.yaml');

// loot.yaml: how near a pouch opens, and each life in milliseconds.
const lootFile = must(load('loot.yaml'), isRecord, 'loot.yaml');
const loot = {
  reach: must(lootFile.reach, isNumber, 'loot.yaml reach'),
  pouch_life_ms: durationMs(lootFile.pouch_life, 'loot.yaml pouch_life'),
  box_life_ms: durationMs(lootFile.box_life, 'loot.yaml box_life'),
};

// npcs.yaml, each NPC with the map that places it: at x east and z north in metres, facing its yaw, radians from north toward east.
const npcsFile = must(load('npcs.yaml'), isRecord, 'npcs.yaml');
const placed = new Map<string, { map: string; x: number; z: number; yaw: number }>();
// world.yaml: each map's place on the world chart, x across and y down, 0 to 100; and a teleport's channel.
const worldFile = must(load('world.yaml'), isRecord, 'world.yaml');
const places = must(worldFile.places, isRecord, 'world.yaml places');

/** An [x, z] or [x, y] pair of numbers. */
function pair(raw: unknown, what: string): [number, number] {
  const p = must(raw, isArray, what);
  return [must(p[0], isNumber, what), must(p[1], isNumber, what)];
}

// maps/*.yaml: each match's map, its banner, art keys and points, none on the chart; its geometry comes from Go (npm run maps).
const maps = [];
const links = new Map<string, readonly [string, string]>(); // each pair of maps a gate joins, once
for (const file of readdirSync(join(dataDir, 'maps'))
  .filter((f) => f.endsWith('.yaml'))
  .sort()) {
  const id = file.replace('.yaml', '');
  const m = must(load(join('maps', file)), isRecord, file);
  if (m.kind !== 'pvp') {
    throw new Error(`gamedata: ${file} kind must be pvp`);
  }
  const look = must(m.look, isRecord, `${file} look`);
  maps.push({
    id,
    name: must(m.name, isString, `${file} name`),
    kind: m.kind,
    start: m.start === true,
    ground: must(look.ground, isString, `${file} look.ground`),
    sky: must(look.sky, isString, `${file} look.sky`),
    under: null,
    waypoints: [],
    spawns: [],
    portals: [],
    place: null,
    areas: [],
    points: (m.points === undefined ? [] : must(m.points, isArray, `${file} points`)).map((raw) => {
      const p = must(raw, isRecord, `a ${file} point`);
      const [x, z] = pair(p.at, `${file} point ${String(p.id)} at`);
      return {
        id: must(p.id, isString, `a ${file} point id`),
        name: must(p.name, isString, `${file} point ${String(p.id)} name`),
        x,
        z,
        radius: must(p.radius, isNumber, `${file} point ${String(p.id)} radius`),
      };
    }),
    bases: (m.bases === undefined ? [] : must(m.bases, isArray, `${file} bases`)).map((raw, i) => {
      const b = must(raw, isRecord, `${file} base ${i + 1}`);
      const [x, z] = pair(b.at, `${file} base ${i + 1} at`);
      return { x, z, radius: must(b.radius, isNumber, `${file} base ${i + 1} radius`) };
    }),
  });
  placeNpcs(file, id, m.npcs);
}
// regions/*.yaml: each region on the map list as a map of kind region, on the chart only if world.yaml places it (a region on the land may be): its name and sky, the region above a place below, its camps as spawns, its gates as portals, and its areas with their corners, levels and bosses for the map views; its bake draws its ground (large-regions.md section 4).
const regionsDir = join(dataDir, 'regions');
for (const file of existsSync(regionsDir)
  ? readdirSync(regionsDir)
      .filter((f) => f.endsWith('.yaml'))
      .sort()
  : []) {
  const id = file.replace('.yaml', '');
  const r = must(load(join('regions', file)), isRecord, file);
  maps.push({
    id,
    name: must(r.name, isString, `${file} name`),
    kind: 'region',
    start: r.beginning === true, // where new characters start
    ground: null,
    sky: must(must(r.look, isRecord, `${file} look`).sky, isString, `${file} look.sky`),
    under: r.under === undefined ? null : must(r.under, isString, `${file} under`), // a place below's region above (underground-and-underwater.md section 3)
    waypoints: (r.waypoints === undefined
      ? []
      : must(r.waypoints, isArray, `${file} waypoints`)
    ).map((raw) => {
      const w = must(raw, isRecord, `a ${file} waypoint`);
      return {
        id: must(w.id, isString, `a ${file} waypoint id`),
        name: must(w.name, isString, `a ${file} waypoint name`), // what a WaypointFound toasts, whichever map is showing
      };
    }),
    spawns: (r.camps === undefined ? [] : must(r.camps, isArray, `${file} camps`)).map((raw) => {
      const c = must(raw, isRecord, `a ${file} camp`);
      const [x, z] = pair(c.at, `${file} camp ${String(c.name)} at`);
      return {
        mob: must(c.mob, isString, `${file} camp ${String(c.name)} mob`),
        x,
        z,
        radius: must(c.radius, isNumber, `${file} camp ${String(c.name)} radius`),
      };
    }),
    portals: (r.gates === undefined ? [] : must(r.gates, isArray, `${file} gates`)).map((raw) => {
      const g = must(raw, isRecord, `a ${file} gate`);
      const name = must(g.name, isString, `a ${file} gate name`);
      const [x, z] = pair(g.at, `${file} gate ${name} at`);
      const to = must(
        must(g.to, isRecord, `${file} gate ${name} to`).region,
        isString,
        `${file} gate ${name} to region`,
      );
      const link = [id, to].sort() as [string, string];
      links.set(link.join(' '), link);
      return {
        name,
        x,
        z,
        radius: must(g.radius, isNumber, `${file} gate ${name} radius`),
        to,
      };
    }),
    place: places[id] === undefined ? null : pair(places[id], `world.yaml place of ${id}`),
    areas: (r.areas === undefined ? [] : must(r.areas, isArray, `${file} areas`)).map((raw) => {
      const a = must(raw, isRecord, `a ${file} area`);
      const name = must(a.id, isString, `a ${file} area id`);
      const kind = must(a.kind, isString, `${file} area ${name} kind`);
      const b = a.boss === undefined ? null : must(a.boss, isRecord, `${file} area ${name} boss`);
      const at = b && pair(b.at, `${file} area ${name} boss at`);
      return {
        id: name,
        name: must(a.name, isString, `${file} area ${name} name`),
        kind,
        levels: kind === 'town' ? null : pair(a.levels, `${file} area ${name} levels`),
        area: must(a.area, isArray, `${file} area ${name} area`).map((c, i) =>
          pair(c, `${file} area ${name} corner ${i + 1}`),
        ),
        boss: b &&
          at && {
            mob: must(b.mob, isString, `${file} area ${name} boss mob`),
            x: at[0],
            z: at[1],
            radius: must(b.radius, isNumber, `${file} area ${name} boss radius`),
          },
      };
    }),
    points: [],
    bases: [],
  });
  placeNpcs(file, id, r.npcs);
}

/** Places each NPC that file, of map or region id, stands: at x east and z north, facing its yaw in radians. */
function placeNpcs(file: string, id: string, raw: unknown) {
  for (const entry of raw === undefined ? [] : must(raw, isArray, `${file} npcs`)) {
    const n = must(entry, isRecord, `a ${file} npc`);
    const at = must(n.at, isArray, `${file} npc ${String(n.id)} at`);
    placed.set(must(n.id, isString, `a ${file} npc id`), {
      map: id,
      x: must(at[0], isNumber, `${file} npc ${String(n.id)} x`),
      z: must(at[1], isNumber, `${file} npc ${String(n.id)} z`),
      yaw:
        ((n.yaw === undefined ? 0 : must(n.yaw, isNumber, `${file} npc ${String(n.id)} yaw`)) *
          Math.PI) /
        180,
    });
  }
}
const npcs = {
  talk_reach: npcsFile.talk_reach,
  npcs: must(npcsFile.npcs, isArray, 'npcs.yaml npcs').map((raw) => {
    const n = must(raw, isRecord, 'an npc');
    const at = placed.get(String(n.id));
    if (!at) {
      throw new Error(`gamedata: npc ${String(n.id)} stands on no map`);
    }
    return { trainer: null, gives: [], takes: [], lines: [], ...n, ...at };
  }),
};

// quests.yaml: every field present, and each objective as {kind, target, count}, as the server reads them.
const questsFile = must(load('quests.yaml'), isRecord, 'quests.yaml');
const quests = must(questsFile.quests, isArray, 'quests.yaml quests').map((raw) => {
  const q = must(raw, isRecord, 'a quest');
  const rewards = isRecord(q.rewards) ? q.rewards : {};
  return {
    ...q,
    level: q.level ?? 0,
    class: q.class ?? null,
    quests: q.quests ?? [],
    objectives: must(q.objectives, isArray, `${String(q.id)} objectives`).map((o) => {
      const { kill, collect, talk, level, count } = must(
        o,
        isRecord,
        `a ${String(q.id)} objective`,
      );
      if (kill !== undefined) return { kind: 'kill', target: kill, count };
      if (collect !== undefined) return { kind: 'collect', target: collect, count };
      if (talk !== undefined) return { kind: 'talk', target: talk, count: 1 };
      return { kind: 'level', target: null, count: level };
    }),
    rewards: { exp: rewards.exp ?? 0, items: rewards.items ?? [] },
    repeatable: q.repeatable ?? false,
  };
});

// kit.yaml: each ground's colour as 0xrrggbb, which the 3D ground and the map image paint with; the region bakes carry the same palette.
const kitFile = must(load('kit.yaml'), isRecord, 'kit.yaml');
const grounds = Object.fromEntries(
  Object.entries(must(kitFile.grounds, isRecord, 'kit.yaml grounds')).map(([name, rgb]) => {
    const hex = must(rgb, isString, `kit.yaml ground ${name}`);
    if (!/^#[0-9a-f]{6}$/.test(hex)) {
      throw new Error(`gamedata: kit.yaml ground ${name} isn't #rrggbb`);
    }
    return [name, Number.parseInt(hex.slice(1), 16)];
  }),
);

mkdirSync(outDir, { recursive: true });
const header =
  '// Generated by scripts/gen-gamedata.ts from ../server/data and the error catalog; do not edit.\n';
// The server's error catalog, each code by its name: ERR.EQUIP_TAB_FULL reads better than 220005.
const errorCodes = Object.fromEntries(
  must(JSON.parse(readFileSync(codesFile, 'utf8')), isArray, 'codes.json').map((raw) => {
    const { code, name } = must(raw, isRecord, 'a codes.json row');
    return [must(name, isString, 'a code name'), must(code, isNumber, `${String(name)}'s code`)];
  }),
);

const files: Record<string, unknown> = {
  'movement.ts': movement,
  'exp-curve.ts': expCurve,
  'items.ts': items,
  'equip-slots.ts': equipSlots,
  'classes.ts': classes,
  'skills.ts': skills,
  'statuses.ts': statuses,
  'mobs.ts': mobs,
  'maps.ts': maps,
  'map-links.ts': [...links.values()] // a line joins two charted places; a place below has none
    .filter(([a, b]) => places[a] !== undefined && places[b] !== undefined)
    .sort((a, b) => a.join(' ').localeCompare(b.join(' '))),
  'loot.ts': loot,
  'economy.ts': economy,
  'enhance.ts': enhance,
  'actions.ts': actions,
  'stats.ts': stats,
  'npcs.ts': npcs,
  'quests.ts': quests,
  'limits.ts': limits,
  'interest.ts': interest,
  'pvp.ts': pvp,
  'outfits.ts': outfits,
  'error-codes.ts': errorCodes,
  'grounds.ts': grounds,
};
for (const [name, value] of Object.entries(files)) {
  const exportName = name.replace('.ts', '').replace(/-(\w)/g, (_, c: string) => c.toUpperCase());
  const body = `${header}export const ${exportName} = ${JSON.stringify(value, null, 2)} as const;\n`;
  writeFileSync(join(outDir, name), body);
}
// Each module that Go's JSON makes is checked against the interface tygo made of the Go type, so a view's change that the module doesn't follow fails the typecheck.
const checked: [string, string, string][] = [
  ['exp-curve', 'expCurve', 'ExpCurve'],
  ['items', 'items', 'Item[]'],
  ['equip-slots', 'equipSlots', 'EquipSlot[]'],
  ['outfits', 'outfits', 'Outfits'],
  ['pvp', 'pvp', 'Pvp'],
  ['classes', 'classes', 'Class[]'],
  ['skills', 'skills', 'Skill[]'],
  ['statuses', 'statuses', 'Status[]'],
  ['economy', 'economy', 'Economy'],
  ['enhance', 'enhance', 'Enhance'],
  ['actions', 'actions', 'Actions'],
  ['limits', 'limits', 'Limits'],
  ['interest', 'interest', 'Interest'],
];
const check = [
  header,
  "import type * as Domain from './types';",
  ...checked.map(([file, name]) => `import { ${name} } from './${file}';`),
  '',
  'type DeepReadonly<T> = T extends (infer E)[]',
  '  ? readonly DeepReadonly<E>[]',
  '  : T extends object',
  '    ? { readonly [K in keyof T]: DeepReadonly<T[K]> }',
  '    : T;',
  '',
  'export const checked = [',
  ...checked.map(([, name, type]) => `  ${name} satisfies DeepReadonly<Domain.${type}>,`),
  '] as const;',
  '',
].join('\n');
writeFileSync(join(outDir, 'checked.ts'), check);
console.log(`gamedata: wrote ${Object.keys(files).length} files to src/gamedata`);
