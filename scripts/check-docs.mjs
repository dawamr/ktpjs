// Task 8: documentation-set checker. Exits 0 when every required doc exists
// and the content rules hold; prints problems and exits 1 otherwise.
// Task 9 extends this with the ADR section checks.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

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

const BANNED = /verified identity|identity verification/i;

const ADR_HEADING_ORDER = [
  'Status',
  'Context',
  'Decision',
  'Alternatives',
  'Consequences',
  'Unresolved risks',
  'Revisit criteria',
];

function checkAdrs(rootDir, problems) {
  const adrDir = join(rootDir, 'docs', 'adr');
  if (!existsSync(adrDir)) {
    problems.push('missing: docs/adr/');
    return;
  }
  for (let n = 1; n <= 4; n++) {
    const prefix = `000${n}`;
    const files = readdirSync(adrDir).filter(
      (f) => f.startsWith(`${prefix}-`) && f.endsWith('.md'),
    );
    if (files.length !== 1) {
      problems.push(`docs/adr: expected exactly one ADR ${prefix}, found ${files.length}`);
      continue;
    }
    const rel = `docs/adr/${files[0]}`;
    const lines = readFileSync(join(adrDir, files[0]), 'utf8')
      .split('\n')
      .map((l) => l.trim());
    const idx = ADR_HEADING_ORDER.map((h) => lines.indexOf(`## ${h}`));
    idx.forEach((i, j) => {
      if (i < 0) problems.push(`${rel}: missing heading "## ${ADR_HEADING_ORDER[j]}"`);
    });
    const present = idx.filter((i) => i >= 0);
    const sorted = [...present].sort((a, b) => a - b);
    if (present.length === idx.length && present.join() !== sorted.join()) {
      problems.push(`${rel}: headings out of order`);
    }
    if (idx[0] >= 0) {
      const statusBlock = lines.slice(idx[0] + 1, idx[0] + 4).join('\n');
      if (!/Proposed|Accepted/.test(statusBlock)) {
        problems.push(`${rel}: Status is not Proposed or Accepted`);
      }
    }
    if (n === 1) {
      const text = lines.join('\n').toLowerCase();
      for (const term of [
        'deadlock',
        'fallback',
        'goroutine lifecycle',
        'promise resolve',
        'worker termination',
      ]) {
        if (!text.includes(term)) problems.push(`${rel}: missing "${term}"`);
      }
    }
  }
  const warningCodes = join(rootDir, 'tests', 'contract', 'warning-codes.json');
  if (existsSync(warningCodes)) {
    const files = existsSync(adrDir)
      ? readdirSync(adrDir).filter((f) => f.startsWith('0004-') && f.endsWith('.md'))
      : [];
    if (files.length === 1) {
      const rel = `docs/adr/${files[0]}`;
      const text = readFileSync(join(adrDir, files[0]), 'utf8');
      for (const code of JSON.parse(readFileSync(warningCodes, 'utf8'))) {
        if (!text.includes(code)) problems.push(`${rel}: missing warning code ${code}`);
      }
    }
  }
}

export function checkDocs(rootDir) {
  const problems = [];
  for (const rel of REQUIRED) {
    const p = join(rootDir, rel);
    if (!existsSync(p) || !statSync(p).isFile()) {
      problems.push(`missing: ${rel}`);
      continue;
    }
    const lines = readFileSync(p, 'utf8').split('\n');
    lines.forEach((line, i) => {
      if (BANNED.test(line) && !/\bnot\b|\bnever\b/i.test(line)) {
        problems.push(`${rel}:${i + 1}: claims verified identity without negation: ${line.trim()}`);
      }
    });
  }
  const privacy = join(rootDir, 'docs', 'PRIVACY.md');
  if (existsSync(privacy)) {
    const text = readFileSync(privacy, 'utf8');
    if (!text.includes('unverified')) problems.push('docs/PRIVACY.md: missing "unverified"');
    if (!text.includes('structural')) problems.push('docs/PRIVACY.md: missing "structural"');
  }
  const pipeline = join(rootDir, 'docs', 'OCR-PIPELINE.md');
  if (existsSync(pipeline)) {
    const text = readFileSync(pipeline, 'utf8');
    if (!text.includes('not yet implemented')) {
      problems.push('docs/OCR-PIPELINE.md: missing "not yet implemented"');
    }
  }
  checkAdrs(rootDir, problems);
  return problems;
}

const invoked = process.argv[1] && import.meta.url === new URL(`file://${process.argv[1]}`).href;
if (invoked) {
  const rootDir = process.argv[2] ?? dirname(dirname(fileURLToPath(import.meta.url)));
  const problems = checkDocs(rootDir);
  if (problems.length > 0) {
    for (const p of problems) console.error(`check-docs: ${p}`);
    process.exit(1);
  }
  console.log(`docs ok (${REQUIRED.length} files checked)`);
}
