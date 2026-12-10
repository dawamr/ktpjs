import { describe, expect, it } from 'vitest';
import {
  KtpDisposedError,
  KtpInitError,
  KtpIntegrityError,
  KtpModelLoadError,
  KtpOcrError,
  KtpRecognitionError,
  KtpUnsupportedInputError,
} from '../src/errors';

const CASES: ReadonlyArray<[new (message: string, options?: ErrorOptions) => KtpOcrError, string]> =
  [
    [KtpInitError, 'INIT'],
    [KtpModelLoadError, 'MODEL_LOAD'],
    [KtpIntegrityError, 'INTEGRITY'],
    [KtpUnsupportedInputError, 'UNSUPPORTED_INPUT'],
    [KtpRecognitionError, 'RECOGNITION'],
    [KtpDisposedError, 'DISPOSED'],
  ];

describe('error classes', () => {
  it.each(CASES)('%j extends KtpOcrError with a stable code', (cls, code) => {
    const err = new cls('boom');
    expect(err).toBeInstanceOf(KtpOcrError);
    expect(err).toBeInstanceOf(Error);
    expect(err.code).toBe(code);
    expect(err.message).toBe('boom');
    expect(err.name).toBe(cls.name);
  });

  it('preserves cause', () => {
    const cause = new Error('root');
    const err = new KtpModelLoadError('boom', { cause });
    expect(err.cause).toBe(cause);
  });

  it('base class carries a code too', () => {
    const err = new KtpOcrError('boom', 'NOT_IMPLEMENTED');
    expect(err.code).toBe('NOT_IMPLEMENTED');
    expect(err).toBeInstanceOf(KtpOcrError);
  });
});
