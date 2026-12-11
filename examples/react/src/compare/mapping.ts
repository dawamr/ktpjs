// Field mapping between our SDK's 14 fields and ktp-kit's result keys.
// ktp-kit (Apache-2.0, pinned 0.4.2, devDependency of this example only)
// returns snake_case keys close to the Indonesian KTP field names. This module
// is the single place where the two vocabularies meet; the compare UI never
// guesses a key.
import type { KtpFieldName } from '@internal/ktp-ocr';

/** Our field name -> ktp-kit result key. One entry per field, no fallbacks. */
export const KTPKIT_FIELD_MAP: Record<KtpFieldName, string> = {
  nik: 'nik',
  nama: 'nama',
  tempatLahir: 'tempat_lahir',
  tanggalLahir: 'tanggal_lahir',
  jenisKelamin: 'jenis_kelamin',
  alamat: 'alamat',
  rtRw: 'rt_rw',
  kelurahan: 'kelurahan_desa',
  kecamatan: 'kecamatan',
  agama: 'agama',
  statusPerkawinan: 'status_perkawinan',
  pekerjaan: 'pekerjaan',
  kewarganegaraan: 'kewarganegaraan',
  berlakuHingga: 'berlaku_hingga',
};

/** ktp-kit keys that fall outside our 14-field scope; shown as "extra". */
export const KTPKIT_EXTRA_FIELDS = [
  'nik_valid',
  'golongan_darah',
  'kabupaten_kota',
  'provinsi',
  'kota_terbit',
  'tanggal_terbit',
  'kode_wilayah',
] as const;

/** A ktp-kit result treated as untrusted data of unknown shape. */
export type KtpKitRaw = Record<string, unknown>;

function asText(value: unknown): string | null {
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  return null;
}

/** All 14 of our fields, filled from the ktp-kit result (null when absent). */
export function mapKtpKitFields(result: KtpKitRaw): Record<KtpFieldName, string | null> {
  const out = {} as Record<KtpFieldName, string | null>;
  for (const [ours, theirs] of Object.entries(KTPKIT_FIELD_MAP)) {
    out[ours as KtpFieldName] = asText(result[theirs]);
  }
  return out;
}

/** ktp-kit-specific keys for the "extra" list, in declaration order. */
export function extraKtpKitFields(
  result: KtpKitRaw,
): Array<{ name: string; value: string | null }> {
  return KTPKIT_EXTRA_FIELDS.filter((name) => name in result).map((name) => ({
    name,
    value: asText(result[name]),
  }));
}

/** ktp-kit's per-field "check this" reasons (perlu_dicek), by our field name. */
export function ktpKitFlags(result: KtpKitRaw): Array<{ field: string; reasons: string[] }> {
  const flags = result.perlu_dicek;
  if (typeof flags !== 'object' || flags === null) return [];
  return Object.entries(flags as Record<string, unknown>).map(([field, reasons]) => ({
    field,
    reasons: Array.isArray(reasons) ? reasons.map((r) => String(r)) : [],
  }));
}
