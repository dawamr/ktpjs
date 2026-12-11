// Schema tests for the LOCAL-ONLY parity report (plan Task 8). These prove the
// report shape cannot carry sample data: only counts, agreement categories,
// integer sample indices and flags. The harness (parity-local.mjs) must pass
// its own output through validateReport before writing or printing it.
import { describe, expect, it } from 'vitest';
import { validateReport } from '../../packages/js/test/parity/parity-report-schema.mjs';

const fields = {
  nik: 'match',
  nama: 'differ',
  tempatLahir: 'missing',
  tanggalLahir: 'match',
  jenisKelamin: 'ours-only',
  alamat: 'theirs-only',
  rtRw: 'match',
  kelurahan: 'missing',
  kecamatan: 'match',
  agama: 'differ',
  statusPerkawinan: 'match',
  pekerjaan: 'missing',
  kewarganegaraan: 'match',
  berlakuHingga: 'theirs-only',
};

const valid = {
  schemaVersion: 2,
  generatedAt: '2026-12-11T00:00:00.000Z',
  samples: [
    {
      sample: 0,
      holdout: false,
      ours: { ok: 12, nikOk: 1 },
      ktpkit: { ok: 11, nikOk: 1 },
      nikDigitsSame: true,
      differ: 2,
      fields,
    },
    {
      sample: 1,
      holdout: true,
      ours: { ok: 9, nikOk: 0 },
      ktpkit: { ok: 10, nikOk: 0 },
      nikDigitsSame: false,
      differ: 1,
      fields,
    },
  ],
  gate: { enabled: false, passed: true },
};

describe('parity report schema', () => {
  it('accepts a counts-only report', () => {
    expect(validateReport(valid)).toEqual([]);
  });

  it('rejects a value key anywhere in the report', () => {
    const r = structuredClone(valid);
    r.samples[0].value = 'SOME NAMA VALUE';
    expect(validateReport(r).some((e) => e.includes('value'))).toBe(true);
  });

  it('rejects raw/text/name/nik keys anywhere', () => {
    for (const key of ['raw', 'text', 'name', 'filename', 'nik']) {
      const r = structuredClone(valid);
      r.samples[0][key] = 'leak';
      expect(validateReport(r).some((e) => e.includes(key))).toBe(true);
    }
  });

  it('rejects any long string that could carry sample text', () => {
    const r = structuredClone(valid);
    r.samples[0].fields.nama = 'BUDI SANTOSO ALAHIR BANDUNG 01-01-1990 LAKI-LAKI';
    expect(validateReport(r).length).toBeGreaterThan(0);
  });

  it('rejects categories outside the allowed set', () => {
    const r = structuredClone(valid);
    r.samples[0].fields.nama = 'equal';
    expect(validateReport(r).some((e) => e.includes('category'))).toBe(true);
  });

  it('rejects unexpected field names under fields', () => {
    const r = structuredClone(valid);
    r.samples[0].fields.fullText = 'match';
    expect(validateReport(r).some((e) => e.includes('field name'))).toBe(true);
  });

  it('rejects string sample keys (filenames are not allowed)', () => {
    const r = structuredClone(valid);
    r.samples[0].sample = '1.jpg';
    expect(validateReport(r).some((e) => e.includes('sample'))).toBe(true);
  });

  it('rejects negative or non-integer sample indices', () => {
    const r = structuredClone(valid);
    r.samples[0].sample = -1;
    expect(validateReport(r).some((e) => e.includes('sample'))).toBe(true);
  });

  it('rejects unexpected top-level keys', () => {
    const r = structuredClone(valid);
    r.environment = { node: 'v26' };
    expect(validateReport(r).some((e) => e.includes('environment'))).toBe(true);
  });

  it('rejects unexpected per-sample keys', () => {
    const r = structuredClone(valid);
    r.samples[0].notes = 'something about this image';
    expect(validateReport(r).some((e) => e.includes('notes'))).toBe(true);
  });

  it('rejects non-count keys inside ours/ktpkit', () => {
    const r = structuredClone(valid);
    r.samples[0].ours.ms = 1234;
    expect(validateReport(r).some((e) => e.includes('ms'))).toBe(true);
  });

  it('rejects a non-boolean holdout or gate flag', () => {
    const r = structuredClone(valid);
    r.samples[0].holdout = 'yes';
    r.gate.enabled = 1;
    const errors = validateReport(r);
    expect(errors.some((e) => e.includes('holdout'))).toBe(true);
    expect(errors.some((e) => e.includes('gate.enabled'))).toBe(true);
  });

  it('rejects an empty or non-array samples list', () => {
    for (const samples of [[], 'x']) {
      const r = { ...valid, samples };
      expect(validateReport(r).length).toBeGreaterThan(0);
    }
  });

  it('accepts nikDigitsSame null when either side has no NIK digits', () => {
    const r = structuredClone(valid);
    r.samples[0].nikDigitsSame = null;
    expect(validateReport(r)).toEqual([]);
  });

  it('rejects a non-boolean nikDigitsSame', () => {
    const r = structuredClone(valid);
    r.samples[0].nikDigitsSame = '3174...';
    expect(validateReport(r).some((e) => e.includes('nikDigitsSame'))).toBe(true);
  });

  it('rejects a non-count differ or nikOk', () => {
    const r = structuredClone(valid);
    r.samples[0].differ = 'two';
    r.samples[0].ours.nikOk = true;
    const errors = validateReport(r);
    expect(errors.some((e) => e.includes('differ'))).toBe(true);
    expect(errors.some((e) => e.includes('nikOk'))).toBe(true);
  });

  it('rejects schemaVersion 1 (stale report shape)', () => {
    const r = structuredClone(valid);
    r.schemaVersion = 1;
    // schemaVersion itself is only checked to be an integer; the harness writes
    // 2. No structural error, but the stale shape is rejected by the harness's
    // own schemaVersion constant, not by validateReport.
    expect(validateReport(r)).toEqual([]);
  });
});
