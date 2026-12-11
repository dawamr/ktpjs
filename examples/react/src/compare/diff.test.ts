import { describe, expect, it } from 'vitest';
import { COMPARE_NORMALIZATION, compareField, compareRows, normalizeForCompare } from './diff';

describe('normalizeForCompare', () => {
  it('trims and uppercases', () => {
    expect(normalizeForCompare('  Sintetis  ')).toBe('SINTETIS');
    expect(normalizeForCompare(null)).toBe('');
    expect(normalizeForCompare(undefined)).toBe('');
  });
});

describe('compareField', () => {
  it('matches after normalization only', () => {
    expect(compareField(' Sintetis ', 'SINTETIS')).toBe('match');
  });

  it('marks a real difference', () => {
    expect(compareField('SINTETIS A', 'SINTETIS B')).toBe('differ');
  });

  it('marks one-sided and double-sided missing separately', () => {
    expect(compareField(null, 'SINTETIS')).toBe('ours-missing');
    expect(compareField('SINTETIS', null)).toBe('theirs-missing');
    expect(compareField(null, null)).toBe('both-missing');
  });
});

describe('compareRows', () => {
  it('builds one row per field in order', () => {
    const rows = compareRows(['nik', 'nama'], { nik: '123', nama: 'X' }, { nik: '123' });
    expect(rows.map((r) => r.field)).toEqual(['nik', 'nama']);
    expect(rows[0].agreement).toBe('match');
    expect(rows[1].agreement).toBe('theirs-missing');
  });

  it('does not count both-missing as agreement', () => {
    const rows = compareRows(['nik'], {}, {});
    expect(rows[0].agreement).toBe('both-missing');
  });

  it('states the normalization string used on the page', () => {
    expect(COMPARE_NORMALIZATION).toBe('trim + uppercase, for display only');
  });
});
