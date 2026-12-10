import { afterEach, describe, expect, it, vi } from 'vitest';
import { KtpInitError, KtpIntegrityError, KtpModelLoadError } from '../src/errors';
import { loadWasm, resolveIntegrityMode } from '../src/wasmLoader';

const WASM_BYTES = new Uint8Array([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]).buffer;

async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

function mockFetch(impl: (url: string) => Promise<Response> | Response) {
  vi.stubGlobal('fetch', vi.fn(impl as typeof fetch));
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('resolveIntegrityMode', () => {
  it('is off by default, strict when a hash is given or strict is requested', () => {
    expect(resolveIntegrityMode(undefined, undefined)).toBe('off');
    expect(resolveIntegrityMode(undefined, 'abc')).toBe('strict');
    expect(resolveIntegrityMode('off', 'abc')).toBe('off');
    expect(resolveIntegrityMode('strict', undefined)).toBe('strict');
  });
});

describe('loadWasm', () => {
  it('fetches ktp-core.wasm and returns the bytes', async () => {
    mockFetch(() => new Response(WASM_BYTES, { status: 200 }));
    const { bytes } = await loadWasm('/wasm/', 'off');
    expect(new Uint8Array(bytes)).toEqual(new Uint8Array(WASM_BYTES));
  });

  it('throws KtpModelLoadError on a failed fetch', async () => {
    mockFetch(() => new Response('nope', { status: 404 }));
    await expect(loadWasm('/wasm/', 'off')).rejects.toBeInstanceOf(KtpModelLoadError);
  });

  it('throws KtpModelLoadError when fetch rejects', async () => {
    mockFetch(() => Promise.reject(new Error('offline')));
    await expect(loadWasm('/wasm/', 'off')).rejects.toBeInstanceOf(KtpModelLoadError);
  });

  it('passes strict mode when the SHA-256 matches', async () => {
    mockFetch(() => new Response(WASM_BYTES, { status: 200 }));
    const sha256 = await sha256Hex(WASM_BYTES);
    await expect(loadWasm('/wasm/', 'strict', sha256)).resolves.toBeDefined();
  });

  it('fails closed with KtpIntegrityError on a SHA-256 mismatch', async () => {
    mockFetch(() => new Response(WASM_BYTES, { status: 200 }));
    const wrong = 'f'.repeat(64);
    await expect(loadWasm('/wasm/', 'strict', wrong)).rejects.toBeInstanceOf(KtpIntegrityError);
  });

  it('skips the integrity check in off mode even with a wrong hash', async () => {
    mockFetch(() => new Response(WASM_BYTES, { status: 200 }));
    await expect(loadWasm('/wasm/', 'off', 'f'.repeat(64))).resolves.toBeDefined();
  });

  it('throws KtpInitError when strict mode has no expected hash', async () => {
    mockFetch(() => new Response(WASM_BYTES, { status: 200 }));
    await expect(loadWasm('/wasm/', 'strict')).rejects.toBeInstanceOf(KtpInitError);
  });
});
