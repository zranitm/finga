import { readFileSync } from 'node:fs';
import path from 'node:path';

import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { blend } from '../systems/interpolation';

import { Body, STILL, sunShadows } from './body';
import type { Gait, Lighting } from './body';
import { classLook } from './looks';
import { Models } from './models';
import {
  airOf,
  climbMove,
  DIVE_GRACE_MS,
  DIVE_SPEED,
  PlungePress,
  struckFromDive,
  withPoses,
} from './poses';
import type { PoseState } from './poses';
import { Palette } from './toon';

const stand: PoseState = { vx: 0, vy: 0, vz: 0, on_ground: true };
const WALK: Gait = { pace: 'walk', onGround: true };

describe('which pose a state picks (flight.md and climbing.md section 7)', () => {
  it('climbs only while it holds a surface: a push toward one, with no surface yet, is not a climb', () => {
    expect(climbMove({ ...stand, climb: {} })).toBeNull();
    expect(climbMove({ ...stand, climb: { kind: 0 } })).toBeNull();
    expect(climbMove(stand)).toBeNull();
    expect(climbMove({ ...stand, on_ground: false, climb: { kind: 1 } })).toBe('hang');
  });

  it('goes up, down or along the surface by the way it moves, and pulls up while the mantle counts down', () => {
    const held = { kind: 2 } as const;
    expect(climbMove({ ...stand, vy: 1.5, climb: held })).toBe('up');
    expect(climbMove({ ...stand, vy: -1.5, climb: held })).toBe('down');
    expect(climbMove({ ...stand, vx: 1, climb: held })).toBe('side');
    expect(climbMove({ ...stand, vy: 0.05, vx: 0.05, climb: held })).toBe('hang'); // too slow to count
    expect(climbMove({ ...stand, vy: 2, climb: { kind: 1, mantle: 4 } })).toBe('pull'); // over the way it goes
  });

  it('glides with open wings, dives by the plunge or by its speed, and is on the ground otherwise', () => {
    const up = { ...stand, on_ground: false };
    expect(airOf(up)).toBeNull(); // a jump or a fall
    expect(airOf({ ...up, flying: true, vy: 1 })).toEqual({ flying: true, dive: false, vy: 1 });
    expect(airOf({ ...up, plunging: true, vy: -25 })).toEqual({
      flying: false,
      dive: true,
      vy: -25,
    });
    expect(airOf({ ...up, vy: -DIVE_SPEED })).toMatchObject({ dive: true }); // a remote's plunge, by its speed
    expect(airOf({ ...up, vy: -DIVE_SPEED + 1 })).toBeNull();
    expect(airOf({ ...stand, flying: true })).toBeNull(); // landed
    expect(airOf({ ...up, flying: true, climb: { kind: 1 } })).toBeNull(); // on a surface
  });

  it('adds only what the state has to the gait, and leaves a plain gait the very same object', () => {
    expect(withPoses(WALK, stand)).toBe(WALK);
    expect(withPoses(WALK, { ...stand, climb: { kind: 1 } })).toEqual({ ...WALK, climb: 'hang' });
    expect(withPoses(WALK, { ...stand, on_ground: false, flying: true })).toEqual({
      ...WALK,
      air: { flying: true, dive: false, vy: 0 },
    });
  });

  it('takes an attack the world announces within a round trip of a dive as its strike, and one long after, or of a body never seen diving, as a basic attack', () => {
    expect(struckFromDive(5000, 5000)).toBe(true);
    expect(struckFromDive(5000 + DIVE_GRACE_MS, 5000)).toBe(true);
    expect(struckFromDive(5000 + DIVE_GRACE_MS + 1, 5000)).toBe(false);
    expect(struckFromDive(5000, -Infinity)).toBe(false);
  });

  it('says a plunge’s press once: the held key’s repeats while the body still flies or dives send nothing, and the next swing comes after the landing', () => {
    const press = new PlungePress();
    const sent: number[] = [];
    // A press and a held key's repeat each frame, as the world drives it: 13 ms apart, three frames before the dive's mark applies.
    const frame = (n: number, body: { flying?: boolean; plunging?: boolean }) => {
      if (press.allows(body)) {
        sent.push(n);
        if (body.flying === true) {
          press.sent();
        }
      }
    };
    frame(0, { flying: true });
    frame(1, { flying: true });
    frame(2, { flying: true });
    frame(3, { plunging: true });
    frame(4, { plunging: true });
    expect(sent).toEqual([0]); // one `attack` for the whole press
    frame(5, {}); // landed, the key still down: a held key's next swing
    frame(6, {});
    expect(sent).toEqual([0, 5, 6]);
    frame(7, { flying: true }); // a fresh press in a new flight is its own
    frame(8, { flying: true });
    expect(sent).toEqual([0, 5, 6, 7]);
    expect(new PlungePress().allows({ flying: true })).toBe(true); // the first press from flight goes
    expect(new PlungePress().allows({ plunging: true })).toBe(false); // none from inside a dive
  });

  it('reaches a remote figure through the interpolation: flying, a dive and a climb come from the nearer state', () => {
    const base = { x: 0, y: 0, z: 0, vx: 0, vy: 0, vz: 0, hx: 0, hz: 1, on_ground: false };
    const a = { ...base, flying: true };
    const b = {
      ...base,
      plunging: true,
      climb: { kind: 1, index: 0, push: 0, mantle: 0, nx: 0, nz: 0 },
    };
    expect(blend(a, b, 0.2)).toMatchObject({ flying: true });
    expect(blend(a, b, 0.8)).toMatchObject({ plunging: true, climb: { kind: 1 } });
    expect(blend(a, b, 0.2).plunging).toBeUndefined();
  });
});

describe('a body in flight', () => {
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

  const lean = (b: Body): number => {
    const n = b.root.getDescendants(false).find((d) => d.name.endsWith(' lean')) as TransformNode;
    return n.rotation.x;
  };
  const glide = (vy: number, pace: Gait['pace'] = 'walk'): Gait => ({
    pace,
    onGround: false,
    air: { flying: true, dive: false, vy },
  });
  const DIVE: Gait = {
    pace: 'still',
    onGround: false,
    air: { flying: false, dive: true, vy: -25 },
  };

  function run(b: Body, gait: Gait, ms = 600): void {
    for (let t = 0; t < ms; t += 16) {
      b.update(1000 + t, 16, gait, true);
    }
  }

  it('leans 20° into its way while it glides, and stands upright rising from a beat, sinking with no key held, or diving', async () => {
    const look = classLook('warrior');
    const b = new Body(scene, await models.load(look.file), look, lighting);
    run(b, STILL);
    expect(lean(b)).toBeCloseTo(0, 3);
    run(b, glide(0));
    expect(lean(b)).toBeCloseTo((20 * Math.PI) / 180, 2);
    run(b, glide(4)); // rising from a beat
    expect(lean(b)).toBeCloseTo(0, 2);
    run(b, glide(0));
    run(b, glide(-1, 'still')); // sinking, no key held
    expect(lean(b)).toBeCloseTo(0, 2);
    run(b, glide(0));
    run(b, DIVE);
    expect(lean(b)).toBeCloseTo(0, 2);
    b.dispose();
  });
});
