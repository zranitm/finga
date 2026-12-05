// A climber's arms and legs, turned in code over the idle clip: the player models have no climbing clip (climbing.md section 7), so each limb is swung from its hang by an angle, as the wings' hinges are.
import { Quaternion, Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { TransformNode } from '@babylonjs/core/Meshes/transformNode';

import type { ClimbMove } from './poses';

const RAD = Math.PI / 180;

/** A climb's cycle: each arm and leg reaches once, in turn, over this long while the body moves along the surface. */
export const CYCLE_MS = 800;

/** The angles of a pose, degrees: an arm's from hanging down to raised (180 straight up), a thigh's from hanging down, lifted forward, and a knee's bend back from the thigh's line. */
export interface Reach {
  readonly arm: number;
  readonly thigh: number;
  readonly knee: number;
}

const HIGH: Reach = { arm: 130, thigh: 10, knee: 25 }; // forward and up, so a hand shows past the big head from the camera behind
const LOW: Reach = { arm: 95, thigh: 55, knee: 80 };

const mix = (a: Reach, b: Reach, k: number): Reach => ({
  arm: a.arm + (b.arm - a.arm) * k,
  thigh: a.thigh + (b.thigh - a.thigh) * k,
  knee: a.knee + (b.knee - a.knee) * k,
});

/** The two sides' reaches for a climb at a place in its cycle (0 to 1) and, for a pull-up, how far through it (0 to 1): hanging holds both arms high; going on, each side reaches in turn, an arm high while the leg on its side is lifted... crossed, as a climber does; a pull-up draws the arms down to the body as the knees come up. */
export function reaches(move: ClimbMove, phase: number, pull: number): { l: Reach; r: Reach } {
  switch (move) {
    case 'hang':
      return { l: HIGH, r: HIGH };
    case 'pull': {
      const to: Reach = { arm: 70, thigh: 40, knee: 70 };
      const r = mix(HIGH, to, Math.min(1, Math.max(0, pull)));
      return { l: r, r };
    }
    default: {
      const k = (1 - Math.cos(2 * Math.PI * phase)) / 2; // 0 to 1 to 0 over the cycle
      return { l: mix(HIGH, LOW, k), r: mix(LOW, HIGH, k) };
    }
  }
}

interface Bone {
  readonly node: TransformNode;
}

/** The nodes a climb turns, found by the KayKit rig's names; null for a model that lacks any. */
export class Limbs {
  private constructor(
    private readonly root: TransformNode,
    private readonly arms: readonly [Bone, Bone],
    private readonly forearms: readonly [Bone, Bone],
    private readonly legs: readonly [Bone, Bone],
    private readonly shins: readonly [Bone, Bone],
    private readonly shoulders: readonly [TransformNode, TransformNode],
    private readonly foot: TransformNode,
    private readonly toes: TransformNode,
  ) {}

  static of(model: TransformNode): Limbs | null {
    const nodes = new Map(model.getChildTransformNodes(false).map((n) => [n.name, n]));
    const get = (name: string) => nodes.get(name);
    const ul = get('upperarm.l');
    const ur = get('upperarm.r');
    const fl = get('lowerarm.l');
    const fr = get('lowerarm.r');
    const tl = get('upperleg.l');
    const tr = get('upperleg.r');
    const sl = get('lowerleg.l');
    const sr = get('lowerleg.r');
    const foot = get('foot.l');
    const toes = get('toes.l');
    return ul && ur && fl && fr && tl && tr && sl && sr && foot && toes
      ? new Limbs(
          model,
          [{ node: ul }, { node: ur }],
          [{ node: fl }, { node: fr }],
          [{ node: tl }, { node: tr }],
          [{ node: sl }, { node: sr }],
          [ul, ur],
          foot,
          toes,
        )
      : null;
  }

  /** Turns the limbs to the sides' reaches, from the pose the clips just left them in: call once after each posing, never twice on one. */
  reach(l: Reach, r: Reach): void {
    for (const n of this.root.getChildTransformNodes(false)) {
      n.computeWorldMatrix(true); // the clips just turned them: every world, parents first
    }
    const [left, right] = [this.shoulders[0], this.shoulders[1]];
    left.computeWorldMatrix(true);
    right.computeWorldMatrix(true);
    const across = right.getAbsolutePosition().subtract(left.getAbsolutePosition()).normalize();
    this.foot.computeWorldMatrix(true);
    this.toes.computeWorldMatrix(true);
    const ahead = this.toes.getAbsolutePosition().subtract(this.foot.getAbsolutePosition());
    ahead.y = 0;
    ahead.normalize();
    const sides = [l, r] as const;
    for (const side of [0, 1] as const) {
      const reach = sides[side];
      const out = side === 0 ? across.scale(-1) : across; // away from the body, on this side
      aim(this.arms[side].node, direction(out, ahead, reach.arm, ARM_SPREAD));
      aim(this.forearms[side].node, direction(out, ahead, reach.arm - ELBOW, ARM_SPREAD));
      aim(this.legs[side].node, direction(out, ahead, reach.thigh, LEG_SPREAD));
      aim(this.shins[side].node, direction(out, ahead, reach.thigh - reach.knee, LEG_SPREAD));
    }
  }
}

const ARM_SPREAD = 0.8; // how far out to its side an arm reaches, for each unit it reaches ahead: wide, so a hand shows past the big head from the camera behind the climber
const LEG_SPREAD = 0.12;
const ELBOW = 12; // degrees a forearm is bent from its arm's line

/** The way a limb points at degrees from straight down toward ahead (180 straight up, negative behind), a share of its swing out to its side. */
function direction(out: Vector3, ahead: Vector3, degrees: number, spread: number): Vector3 {
  const a = degrees * RAD;
  const sin = Math.sin(a);
  return out
    .scale(spread * Math.abs(sin))
    .add(ahead.scale(sin))
    .add(new Vector3(0, -Math.cos(a), 0))
    .normalize();
}

/** Turns node by the shortest turn that points what hangs from it along `toward` (a direction in the world), from wherever the clips left it (their arms hang out to the sides, not straight down). Worked in the parent's frame, so a mirrored or scaled ancestor changes nothing. */
function aim(node: TransformNode, toward: Vector3): void {
  const child = node.getChildTransformNodes(true)[0];
  const parent = node.parent as TransformNode | null;
  if (!child || !parent) {
    return;
  }
  const into = parent.computeWorldMatrix(true).clone().invert(); // a node's world reads its parent's as last worked out: this one's turn, just made, counts
  const want = Vector3.TransformNormal(toward, into).normalize();
  const own = node.rotationQuaternion ?? Quaternion.FromEulerVector(node.rotation);
  const has = child.position.clone().normalize().applyRotationQuaternion(own);
  const axis = Vector3.Cross(has, want);
  if (axis.lengthSquared() < 1e-12) {
    return;
  }
  const turn = Quaternion.RotationAxis(
    axis.normalize(),
    Math.acos(Math.min(1, Math.max(-1, Vector3.Dot(has, want)))),
  );
  node.rotationQuaternion = turn.multiply(own);
}
