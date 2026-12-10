// Task 7 step 1: failing tests for findFloatingRanges and check-pins.
import { describe, expect, it } from 'vitest';
import { execFileSync } from 'node:child_process';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { findFloatingRanges } from '../../scripts/lib/pins.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

describe('findFloatingRanges', () => {
  it('flags ^, ~, latest, * and comparison ranges', () => {
    const pkg = {
      dependencies: { a: '^1.0.0', b: '~1', c: 'latest', d: '>=2' },
      devDependencies: { e: '*', f: '<0.1' },
    };
    const found = findFloatingRanges(pkg);
    expect(found).toContain('dependencies.a: "^1.0.0"');
    expect(found).toContain('dependencies.b: "~1"');
    expect(found).toContain('dependencies.c: "latest"');
    expect(found).toContain('dependencies.d: ">=2"');
    expect(found).toContain('devDependencies.e: "*"');
    expect(found).toContain('devDependencies.f: "<0.1"');
  });

  it('flags ranges containing x or ||', () => {
    const found = findFloatingRanges({ dependencies: { a: '1.x', b: '1.2 || 2' } });
    expect(found).toContain('dependencies.a: "1.x"');
    expect(found).toContain('dependencies.b: "1.2 || 2"');
  });

  it('accepts exact versions', () => {
    const found = findFloatingRanges({
      dependencies: { a: '1.2.3', b: '10.17.1' },
      devDependencies: { c: '5.1.2' },
    });
    expect(found).toEqual([]);
  });

  it('ignores workspace:* only for internal (@internal/) packages', () => {
    const found = findFloatingRanges({
      dependencies: { '@internal/ktp-ocr': 'workspace:*' },
      devDependencies: { other: 'workspace:*' },
    });
    expect(found).toEqual(['devDependencies.other: "workspace:*"']);
  });

  it('scans every dependency section', () => {
    const found = findFloatingRanges({
      optionalDependencies: { a: '^1' },
      peerDependencies: { b: '~2' },
    });
    expect(found).toContain('optionalDependencies.a: "^1"');
    expect(found).toContain('peerDependencies.b: "~2"');
  });
});

describe('check-pins over the real repo', () => {
  it('exits 0 (all pinned)', () => {
    const out = execFileSync(process.execPath, [join(root, 'scripts', 'check-pins.mjs')], {
      cwd: root,
      encoding: 'utf8',
    });
    expect(out).toContain('checked');
  });
});
