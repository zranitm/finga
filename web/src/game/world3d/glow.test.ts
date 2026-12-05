import { readFileSync } from 'node:fs';
import path from 'node:path';

import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import type { NodeMaterial } from '@babylonjs/core/Materials/Node/nodeMaterial';
import type { StandardMaterial } from '@babylonjs/core/Materials/standardMaterial';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { Body, sunShadows } from './body';
import type { Lighting } from './body';
import { Figures } from './figures';
import { EMBER_RATE, SPARK_RATE, TIERS, tierOf } from './glow';
import { classLook } from './looks';
import { Models } from './models';
import { PIECE_LOOKS } from './outfit-looks';
import { Palette } from './toon';

describe('the weapon glow’s tiers (enhancement.md section 3)', () => {
  it('step up at +5, +8, +11, +14 and +15, and below +5 there is none', () => {
    const at = (level: number) => tierOf(level)?.from ?? null;
    expect([0, 4].map(at)).toEqual([null, null]);
    expect([5, 7].map(at)).toEqual([5, 5]);
    expect([8, 10].map(at)).toEqual([8, 8]);
    expect([11, 13].map(at)).toEqual([11, 11]);
    expect([14].map(at)).toEqual([14]);
    expect([15].map(at)).toEqual([15]);
  });

  it('give white, blue, purple, orange and gold, with sparks from +11, embers from +14 and both at +15', () => {
    expect(TIERS.map((t) => t.color)).toEqual([0xffffff, 0x4aa8ff, 0xb060ff, 0xff8a30, 0xffd24a]);
    expect(TIERS.map((t) => [t.sparks, t.embers])).toEqual([
      [false, false],
      [false, false],
      [true, false],
      [false, true],
      [true, true],
    ]);
  });
});

describe('a body’s enhanced weapon', () => {
  let engine: NullEngine;
  let scene: Scene;
  let lighting: Lighting;
  let models: Models;

  beforeAll(() => {
    engine = new NullEngine();
    scene = new Scene(engine);
    const sun = new DirectionalLight('sun', new Vector3(0.35, -1, 0.6).normalize(), scene);
    lighting = { palette: new Palette(scene), shadows: sunShadows(sun, 256) };
    models = new Models(
      scene,
      (f) => new Uint8Array(readFileSync(path.join(process.cwd(), 'public/models', f))),
    );
  });

  afterAll(() => {
    scene.dispose();
    engine.dispose();
  });

  const body = async (cls: string) =>
    new Body(scene, await models.load(classLook(cls).file), classLook(cls), lighting);
  const materialOf = (b: Body, name: string) =>
    b.root.getChildMeshes(false).find((m) => m.name === name)?.material as NodeMaterial | undefined;
  const weaponName = (cls: string) => classLook(cls).own!.weapon[0]!;

  it('glows in its tier’s colour from +5, in the lit band with a rim, and goes plain again at +0, on either class', async () => {
    for (const cls of ['warrior', 'bowman']) {
      const name = weaponName(cls);
      const b = await body(cls);
      const plain = materialOf(b, name)!;
      expect(plain.name).not.toContain('glow');
      b.enhance(4);
      expect(materialOf(b, name)).toBe(plain); // below +5: nothing
      b.enhance(5);
      const white = materialOf(b, name)!;
      expect(white.name).toContain('glow');
      expect(white.name).toContain('tint #FFFFFF');
      b.enhance(8);
      const blue = materialOf(b, name)!;
      expect(blue).not.toBe(white);
      expect(blue.name).toContain('tint');
      b.enhance(0);
      expect(materialOf(b, name)).toBe(plain);
      b.dispose();
    }
  });

  it('keeps the glow through a dodge’s fade and back', async () => {
    const b = await body('warrior');
    const name = weaponName('warrior');
    b.enhance(8);
    const whole = materialOf(b, name)!;
    b.fade(true);
    const faded = materialOf(b, name)!;
    expect(faded).not.toBe(whole);
    expect(faded.name).toContain('tint');
    b.fade(false);
    expect(materialOf(b, name)).toBe(whole);
    b.enhance(11); // enhanced while faded: the faded version of the new tier
    b.fade(true);
    expect(materialOf(b, name)!.name).toContain('tint');
    b.dispose();
  });

  it('turns the swing’s trail to the tier’s colour, white again with none', async () => {
    const b = await body('warrior');
    const trail = () =>
      (scene.materials.filter((m) => m.name === 'swing') as StandardMaterial[]).at(-1)!;
    expect(trail().emissiveColor.equals(Color3.White())).toBe(true);
    b.enhance(8);
    expect(trail().emissiveColor.toHexString()).toBe('#4AA8FF');
    b.enhance(15);
    expect(trail().emissiveColor.toHexString()).toBe('#FFD24A');
    b.enhance(0);
    expect(trail().emissiveColor.equals(Color3.White())).toBe(true);
    b.dispose();
  });

  it('gives off sparks from +11 and embers from +14, both at +15, and only while the body is within reach of the camera', async () => {
    const b = await body('warrior');
    const weapon = b.root.getChildMeshes(false).find((m) => m.name === weaponName('warrior'))!;
    // What the scene holds: each stream is a particle system of the weapon, by its emit rate.
    const streams = () =>
      scene.particleSystems
        .filter((s) => s.name === 'weapon glow' && s.emitter === weapon)
        .map((s) => s.emitRate)
        .sort((a, c) => a - c);
    for (const [level, rates] of [
      [10, []],
      [11, [SPARK_RATE]],
      [13, [SPARK_RATE]],
      [14, [EMBER_RATE]],
      [15, [EMBER_RATE, SPARK_RATE]],
      [0, []],
    ] as const) {
      b.enhance(level);
      expect([level, streams()]).toEqual([level, rates]);
    }
    b.enhance(15);
    b.cast(false); // past 25 m: no particles, so a crowd's cost stays bounded
    expect(streams()).toEqual([0, 0]);
    b.cast(true);
    expect(streams()).toEqual([EMBER_RATE, SPARK_RATE]);
    b.enhance(0);
    b.dispose();
    expect(scene.particleSystems.filter((s) => s.name === 'weapon glow')).toEqual([]);
  });

  it('draws sparks and embers 8 to 20 cm across, big enough to read at the game’s zoom', async () => {
    const b = await body('warrior');
    const weapon = b.root.getChildMeshes(false).find((m) => m.name === weaponName('warrior'))!;
    b.enhance(15);
    const sizes = scene.particleSystems
      .filter((s) => s.name === 'weapon glow' && s.emitter === weapon)
      .map((s) => [s.minSize, s.maxSize]);
    expect(sizes).toEqual([
      [0.08, 0.2],
      [0.08, 0.2],
    ]);
    b.dispose();
  });

  it('keeps a crowd cheap: a weapon’s two streams are a few dozen particles a second at most', () => {
    expect(SPARK_RATE + EMBER_RATE).toBeLessThanOrEqual(30);
  });

  it('glows the wardrobe’s weapon look in place of the class’s own', async () => {
    const piece = PIECE_LOOKS.two_handed_sword!;
    const b = (await new Figures(scene, lighting, models).make({
      ...classLook('warrior'),
      wear: [piece],
    })) as Body;
    const worn = b.root.getChildMeshes(false).find((m) => m.name === `${piece.meshes[0]} worn`);
    expect(worn, 'the greatsword look is drawn').toBeDefined();
    expect(materialOf(b, weaponName('warrior'))?.name ?? '').not.toContain('tint'); // the class's own is hidden, and stays as it was
    b.enhance(8);
    expect(worn!.material!.name).toContain('tint');
    b.enhance(0);
    expect(worn!.material!.name).not.toContain('tint');
    b.dispose();
  });
});
