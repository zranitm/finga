// The glTF files the world draws, loaded into a scene once per file, and the colourways' atlases they're drawn in.
import type { AssetContainer } from '@babylonjs/core/assetContainer';
import { LoadAssetContainerAsync } from '@babylonjs/core/Loading/sceneLoader';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import type { Scene } from '@babylonjs/core/scene';
import { registerBuiltInLoaders } from '@babylonjs/loaders/dynamic';
import type {
  GLTFLoaderAnimationStartMode,
  IGLTFLoaderData,
} from '@babylonjs/loaders/glTF/glTFFileLoader';

/** Where a model file comes from: its URL in the page, its bytes in a test. */
export type ModelSource = (file: string) => string | ArrayBufferView;

let loadersRegistered = false;

/** Starts fetching what a model load imports (vite.config.ts's babylon-gltf) as the world opens, not once its map names a model; a failure shows when one loads. */
export function fetchLoader(): void {
  import('@babylonjs/loaders/glTF/2.0/glTFLoader.pure').catch(() => undefined);
}

/** Loads files into scene from source, each once however often it's asked for. */
export class Models {
  private readonly containers = new Map<string, Promise<AssetContainer>>();
  private readonly atlases = new Map<string, Texture>();
  private readonly loaded = new Set<AssetContainer>(); // the containers that finished, to dispose
  private disposed = false;

  constructor(
    private readonly scene: Scene,
    private readonly source: ModelSource,
  ) {
    if (!loadersRegistered) {
      registerBuiltInLoaders();
      loadersRegistered = true;
    }
  }

  /** The file's container; a load that failed is forgotten, so the next asks again. */
  load(file: string): Promise<AssetContainer> {
    let c = this.containers.get(file);
    if (!c) {
      c = LoadAssetContainerAsync(this.source(file), this.scene, {
        pluginExtension: '.glb',
        // Quaternius's skins name a joint that isn't their joints' common root; without this Babylon skins them lying down, 100 times over.
        pluginOptions: {
          gltf: {
            alwaysComputeSkeletonRootNode: true,
            animationStartMode: 0 satisfies GLTFLoaderAnimationStartMode.NONE, // the file at rest, so every body cloned from it stands as tall; its enum would load the loader up front
            onParsed: (data: IGLTFLoaderData) => unnameStrayRoots(data.json),
          },
        },
      });
      const made = c.then((container) => {
        if (this.disposed) {
          container.dispose(); // it finished after the map was torn down
        } else {
          this.loaded.add(container);
        }
        return container;
      });
      this.containers.set(file, made);
      made.catch(() => this.containers.delete(file));
      c = made;
    }
    return c;
  }

  /** A colourway's atlas from file, made once and sampled as like, the atlas the glTF loader made for the file it recolours, is. */
  atlas(file: string, like: Texture): Texture {
    let t = this.atlases.get(file);
    if (!t) {
      const source = this.source(file);
      t = new Texture(typeof source === 'string' ? source : `data:${file}`, this.scene, {
        noMipmap: like.noMipmap,
        invertY: like.invertY,
        samplingMode: like.samplingMode,
        useSRGBBuffer: like._useSRGBBuffer === true,
        mimeType: 'image/png',
        ...(typeof source !== 'string' && { buffer: source }),
      });
      t.wrapU = like.wrapU;
      t.wrapV = like.wrapV;
      this.atlases.set(file, t);
    }
    return t;
  }

  /** Lets go of every container and atlas, as a map's teardown does: a scene's disposal leaves them held. One still loading is disposed when it finishes. */
  dispose(): void {
    this.disposed = true;
    for (const container of this.loaded) {
      container.dispose();
    }
    this.loaded.clear();
    for (const atlas of this.atlases.values()) {
      atlas.dispose();
    }
    this.atlases.clear();
    this.containers.clear();
  }
}

interface SkinsJson {
  readonly nodes?: readonly { readonly children?: readonly number[] }[];
  readonly skins?: { skeleton?: number; readonly joints: readonly number[] }[];
}

/** Forgets the root a skin names when it isn't above all its joints, so Babylon finds their common root itself, as it would anyway, without a warning each load. */
function unnameStrayRoots(json: object): void {
  const { nodes = [], skins = [] } = json as SkinsJson;
  const parent = new Map<number, number>();
  nodes.forEach((n, i) => n.children?.forEach((c) => parent.set(c, i)));
  const above = (root: number, j: number | undefined): boolean =>
    j !== undefined && (j === root || above(root, parent.get(j)));
  for (const skin of skins) {
    const root = skin.skeleton;
    if (root !== undefined && !skin.joints.every((j) => above(root, j))) {
      delete skin.skeleton;
    }
  }
}
