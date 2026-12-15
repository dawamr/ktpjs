import { vi } from 'vitest';
import type { KtpFieldName, KtpResult } from '../src/types';

/** A minimal contract-valid KtpResult, mirroring the Go FailedResult shape. */
export function makeKtpResult(overrides?: Partial<KtpResult['meta']>): KtpResult {
  const fieldNames: KtpFieldName[] = [
    'nik',
    'nama',
    'tempatLahir',
    'tanggalLahir',
    'jenisKelamin',
    'alamat',
    'rtRw',
    'kelurahan',
    'kecamatan',
    'agama',
    'statusPerkawinan',
    'pekerjaan',
    'kewarganegaraan',
    'berlakuHingga',
  ];
  const fields = {} as KtpResult['fields'];
  for (const name of fieldNames) {
    fields[name] = { value: null, raw: null, confidence: null, status: 'missing', warnings: [] };
  }
  return {
    fields,
    warnings: [{ code: 'PIPELINE_FAILED', message: 'test' }],
    meta: {
      status: 'failed',
      durationMs: 1,
      modelVersion: 'phase3-fake',
      verification: 'unverified',
      ...overrides,
    },
  };
}

export interface FakeImageData {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}

export interface Fake2dCtx {
  drawImageCalls: unknown[];
  getImageDataCalls: number;
  getImageDataError: Error | null;
  drawImage(...args: unknown[]): void;
  getImageData(sx: number, sy: number, sw: number, sh: number): FakeImageData;
}

export interface FakeOffscreenCanvas {
  width: number;
  height: number;
  ctx: Fake2dCtx;
}

interface InstallOptions {
  /** createImageBitmap resolves with an ImageBitmap of this size. */
  bitmapSize?: { width: number; height: number };
  /** createImageBitmap rejects with this error instead. */
  createImageBitmapError?: Error;
  /** OffscreenCanvas getImageData throws this (tainted canvas). */
  getImageDataError?: Error;
}

let imageSeq = 0;

/**
 * jsdom-free image mocks: install OffscreenCanvas, ImageData and
 * createImageBitmap stubs on globalThis. Returns the recorded state.
 */
export function installImageMocks(options: InstallOptions = {}) {
  const created: FakeOffscreenCanvas[] = [];
  const bitmapDraws: unknown[] = [];
  /** Arguments each createImageBitmap call received (source, options?). */
  const bitmapOptions: unknown[] = [];

  class FakeImageDataImpl {
    width: number;
    height: number;
    data: Uint8ClampedArray;
    constructor(width: number, height: number) {
      this.width = width;
      this.height = height;
      this.data = new Uint8ClampedArray(width * height * 4);
    }
  }

  class FakeOffscreenCanvasImpl {
    width: number;
    height: number;
    ctx: Fake2dCtx;
    constructor(width: number, height: number) {
      this.width = width;
      this.height = height;
      this.ctx = {
        drawImageCalls: bitmapDraws,
        getImageDataCalls: 0,
        getImageDataError: options.getImageDataError ?? null,
        drawImage(...args: unknown[]) {
          this.drawImageCalls.push(args);
        },
        getImageData(sx: number, sy: number, sw: number, sh: number): FakeImageData {
          this.getImageDataCalls++;
          if (this.getImageDataError) throw this.getImageDataError;
          return new FakeImageDataImpl(sw - sx, sh - sy);
        },
      };
      created.push(this as unknown as FakeOffscreenCanvas);
    }
    getContext(kind: string): Fake2dCtx | null {
      if (kind !== '2d') return null;
      return this.ctx;
    }
  }

  vi.stubGlobal('ImageData', FakeImageDataImpl);
  vi.stubGlobal('OffscreenCanvas', FakeOffscreenCanvasImpl);
  const closedBitmaps: unknown[] = [];
  vi.stubGlobal('createImageBitmap', (source: unknown, bitmapOptionArg?: unknown) => {
    bitmapOptions.push(bitmapOptionArg);
    if (options.createImageBitmapError) return Promise.reject(options.createImageBitmapError);
    const size = options.bitmapSize ?? { width: 4, height: 3 };
    imageSeq++;
    const bitmap = {
      width: size.width,
      height: size.height,
      close() {
        closedBitmaps.push(bitmap);
      },
      source,
      __id: imageSeq,
    };
    return Promise.resolve(bitmap);
  });

  return { created, bitmapDraws, closedBitmaps, bitmapOptions };
}

export type FakeBitmap = {
  width: number;
  height: number;
  close(): void;
  source: unknown;
  __id: number;
};
