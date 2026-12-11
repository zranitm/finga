// What a map's scene is made of: built once its files are in, let go of as one when the player leaves it or its build is thrown away.
import { TargetCamera } from '@babylonjs/core/Cameras/targetCamera';
import type { AbstractEngine } from '@babylonjs/core/Engines/abstractEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';

import { Disposables } from '../core/disposables';
import { Fx } from '../effects/fx';
import type { Art } from '../effects/fx';

import { BattleMarks } from './battle-marks';
import { regionShadows, sunShadows } from './body';
import type { Lighting } from './body';
import type { ChunkSource } from './chunk-build';
import { Figures } from './figures';
import { FishSchools } from './fish-schools';
import { Flames } from './flames';
import { LockRing } from './lock-ring';
import type { RegionMap, WorldMap } from './map';
import { Models } from './models';
import type { ModelSource } from './models';
import { Outline } from './outline';
import { buildPlace, fogFor } from './place';
import type { Place } from './place';
import { PouchMarks } from './pouch';
import { PrepWall } from './prep-wall';
import { buildRegion } from './region-place';
import { RoundShadows } from './round-shadows';
import { SeaBubbles } from './sea-bubbles';
import { SeaRays } from './sea-rays';
import { SEA_SUN } from './sealight';
import { ShieldBubbles } from './shield-bubbles';
import { Palette } from './toon';
import { Torchlight } from './torchlight';

const SUN = new Vector3(0.35, -1, 0.6);
const SHADOW_MAP = 2048;
const FAR_PLANE_M = 1500; // the camera sees no farther (large-regions.md section 9)

/** A map under the sun: its light, and its shadows, cascaded over a region. */
function sunLighting(scene: Scene, map: WorldMap): Lighting {
  const sun = new DirectionalLight('sun', SUN.normalizeToNew(), scene);
  return {
    palette: new Palette(scene),
    shadows: (map.region ? regionShadows : sunShadows)(sun, SHADOW_MAP),
  };
}

/** A sea region's lighting (underground-and-underwater.md section 7): its sun nearly overhead, its shadows cascaded and falling almost straight down, its toon materials cyan and softer with the caustics. */
function seaLighting(scene: Scene): Lighting {
  const sun = new DirectionalLight('sun', SEA_SUN.normalizeToNew(), scene);
  return { palette: new Palette(scene, 'sea'), shadows: regionShadows(sun, SHADOW_MAP) };
}

/** A cave region's lighting (underground-and-underwater.md section 7): no sun and so no shadows, its toon materials lit by its torches' light map; the old open-topped Cave keeps the sun. */
function caveLighting(scene: Scene, cave: RegionMap): Lighting {
  return { palette: new Palette(scene, new Torchlight(scene, cave.light)), shadows: null };
}

/** What a session's build needs of the world around it. */
export interface SessionDeps {
  readonly engine: AbstractEngine;
  readonly models: ModelSource;
  readonly chunks: ChunkSource;
  readonly now: () => number;
  /** The zoom the fog is set for. */
  readonly zoom: number;
  /** A region's ground round the player has come. */
  readonly landed: () => void;
  /** A chunk of a region won't load. */
  readonly broke: (chunk: string) => void;
}

export class MapSession {
  private readonly bag: Disposables;
  readonly scene!: Scene;
  readonly models!: Models;
  readonly map!: WorldMap;
  readonly lighting!: Lighting;
  readonly roundShadows!: RoundShadows | null;
  readonly flames!: Flames | null;
  readonly rays!: SeaRays | null;
  readonly seaBubbles!: SeaBubbles | null;
  readonly fish!: FishSchools | null;
  readonly figures!: Figures;
  readonly pouchMarks!: PouchMarks;
  readonly fx!: Fx;
  readonly place!: Place;
  readonly camera!: TargetCamera;
  readonly outline!: Outline;
  readonly ring!: LockRing;
  readonly bubbles!: ShieldBubbles;
  readonly prepWall!: PrepWall | null;
  readonly battleMarks!: BattleMarks | null;

  private constructor(parts: Omit<MapSession, 'own' | 'dispose'>, bag: Disposables) {
    Object.assign(this, parts);
    this.bag = bag;
  }

  /** Builds the map's scene; one that fails lets go of what it had made, and throws. */
  static async build(deps: SessionDeps, map: WorldMap, art: Art): Promise<MapSession> {
    const bag = new Disposables();
    try {
      const scene = bag.own(new Scene(deps.engine), (s) => {
        s.dispose();
      });
      const models = bag.own(new Models(scene, deps.models), (m) => {
        m.dispose(); // the containers hold the files' meshes, skeletons and textures, which no scene owns
      });
      const cave = map.region?.region.sky === 'cave' ? map.region : null;
      const sea = map.region?.region.sky === 'sea';
      const lighting = cave
        ? caveLighting(scene, cave)
        : sea
          ? seaLighting(scene)
          : sunLighting(scene, map);
      const rays = sea ? new SeaRays(scene, lighting.palette) : null;
      const roundShadows = cave && new RoundShadows(scene, lighting.palette, map);
      const seaBubbles = sea ? new SeaBubbles(scene) : null;
      const fish = sea ? new FishSchools(scene, lighting.palette, models, map.geometry) : null;
      const flames = cave && new Flames(scene, lighting.palette, models, cave.region.lights);
      const figures = new Figures(scene, lighting, models);
      const pouchMarks = new PouchMarks(scene, models, lighting);
      const fx = new Fx(scene, map, art, deps.now, lighting.palette);
      const place = bag.own(
        map.region
          ? buildRegion(scene, map.region, lighting, models, deps.chunks, {
              landed: deps.landed,
              broke: deps.broke,
              now: deps.now,
            })
          : await buildPlace(scene, map, lighting, models),
        (p) => {
          p.dispose(); // a region's chunk work and stones' listener outlive the scene
        },
      );
      const camera = new TargetCamera('camera', Vector3.Zero(), scene);
      camera.maxZ = FAR_PLANE_M;
      fogFor(scene, map.sky, deps.zoom);
      const outline = bag.own(new Outline(scene), (o) => {
        o.dispose();
      });
      const ring = bag.own(new LockRing(scene, map, lighting.palette), (r) => {
        r.dispose();
      });
      const bubbles = bag.own(new ShieldBubbles(scene), (b) => {
        b.dispose();
      });
      const prepWall =
        map.prepWall && new PrepWall(scene, map.prepWall.boxes, map.geometry.terrain);
      if (prepWall) {
        bag.add(() => {
          prepWall.dispose();
        });
      }
      const battleMarks =
        map.battle &&
        new BattleMarks(scene, map, map.battle.points, map.battle.bases, lighting.palette);
      if (battleMarks) {
        bag.add(() => {
          battleMarks.dispose();
        });
      }
      return new MapSession(
        {
          scene,
          models,
          map,
          lighting,
          roundShadows,
          flames,
          rays,
          seaBubbles,
          fish,
          figures,
          pouchMarks,
          fx,
          place,
          camera,
          outline,
          ring,
          bubbles,
          prepWall,
          battleMarks,
        },
        bag,
      );
    } catch (err) {
      try {
        bag.dispose();
      } catch (again) {
        console.error('finga: a map build let go badly', again);
      }
      throw err;
    }
  }

  /** What the session's owner made for it, let go of with it: first, before what it was made on. */
  own<T>(subject: T, dispose: (subject: T) => void): T {
    return this.bag.own(subject, dispose);
  }

  /** The scene, everything made on it and the files' models go, the last made first. */
  dispose(): void {
    this.bag.dispose();
  }
}
