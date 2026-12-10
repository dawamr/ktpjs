import { describe, expect, it } from 'vitest';

const EXPECTED_EXPORTS = [
  'createKtpOCR',
  'KtpOcrError',
  'KtpInitError',
  'KtpModelLoadError',
  'KtpIntegrityError',
  'KtpUnsupportedInputError',
  'KtpRecognitionError',
  'KtpDisposedError',
  'WARNING_CODES',
];

describe('module export surface', () => {
  it('exports exactly the expected runtime names', async () => {
    const ns = (await import('../src/index')) as Record<string, unknown>;
    expect(Object.keys(ns).sort()).toEqual([...EXPECTED_EXPORTS].sort());
  });

  it('has no verdict-shaped export names', async () => {
    const ns = (await import('../src/index')) as Record<string, unknown>;
    const banned = /verif|approve|reject|decision/i;
    for (const name of Object.keys(ns)) {
      expect(name).not.toMatch(banned);
    }
  });
});
