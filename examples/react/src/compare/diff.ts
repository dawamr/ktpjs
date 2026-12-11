// Agreement comparison for display only. No ground truth exists in this app,
// so a "match" only means both engines printed the same text after the stated
// normalization; it is never a verdict on either value.
import type { KtpFieldName } from '@internal/ktp-ocr';

/** Shown on the page next to the table; keep in sync with the implementation. */
export const COMPARE_NORMALIZATION = 'trim + uppercase, for display only';

export type Agreement = 'match' | 'differ' | 'ours-missing' | 'theirs-missing' | 'both-missing';

export interface CompareRow {
  field: KtpFieldName;
  ours: string | null;
  theirs: string | null;
  agreement: Agreement;
}

/** Display normalization: strip surrounding whitespace, compare case-insensitively. */
export function normalizeForCompare(value: string | null | undefined): string {
  return (value ?? '').trim().toUpperCase();
}

/** One field verdict. Missing on both sides is not an agreement. */
export function compareField(ours: string | null, theirs: string | null): Agreement {
  const a = normalizeForCompare(ours);
  const b = normalizeForCompare(theirs);
  if (a === '' && b === '') return 'both-missing';
  if (a === '') return 'ours-missing';
  if (b === '') return 'theirs-missing';
  return a === b ? 'match' : 'differ';
}

/** Rows for the compare table, in the given field order. */
export function compareRows(
  fields: readonly KtpFieldName[],
  ours: Partial<Record<KtpFieldName, string | null>>,
  theirs: Partial<Record<KtpFieldName, string | null>>,
): CompareRow[] {
  return fields.map((field) => {
    const a = ours[field] ?? null;
    const b = theirs[field] ?? null;
    return { field, ours: a, theirs: b, agreement: compareField(a, b) };
  });
}
