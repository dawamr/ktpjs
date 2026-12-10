// Task 8 step 1: failing tests for check-docs and the documentation set.

import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { checkDocs } from '../../scripts/check-docs.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');

const REQUIRED = [
  'README.md',
  'CONTRIBUTING.md',
  'docs/ARCHITECTURE.md',
  'docs/SECURITY.md',
  'docs/PRIVACY.md',
  'docs/OCR-PIPELINE.md',
  'docs/MODEL-MANAGEMENT.md',
  'docs/DEVELOPMENT.md',
  'docs/DEPENDENCIES.md',
];

describe('checkDocs', () => {
  it('reports every required file missing on an empty temp dir', () => {
    const empty = mkdtempSync(join(tmpdir(), 'docs-'));
    try {
      const problems = checkDocs(empty);
      for (const rel of REQUIRED) {
        expect(problems).toContain(`missing: ${rel}`);
      }
    } finally {
      rmSync(empty, { recursive: true, force: true });
    }
  });

  it('reports no problems on the real repo', () => {
    expect(checkDocs(root)).toEqual([]);
  });
});

describe('documentation content', () => {
  it('PRIVACY.md states output is unverified and NIK validation is structural', () => {
    const privacy = join(root, 'docs', 'PRIVACY.md');
    const text = readFileSync(privacy, 'utf8');
    expect(text).toContain('unverified');
    expect(text).toContain('structural');
  });

  it('OCR-PIPELINE.md marks the pipeline as not yet implemented', () => {
    const text = readFileSync(join(root, 'docs', 'OCR-PIPELINE.md'), 'utf8');
    expect(text).toContain('not yet implemented');
  });

  it('no doc claims verified identity outside a negated sentence', () => {
    for (const rel of REQUIRED) {
      const lines = readFileSync(join(root, rel), 'utf8').split('\n');
      for (const line of lines) {
        if (/verified identity|identity verification/i.test(line)) {
          expect(line).toMatch(/\bnot\b|\bnever\b/i);
        }
      }
    }
  });
});

describe('check-docs.mjs CLI', () => {
  it('exits 0 on the real repo', () => {
    const out = execFileSync(process.execPath, [join(root, 'scripts', 'check-docs.mjs')], {
      cwd: root,
      encoding: 'utf8',
    });
    expect(out).toContain('docs ok');
  });

  it('exits non-zero on an empty temp dir', () => {
    const empty = mkdtempSync(join(tmpdir(), 'docs-'));
    try {
      let code = 0;
      try {
        execFileSync(process.execPath, [join(root, 'scripts', 'check-docs.mjs'), empty], {
          cwd: empty,
          encoding: 'utf8',
          stdio: 'pipe',
        });
      } catch (e) {
        code = e.status ?? 1;
      }
      expect(code).not.toBe(0);
    } finally {
      rmSync(empty, { recursive: true, force: true });
    }
  });
});
