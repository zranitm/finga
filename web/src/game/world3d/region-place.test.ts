import { readFileSync } from 'node:fs';
import path from 'node:path';

import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import '@babylonjs/core/Lights/Shadows/shadowGeneratorSceneComponent';
import { NodeMaterial } from '@babylonjs/core/Materials/Node/nodeMaterial';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { Scene } from '@babylonjs/core/scene';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { movement } from '@/gamedata/movement';
import { servePublic } from '@/testing/public-on-disk';
import { TINY, tinyFile } from '@/testing/region-fixture';

import { sunShadows } from './body';
import type { Lighting } from './body';
import { buildChunk } from './chunk-build';
import type { BuiltChunk, ChunkRequest, ChunkSource } from './chunk-build';
import { kitModels } from './kit-models';
import type { KitModel } from './kit-models';
import { Models } from './models';
import { fade } from './place';
import type { Look, Place } from './place';
import { loadRegion, readChunk } from './region-bake';
import { RegionGround } from './region-ground';
import { buildRegion, chunkDistance, chunksNear, detailAt } from './region-place';
import { Palette } from './toon';

const MODELS = path.resolve(process.cwd(), 'public/models');
const WHOLE = 16 * 16 * 6; // the overview's indices with no holes: 128 m every 8 m

/** Once every promise settled so far has run what waits on it: no clock, just the queue. */
const drained = () => new Promise<void>((r) => setImmediate(r));

/** Chunks the test hands over itself: each waits till answer builds it, or fails it where fails says. */
class Held implements ChunkSource {
  readonly built: BuiltChunk[] = [];
  private waiting: {
    req: ChunkRequest;
    resolve: (b: BuiltChunk) => void;
    reject: (e: Error) => void;
  }[] = [];

  constructor(
    private readonly asked: string[],
    private readonly fails: (url: string) => boolean,
    private readonly alter: (b: BuiltChunk) => BuiltChunk = (b) => b,
  ) {}

  build(req: ChunkRequest): Promise<BuiltChunk> {
    this.asked.push(req.url.slice(req.url.indexOf('chunks/')));
    return new Promise((resolve, reject) => this.waiting.push({ req, resolve, reject }));
  }

  close(): void {
    this.waiting = [];
  }

  /** Builds every chunk asked so far and hands each over, then lets the region take them. */
  async answer(): Promise<void> {
    for (const { req, resolve, reject } of this.waiting.splice(0)) {
      if (this.fails(req.url)) {
        reject(new Error('gone'));
      } else {
        const b = this.alter(await buildChunk(req));
        this.built.push(b);
        resolve(b);
      }
    }
    await drained();
  }
}

/** Models that keep each load, so a test can wait for the kit models a region asked for. */
class Loading extends Models {
  readonly loads: Promise<unknown>[] = [];

  override load(file: string) {
    const c = super.load(file);
    this.loads.push(c);
    return c;
  }
}

describe('which chunks a target wants', () => {
  it('measures to the nearest point of a chunk, 0 inside it', () => {
    expect(chunkDistance(1, 1, 64, 100, 100)).toBe(0);
    expect(chunkDistance(1, 1, 64, 30, 100)).toBe(34);
    expect(chunkDistance(1, 1, 64, 30, 30)).toBeCloseTo(Math.hypot(34, 34));
  });

  it('draws every sample within 64 m, every 2nd within 128 m and every 4th beyond', () => {
    expect([0, 63.9, 64, 127.9, 128, 300].map(detailAt)).toEqual([0, 0, 1, 1, 2, 2]);
  });

  it('lists the chunks within reach, held to the region, nearest first', () => {
    const near = chunksNear(16, 16, 64, 100, 30, 100);
    expect(near[0]).toEqual({ cx: 1, cz: 0, d: 0 });
    expect(near.map((c) => c.d)).toEqual([...near.map((c) => c.d)].sort((a, b) => a - b));
    expect(near.every((c) => c.d <= 100 && c.cx >= 0 && c.cz >= 0)).toBe(true);
    expect(near.some((c) => c.cx === 3 && c.cz === 0)).toBe(true); // 92 m east
    expect(near.some((c) => c.cx === 3 && c.cz === 2)).toBe(false); // 128 m off
  });
});

describe('a region drawn from its bake', () => {
  let engine: NullEngine;
  let scene: Scene;
  let lighting: Lighting;
  let asked: string[];
  let source: Held;
  let models: Loading;
  let place: Place | undefined;
  let ground: RegionGround;
  let landed: number;
  let broke: string[];
  let clock: number;
  const meshes = (prefix: string) =>
    scene.meshes.filter((m) => m.name.startsWith(prefix)) as Mesh[];
  const chunkNames = () =>
    meshes('chunk ')
      .map((m) => m.name)
      .sort();
  const props = (k: string) => scene.getTransformNodeByName(`chunk ${k} props`);
  const copies = (k: string) =>
    (props(k)?.getChildMeshes(true) ?? []).filter((m): m is Mesh => m instanceof Mesh);
  const overview = (name = 'overview') => scene.getMeshByName(name) as Mesh;
  /** The overview's indices that draw: the triangles of the cells no chunk covers, the others zeroed in place. */
  const overviewDrawn = () => {
    const at = overview().getIndices()!;
    let n = 0;
    for (let i = 0; i < at.length; i += 3) {
      n += at[i] !== 0 || at[i + 1] !== 0 || at[i + 2] !== 0 ? 3 : 0;
    }
    return n;
  };
  const allLooks = () => place!.looks.around(new Vector3(-1, 0, -1), new Vector3(1000, 0, 1000));
  let kitNames: readonly string[] = [];
  /** The props in chunks ks, or those of model alone. */
  const propsIn = (ks: readonly string[], model?: string) =>
    ks.reduce(
      (n, k) =>
        n +
        readChunk(tinyFile(`chunks/${k}.bin`)).props.models.filter(
          (m) => model === undefined || kitNames[m] === model,
        ).length,
      0,
    );
  const ALL = ['0_0', '0_1', '1_0', '1_1'];

  async function built(
    fails: (url: string) => boolean = () => false,
    alter?: (b: BuiltChunk) => BuiltChunk,
  ): Promise<void> {
    source = new Held(asked, fails, alter);
    models = new Loading(scene, (f) => new Uint8Array(readFileSync(path.join(MODELS, f))));
    const { region, overview } = await loadRegion(TINY);
    kitNames = region.models;
    ground = new RegionGround(region, movement.max_slope);
    landed = 0;
    broke = [];
    clock = 0;
    const waypoints = [{ id: 'field', name: 'Field', x: 30, z: 64, y: 0, main: true }]; // the tiny plan's
    place = buildRegion(
      scene,
      { ref: TINY, region, overview, light: null, ground, waypoints },
      lighting,
      models,
      source,
      {
        landed: () => landed++,
        broke: (k) => broke.push(k),
        now: () => clock,
      },
    );
  }

  /** The kit models every chunk made so far asked for, loaded and copied in. */
  async function kitsIn(): Promise<void> {
    await Promise.allSettled(models.loads);
    await drained();
  }

  /** Follows (x, z) till the chunks round it are built and made, and their props are in. */
  async function settle(x: number, z: number): Promise<void> {
    place!.follow(x, z);
    await source.answer();
    place!.follow(x, z);
    place!.follow(x, z); // two a frame
    await kitsIn();
    for (let i = 0; i < 20; i++) {
      place!.follow(x, z); // the props' copies come a few milliseconds a frame, at least one a frame: these frames make them all
    }
  }

  beforeEach(() => {
    servePublic();
    engine = new NullEngine();
    engine.getCaps().instancedArrays = true;
    scene = new Scene(engine);
    const sun = new DirectionalLight('sun', new Vector3(0.35, -1, 0.6).normalize(), scene);
    lighting = { palette: new Palette(scene), shadows: sunShadows(sun, 256) };
    asked = [];
  });

  afterEach(() => {
    place?.dispose();
    place = undefined;
    scene.dispose();
    engine.dispose();
    vi.unstubAllGlobals();
  });

  it('starts with the whole overview, then makes the chunks round the target, two a frame, cutting the overview where they stand', async () => {
    await built();
    expect(overviewDrawn()).toBe(WHOLE);
    place!.follow(30, 60);
    expect(asked).toEqual(['chunks/0_0.bin', 'chunks/0_1.bin', 'chunks/1_0.bin', 'chunks/1_1.bin']);
    expect(chunkNames()).toEqual([]);
    await source.answer();
    place!.follow(30, 60);
    expect(chunkNames().length).toBe(2);
    expect(overview('overview skirts').getTotalIndices()).toBe(2 * 8 * 6); // where each meets one not yet drawn
    place!.follow(30, 60);
    expect(chunkNames()).toEqual(['chunk 0_0', 'chunk 0_1', 'chunk 1_0', 'chunk 1_1']);
    expect(overviewDrawn()).toBe(0);
    expect(meshes('overview skirts')).toHaveLength(0); // no chunk drawn meets one undrawn
    expect(asked.length).toBe(4); // each asked once
    const c = meshes('chunk 1_1')[0]!;
    expect(c.position.asArray()).toEqual([64, 0, 64]);
    expect(c.getTotalIndices()).toBe((32 * 32 * 2 + 4 * 32 * 2) * 3); // every sample, with its skirts
  });

  it('makes no skirts mesh where no drawn chunk meets one undrawn, so Babylon never sets vertex data with an empty array', async () => {
    const said = [vi.spyOn(console, 'log'), vi.spyOn(console, 'warn')].map((spy) =>
      spy.mockImplementation(() => undefined),
    ); // Babylon's Logger writes to either
    await built();
    place!.follow(30, 60);
    await source.answer();
    place!.follow(30, 60);
    place!.follow(30, 60); // every chunk of the tiny region is drawn: no side left to skirt
    expect(chunkNames().length).toBe(4);
    expect(meshes('overview skirts')).toHaveLength(0);
    place!.follow(-330, 60); // and none drawn: nothing to skirt either
    expect(meshes('overview skirts')).toHaveLength(0);
    expect(
      said.flatMap((spy) => spy.mock.calls).filter((c) => String(c[0]).includes('empty array')),
    ).toEqual([]);
  });

  it('makes a chunk’s props a kit model’s copies at a time, a frame at a time, and ends with the meshes and instances it made all at once', async () => {
    await built();
    place!.follow(30, 60);
    await source.answer();
    place!.follow(30, 60);
    place!.follow(30, 60);
    await kitsIn();
    const now = vi.spyOn(performance, 'now');
    let t = 0;
    now.mockImplementation(() => (t += 10)); // every check of the clock is past the frame's few milliseconds: one job a frame
    const inventory = () =>
      [
        scene.meshes.length,
        (scene.meshes as Mesh[]).reduce((n, m) => n + m.thinInstanceCount, 0),
      ] as const;
    const counts = [inventory()];
    for (let i = 0; i < 40; i++) {
      place!.follow(30, 60);
      counts.push(inventory());
    }
    now.mockRestore();
    expect(counts[1]![0]).toBeGreaterThan(counts[0]![0]); // the first frame made some
    expect(counts[1]![1]).toBeLessThan(counts.at(-1)![1]); // and not all
    expect(counts.map((c) => c[1])).toEqual([...counts.map((c) => c[1])].sort((a, b) => a - b)); // only more, a frame at a time
    expect(counts.at(-1)).toEqual([89, 222]); // as made at once before: the meshes and the thin instances of the four chunks' oaks and houses, the stones and the water
  });

  it('frees a dropped chunk’s props a chunk a frame, its ground and looks at once', async () => {
    await built();
    await settle(30, 60);
    const now = vi.spyOn(performance, 'now');
    let t = 0;
    now.mockImplementation(() => (t += 10));
    const left = () => ALL.filter((k) => props(k) !== null).length;
    expect(left()).toBe(4);
    place!.follow(-330, 60); // all four 330 m off
    expect(chunkNames()).toEqual([]); // their ground is gone
    expect(allLooks()).toHaveLength(1); // and their looks, the stone's alone left
    expect(left()).toBe(3); // one chunk's props freed this frame, the rest hidden till theirs
    expect(props('1_1')?.isEnabled() ?? false).toBe(false);
    for (let i = 0; i < 3; i++) {
      place!.follow(-330, 60);
    }
    now.mockRestore();
    expect(left()).toBe(0);
  });

  it('patches the overview’s index buffer where a chunk is drawn or freed, not rebuilding it', async () => {
    await built();
    const setIndices = vi.spyOn(overview(), 'setIndices');
    const updateIndices = vi.spyOn(overview(), 'updateIndices');
    place!.follow(30, 60);
    await source.answer();
    place!.follow(30, 60);
    expect(updateIndices).toHaveBeenCalledTimes(1);
    expect(overviewDrawn()).toBe(WHOLE - 2 * 8 * 8 * 6); // two chunks drawn: the cells under them zeroed in place
    place!.follow(-330, 60); // all freed: the cells given back
    expect(updateIndices).toHaveBeenCalledTimes(2);
    expect(overviewDrawn()).toBe(WHOLE);
    expect(setIndices).not.toHaveBeenCalled();
  });

  it('draws each chunk at its detail and its props within 160 m, and frees it past 320 m', async () => {
    await built();
    await settle(30, 60);
    expect(chunkNames().length).toBe(4);
    for (const k of ['0_0', '1_1']) {
      const oaks = readChunk(tinyFile(`chunks/${k}.bin`)).props.models.length; // the tiny plan scatters oaks alone
      for (const part of copies(k)) {
        expect(part.thinInstanceCount).toBe(oaks);
        expect((part.getChildMeshes(true)[0] as Mesh).thinInstanceCount).toBe(oaks); // its ink
      }
    }
    const casting = () => new Set(lighting.shadows!.getShadowMap()!.renderList);
    expect(casting()).toEqual(new Set(ALL.flatMap(copies))); // each chunk's props, within 128 m, their inks not
    for (const part of copies('1_1')) {
      const { minimumWorld: lo, maximumWorld: hi } = part.getBoundingInfo().boundingBox;
      for (const m of part.thinInstanceGetWorldMatrices()) {
        const at = m.getTranslation();
        expect([
          at.x >= lo.x - 1e-3,
          at.x <= hi.x + 1e-3,
          at.z >= lo.z - 1e-3,
          at.z <= hi.z + 1e-3,
        ]).toEqual([true, true, true, true]); // culled by where its copies stand
      }
    }
    const templates = scene
      .getTransformNodeByName('kit models')!
      .getChildMeshes(false)
      .map((m) => m.name);
    expect(templates.length).toBeGreaterThan(0);
    expect(new Set(templates).size).toBe(templates.length); // each kit model loaded once for every chunk
    const [a, b] = [copies('0_0')[0]!, copies('1_1')[0]!]; // the same part in two chunks
    expect(a.name.split(' ').slice(0, -1)).toEqual(b.name.split(' ').slice(0, -1));
    expect(a.geometry).not.toBe(b.geometry); // each its own: thin instances' matrices live on the geometry
    expect(a.getChildMeshes(true)[0]!.geometry).toBe(a.geometry); // its ink draws the same instances

    place!.follow(-100, 60); // the west chunks 100 m off, the east ones 164 m
    expect(casting()).toEqual(new Set(['0_0', '0_1'].flatMap(copies))); // the east ones past 128 m
    expect(meshes('chunk 0_0')[0]!.getTotalIndices()).toBe((16 * 16 * 2 + 4 * 16 * 2) * 3);
    expect(meshes('chunk 1_0')[0]!.getTotalIndices()).toBe((8 * 8 * 2 + 4 * 8 * 2) * 3);
    expect(props('0_0')!.isEnabled()).toBe(true);
    expect(props('1_0')!.isEnabled()).toBe(false);
    place!.follow(30, 60);
    expect(casting()).toEqual(new Set(ALL.flatMap(copies))); // back within it

    place!.follow(-330, 60); // the west chunks 330 m off: freed; the east ones too
    for (let i = 0; i < 5; i++) {
      place!.follow(-330, 60); // their props freed a chunk or more a frame
    }
    expect(chunkNames()).toEqual([]);
    expect(casting()).toEqual(new Set()); // none left casting once freed
    expect(props('0_0')).toBeNull();
    expect(overviewDrawn()).toBe(WHOLE);
    expect(meshes('overview skirts')).toHaveLength(0);
  });

  it("leaves the overview where a chunk won't come, asking again only once its backoff is past", async () => {
    await built((url) => url.endsWith('1_1.bin'));
    vi.spyOn(Math, 'random').mockReturnValue(0.99); // near the top of the first window, 250 to 500 ms
    const said = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    await settle(30, 60);
    for (let i = 0; i < 5; i++) {
      place!.follow(30, 60);
    }
    expect(chunkNames()).toEqual(['chunk 0_0', 'chunk 0_1', 'chunk 1_0']);
    expect(asked.filter((a) => a.endsWith('1_1.bin')).length).toBe(1);
    expect(overviewDrawn()).toBe(8 * 8 * 6);
    const skirts = overview('overview skirts');
    expect(skirts.getTotalIndices()).toBe(2 * 8 * 6); // 1_0's north and 0_1's east, which meet it
    const at = skirts.getVerticesData('position')!;
    const skirtOf = (cx: number, cz: number) =>
      source.built.find((b) => b.cx === cx && b.cz === cz)!.ground.skirt;
    for (let v = 0; v < at.length / 3; v += 2) {
      const [x, y, z, foot] = [at[3 * v]!, at[3 * v + 1]!, at[3 * v + 2]!, at[3 * v + 4]!];
      const north = v < 18; // 1_0's side comes first, its nine tops and feet
      expect(north ? z : x).toBe(64);
      expect(y - foot).toBeCloseTo(north ? skirtOf(1, 0) : skirtOf(0, 1), 5);
    }
    expect(said).toHaveBeenCalledWith(
      expect.stringContaining("chunk 1_1 of tiny didn't load, try 1 of 5"),
    );
    clock = 496;
    place!.follow(30, 60);
    expect(asked.filter((a) => a.endsWith('1_1.bin')).length).toBe(1);
    clock = 497;
    place!.follow(30, 60);
    expect(asked.filter((a) => a.endsWith('1_1.bin')).length).toBe(2);
    said.mockRestore();
  });

  it('breaks the region once a chunk has failed five times, each try after a longer backoff, and asks for it no more', async () => {
    await built((url) => url.endsWith('1_1.bin'));
    vi.spyOn(Math, 'random').mockReturnValue(0);
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    const tries = () => asked.filter((a) => a.endsWith('1_1.bin')).length;
    const waits: number[] = [];
    place!.follow(30, 60);
    await source.answer();
    while (tries() < 5) {
      const from = clock;
      const before = tries();
      while (tries() === before) {
        clock += 10;
        place!.follow(30, 60);
      }
      waits.push(clock - from);
      await source.answer();
    }
    expect(waits).toEqual([250, 500, 1000, 2000]); // each at its floor, half its window: 3.75 s at the least
    expect(broke).toEqual(['1_1']);
    clock += 60_000;
    place!.follow(30, 60);
    expect([tries(), broke]).toEqual([5, ['1_1']]);
  });

  it('asks again for a chunk that failed, and counts afresh once it comes', async () => {
    let failing = true;
    await built((url) => failing && url.endsWith('1_1.bin'));
    vi.spyOn(Math, 'random').mockReturnValue(0);
    const said = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    const fourFailures = async () => {
      for (let i = 0; i < 4; i++) {
        clock += 10_000; // past any backoff
        await settle(30, 60);
      }
    };
    await fourFailures();
    failing = false;
    clock += 10_000;
    await settle(30, 60);
    expect(chunkNames()).toContain('chunk 1_1');
    place!.follow(-400, 60); // freed
    failing = true;
    await fourFailures(); // eight failures in all, but four since it came
    expect(said.mock.calls.at(-1)?.[0]).toContain('try 4 of 5');
    expect(broke).toEqual([]);
  });

  it('is ready once every chunk within 128 m of the target is drawn, never while one fails', async () => {
    await built((url) => url.endsWith('1_1.bin'));
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    expect(place!.ready(30, 60)).toBe(false);
    await settle(30, 60);
    expect(place!.ready(30, 60)).toBe(false); // 1_1 is 34 m off
    expect(place!.ready(-200, 60)).toBe(true); // no chunk within 128 m
    place!.dispose();
    await built();
    await settle(30, 60);
    expect(place!.ready(30, 60)).toBe(true);
  });

  it('says nothing of a chunk that fails after the region went', async () => {
    await built((url) => url.endsWith('1_1.bin'));
    const said = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    place!.follow(30, 60);
    place!.dispose();
    place = undefined;
    await source.answer();
    const chunks = said.mock.calls.filter(([line]) => String(line).includes('chunk')); // a worker's other files may log meanwhile
    expect([chunks, broke]).toEqual([[], []]);
  });

  it('takes a chunk whose ground doesn’t fit the region as one that didn’t come', async () => {
    await built(undefined, (b) =>
      b.cx === 1 && b.cz === 1 ? { ...b, sim: { ...b.sim, n: 17 } } : b,
    );
    const said = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    await settle(30, 60);
    place!.follow(30, 60);
    expect(chunkNames()).toEqual(['chunk 0_0', 'chunk 0_1', 'chunk 1_0']);
    expect([landed, ground.covers(32, 32, 0), ground.covers(96, 96, 0)]).toEqual([3, true, false]);
    expect(said).toHaveBeenCalledWith(
      "finga: chunk 1_1 of tiny didn't load, try 1 of 5: chunk 1_1 has 17 samples a side; the region's have 33",
    );
  });

  it('makes no chunk that was built while the target went out of its reach', async () => {
    await built();
    place!.follow(30, 60);
    await source.answer(); // all four built
    place!.follow(-400, 60);
    expect(chunkNames()).toEqual([]);
    place!.follow(-400, 60);
    expect(chunkNames()).toEqual([]);
  });

  it('leaves no props for a chunk freed before its models came', async () => {
    await built();
    place!.follow(30, 60);
    await source.answer();
    place!.follow(30, 60); // two made, their oaks still loading
    expect(chunkNames().length).toBe(2);
    place!.follow(-400, 60); // and freed
    await kitsIn();
    expect(allLooks()).toHaveLength(1); // the stone's alone
    expect(
      scene.getTransformNodeByName('kit models')!.getChildMeshes(false).length,
    ).toBeGreaterThan(0);
    expect(scene.meshes.filter((m) => / \d+_\d+$/.test(m.name))).toEqual([]);
  });

  it('copies no kit model into a region gone while it loaded', async () => {
    await built();
    await source.answer();
    place!.follow(30, 60);
    await source.answer();
    place!.follow(30, 60); // two made, their oaks loading
    expect(models.loads.length).toBeGreaterThan(0);
    place!.dispose();
    place = undefined;
    await kitsIn();
    expect(scene.meshes).toEqual([]);
  });

  it('fades a drawn chunk’s tall prop out of the camera’s way, its instance and ink hidden for a see-through copy of it alone made as it first fades, and gives it back', async () => {
    await built();
    await settle(30, 60);
    const parts = copies('0_0');
    const inks = parts.map((p) => p.getChildMeshes(true)[0] as Mesh);
    expect(parts.some((m) => m.name.endsWith(' faded'))).toBe(false);
    const oak = parts[0]!.thinInstanceGetWorldMatrices()[0]!.getTranslation();
    const off = (l: Look) =>
      Math.hypot((l.min.x + l.max.x) / 2 - oak.x, (l.min.z + l.max.z) / 2 - oak.z);
    const [look] = place!.looks.around(oak, oak).sort((a, b) => off(a) - off(b));
    expect(off(look!)).toBeLessThan(1);
    const mid = look!.min.add(look!.max).scale(0.5);
    const up = new Vector3(0, 10, -10);
    const [camera, head] = [mid.add(up), mid.subtract(up)];
    fade(camera, head, place!.looks.around(camera, head), 1000);
    const made = copies('0_0').filter(
      (m) =>
        m.name.endsWith(' faded') && Math.hypot(m.position.x - oak.x, m.position.z - oak.z) < 1e-4,
    );
    expect(made).toHaveLength(parts.length);
    for (const c of made) {
      expect([c.isEnabled(), c.material?.name]).toEqual([true, expect.stringMatching(/ 0\.3$/)]);
      expect(c.getChildMeshes(true)).toEqual([]); // no ink
      expect(lighting.shadows!.getShadowMap()!.renderList).toContain(c); // its shadow cast still, as its chunk's near
    }
    const scale = (m: Mesh, n: number) => {
      const s = new Vector3();
      m.thinInstanceGetWorldMatrices()[n]!.decompose(s);
      return s.x;
    };
    expect(propsIn(['0_0'], 'tree_oak')).toBe(propsIn(['0_0'])); // oaks alone here
    expect(propsIn(['0_0'])).toBeGreaterThan(1);
    for (const m of [...parts, ...inks]) {
      expect([scale(m, 0), scale(m, 1) > 0]).toEqual([0, true]);
    }
    const away = [new Vector3(-50, 10, -50), new Vector3(-40, 1, -40)] as const;
    fade(...away, place!.looks.around(...away), 1000);
    for (const c of made) {
      expect(c.isEnabled()).toBe(false);
    }
    for (const m of [...parts, ...inks]) {
      expect(scale(m, 0)).toBeGreaterThan(0);
    }
  });

  it('files each drawn chunk’s tall props’ looks, and takes them out as it’s freed', async () => {
    await built();
    await settle(30, 60);
    expect(allLooks()).toHaveLength(1 + propsIn(ALL)); // the stone's, and each oak's and house's
    place!.follow(-100, 60); // the east chunks 164 m off: drawn, their props hidden
    expect(allLooks()).toHaveLength(1 + propsIn(ALL));
    place!.follow(-200, 60); // the west chunks 200 m off, the east ones 264 m: drawn yet
    place!.follow(-330, 60); // all freed
    expect(allLooks()).toHaveLength(1);
  });

  it('files no look for a prop no taller than half a player', async () => {
    const kits = kitModels as Record<string, KitModel>;
    const oak = kits.tree_oak!;
    kits.tree_oak = { ...oak, scale: 0.1 };
    try {
      await built();
      await settle(30, 60);
      expect(copies('0_0').length).toBeGreaterThan(0);
      expect(propsIn(ALL, 'tree_oak')).toBeGreaterThan(0);
      expect(allLooks()).toHaveLength(1 + propsIn(ALL) - propsIn(ALL, 'tree_oak')); // the houses' yet
      const kept = scene.getTransformNodeByName('kit models')!.getChildMeshes(true);
      expect(kept.filter((m) => m.name.startsWith('tree_oak ')).length).toBeGreaterThan(0);
      expect(
        kept.filter((m) => m.name.startsWith('tree_oak ') && m.name.endsWith(' faded')),
      ).toEqual([]); // nothing to warm
    } finally {
      kits.tree_oak = oak;
    }
  });

  it('builds a tall kit model’s see-through shaders once for the region as it loads, on a copy and a submesh of their own, so a first fade doesn’t stall', async () => {
    const ready = vi.spyOn(NodeMaterial.prototype, 'isReadyForSubMesh');
    await built();
    await settle(30, 60);
    const kept = scene.getTransformNodeByName('kit models')!.getChildMeshes(true);
    const trials = kept.filter((m) => m.name.endsWith(' faded'));
    const parts = kept.filter((m) => !m.name.endsWith(' faded'));
    expect(trials).toHaveLength(parts.length); // a copy of each part, once
    expect(trials.some((m) => m.name.startsWith('tree_oak '))).toBe(true);
    const warmed = new Set(ready.mock.contexts);
    for (const p of parts) {
      for (const alpha of ['0.65', '0.3', '0.15', '0']) {
        const name = `${p.material!.name.replace(/ hollow$/, '')} ${alpha}`; // a whole one shows its inside, a faded one none
        const step = scene.materials.find((m) => m.name === name);
        expect(step && warmed.has(step), `${p.name} ${alpha}`).toBe(true);
      }
    }
    for (const [mesh, sub] of ready.mock.calls) {
      expect(mesh.subMeshes).not.toContain(sub);
    }
    expect(copies('0_0').some((m) => m.name.endsWith(' faded'))).toBe(false); // none in a chunk till it fades
  });

  it('lays its river’s water before any chunk comes, along its path at its levels, and lets it go with itself', async () => {
    await built();
    const river = scene.getMeshByName('river 0') as Mesh;
    expect(river.parent?.name).toBe('region tiny');
    const at = river.getVerticesData('position')!;
    const xs = at.filter((_, k) => k % 3 === 0);
    expect([Math.min(...xs), Math.max(...xs)]).toEqual([91, 101]); // the tiny plan's river along x = 96, 6 m wide
    expect(at[1]).toBeCloseTo(-1.079, 3);
    expect(asked).toEqual([]);
    expect(scene.getMeshByName('lake 0')).toBeNull(); // it has none
    place!.dispose();
    place = undefined;
    expect(scene.getMeshByName('river 0')).toBeNull();
  });

  it('says nothing of its stones’ model coming after it and its scene went', async () => {
    const said = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    await built();
    place!.dispose();
    place = undefined;
    scene.dispose();
    await kitsIn(); // the stone model's load fails on the scene gone, and is let go
    expect(said).not.toHaveBeenCalled();
    said.mockRestore();
    scene = new Scene(engine); // for the next to dispose
  });

  it('stands its waypoints’ stones before any chunk comes, each one’s look among its own, and lets them go with itself', async () => {
    await built();
    expect(place!.looks.around(Vector3.Zero(), new Vector3(1000, 0, 1000))).toHaveLength(1); // the field's, which the world fades out of the camera's way
    await vi.waitFor(() => {
      expect(
        (scene.getMeshByName('waypoint stone Crystal') as Mesh | null)?.thinInstanceCount,
      ).toBe(1);
    });
    expect(asked).toEqual([]);
    place!.dispose();
    place = undefined;
    expect(scene.meshes).toEqual([]);
  });

  // From the regions playtest on Fast 3G: four at a time, the loading screen waited on its chunks in turns.
  it('asks for every chunk the loading screen waits on at once, then the rest four at a time, nearest first', async () => {
    const disk = globalThis.fetch;
    vi.stubGlobal('fetch', async (url: string) => {
      const r = await disk(url);
      return url.endsWith('region.json')
        ? Response.json({ ...(await r.json()), chunks: [8, 8] })
        : r;
    }); // the tiny bake, said to be 8 by 8 chunks
    await built((url) => !/chunks\/[01]_[01]\.bin$/.test(url)); // the bake's own four come, the rest aren't in it
    place!.follow(100, 100);
    place!.follow(100, 100);
    expect(asked).toEqual(
      [
        '1_1',
        '2_1',
        '1_2',
        '1_0',
        '0_1',
        '2_2',
        '2_0',
        '0_2',
        '0_0',
        '3_1',
        '1_3',
        '3_2',
        '2_3',
        '3_0',
        '0_3',
      ].map((k) => `chunks/${k}.bin`),
    ); // 0 to 99 m off, all within 128 m; 3_3, 130 m off, waits
    asked.length = 0;
    await source.answer();
    place!.follow(100, 100);
    expect(asked).toEqual(['chunks/3_3.bin', 'chunks/4_1.bin', 'chunks/1_4.bin', 'chunks/4_2.bin']); // 130, 156, 156 and 158 m off
  });

  it('drops a chunk that comes after it went out of reach, and one that comes after the region went', async () => {
    await built();
    place!.follow(30, 60);
    place!.follow(-400, 60);
    await source.answer();
    place!.follow(30, 60); // asked again, as they're back in reach
    expect(chunkNames()).toEqual([]);
    place!.dispose();
    place = undefined;
    await source.answer();
    expect(scene.fogMode).toBe(Scene.FOGMODE_NONE);
    expect(scene.meshes).toEqual([]);
  });

  it('hands each chunk’s ground to the sim as it comes, drawn or dropped, and says so; none once the region went', async () => {
    await built();
    place!.follow(30, 60);
    expect(ground.covers(30, 60, 0)).toBe(false);
    place!.follow(-400, 60); // out of reach before they come
    await source.answer();
    expect([landed, ground.covers(64, 64, 64)]).toEqual([4, true]);
    expect(chunkNames()).toEqual([]); // not drawn
    const c = readChunk(tinyFile('chunks/1_0.bin'));
    expect(ground.geometry.terrain.heights[32 * 65 + 64]).toBe(c.heights[(32 + 1) * 35 + 32 + 1]);

    await built();
    place!.follow(30, 60);
    place!.dispose();
    place = undefined;
    await source.answer();
    expect([landed, ground.covers(0, 0, 0)]).toEqual([0, false]);
  });
});
