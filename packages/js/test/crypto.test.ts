import { afterEach, describe, expect, it, vi } from 'vitest';
import { SECURE_CONTEXT_HINT, sha256Hex } from '../src/crypto';
import { KtpInitError } from '../src/errors';

const BYTES = new Uint8Array([0x6b, 0x74, 0x70, 0x2d, 0x67, 0x6f]).buffer;

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('sha256Hex', () => {
  it('computes the SHA-256 hex digest when crypto.subtle exists', async () => {
    // jsdom/node exposes crypto.subtle; just assert a stable hex digest.
    const hex = await sha256Hex(BYTES);
    expect(hex).toMatch(/^[0-9a-f]{64}$/);
  });

  it('throws a KtpInitError with the secure-context hint when crypto.subtle is missing', async () => {
    vi.stubGlobal('crypto', {} as typeof crypto);
    const err = await sha256Hex(BYTES).then(
      () => {
        throw new Error('expected rejection');
      },
      (cause: Error) => cause,
    );
    expect(err).toBeInstanceOf(KtpInitError);
    expect(err.message).toContain('secure context');
    expect(err.message).toContain(SECURE_CONTEXT_HINT);
    expect(err.message).toContain("integrity: 'off'");
  });

  it('throws when crypto itself is missing', async () => {
    vi.stubGlobal('crypto', undefined as unknown as typeof crypto);
    await expect(sha256Hex(BYTES)).rejects.toBeInstanceOf(KtpInitError);
  });
});
