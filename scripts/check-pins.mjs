// Fails if any package.json in the repo has a floating dependency range.
// Node built-ins only (plan Task 7, Review Focus 6).
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { findFloatingRanges } from './lib/pins.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

function packageJsonFiles(dir, out = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === '.git' || entry.name === 'dist') continue;
    const p = join(dir, entry.name);
    if (entry.isDirectory()) packageJsonFiles(p, out);
    else if (entry.name === 'package.json') out.push(p);
  }
  return out;
}

const findings = [];
for (const file of packageJsonFiles(root)) {
  let pkg;
  try {
    pkg = JSON.parse(readFileSync(file, 'utf8'));
  } catch (err) {
    findings.push(`${relative(root, file)}: invalid JSON (${err.message})`);
    continue;
  }
  for (const f of findFloatingRanges(pkg)) {
    findings.push(`${relative(root, file)}: ${f}`);
  }
}

if (findings.length > 0) {
  console.error('Floating dependency ranges found (pin to exact versions):');
  for (const f of findings) console.error(`  ${f}`);
  process.exit(1);
}
console.log(`pins ok: all package.json files checked (${packageJsonFiles(root).length} files)`);
