// Pin checks for supply-chain hygiene (plan Task 7, Review Focus 6).
// Node built-ins only.
const DEP_SECTIONS = [
  'dependencies',
  'devDependencies',
  'optionalDependencies',
  'peerDependencies',
];

// Internal packages (the pnpm workspace packages of this monorepo) may use the
// `workspace:*` protocol; nothing else may.
const WORKSPACE_INTERNAL_RE = /^@internal\//;

function isFloating(version, name) {
  if (typeof version !== 'string') return true;
  if (version === 'workspace:*' || version === 'workspace:~' || version === 'workspace:^') {
    return !WORKSPACE_INTERNAL_RE.test(name);
  }
  if (/^[~^><*]/.test(version)) return true; // tilde/caret/star/comparison ranges
  if (/^[^\d]/.test(version)) return true; // tags like "latest", protocols, anything non-exact
  if (version.includes('x')) return true;
  if (version.includes('||')) return true;
  return false;
}

/**
 * Find floating (non-exact-pinned) dependency ranges in a parsed package.json.
 * @param {Record<string, unknown>} pkgJson parsed package.json object
 * @returns {string[]} human-readable findings, one per floating range
 */
export function findFloatingRanges(pkgJson) {
  if (pkgJson === null || typeof pkgJson !== 'object' || Array.isArray(pkgJson)) return [];
  const findings = [];
  for (const section of DEP_SECTIONS) {
    const deps = pkgJson[section];
    if (deps === null || typeof deps !== 'object' || Array.isArray(deps)) continue;
    for (const [name, version] of Object.entries(deps)) {
      if (isFloating(version, name)) {
        findings.push(`${section}.${name}: ${JSON.stringify(version)}`);
      }
    }
  }
  return findings;
}
