import { afterEach, describe, expect, it, vi } from 'vitest';
import { KtpInitError, KtpIntegrityError } from '../src/errors';
import { loadModel } from '../src/modelLoader';

const MODEL_BYTES = new Uint8Array([0x01, 0x02, 0x03, 0x04, 0x05]).buffer;

async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

function mockFetch(impl: (url: string) => Promise<Response> | Response) {
  vi.stubGlobal('fetch', vi.fn(impl as typeof fetch));
}

function okFetch() {
  mockFetch((url) => {
    if (!url.startsWith('/models/') || !url.endsWith('.onnx')) {
      throw new Error(`unexpected url: ${url}`);
    }
    return new Response(MODEL_BYTES, { status: 200 });
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('loadModel', () => {
  it('fetches basePath + kind + file with redirect error', async () => {
    okFetch();
    const seen: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(((url: string, init?: RequestInit) => {
        seen.push(url);
        expect(init?.redirect).toBe('error');
        return new Response(MODEL_BYTES, { status: 200 });
      }) as unknown as typeof fetch),
    );
    const bytes = await loadModel(
      '/models/',
      'detection',
      {
        file: 'PP-OCRv6_det_small.onnx',
        sha256: await sha256Hex(MODEL_BYTES),
      },
      'strict',
    );
    expect(seen).toEqual(['/models/detection/PP-OCRv6_det_small.onnx']);
    expect(new Uint8Array(bytes)).toEqual(new Uint8Array(MODEL_BYTES));
  });

  it('throws KtpModelLoadError on a failed fetch', async () => {
    mockFetch(() => new Response('nope', { status: 404 }));
    await expect(
      loadModel('/models/', 'recognition', { file: 'rec.onnx', sha256: 'a'.repeat(64) }, 'strict'),
    ).rejects.toMatchObject({ code: 'MODEL_LOAD' });
  });

  it('fails closed with KtpInitError in strict mode without a hash', async () => {
    okFetch();
    await expect(
      loadModel('/models/', 'detection', { file: 'det.onnx', sha256: '' }, 'strict'),
    ).rejects.toBeInstanceOf(KtpInitError);
  });

  it('fails closed with KtpIntegrityError on a hash mismatch', async () => {
    okFetch();
    await expect(
      loadModel('/models/', 'detection', { file: 'det.onnx', sha256: 'f'.repeat(64) }, 'strict'),
    ).rejects.toBeInstanceOf(KtpIntegrityError);
  });

  it('passes strict mode when the SHA-256 matches', async () => {
    okFetch();
    await expect(
      loadModel(
        '/models/',
        'detection',
        { file: 'det.onnx', sha256: await sha256Hex(MODEL_BYTES) },
        'strict',
      ),
    ).resolves.toBeDefined();
  });

  it('skips the integrity check in off mode even with a wrong hash', async () => {
    okFetch();
    await expect(
      loadModel('/models/', 'detection', { file: 'det.onnx', sha256: 'f'.repeat(64) }, 'off'),
    ).resolves.toBeDefined();
  });

  it.each([
    '../det.onnx',
    'a/../det.onnx',
    'sub/dir/det.onnx',
    '..\\det.onnx',
    'sub\\det.onnx',
    '/etc/passwd',
    'C:\\det.onnx',
  ])('rejects spec.file with path traversal %j before any fetch', async (file) => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock as unknown as typeof fetch);
    await expect(
      loadModel('/models/', 'detection', { file, sha256: 'a'.repeat(64) }, 'off'),
    ).rejects.toMatchObject({ code: 'MODEL_LOAD' });
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
