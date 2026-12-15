// Manifest validator for model distribution. Node built-ins only (spec §9, plan Task 6).
// Review Focus 5: hostile entries (missing sha256, non-https URL, path traversal) are refused.

const KINDS = new Set(['detection', 'recognition']);
const SHA256_RE = /^[0-9a-fA-F]{64}$/;
// Task 7: optional provenance block. When present it must be a plain object
// of strings; the unconfirmed watermark is enforced so a "cleared" claim can
// never enter the manifest silently.
const WATERMARK_UNCONFIRMED = 'belum dikonfirmasi pemilik';

function validateProvenance(provenance, at) {
  if (provenance === undefined) return [];
  if (provenance === null || typeof provenance !== 'object' || Array.isArray(provenance)) {
    return [at('"provenance", when present, must be an object')];
  }
  const errors = [];
  for (const key of ['source', 'licenseUrl', 'watermark', 'trainingData', 'trainingDataLicense']) {
    if (!isNonEmptyString(provenance[key])) {
      errors.push(at(`"provenance.${key}" must be a non-empty string`));
    }
  }
  for (const [key, value] of Object.entries(provenance)) {
    if (!isNonEmptyString(value)) {
      errors.push(at(`"provenance.${key}" must be a non-empty string`));
    }
  }
  if (provenance.watermark !== undefined && provenance.watermark !== WATERMARK_UNCONFIRMED) {
    errors.push(
      at(
        `"provenance.watermark" must be "${WATERMARK_UNCONFIRMED}" until the owner confirms otherwise (never claim sign-off)`,
      ),
    );
  }
  return errors;
}
const HTTPS_RE = /^https:\/\//i;

function isNonEmptyString(v) {
  return typeof v === 'string' && v.length > 0;
}

// A safe `file` is a flat relative filename: no directory separators at all,
// no absolute paths, no traversal segments.
function isSafeRelativeFile(file) {
  if (!isNonEmptyString(file)) return false;
  if (file.startsWith('/') || file.startsWith('\\')) return false;
  if (/^[a-zA-Z]:/.test(file)) return false; // Windows drive letter
  if (/[/\\]/.test(file)) return false; // must be a flat filename
  return file !== '.' && file !== '..';
}

function validateEntry(entry, index) {
  const errors = [];
  const at = (msg) => `models[${index}]: ${msg}`;

  if (entry === null || typeof entry !== 'object' || Array.isArray(entry)) {
    return [at('entry must be an object')];
  }

  for (const key of ['id', 'version', 'license', 'inputSpec', 'outputSpec']) {
    if (!isNonEmptyString(entry[key])) errors.push(at(`"${key}" must be a non-empty string`));
  }

  if (!KINDS.has(entry.kind)) {
    errors.push(at(`"kind" must be one of ${[...KINDS].join(', ')}`));
  }

  if (!isNonEmptyString(entry.url) || !HTTPS_RE.test(entry.url)) {
    errors.push(at('"url" must be an https:// URL'));
  }

  if (!isSafeRelativeFile(entry.file)) {
    errors.push(
      at('"file" must be a flat relative filename (no "/", "\\", "..", or absolute path)'),
    );
  }

  if (typeof entry.sha256 !== 'string' || !SHA256_RE.test(entry.sha256)) {
    errors.push(at('"sha256" must be 64 hex characters'));
  }

  if (!Number.isSafeInteger(entry.sizeBytes) || entry.sizeBytes <= 0) {
    errors.push(at('"sizeBytes" must be a positive integer'));
  }

  errors.push(...validateProvenance(entry.provenance, at));

  return errors;
}

/**
 * Validate a parsed manifest object.
 * @param {{ schemaVersion?: unknown, models?: unknown }} obj
 * @returns {{ ok: boolean, errors: string[] }}
 */
export function validateManifest(obj) {
  const errors = [];

  if (obj === null || typeof obj !== 'object' || Array.isArray(obj)) {
    return { ok: false, errors: ['manifest must be an object'] };
  }

  if (obj.schemaVersion !== 1) {
    errors.push('"schemaVersion" must be 1');
  }

  if (!Array.isArray(obj.models)) {
    errors.push('"models" must be an array');
    return { ok: false, errors };
  }

  const seenIds = new Set();
  obj.models.forEach((entry, i) => {
    errors.push(...validateEntry(entry, i));
    if (entry !== null && typeof entry === 'object' && isNonEmptyString(entry.id)) {
      if (seenIds.has(entry.id)) errors.push(`models[${i}]: duplicate id "${entry.id}"`);
      seenIds.add(entry.id);
    }
  });

  return { ok: errors.length === 0, errors };
}
