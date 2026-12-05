import { readFileSync } from 'node:fs';
import path from 'node:path';

import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';

import { mobs } from '@/gamedata/mobs';

import { Body, STILL, sunShadows } from './body';
import type { Gait, Lighting } from './body';
import { CYCLE_MS, reaches } from './limbs';
import { classLook, mobLook } from './looks';
import { Models } from './models';
import { Palette } from './toon';

const MODELS = path.resolve(process.cwd(), 'public/models');
const FRAME_MS = 16;

let engine: NullEngine;
let scene: Scene;
let lighting: Lighting;
let models: Models;

beforeAll(() => {
  engine = new NullEngine();
  scene = new Scene(engine);
  const sun = new DirectionalLight('sun', new Vector3(0.35, -1, 0.6).normalize(), scene);
  lighting = { palette: new Palette(scene), shadows: sunShadows(sun, 256) };
  models = new Models(scene, (f) => new Uint8Array(readFileSync(path.join(MODELS, f))));
});

afterAll(() => {
  scene.dispose();
  engine.dispose();
});

const CLIMB = (climb: NonNullable<Gait['climb']>): Gait => ({
  pace: 'still',
  onGround: false,
  climb,
});

async function body(cls: string): Promise<Body> {
  return new Body(scene, await models.load(classLook(cls).file), classLook(cls), lighting);
}

function at(b: Body, name: string): Vector3 {
  for (const d of b.root.getChildTransformNodes(false)) {
    d.computeWorldMatrix(true); // parents first, as the renderer works them out
  }
  const n = b.root.getDescendants(false).find((d) => d.name === name) as TransformNode;
  return n.getAbsolutePosition().clone();
}

/** Steps b for ms at gait, returning the clock. */
function run(b: Body, from: number, ms: number, gait: Gait): number {
  let now = from;
  for (let left = ms; left > 0; left -= FRAME_MS) {
    now += FRAME_MS;
    b.update(now, FRAME_MS, gait, true);
  }
  return now;
}

const forward = (b: Body): Vector3 => {
  const f = at(b, 'toes.l').subtract(at(b, 'foot.l'));
  f.y = 0;
  return f.normalize();
};

describe('a climber’s limbs (climbing.md section 7)', () => {
  it('pick the move from the sides’ reach: both arms high to hang, each side in turn while it goes on, the arms coming down for a pull-up', () => {
    const hang = reaches('hang', 0.3, 0);
    expect(hang.l).toEqual(hang.r);
    const start = reaches('up', 0, 0);
    const half = reaches('up', 0.5, 0);
    expect(start.l.arm).toBeGreaterThan(start.r.arm); // left high as the cycle begins
    expect(half.r.arm).toBeGreaterThan(half.l.arm); // right high half a cycle on
    expect(reaches('side', 0, 0)).toEqual(start);
    const pull = [0, 0.5, 1].map((k) => reaches('pull', 0, k).l.arm);
    expect(pull[0]).toBeGreaterThan(pull[1]!);
    expect(pull[1]).toBeGreaterThan(pull[2]!);
    expect(reaches('pull', 0, 5).l.arm).toBe(pull[2]); // held at the end
  });

  it('lift the hands over the shoulders, reaching toward the way it faces, and hold a hang steady however long it lasts', async () => {
    const b = await body('warrior');
    let now = run(b, 0, 500, STILL);
    const standing = at(b, 'wrist.l').y - at(b, 'upperarm.l').y;
    expect(standing).toBeLessThan(0); // hands down at rest
    now = run(b, now, 500, CLIMB('hang'));
    const lifted = at(b, 'wrist.l').y - at(b, 'upperarm.l').y;
    expect(lifted).toBeGreaterThan(0.15); // over the shoulder
    const ahead = at(b, 'wrist.l').subtract(at(b, 'upperarm.l'));
    expect(Vector3.Dot(ahead, forward(b))).toBeGreaterThan(0.05); // forward of the shoulder, to read past the head from behind
    const rise = ahead.y / ahead.length();
    expect(rise).toBeGreaterThan(0.35); // up, as a reach is, but not straight up where the big head hides it:
    expect(rise).toBeLessThan(0.8);
    const out = Math.abs(at(b, 'wrist.l').x - at(b, 'upperarm.l').x);
    expect(out).toBeGreaterThan(0.05); // and out to its side
    const first = at(b, 'wrist.l');
    run(b, now, 2000, CLIMB('hang'));
    expect(Vector3.Distance(first, at(b, 'wrist.l'))).toBeLessThan(0.02); // no drift from posing again and again: only the idle clip's own breathing
    b.dispose();
  });

  it('reach each side in turn while it goes up, the legs crossed with the arms, and let go when it stops climbing', async () => {
    const b = await body('warrior');
    let now = run(b, 0, 300, STILL);
    now = run(b, now, FRAME_MS, CLIMB('up'));
    const mark = () => [
      at(b, 'wrist.l').y,
      at(b, 'wrist.r').y,
      at(b, 'foot.l').y,
      at(b, 'foot.r').y,
    ];
    const start = mark();
    now = run(b, now, CYCLE_MS / 2, CLIMB('up'));
    const half = mark();
    expect(start[0]).toBeGreaterThan(start[1]!); // the left arm high, then the right
    expect(half[1]).toBeGreaterThan(half[0]!);
    expect(start[2]).toBeLessThan(start[3]!); // the leg on the other side lifted
    expect(half[3]).toBeLessThan(half[2]!);
    run(b, now, 700, STILL);
    expect(at(b, 'wrist.l').y - at(b, 'upperarm.l').y).toBeLessThan(0); // the clips' own pose again
    b.dispose();
  });

  it('are skipped by a body whose rig lacks them: no throw, no pose', async () => {
    const look = mobLook(mobs[0].id);
    const b = new Body(scene, await models.load(look.file), look, lighting);
    expect(() => run(b, 0, 200, CLIMB('hang'))).not.toThrow();
    b.dispose();
  });
});
