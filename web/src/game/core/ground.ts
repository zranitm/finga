import { movement } from '@/gamedata/movement';
import { ground } from '@/sim/step';
import type { Geometry } from '@/sim/step';
import { height } from '@/sim/terrain';

/** What of a map the ground under feet needs. */
export interface Grounded {
  readonly geometry: Geometry;
}

/** The ground under (x, z) for feet at y, as the server's groundUnder: the terrain, or a solid's top no more than a step above the higher of the two. */
export function groundUnder(map: Grounded, x: number, z: number, y = -Infinity): number {
  const g = map.geometry;
  return ground(x, z, Math.max(y, height(g.terrain, x, z)) + movement.step, g);
}
