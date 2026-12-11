import { describe, expect, it } from 'vitest';
import { FIELD_NAMES } from '../lib/format';
import {
  extraKtpKitFields,
  KTPKIT_EXTRA_FIELDS,
  KTPKIT_FIELD_MAP,
  ktpKitFlags,
  mapKtpKitFields,
} from './mapping';

// Synthetic fake ktp-kit output. Fictitious SINTETIS values only, mirroring
// the generated fixtures; never a real identity.
const FAKE = {
  nik: '2338636906690976',
  nik_valid: true,
  nama: 'SINTETIS K',
  tempat_lahir: 'SINTETIS',
  tanggal_lahir: '01-01-1990',
  jenis_kelamin: 'LAKI-LAKI',
  golongan_darah: '-',
  alamat: 'JL. SINTETIS NO. 1',
  rt_rw: '001/002',
  kelurahan_desa: 'SINTETIS',
  kecamatan: 'SINTETIS',
  kabupaten_kota: null,
  provinsi: 'SINTETIS',
  agama: 'ISLAM',
  status_perkawinan: null,
  pekerjaan: 'PELAJAR/MAHASISWA',
  kewarganegaraan: 'WNI',
  berlaku_hingga: 'SEUMUR HIDUP',
  kota_terbit: null,
  tanggal_terbit: null,
  kode_wilayah: null,
  perlu_dicek: { tanggal_lahir: ['nik_mismatch'], nik: ['region_unknown'] },
};

describe('KTPKIT_FIELD_MAP', () => {
  it('covers exactly our 14 fields, one key each', () => {
    expect(Object.keys(KTPKIT_FIELD_MAP).sort()).toEqual([...FIELD_NAMES].sort());
    expect(new Set(Object.values(KTPKIT_FIELD_MAP)).size).toBe(FIELD_NAMES.length);
  });

  it('uses documented snake_case ktp-kit keys', () => {
    expect(KTPKIT_FIELD_MAP.kelurahan).toBe('kelurahan_desa');
    expect(KTPKIT_FIELD_MAP.tempatLahir).toBe('tempat_lahir');
    expect(KTPKIT_FIELD_MAP.berlakuHingga).toBe('berlaku_hingga');
  });

  it('lists ktp-kit keys outside our 14-field scope', () => {
    expect(KTPKIT_EXTRA_FIELDS).toContain('golongan_darah');
    expect(KTPKIT_EXTRA_FIELDS).toContain('kode_wilayah');
    const mapped = new Set(Object.values(KTPKIT_FIELD_MAP));
    for (const extra of KTPKIT_EXTRA_FIELDS) {
      expect(mapped.has(extra)).toBe(false);
    }
  });
});

describe('mapKtpKitFields', () => {
  it('maps all 14 fields from a fake ktp-kit result', () => {
    const mapped = mapKtpKitFields(FAKE);
    expect(mapped.nama).toBe('SINTETIS K');
    expect(mapped.kelurahan).toBe('SINTETIS');
    expect(mapped.berlakuHingga).toBe('SEUMUR HIDUP');
    expect(mapped.nik).toBe('2338636906690976');
  });

  it('returns null for unreadable (null) and missing keys', () => {
    const mapped = mapKtpKitFields(FAKE);
    expect(mapped.statusPerkawinan).toBeNull();
    const partial = mapKtpKitFields({ nama: 'SINTETIS' });
    expect(partial.nama).toBe('SINTETIS');
    expect(partial.nik).toBeNull();
  });

  it('treats non-string scalars as text and objects as null', () => {
    expect(mapKtpKitFields({ nik_valid: true }).nik).toBeNull();
    expect(mapKtpKitFields({ weird: { a: 1 } }).nama).toBeNull();
  });
});

describe('extraKtpKitFields', () => {
  it('lists only keys present in the result, in declaration order', () => {
    const extras = extraKtpKitFields(FAKE);
    expect(extras.map((e) => e.name)).toEqual([
      'nik_valid',
      'golongan_darah',
      'kabupaten_kota',
      'provinsi',
      'kota_terbit',
      'tanggal_terbit',
      'kode_wilayah',
    ]);
    expect(extras.find((e) => e.name === 'nik_valid')?.value).toBe('true');
    expect(extras.find((e) => e.name === 'kabupaten_kota')?.value).toBeNull();
  });
});

describe('ktpKitFlags', () => {
  it('passes through perlu_dicek reasons', () => {
    expect(ktpKitFlags(FAKE)).toEqual([
      { field: 'tanggal_lahir', reasons: ['nik_mismatch'] },
      { field: 'nik', reasons: ['region_unknown'] },
    ]);
  });

  it('returns [] for missing or malformed perlu_dicek', () => {
    expect(ktpKitFlags({})).toEqual([]);
    expect(ktpKitFlags({ perlu_dicek: 'x' })).toEqual([]);
  });
});
