// Task 8: documentation-set checker. Exits 0 when every required doc exists
// and the content rules hold; prints problems and exits 1 otherwise.
// Task 9 extends this with the ADR section checks.
import { existsSync, readFileSync, statSync } from 'node:fs';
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
