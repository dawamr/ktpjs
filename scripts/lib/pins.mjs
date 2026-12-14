// Pin checks for supply-chain hygiene (plan Task 7, Review Focus 6).
// Node built-ins only.
const DEP_SECTIONS = [
  'dependencies',
  'devDependencies',
  'optionalDependencies',
  'peerDependencies',
  'overrides',
  'resolutions',
];

// Internal packages (the pnpm workspace packages of this monorepo) may use the
// `workspace:*` protocol; nothing else may.
const WORKSPACE_INTERNAL_RE = /^(?:@internal\/|ktp-go(?:-models)?$)/;

const EXACT_SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;
const GIT_SHA_RE = /^[0-9a-f]{40}$/i;

// A git ref is exact when it is a semver tag (optionally `v`-prefixed) or a full sha.
function isExactGitRef(ref) {
  return (
    GIT_SHA_RE.test(ref) ||
    EXACT_SEMVER_RE.test(ref) ||
    (ref[0] === 'v' && EXACT_SEMVER_RE.test(ref.slice(1)))
  );
}

function isFloating(version, name) {
  if (typeof version !== 'string') return true;
  if (version === 'workspace:*' || version === 'workspace:~' || version === 'workspace:^') {
    return !WORKSPACE_INTERNAL_RE.test(name);
  }
  // Local paths are always exact.
  if (version.startsWith('file:') || version.startsWith('link:')) return false;
  // Aliases: npm:<name>@<range>; exact only when the range is an exact semver.
  if (version.startsWith('npm:')) {
    const at = version.lastIndexOf('@');
    if (at <= 4) return true; // no version part (or scoped name only)
    return !EXACT_SEMVER_RE.test(version.slice(at + 1));
  }
  // Git/github specs: exact only with a semver tag or full sha as the ref.
  if (/^(?:git[+]|github:|gitlab:|bitbucket:)/.test(version)) {
    const hash = version.indexOf('#');
    if (hash === -1) return true; // no ref: floating default branch
    return !isExactGitRef(version.slice(hash + 1));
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
  const sections = DEP_SECTIONS.map((section) => [section, pkgJson[section]]);
  const pnpm = pkgJson.pnpm;
  if (pnpm !== null && typeof pnpm === 'object' && !Array.isArray(pnpm)) {
    sections.push(['pnpm.overrides', pnpm.overrides]);
  }
  for (const [section, deps] of sections) {
    if (deps === null || typeof deps !== 'object' || Array.isArray(deps)) continue;
    for (const [name, version] of Object.entries(deps)) {
      if (isFloating(version, name)) {
        findings.push(`${section}.${name}: ${JSON.stringify(version)}`);
      }
    }
  }
  return findings;
}
