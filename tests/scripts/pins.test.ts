// Task 7 step 1: failing tests for findFloatingRanges and check-pins.

import { execFileSync } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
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

  it('ignores workspace:* only for workspace-internal packages (@internal/ or ktp-go)', () => {
    const found = findFloatingRanges({
      dependencies: { 'ktp-go': 'workspace:*' },
      devDependencies: { other: 'workspace:*' },
    });
    expect(found).toEqual(['devDependencies.other: "workspace:*"']);
  });

  it('scans overrides, pnpm.overrides and resolutions', () => {
    const found = findFloatingRanges({
      dependencies: { a: '1.0.0' },
      overrides: { b: '^1' },
      resolutions: { c: '~2' },
      pnpm: { overrides: { d: 'latest' } },
    });
    expect(found).toContain('overrides.b: "^1"');
    expect(found).toContain('resolutions.c: "~2"');
    expect(found).toContain('pnpm.overrides.d: "latest"');
    expect(found).toHaveLength(3);
  });

  it('accepts exact non-registry specs', () => {
    const found = findFloatingRanges({
      dependencies: {
        a: 'npm:other@1.2.3',
        b: 'git+https://host/x.git#v1.2.3',
        c: 'git+https://host/x.git#3fa1c2d4b5a697887766554433221100ffeeddcc',
        d: 'github:user/repo#v2.0.0',
        e: 'github:user/repo#3fa1c2d4b5a697887766554433221100ffeeddcc',
        f: 'file:../local',
        g: 'link:../local',
      },
    });
    expect(found).toEqual([]);
  });

  it('flags floating non-registry specs', () => {
    const found = findFloatingRanges({
      dependencies: {
        a: 'npm:other@^1',
        b: 'npm:other',
        c: 'github:user/repo',
        d: 'github:user/repo#main',
        e: 'git+https://host/x.git#main',
      },
    });
    expect(found).toContain('dependencies.a: "npm:other@^1"');
    expect(found).toContain('dependencies.b: "npm:other"');
    expect(found).toContain('dependencies.c: "github:user/repo"');
    expect(found).toContain('dependencies.d: "github:user/repo#main"');
    expect(found).toContain('dependencies.e: "git+https://host/x.git#main"');
    expect(found).toHaveLength(5);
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
