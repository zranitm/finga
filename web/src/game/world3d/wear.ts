// Dressing a body in its outfit pieces (outfits.md section 6): skinned parts bound to its rig, rigid ones on their joints, pieces made in code on their slot's joint: wings on hinges at the back of its chest that open and beat with its gait, face pieces on its head.
import type { AssetContainer } from '@babylonjs/core/assetContainer';
import type { Skeleton } from '@babylonjs/core/Bones/skeleton';
import type { Texture } from '@babylonjs/core/Materials/Textures/texture';
import type { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';

import type { Gait } from './body';
import type { ModelLook } from './looks';
import type { PieceLook } from './outfit-looks';

/** A piece ready to wear: its look, its parts file loaded, and its colourway's atlas if it has one. */
export interface Worn {
  readonly piece: PieceLook;
  readonly parts: AssetContainer;
  readonly atlas: Texture | null;
}

/** A part drawn on a body, with the atlas it's drawn in when a colourway gives one, and whether it glows. */
export interface Part {
  readonly mesh: AbstractMesh;
  readonly atlas: Texture | null;
  readonly glow: boolean;
}

export interface Dressed {
  readonly parts: readonly Part[];
  readonly weapon: AbstractMesh | null; // the weapon look's, in place of the class's own
  readonly hinges: readonly Hinge[];
  readonly capes: readonly TransformNode[]; // the body's own capes, which the spirit wings hide while they show
}

/** A wing half's hinge, and the side its half spreads to: 1 for the model's +x, -1 for its -x. */
export interface Hinge {
  readonly node: TransformNode;
  readonly side: 1 | -1;
  readonly spirit?: boolean; // a half of the spirit wings, which show only in flight
}

/** The joint a piece made in code hangs on, by its slot: the pieces' meshes lie in that joint's axes at the root of their file. */
const MOUNTS = { wings: 'chest', face: 'head' } as const;
const mountOf = (slot: string): string | undefined =>
  slot === 'wings' || slot === 'face' ? MOUNTS[slot] : undefined;

const isCape = (name: string) => name.endsWith('_Cape');

/** A worn part's name, apart from the class's own of the same mesh. */
const wornName = (mesh: string) => `${mesh} worn`;

/** Hides the class's own meshes each worn piece takes the place of, its headwear on a bare head, its hooded head under headwear and its cape under wings, then draws the pieces' meshes on model: skinned ones on skeleton, rigid ones on their joints, wings on hinges. */
export function dress(
  model: TransformNode,
  skeleton: Skeleton | undefined,
  look: ModelLook,
  worn: readonly Worn[],
): Dressed {
  if (worn.length === 0 && !look.bareHead) {
    return { parts: [], weapon: null, hinges: [], capes: [] };
  }
  const own = look.own;
  if (!own || !skeleton) {
    throw new Error(`${look.file} wears no pieces`); // a mob's or an NPC's model
  }
  const nodes = new Map<string, TransformNode>();
  for (const n of model.getDescendants(false)) {
    if (n instanceof TransformNode) {
      nodes.set(n.name, n);
    }
  }
  const winged = worn.some((w) => w.piece.slot === 'wings' && w.piece.spirit !== true); // spirit wings take the cape's place only while they show
  const hidden = [
    ...worn.flatMap((w) =>
      w.piece.slot === 'face' || w.piece.slot === 'wings' ? [] : own[w.piece.slot],
    ),
    ...(look.bareHead ? own.headwear : []),
    ...(worn.some((w) => w.piece.ownHead) ? own.head : []), // a skeleton's own skull
    ...(look.hood && worn.some((w) => w.piece.slot === 'headwear') ? [look.hood.head] : []), // its bare head is worn in its place
  ];
  for (const name of hidden) {
    nodes.get(name)?.setEnabled(false);
  }
  if (winged) {
    for (const [name, n] of nodes) {
      if (isCape(name)) {
        n.setEnabled(false);
      }
    }
  }
  const parts: Part[] = [];
  const hinges: Hinge[] = [];
  let weapon: AbstractMesh | null = null;
  for (const w of worn) {
    const rig = w.parts.skeletons[0];
    if (rig && !sameJoints(rig, skeleton)) {
      throw new Error(`${w.piece.file}'s rig has other joints than ${look.file}'s`);
    }
    for (const name of w.piece.meshes) {
      if (winged && isCape(name)) {
        continue; // wings take the cape's place
      }
      const source = w.parts.meshes.find((m) => m.name === name) as Mesh | undefined;
      if (!source) {
        throw new Error(`${w.piece.file}'s parts have no ${name}`);
      }
      const mount = source.skeleton ? undefined : mountOf(w.piece.slot);
      const mesh = mount
        ? mounted(source, at(nodes, mount, look), w.piece, look, hinges)
        : source.skeleton
          ? bound(source, at(nodes, source.parent?.name, look), skeleton)
          : hung(source, at(nodes, source.parent?.name, look), w.piece, look);
      parts.push({ mesh, atlas: w.atlas, glow: w.piece.glow === true });
      if (w.piece.slot === 'weapon') {
        weapon ??= mesh;
      }
    }
  }
  return {
    parts,
    weapon,
    hinges,
    capes: [...nodes].filter(([name]) => isCape(name)).map(([, n]) => n),
  };
}

/** Whether two rigs name the same joints in the same order, so a mesh skinned to one is skinned to the other. */
export function sameJoints(a: Skeleton, b: Skeleton): boolean {
  return a.bones.length === b.bones.length && a.bones.every((j, i) => j.name === b.bones[i]!.name);
}

function at(
  nodes: ReadonlyMap<string, TransformNode>,
  name: string | undefined,
  look: ModelLook,
): TransformNode {
  const n = name === undefined ? undefined : nodes.get(name);
  if (!n) {
    throw new Error(`${look.file} has no joint ${name ?? '(none)'} to wear a piece on`);
  }
  return n;
}

/** A skinned part on the wearer's rig: the same parent as its own body's, its rig swapped for the wearer's. */
function bound(source: Mesh, parent: TransformNode, skeleton: Skeleton): Mesh {
  const mesh = source.clone(wornName(source.name), parent, true);
  mesh.skeleton = skeleton;
  mesh.setEnabled(true);
  skeleton.prepare(true);
  mesh.refreshBoundingInfo({ applySkeleton: true }); // its bounds as drawn, for culling
  return mesh;
}

/** A rigid part on its joint, where it hangs in its own file, moved and scaled by its fit to this body. */
function hung(source: Mesh, joint: TransformNode, piece: PieceLook, look: ModelLook): Mesh {
  const mesh = source.clone(wornName(source.name), joint, true);
  const fit = piece.fit?.[look.file];
  if (fit) {
    mesh.position.addInPlaceFromFloats(...fit.offset);
    mesh.scaling.scaleInPlace(fit.scale);
  }
  mesh.setEnabled(true);
  return mesh;
}

/** A piece made in code, on a node at its source's place on the slot's joint, moved and scaled by its fit to this body: a wing half's node is its hinge, which turns to the side its middle lies on; a face piece's holds still. */
function mounted(
  source: Mesh,
  joint: TransformNode,
  piece: PieceLook,
  look: ModelLook,
  hinges: Hinge[],
): Mesh {
  const wing = piece.slot === 'wings';
  const node = new TransformNode(`${source.name} ${wing ? 'hinge' : 'mount'}`, joint.getScene());
  node.parent = joint;
  node.position.copyFrom(source.position);
  const fit = piece.fit?.[look.file];
  if (fit) {
    node.position.addInPlaceFromFloats(...fit.offset);
    node.scaling.scaleInPlace(fit.scale);
  }
  const mesh = source.clone(wornName(source.name), node, true);
  mesh.position.setAll(0);
  mesh.setEnabled(true);
  if (wing) {
    const middle = source.getBoundingInfo().boundingBox.center.x;
    hinges.push({ node, side: middle < 0 ? -1 : 1, ...(piece.spirit && { spirit: true }) });
    if (piece.spirit) {
      node.setEnabled(false); // grown by Spirit when the body flies
    }
  }
  return mesh;
}

/** How a pair of wings moves: a beat's length, the swing either side, and how far open, in degrees from folded straight back to 90, spread flat. */
interface Flap {
  beatMs: number;
  swing: number;
  open: number;
  scale: number; // how large the pair is drawn, a multiple of its size at rest
}

/** Each state's flap (outfits.md section 6); folded keeps its beat, with no swing. */
export const FLAPS = {
  standing: { beatMs: 2400, swing: 6, open: 55, scale: 1 },
  moving: { beatMs: 1200, swing: 10, open: 60, scale: 1 },
  sprinting: { beatMs: 600, swing: 16, open: 45, scale: 1 }, // swept back
  air: { beatMs: 1600, swing: 12, open: 80, scale: 1 },
  flying: { beatMs: 2000, swing: 8, open: 90, scale: 1.3 }, // gliding, spread flat and drawn larger, so a pair reads as a span beside the big head (flight.md section 7)
  folded: { swing: 0, open: 10, scale: 1 },
} as const;

export type WingState = keyof typeof FLAPS;

export const WING_EASE_MS = 150;

/** A wingbeat: one stroke down to this angle open and back up, over STROKE_MS. */
export const STROKE_OPEN = 20;
export const STROKE_MS = 300;

const RAD = Math.PI / 180;

/** The wings' state for a body's gait, folded while it acts, flinches, falls or lies dead, so they never hide its pose. */
export function wingState(gait: Gait, acting: boolean): WingState {
  if (acting || gait.air?.dive) return 'folded'; // a dive folds them at once
  if (gait.air?.flying) return 'flying';
  if (!gait.onGround) return 'air';
  switch (gait.pace) {
    case 'still':
      return 'standing';
    case 'sprint':
      return 'sprinting';
    default:
      return 'moving';
  }
}

/** Turns a pair's hinges each frame: open and swinging by the state's flap, eased over WING_EASE_MS from wherever a change of state found them. */
export class Wings {
  private state: WingState = 'standing';
  private readonly from: Flap = { ...FLAPS.standing };
  private readonly now: Flap = { ...FLAPS.standing };
  private changedAt = -Infinity;
  private strokeAt = -Infinity; // when the last wingbeat's stroke began
  private at = 0; // the clock of the last update
  private phase = 0; // of the beat, in beats
  private readonly base: readonly Vector3[]; // each hinge's size at rest
  /** How much of its size the pair shows, 0 to 1: the spirit wings grow from the back by it. */
  grow = 1;

  constructor(private readonly hinges: readonly Hinge[]) {
    this.base = hinges.map((h) => h.node.scaling.clone());
    this.turn();
  }

  /** Starts a stroke now: down to STROKE_OPEN and back over STROKE_MS, while the wings are open to fly. */
  beat(now: number): void {
    this.strokeAt = now;
  }

  update(now: number, dtMs: number, state: WingState): void {
    this.at = now;
    if (state !== this.state) {
      this.state = state;
      Object.assign(this.from, this.now);
      this.changedAt = now;
    }
    const to = FLAPS[state];
    const k = Math.min(1, Math.max(0, (now - this.changedAt) / WING_EASE_MS));
    const toBeat = 'beatMs' in to ? to.beatMs : this.from.beatMs;
    this.now.beatMs = this.from.beatMs + (toBeat - this.from.beatMs) * k;
    this.now.swing = this.from.swing + (to.swing - this.from.swing) * k;
    this.now.open = this.from.open + (to.open - this.from.open) * k;
    this.now.scale = this.from.scale + (to.scale - this.from.scale) * k;
    this.phase = (this.phase + dtMs / this.now.beatMs) % 1;
    this.turn();
  }

  /** Turns each half back from spread flat by its open angle less 90, about the chest's up axis; a swing never takes it past either. */
  private turn(): void {
    const swung = this.now.open + this.now.swing * Math.sin(2 * Math.PI * this.phase);
    const into = this.state === 'flying' ? (this.at - this.strokeAt) / STROKE_MS : 1;
    const stroke = into >= 0 && into < 1 ? Math.sin(Math.PI * into) : 0;
    const open = Math.min(
      90,
      Math.max(0, stroke > 0 ? swung - (swung - STROKE_OPEN) * stroke : swung),
    );
    this.hinges.forEach((h, i) => {
      h.node.scaling.copyFrom(this.base[i]!).scaleInPlace(this.now.scale * this.grow);
      h.node.rotation.y = h.side * (90 - open) * RAD;
    });
  }
}

/** A body's spirit wings (flight.md section 7): grown from its back over WING_EASE_MS as it flies and folded away as it stops, flapping as any pair does while they show; the body's own capes hide meanwhile. */
export class Spirit {
  readonly wings: Wings;
  private grow = 0; // 0 away to 1 grown
  private readonly capes: readonly { readonly node: TransformNode; readonly was: boolean }[];

  constructor(
    private readonly hinges: readonly Hinge[],
    capes: readonly TransformNode[],
  ) {
    this.wings = new Wings(hinges);
    this.wings.grow = 0;
    this.capes = capes.map((node) => ({ node, was: node.isEnabled() }));
  }

  /** Whether any of them shows. */
  get shown(): boolean {
    return this.grow > 0;
  }

  update(now: number, dtMs: number, state: WingState, show: boolean): void {
    const was = this.grow;
    this.grow = Math.min(1, Math.max(0, this.grow + ((show ? 1 : -1) * dtMs) / WING_EASE_MS));
    this.wings.grow = this.grow; // the pair's size at the time, which Wings draws with its flap's
    for (const h of this.hinges) {
      h.node.setEnabled(this.grow > 0);
    }
    if (this.grow > 0) {
      this.wings.update(now, dtMs, state);
    }
    if (was > 0 !== this.grow > 0) {
      for (const c of this.capes) {
        c.node.setEnabled(this.grow > 0 ? false : c.was);
      }
    }
  }
}
