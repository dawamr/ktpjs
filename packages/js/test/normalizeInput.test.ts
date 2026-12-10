import { afterEach, describe, expect, it, vi } from 'vitest';
import { normalizeInput } from '../src/normalizeInput';
import { type Fake2dCtx, installImageMocks } from './helpers';

afterEach(() => {
  vi.unstubAllGlobals();
});

/** Minimal HTMLCanvasElement stand-in: no jsdom needed. */
function makeCanvas(
  width: number,
  height: number,
  opts: { ctx?: Fake2dCtx | undefined } = {},
): HTMLCanvasElement {
  return {
    width,
    height,
    getContext(kind: string) {
      if (kind !== '2d') return null;
      if (opts.ctx) return opts.ctx;
      const Offscreen = (globalThis as Record<string, unknown>).OffscreenCanvas as new (
        w: number,
        h: number,
      ) => { ctx: Fake2dCtx };
      return new Offscreen(width, height).ctx;
    },
  } as unknown as HTMLCanvasElement;
}

describe('normalizeInput', () => {
  it('normalizes a Blob via createImageBitmap and OffscreenCanvas', async () => {
    const { created, bitmapDraws } = installImageMocks();
    const blob = new Blob(['x'], { type: 'image/png' });
    const imageData = await normalizeInput(blob);
    expect(imageData.width).toBe(4);
    expect(imageData.height).toBe(3);
    expect(bitmapDraws).toHaveLength(1);
    expect(created).toHaveLength(1);
  });

  it('normalizes an ImageBitmap input', async () => {
    const { bitmapDraws } = installImageMocks();
    const bitmap = { width: 8, height: 2, close() {} } as unknown as ImageBitmap;
    const imageData = await normalizeInput(bitmap);
    expect(imageData.width).toBe(8);
    expect(imageData.height).toBe(2);
    expect(bitmapDraws).toHaveLength(1);
  });

  it('reads an HTMLCanvasElement directly', async () => {
    installImageMocks();
    const imageData = await normalizeInput(makeCanvas(300, 150));
    expect(imageData.width).toBe(300);
    expect(imageData.height).toBe(150);
  });

  it('rejects a zero-size ImageBitmap', async () => {
    installImageMocks({ bitmapSize: { width: 0, height: 0 } });
    await expect(normalizeInput(new Blob(['x']))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
      code: 'UNSUPPORTED_INPUT',
    });
  });

  it('rejects a zero-size canvas', async () => {
    installImageMocks();
    await expect(normalizeInput(makeCanvas(0, 0))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
  });

  it('rejects a non-image Blob', async () => {
    installImageMocks({ createImageBitmapError: new Error('not an image') });
    await expect(normalizeInput(new Blob(['x'], { type: 'text/plain' }))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
  });

  it('rejects an SVG Blob', async () => {
    installImageMocks();
    const svg = new Blob(['<svg/>'], { type: 'image/svg+xml' });
    await expect(normalizeInput(svg)).rejects.toMatchObject({ name: 'KtpUnsupportedInputError' });
  });

  it('closes the created ImageBitmap after normalization', async () => {
    const { closedBitmaps } = installImageMocks();
    await normalizeInput(new Blob(['x'], { type: 'image/png' }));
    expect(closedBitmaps).toHaveLength(1);
  });

  it('closes the created ImageBitmap even when normalization throws', async () => {
    const { closedBitmaps } = installImageMocks({ bitmapSize: { width: 0, height: 0 } });
    await expect(normalizeInput(new Blob(['x']))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
    expect(closedBitmaps).toHaveLength(1);
  });

  it('rejects an image above MAX_IMAGE_PIXELS', async () => {
    installImageMocks({ bitmapSize: { width: 4000, height: 4000 } });
    await expect(normalizeInput(new Blob(['x'], { type: 'image/png' }))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
      code: 'UNSUPPORTED_INPUT',
    });
  });

  it('rejects an SVG Blob with a misleading MIME type via content sniff', async () => {
    installImageMocks();
    const svg = new Blob(['<svg xmlns="http://www.w3.org/2000/svg"></svg>'], { type: '' });
    await expect(normalizeInput(svg)).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
  });

  it('rejects an SVG File by extension even with an empty MIME type', async () => {
    installImageMocks();
    const svg = new File(['plain'], 'scan.svg', { type: '' });
    await expect(normalizeInput(svg)).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
  });

  it('rejects a canvas above MAX_IMAGE_PIXELS', async () => {
    installImageMocks();
    await expect(normalizeInput(makeCanvas(4000, 4000))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
      code: 'UNSUPPORTED_INPUT',
    });
  });

  it('rejects a cross-origin-tainted canvas', async () => {
    installImageMocks({ getImageDataError: new Error('SecurityError: tainted canvas') });
    await expect(normalizeInput(makeCanvas(10, 10))).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
      code: 'UNSUPPORTED_INPUT',
    });
  });

  it('rejects a canvas with no 2d context', async () => {
    installImageMocks();
    const canvas = makeCanvas(10, 10, { ctx: undefined });
    (canvas as unknown as Record<string, unknown>).getContext = () => null;
    await expect(normalizeInput(canvas)).rejects.toMatchObject({
      name: 'KtpUnsupportedInputError',
    });
  });
});
