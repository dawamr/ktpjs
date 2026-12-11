import type { FieldResult, KtpResult } from '@internal/ktp-ocr';
import { describe, expect, it } from 'vitest';
import {
  buildReviewedJson,
  confidencePercent,
  describeError,
  FIELD_NAMES,
  roundMs,
} from './format';

const field = (over: Partial<FieldResult> = {}): FieldResult => ({
  value: 'X',
  raw: ' X',
  confidence: 0.9,
  status: 'ok',
  warnings: [],
  ...over,
});

const result = (over: Partial<KtpResult> = {}): KtpResult =>
  ({
    fields: Object.fromEntries(FIELD_NAMES.map((n) => [n, field()])) as KtpResult['fields'],
    warnings: [],
    meta: {
      status: 'complete',
      durationMs: 123,
      modelVersion: 'pp-ocrv6-small-spike',
      verification: 'unverified',
    },
    ...over,
  }) as KtpResult;

describe('confidencePercent', () => {
  it('formats 0..1 as a percent with one decimal', () => {
    expect(confidencePercent(0.9873)).toBe('98.7%');
    expect(confidencePercent(0)).toBe('0.0%');
    expect(confidencePercent(1)).toBe('100.0%');
  });
  it('returns n/a for null and undefined', () => {
    expect(confidencePercent(null)).toBe('n/a');
    expect(confidencePercent(undefined)).toBe('n/a');
  });
});

describe('buildReviewedJson', () => {
  it('uses the edited value when present and keeps raw/confidence/status', () => {
    const r = result({
      fields: {
        ...result().fields,
        nik: field({ value: '331234', raw: ' 3312J4' }),
        nama: field({ value: null, raw: null, confidence: null, status: 'missing' }),
      },
    });
    const parsed = JSON.parse(buildReviewedJson(r, { nik: '3312345678901234' }));
    const nik = parsed.fields.find((f: { field: string }) => f.field === 'nik');
    expect(nik.value).toBe('3312345678901234');
    expect(nik.raw).toBe(' 3312J4');
    expect(nik.status).toBe('ok');
    const nama = parsed.fields.find((f: { field: string }) => f.field === 'nama');
    expect(nama.value).toBeNull();
    expect(parsed.document.verification).toBe('unverified');
    expect(parsed.review.output).toBe('unverified-ocr');
  });

  it('carries warnings into the payload', () => {
    const r = result({
      warnings: [
        { code: 'NIK_BIRTHDATE_MISMATCH', message: 'NIK birthdate differs from tanggalLahir' },
      ],
    });
    const parsed = JSON.parse(buildReviewedJson(r, {}));
    expect(parsed.document.warnings[0].code).toBe('NIK_BIRTHDATE_MISMATCH');
  });
});

describe('roundMs', () => {
  it('rounds to whole milliseconds', () => {
    expect(roundMs(123.4)).toBe(123);
    expect(roundMs(123.5)).toBe(124);
    expect(roundMs(0)).toBe(0);
  });
  it('returns null for null and undefined', () => {
    expect(roundMs(null)).toBeNull();
    expect(roundMs(undefined)).toBeNull();
  });
});

describe('describeError', () => {
  it('keeps the error class name and message', () => {
    const e = new TypeError('bad input');
    expect(describeError(e)).toBe('TypeError: bad input');
  });
  it('handles non-Error values', () => {
    expect(describeError('boom')).toBe('boom');
  });
});
