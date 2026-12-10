import { describe, expect, expectTypeOf, it } from 'vitest';
import failedResultJson from '../../../tests/contract/failed-result.json';
import warningCodesJson from '../../../tests/contract/warning-codes.json';
import type { FieldResult, KtpFieldName, KtpResult } from '../src/types';
import { WARNING_CODES } from '../src/warnings';

// Canonical field order, spec §6. Kept local: the runtime export surface is
// deliberately frozen (api-surface.test.ts) and this list is not part of it.
const KTP_FIELD_NAMES = [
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
] as const satisfies readonly KtpFieldName[];

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

// Runtime shape check so a drifted Go fixture fails loudly in the test run,
// not just at compile time. Narrow to KtpResult for the typed assertions.
function assertKtpResult(value: unknown): asserts value is KtpResult {
  if (!isRecord(value)) throw new Error('fixture is not an object');
  if (!isRecord(value.fields)) throw new Error('fields is not an object');
  if (!Array.isArray(value.warnings)) throw new Error('warnings is not an array');
  if (!isRecord(value.meta)) throw new Error('meta is not an object');
  for (const name of KTP_FIELD_NAMES) {
    const field = value.fields[name];
    if (!isRecord(field)) throw new Error(`field ${name} missing`);
    const f = field as unknown as Record<keyof FieldResult, unknown>;
    if (
      !('value' in f) ||
      !('raw' in f) ||
      !('confidence' in f) ||
      !('status' in f) ||
      !('warnings' in f)
    ) {
      throw new Error(`field ${name} missing keys`);
    }
    if (!Array.isArray(f.warnings)) throw new Error(`field ${name} warnings not an array`);
  }
}

describe('Go fixture satisfies KtpResult', () => {
  it('failed-result.json has the full contract shape', () => {
    const fixture: unknown = failedResultJson;
    assertKtpResult(fixture);
    const result: KtpResult = fixture;
    expectTypeOf(result).toEqualTypeOf<KtpResult>();

    expect(Object.keys(result.fields).sort()).toEqual([...KTP_FIELD_NAMES].sort());
    for (const name of KTP_FIELD_NAMES) {
      const field = result.fields[name];
      expect(field.value).toBeNull();
      expect(field.raw).toBeNull();
      expect(field.confidence).toBeNull();
      expect(field.status).toBe('missing');
      expect(field.warnings).toEqual([]);
    }

    expect(result.warnings).toEqual([
      { code: 'NO_DOCUMENT_FOUND', message: 'No document detected in the submitted image.' },
    ]);
    expect(result.meta).toEqual({
      status: 'failed',
      durationMs: 0,
      modelVersion: 'unknown',
      verification: 'unverified',
    });
  });
});

describe('WARNING_CODES', () => {
  it('matches the Go fixture exactly, in order', () => {
    expect([...WARNING_CODES]).toEqual(warningCodesJson);
  });

  it('is a readonly string list', () => {
    expectTypeOf(WARNING_CODES).toMatchTypeOf<readonly string[]>();
  });
});
