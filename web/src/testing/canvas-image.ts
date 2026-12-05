import { vi } from 'vitest';

/** One image a page drew with putImageData and read back with toDataURL. */
export interface Drawn {
  readonly width: number;
  readonly height: number;
  readonly data: Uint8ClampedArray;
  readonly url: string;
}

/** Makes the page able to draw an image, which jsdom can't: ImageData is a plain holder and a canvas keeps what is put on it, so toDataURL answers `data:image/png;base64,drawn<N>` for the Nth image and `drawn` lists each. vi.unstubAllGlobals and vi.restoreAllMocks take it back. */
export function drawsImages(): Drawn[] {
  const drawn: Drawn[] = [];
  vi.stubGlobal(
    'ImageData',
    class {
      constructor(
        readonly data: Uint8ClampedArray,
        readonly width: number,
        readonly height: number,
      ) {}
    },
  );
  const put = new WeakMap<HTMLCanvasElement, { data: Uint8ClampedArray; w: number; h: number }>();
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (
    this: HTMLCanvasElement,
  ) {
    return {
      putImageData: (image: { data: Uint8ClampedArray; width: number; height: number }) => {
        put.set(this, { data: image.data, w: image.width, h: image.height });
      },
    } as never;
  });
  vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockImplementation(function (
    this: HTMLCanvasElement,
  ) {
    const image = put.get(this)!;
    const url = `data:image/png;base64,drawn${drawn.length + 1}`;
    drawn.push({ width: image.w, height: image.h, data: image.data, url });
    return url;
  });
  return drawn;
}
