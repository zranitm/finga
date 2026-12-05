import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import { Scene } from '@babylonjs/core/scene';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { steepMap } from '@/testing/baked-map';
import { servePublic } from '@/testing/public-on-disk';

import type { WorldMap } from '../world3d/map';
import { Palette } from '../world3d/toon';

import { Fx } from './fx';
import { effectIds } from './ids';
import { emptyManifest } from './manifest';
import { STRIKE_M } from './plunge';

let engine: NullEngine;
let scene: Scene;
let map: WorldMap;
let fx: Fx;
let now: number;

beforeEach(async () => {
  engine = new NullEngine();
  scene = new Scene(engine);
  servePublic();
  now = 1000;
  map = await steepMap();
  fx = new Fx(
    scene,
    map,
    { manifest: emptyManifest, sound: () => undefined },
    () => now,
    new Palette(scene),
  );
});

afterEach(() => {
  fx.dispose();
  scene.dispose();
  engine.dispose();
});

const named = (name: string) => scene.meshes.filter((m) => m.name === name) as Mesh[];

describe('the plunge’s look (flight.md section 7)', () => {
  it('is among the effects the game plays, each drawn when the manifest names no art', () => {
    expect(effectIds).toEqual(expect.arrayContaining(['plunge.dive', 'plunge.strike']));
    expect(() => fx.play('plunge.strike', { x: 4, y: 1, z: 20, yaw: 0 })()).not.toThrow();
  });

  it('spreads a ring of dust over the ground at the landing spot to the strike’s reach, fading as it goes, and takes it away', () => {
    const stop = fx.play('plunge.strike', { x: 4, y: 1, z: 20, yaw: 0 });
    const [wave] = named('ring');
    expect(wave).toBeDefined();
    expect([wave!.position.x, wave!.position.z]).toEqual([4, 20]);
    expect(wave!.position.y).toBeGreaterThan(1); // just over the ground
    expect(wave!.position.y).toBeLessThan(1.2);
    const radii: number[] = [];
    const seen: number[] = [];
    for (now = 1000; now <= 1500; now += 50) {
      fx.update(now);
      radii.push(wave!.scaling.x);
      seen.push(wave!.visibility);
    }
    expect(STRIKE_M).toBe(3); // actions.yaml's plunge radius
    expect(Math.max(...radii)).toBeLessThanOrEqual(STRIKE_M + 1e-9);
    expect(radii.at(-2)).toBeGreaterThan(STRIKE_M * 0.9); // reaches the strike's 3 m
    expect(radii).toEqual([...radii].sort((a, b) => a - b)); // only spreading
    expect(seen[1]!).toBeGreaterThan(seen.at(-2)!); // fading out
    expect(wave!.isDisposed()).toBe(true); // gone by its end
    stop();
  });

  it('draws a thin streak above a diving body, three segments fading toward the top, that follows it down, and stop takes it away', () => {
    let at = { x: 4, y: 6, z: 20, radius: 0.4, height: 1.8 };
    const stop = fx.play('plunge.dive', { x: at.x, y: at.y, z: at.z, yaw: 0, follow: () => at });
    const lines = () => named('line');
    expect(lines()).toHaveLength(3);
    now = 1016;
    fx.update(now);
    const top = (m: Mesh) => m.getBoundingInfo().boundingBox.maximumWorld.y;
    const width = (m: Mesh) => {
      const box = m.getBoundingInfo().boundingBox;
      return box.maximumWorld.x - box.minimumWorld.x;
    };
    const before = lines().map(top);
    expect(before).toEqual([...before].sort((a, b) => a - b)); // segment after segment, up the streak
    expect(lines().map((m) => m.visibility)).toEqual([0.8, 0.5, 0.25]); // fading toward its top
    expect(Math.max(...lines().map(width))).toBeLessThan(0.07); // thin: radius 0.03 at the foot
    at = { ...at, y: 2 }; // it has fallen 4 m
    now = 1032;
    fx.update(now);
    for (const m of lines()) {
      m.refreshBoundingInfo({});
    }
    expect(top(lines()[2]!)).toBeLessThan(before[2]! - 3);
    stop();
    expect(lines()).toHaveLength(0);
  });
});
