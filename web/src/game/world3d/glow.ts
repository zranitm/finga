// An enhanced weapon's glow (enhancement.md section 3): its tier by level, the colour of its rim and trail, and the sparks and embers that drift off it within reach of the camera.
import { RawTexture } from '@babylonjs/core/Materials/Textures/rawTexture';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import { Color3, Color4 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import { BoxParticleEmitter } from '@babylonjs/core/Particles/EmitterTypes/boxParticleEmitter';
import { ParticleSystem } from '@babylonjs/core/Particles/particleSystem';
import type { Scene } from '@babylonjs/core/scene';

/** One step of the glow: from its level up, the colour of the rim and the trail (sRGB), and what drifts off the weapon. */
export interface Tier {
  readonly from: number;
  readonly color: number;
  readonly sparks: boolean;
  readonly embers: boolean;
}

const EMBER = 0xff7a1a;

/** Each tier by its first level, in order: +5 white, +8 blue, +11 purple with sparks, +14 orange with embers, +15 gold with both. */
export const TIERS: readonly Tier[] = [
  { from: 5, color: 0xffffff, sparks: false, embers: false },
  { from: 8, color: 0x4aa8ff, sparks: false, embers: false },
  { from: 11, color: 0xb060ff, sparks: true, embers: false },
  { from: 14, color: 0xff8a30, sparks: false, embers: true },
  { from: 15, color: 0xffd24a, sparks: true, embers: true },
];

/** The tier a level is in; null below +5. */
export function tierOf(level: number): Tier | null {
  let found: Tier | null = null;
  for (const t of TIERS) {
    if (level >= t.from) {
      found = t;
    }
  }
  return found;
}

/** A tier's colour as the toon material takes it: linear. */
export const linearTint = (t: Tier): Color3 =>
  Color3.FromHexString(`#${t.color.toString(16).padStart(6, '0')}`).toLinearSpace();

/** Particles a second, each stream, at its peak: few, so a crowd of enhanced weapons stays cheap. */
export const SPARK_RATE = 14;
export const EMBER_RATE = 10;

const DOT_PX = 16;
const dots = new WeakMap<Scene, RawTexture>();

/** A soft white dot fading from its middle out, one for a scene. */
function dotOf(scene: Scene): RawTexture {
  let t = dots.get(scene);
  if (!t) {
    const px = new Uint8Array(DOT_PX * DOT_PX * 4);
    const mid = (DOT_PX - 1) / 2;
    for (let y = 0; y < DOT_PX; y++) {
      for (let x = 0; x < DOT_PX; x++) {
        const r = Math.min(1, Math.hypot(x - mid, y - mid) / mid);
        const i = (y * DOT_PX + x) * 4;
        px.fill(255, i, i + 3);
        px[i + 3] = Math.round(255 * (1 - r) ** 2);
      }
    }
    t = RawTexture.CreateRGBATexture(
      px,
      DOT_PX,
      DOT_PX,
      scene,
      false,
      false,
      Texture.BILINEAR_SAMPLINGMODE,
    );
    dots.set(scene, t);
  }
  return t;
}

const color4 = (hex: number, a: number) =>
  new Color4(((hex >> 16) & 0xff) / 255, ((hex >> 8) & 0xff) / 255, (hex & 0xff) / 255, a);

/** The sparks and embers off one weapon: a stream along its length each, running only while a body is near enough to be seen. */
export class WeaponGlow {
  private readonly sparks: ParticleSystem | null;
  private readonly embers: ParticleSystem | null;
  private going = false; // whether the streams are asked to run: a stopped system keeps its last particles a moment

  constructor(scene: Scene, weapon: AbstractMesh, tier: Tier) {
    const box = weapon.getBoundingInfo().boundingBox;
    this.sparks = tier.sparks
      ? this.stream(scene, weapon, box, SPARK_RATE, tier.color, 0.25, 0.12)
      : null;
    this.embers = tier.embers
      ? this.stream(scene, weapon, box, EMBER_RATE, EMBER, 0.7, 0.35)
      : null;
  }

  /** A stream along the weapon's bounds, light, drifting up by `rise` m/s each second. */
  private stream(
    scene: Scene,
    weapon: AbstractMesh,
    box: { readonly minimum: Vector3; readonly maximum: Vector3 },
    rate: number,
    color: number,
    rise: number,
    power: number,
  ): ParticleSystem {
    const ps = new ParticleSystem('weapon glow', Math.ceil(rate * 1.4) + 4, scene);
    ps.particleTexture = dotOf(scene);
    ps.emitter = weapon;
    const emit = new BoxParticleEmitter();
    emit.minEmitBox = box.minimum.clone();
    emit.maxEmitBox = box.maximum.clone();
    emit.direction1 = new Vector3(-0.3, 1, -0.3);
    emit.direction2 = new Vector3(0.3, 1, 0.3);
    ps.particleEmitterType = emit;
    ps.updateSpeed = 1 / 60; // ages in seconds at any frame rate
    ps.emitRate = rate;
    ps.minSize = 0.04;
    ps.maxSize = 0.1;
    ps.minEmitPower = power * 0.5;
    ps.maxEmitPower = power;
    ps.minLifeTime = 0.6;
    ps.maxLifeTime = 1.2;
    ps.color1 = color4(color, 1);
    ps.color2 = color4(color, 0.8);
    ps.colorDead = color4(color, 0);
    ps.gravity = new Vector3(0, rise, 0);
    ps.blendMode = ParticleSystem.BLENDMODE_ADD;
    return ps;
  }

  /** Whether a stream is making particles. */
  get running(): { readonly sparks: boolean; readonly embers: boolean } {
    return {
      sparks: this.sparks !== null && this.going,
      embers: this.embers !== null && this.going,
    };
  }

  /** Starts or stops both streams: they run while the body is within reach of the camera, as the cast shadows do. */
  run(on: boolean): void {
    this.going = on;
    for (const ps of [this.sparks, this.embers]) {
      if (!ps) {
        continue;
      }
      if (on && !ps.isStarted()) {
        ps.start();
      } else if (!on && ps.isStarted()) {
        ps.stop();
      }
    }
  }

  dispose(): void {
    this.sparks?.dispose(false);
    this.embers?.dispose(false);
  }
}
