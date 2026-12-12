import type { Material } from '@babylonjs/core/Materials/material';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import type { TransformNode } from '@babylonjs/core/Meshes/transformNode';

/** A figure's still copy: placed and faded by its owner, hidden till it's posed again. */
export interface Still {
  readonly root: TransformNode;
  readonly meshes: readonly AbstractMesh[];
}

/** What an effect needs of a figure: a still copy of it as posed now, drawn in material, for a cancel's afterimage; null for one that has none. */
export interface Copyable {
  afterimage(material: Material): Still | null;
}
