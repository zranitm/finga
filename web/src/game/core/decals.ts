import type { Material } from '@babylonjs/core/Materials/material';
import type { Color3 } from '@babylonjs/core/Maths/math.color';

/** What an effect needs of a scene's palette: a new decal in color, at alpha and blended by mode, laid on the place; its owner disposes it. */
export interface Decals {
  decal(color: Color3, alpha: number, mode: number): Material;
}
