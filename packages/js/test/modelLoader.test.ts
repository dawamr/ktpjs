import { afterEach, describe, expect, it, vi } from 'vitest';
import { KtpInitError, KtpIntegrityError, KtpModelLoadError } from '../src/errors';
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

  it('fails closed with a secure-context KtpInitError when crypto.subtle is absent', async () => {
    okFetch();
    vi.stubGlobal('crypto', {} as typeof crypto);
    const err = await loadModel(
      '/models/',
      'detection',
      { file: 'det.onnx', sha256: 'a'.repeat(64) },
      'strict',
    ).then(
      () => {
        throw new Error('expected rejection');
      },
      (cause: Error) => cause,
    );
    expect(err).toBeInstanceOf(KtpInitError);
    expect(err.message).toContain('secure context');
    expect(err.message).toContain('HTTPS');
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

  describe('asset errors', () => {
    const URL_ = '/ktp-go/detection/PP-OCRv6_det_small.onnx';
    const HINT = 'npx ktp-go assets';

    async function loadError(response: Response): Promise<Error> {
      mockFetch(() => response);
      return loadModel('/ktp-go/', 'detection', { file: 'PP-OCRv6_det_small.onnx' }, 'strict').then(
        () => {
          throw new Error('expected rejection');
        },
        (cause: Error) => cause,
      );
    }

    it('404 message includes the url, status, and the actionable hint', async () => {
      const err = await loadError(new Response('nope', { status: 404, statusText: 'Not Found' }));
      expect(err).toBeInstanceOf(KtpModelLoadError);
      expect(err.message).toContain(URL_);
      expect(err.message).toContain('404');
      expect(err.message).toContain(HINT);
      expect(err.message).toContain('base');
    });

    it('non-OK 500 message includes the url, status, and the actionable hint', async () => {
      const err = await loadError(
        new Response('boom', { status: 500, statusText: 'Internal Server Error' }),
      );
      expect(err).toBeInstanceOf(KtpModelLoadError);
      expect(err.message).toContain(URL_);
      expect(err.message).toContain('500');
      expect(err.message).toContain(HINT);
    });

    it('200 with a text/html content-type reports HTML, the url, and the hint', async () => {
      const err = await loadError(
        new Response('<html><body>404 page</body></html>', {
          status: 200,
          headers: { 'content-type': 'text/html' },
        }),
      );
      expect(err).toBeInstanceOf(KtpModelLoadError);
      expect(err.message).toContain(URL_);
      expect(err.message).toContain('HTML');
      expect(err.message).toContain(HINT);
      expect(err.message).toContain('base');
    });

    it('200 with an HTML body and no content-type reports HTML, the url, and the hint', async () => {
      const err = await loadError(
        new Response('  \n <!DOCTYPE html><html></html>', { status: 200 }),
      );
      expect(err).toBeInstanceOf(KtpModelLoadError);
      expect(err.message).toContain(URL_);
      expect(err.message).toContain('HTML');
      expect(err.message).toContain(HINT);
    });

    it('200 with an HTML body still reports the status when present', async () => {
      const err = await loadError(
        new Response('<html></html>', { status: 200, headers: { 'content-type': 'text/html' } }),
      );
      expect(err.message).toContain('200');
    });
  });
});
