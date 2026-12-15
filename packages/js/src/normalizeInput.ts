import { KtpUnsupportedInputError } from './errors';
import type { KtpImageInput } from './types';

/**
 * Working long side. Inputs whose longer side exceeds this are downscaled
 * (aspect ratio preserved, integer rounding) before they reach the worker.
 * The detector pre-processing (`internal/detection`) only needs the short
 * side at `detLimitSideLen` (736) and rounds both sides to multiples of 32,
 * so 2048 is far above the model's requirement while keeping the RGBA
 * buffer at ~33 MB instead of the ~48 MB a full 12 MP frame would need.
 */
export const WORKING_MAX_LONG_SIDE = 2048;

/**
 * Hard pixel cap (64 MP). Beyond this the input is rejected instead of
 * decoded/downscaled, so a hostile file cannot exhaust device memory.
 */
export const HARD_MAX_PIXELS = 64_000_000;

/**
 * Hard per-side cap in pixels. Matches the Go core's `image.MaxDimension`
 * (1 << 14), so anything the SDK would pass along is decodable there.
 */
export const HARD_MAX_SIDE = 16_384;

/**
 * @deprecated Use {@link HARD_MAX_PIXELS}. Kept for source compatibility;
 * this is no longer the acceptance limit, only the DoS guard.
 */
export const MAX_IMAGE_PIXELS = HARD_MAX_PIXELS;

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
 * Rejects inputs beyond the hard DoS caps. Zero dimensions are a separate,
 * more specific error.
 */
function assertWithinHardCaps(kind: string, width: number, height: number): void {
  if (width <= 0 || height <= 0) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: ${kind} has zero dimension ${width}x${height}`,
    );
  }
  if (width > HARD_MAX_SIDE || height > HARD_MAX_SIDE) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: ${kind} ${width}x${height} exceeds the hard side cap of ` +
        `${HARD_MAX_SIDE} px; provide a smaller image`,
    );
  }
  if (width * height > HARD_MAX_PIXELS) {
    throw new KtpUnsupportedInputError(
      `normalizeInput: ${kind} ${width}x${height} exceeds the hard cap of ` +
        `${HARD_MAX_PIXELS} pixels (${HARD_MAX_PIXELS / 1_000_000} MP); ` +
        'downscale the image before recognition',
    );
  }
}

/**
 * Returns the target size for the working frame or null when the source is
 * already small enough. Pure integer math, so the result is deterministic:
 * the longer side is clamped to {@link WORKING_MAX_LONG_SIDE} and the
 * shorter side is rounded proportionally, never below 1 px.
 */
export function workingSize(
  width: number,
  height: number,
): { width: number; height: number } | null {
  const longSide = Math.max(width, height);
  if (longSide <= WORKING_MAX_LONG_SIDE) return null;
  const scale = WORKING_MAX_LONG_SIDE / longSide;
  // Round half-up once, then clamp: the same input always yields the same size.
  const scaledWidth = Math.max(1, Math.round(width * scale));
  const scaledHeight = Math.max(1, Math.round(height * scale));
  // Guard the degenerate rounding case: keep the long side exactly at the cap.
  if (width >= height) {
    return { width: WORKING_MAX_LONG_SIDE, height: Math.min(scaledHeight, WORKING_MAX_LONG_SIDE) };
  }
  return { width: Math.min(scaledWidth, WORKING_MAX_LONG_SIDE), height: WORKING_MAX_LONG_SIDE };
}

function readPixels(source: CanvasImageSource, width: number, height: number): ImageData {
  const canvas = new OffscreenCanvas(width, height);
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new KtpUnsupportedInputError('normalizeInput: OffscreenCanvas has no 2d context');
  }
  try {
    // Drawing an oversized source into the smaller canvas lets the browser
    // resample in GPU-backed memory; the full-size RGBA buffer is never
    // materialized on the main thread.
    ctx.drawImage(source, 0, 0, width, height);
    // A tainted source taints the target, so getImageData throws here.
    return ctx.getImageData(0, 0, width, height);
  } catch (cause) {
    if (cause instanceof KtpUnsupportedInputError) throw cause;
    throw new KtpUnsupportedInputError(
      `normalizeInput: source is not readable (cross-origin tainted?): ${String(cause)}`,
    );
  }
}

/**
 * Reads an HTMLCanvasElement directly through its own 2d context, so a
 * context-less canvas is reported before any OffscreenCanvas allocation and
 * the caller's canvas is never mutated.
 */
function canvasToImageData(canvas: HTMLCanvasElement): ImageData {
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

/**
 * Normalizes any supported image input to ImageData on the main thread.
 * Blobs are decoded with EXIF orientation applied (`from-image`), phones
 * rotate portrait photos only in metadata, and oversized frames are
 * downscaled to the working long side ({@link WORKING_MAX_LONG_SIDE}) while
 * preserving aspect ratio. Inputs beyond the hard caps
 * ({@link HARD_MAX_PIXELS}, {@link HARD_MAX_SIDE}) are rejected with
 * `KtpUnsupportedInputError`, as are zero-size images, non-image and SVG
 * blobs, canvases without a 2d context, and cross-origin-tainted canvases.
 */
export async function normalizeInput(input: KtpImageInput): Promise<ImageData> {
  if (isCanvas(input)) {
    assertWithinHardCaps('canvas', input.width, input.height);
    const target = workingSize(input.width, input.height);
    if (!target) return canvasToImageData(input);
    return readPixels(input, target.width, target.height);
  }
  if (isImageBitmap(input)) {
    assertWithinHardCaps('image', input.width, input.height);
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
      // `from-image` honors EXIF Orientation, so camera JPEGs are not
      // decoded sideways. Unsupported browsers ignore the option. The bitmap
      // remains GPU-backed; no full-resolution RGBA buffer is created.
      bitmap = await createImageBitmap(input, { imageOrientation: 'from-image' });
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
  assertWithinHardCaps('image', bitmap.width, bitmap.height);
  const target = workingSize(bitmap.width, bitmap.height);
  return readPixels(bitmap, target?.width ?? bitmap.width, target?.height ?? bitmap.height);
}
