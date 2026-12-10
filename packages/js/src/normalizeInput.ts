import { KtpUnsupportedInputError } from './errors';
import type { KtpImageInput } from './types';

/**
 * Hard cap on accepted image size (12 megapixels). Larger inputs are
 * rejected with `KtpUnsupportedInputError` instead of being decoded into
 * a ~48 MB RGBA buffer; downscaling is left to the caller.
 */
export const MAX_IMAGE_PIXELS = 12_000_000;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

/**
 * SVG rejection is not MIME-only: empty/wrong MIME types fall back to the
 * file extension and a small content sniff, so a relabeled SVG cannot
 * reach `createImageBitmap`.
 */
async function isSvgBlob(blob: Blob): Promise<boolean> {
  if (blob.type === 'image/svg+xml') return true;
  if (blob.type !== '') return false;
  const name = (blob as File).name;
  if (typeof name === 'string' && name.toLowerCase().endsWith('.svg')) return true;
  try {
    const head = new TextDecoder().decode(await blob.slice(0, 512).arrayBuffer());
    return head.includes('<svg');
  } catch {
    return false;
  }
}

/**
 * Node (unit-test) fallbacks: ImageBitmap/HTMLCanvasElement globals do not
 * exist there, so recognize them structurally.
 */
function isImageBitmap(value: unknown): value is ImageBitmap {
  if (typeof ImageBitmap !== 'undefined') return value instanceof ImageBitmap;
  return (
    isRecord(value) &&
    typeof value.width === 'number' &&
    typeof value.height === 'number' &&
    typeof value.close === 'function' &&
    typeof value.getContext !== 'function'
  );
}

function isCanvas(value: unknown): value is HTMLCanvasElement {
  if (typeof HTMLCanvasElement !== 'undefined') return value instanceof HTMLCanvasElement;
  return isRecord(value) && typeof value.getContext === 'function';
}

/**
 * Normalizes any supported image input to ImageData on the main thread:
 * File/Blob -> createImageBitmap -> OffscreenCanvas getImageData;
 * ImageBitmap -> draw to OffscreenCanvas; HTMLCanvasElement -> 2d context
 * getImageData. Rejects with `KtpUnsupportedInputError` for zero-size
 * images, non-image and SVG blobs, canvases without a 2d context, and
 * cross-origin-tainted canvases.
 */
export async function normalizeInput(input: KtpImageInput): Promise<ImageData> {
  if (isCanvas(input)) {
    return canvasToImageData(input);
  }
  if (isImageBitmap(input)) {
    return bitmapToImageData(input);
  }
  if (typeof Blob !== 'undefined' && input instanceof Blob) {
    if (await isSvgBlob(input)) {
      throw new KtpUnsupportedInputError(
        'normalizeInput: SVG images are not supported; provide a raster PNG/JPEG',
      );
    }
    let bitmap: ImageBitmap;
    try {
      bitmap = await createImageBitmap(input);
    } catch (cause) {
      throw new KtpUnsupportedInputError(
        `normalizeInput: input is not a decodable image: ${String(cause)}`,
      );
    }
    // The bitmap is ours: always release its GPU-backed memory.
    try {
      return bitmapToImageData(bitmap);
    } finally {
      bitmap.close();
    }
  }
  throw new KtpUnsupportedInputError(
    'normalizeInput: unsupported input type; expected File, Blob, ImageBitmap or HTMLCanvasElement',
  );
}

function bitmapToImageData(bitmap: ImageBitmap): ImageData {
  if (bitmap.width <= 0 || bitmap.height <= 0) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: image has zero dimension ${bitmap.width}x${bitmap.height}`,
    );
  }
  if (bitmap.width * bitmap.height > MAX_IMAGE_PIXELS) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: image ${bitmap.width}x${bitmap.height} exceeds the ` +
        `${MAX_IMAGE_PIXELS}-pixel cap; downscale the image before recognition`,
    );
  }
  const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
  return drawToImageData(canvas, bitmap, bitmap.width, bitmap.height);
}

function canvasToImageData(canvas: HTMLCanvasElement): ImageData {
  if (canvas.width <= 0 || canvas.height <= 0) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: canvas has zero dimension ${canvas.width}x${canvas.height}`,
    );
  }
  if (canvas.width * canvas.height > MAX_IMAGE_PIXELS) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: canvas ${canvas.width}x${canvas.height} exceeds the ` +
        `${MAX_IMAGE_PIXELS}-pixel cap; downscale the image before recognition`,
    );
  }
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new KtpUnsupportedInputError('normalizeInput: canvas has no 2d context');
  }
  try {
    return ctx.getImageData(0, 0, canvas.width, canvas.height);
  } catch (cause) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: canvas is not readable (cross-origin tainted?): ${String(cause)}`,
    );
  }
}

function drawToImageData(
  canvas: OffscreenCanvas,
  source: ImageBitmap,
  width: number,
  height: number,
): ImageData {
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new KtpUnsupportedInputError('normalizeInput: OffscreenCanvas has no 2d context');
  }
  ctx.drawImage(source, 0, 0);
  return ctx.getImageData(0, 0, width, height);
}
