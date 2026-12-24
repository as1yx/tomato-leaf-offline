// Texture generation for the demonstration. The model input image is read
// once through a Canvas and the channel textures are built from the real
// pixels. No colour filter over the original image is used.
import * as THREE from "three";

export const GRID_SIZE = 224;

export interface ChannelSet {
  full: THREE.Texture;
  red: THREE.Texture;
  green: THREE.Texture;
  blue: THREE.Texture;
  // The real channel values, in row major order.
  r: Uint8ClampedArray;
  g: Uint8ClampedArray;
  b: Uint8ClampedArray;
  // The downsampled thumbnail for the feature stages.
  thumb: Uint8ClampedArray;
  thumbSize: number;
  width: number;
  height: number;
}

function channelTexture(plane: Uint8ClampedArray, channel: 0 | 1 | 2, size: number): THREE.Texture {
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    return new THREE.Texture();
  }
  const image = ctx.createImageData(size, size);
  for (let i = 0; i < size * size; i += 1) {
    const value = plane[i];
    image.data[i * 4] = channel === 0 ? value : 0;
    image.data[i * 4 + 1] = channel === 1 ? value : 0;
    image.data[i * 4 + 2] = channel === 2 ? value : 0;
    image.data[i * 4 + 3] = 255;
  }
  ctx.putImageData(image, 0, 0);
  const texture = new THREE.CanvasTexture(canvas);
  texture.colorSpace = THREE.SRGBColorSpace;
  texture.anisotropy = 4;
  return texture;
}

/** Loads the model input image and builds the real channel textures. */
export function loadChannels(url: string, thumbSize = 56): Promise<ChannelSet> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.crossOrigin = "anonymous";
    image.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = GRID_SIZE;
      canvas.height = GRID_SIZE;
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) {
        reject(new Error("canvas is not available"));
        return;
      }
      ctx.drawImage(image, 0, 0, GRID_SIZE, GRID_SIZE);
      const data = ctx.getImageData(0, 0, GRID_SIZE, GRID_SIZE).data;
      const r = new Uint8ClampedArray(GRID_SIZE * GRID_SIZE);
      const g = new Uint8ClampedArray(GRID_SIZE * GRID_SIZE);
      const b = new Uint8ClampedArray(GRID_SIZE * GRID_SIZE);
      for (let i = 0; i < GRID_SIZE * GRID_SIZE; i += 1) {
        r[i] = data[i * 4];
        g[i] = data[i * 4 + 1];
        b[i] = data[i * 4 + 2];
      }
      const fullCanvas = document.createElement("canvas");
      fullCanvas.width = GRID_SIZE;
      fullCanvas.height = GRID_SIZE;
      const fctx = fullCanvas.getContext("2d");
      if (!fctx) {
        reject(new Error("canvas is not available"));
        return;
      }
      fctx.putImageData(ctx.getImageData(0, 0, GRID_SIZE, GRID_SIZE), 0, 0);
      const full = new THREE.CanvasTexture(fullCanvas);
      full.colorSpace = THREE.SRGBColorSpace;
      full.anisotropy = 4;

      // The downsampled thumbnail feeds the feature and pixel stages.
      const thumbCanvas = document.createElement("canvas");
      thumbCanvas.width = thumbSize;
      thumbCanvas.height = thumbSize;
      const tctx = thumbCanvas.getContext("2d", { willReadFrequently: true });
      if (!tctx) {
        reject(new Error("canvas is not available"));
        return;
      }
      tctx.drawImage(image, 0, 0, thumbSize, thumbSize);
      const thumb = tctx.getImageData(0, 0, thumbSize, thumbSize).data;

      resolve({
        full,
        red: channelTexture(r, 0, GRID_SIZE),
        green: channelTexture(g, 1, GRID_SIZE),
        blue: channelTexture(b, 2, GRID_SIZE),
        r,
        g,
        b,
        thumb,
        thumbSize,
        width: GRID_SIZE,
        height: GRID_SIZE,
      });
    };
    image.onerror = () => reject(new Error("cannot load the image " + url));
    image.src = url;
  });
}

/** Releases every texture of a channel set. */
export function releaseChannels(set: ChannelSet | null): void {
  if (!set) {
    return;
  }
  for (const texture of [set.full, set.red, set.green, set.blue]) {
    texture.dispose();
  }
}

/** The value of one pixel of one channel. */
export function channelValue(set: ChannelSet, channel: "r" | "g" | "b", x: number, y: number): number {
  const plane = channel === "r" ? set.r : channel === "g" ? set.g : set.b;
  return plane[y * GRID_SIZE + x];
}
