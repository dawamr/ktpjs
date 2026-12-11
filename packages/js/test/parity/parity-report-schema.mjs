// Schema validator for the LOCAL-ONLY parity report (plan Task 8).
// Privacy boundary: the report may carry ONLY counts and per-field agreement
// categories. No value, raw text, name, NIK, filename, or any sample-derived
// text may appear anywhere in the report. The schema test proves this.
const CATEGORIES = ['match', 'differ', 'missing', 'ours-only', 'theirs-only'];

// Top-level and per-sample keys allowed. Anything else is a leak risk.
const TOP_KEYS = ['schemaVersion', 'generatedAt', 'samples', 'gate'];
const SAMPLE_KEYS = ['sample', 'holdout', 'ours', 'ktpkit', 'fields', 'nikDigitsSame', 'differ'];
const COUNT_KEYS = ['ok', 'nikOk'];
const GATE_KEYS = ['enabled', 'passed'];

// A key with any of these names is rejected wherever it appears: they are the
// shapes sample text travels in.
const FORBIDDEN_KEYS = new Set([
  'value',
  'raw',
  'text',
  'name',
  'filename',
  'file',
  'nik',
  'suggestion',
  'confidence',
  'warnings',
  'metas',
  'meta',
]);

// The only keys allowed under `fields`: the 14 contract field names. Field
// keys are fixed vocabulary; anything else under `fields` is unexpected.
const FIELD_KEYS = new Set([
  'nik',
  'nama',
  'tempatLahir',
  'tanggalLahir',
  'jenisKelamin',
  'alamat',
  'rtRw',
  'kelurahan',
  'kecamatan',
  'agama',
  'statusPerkawinan',
  'pekerjaan',
  'kewarganegaraan',
  'berlakuHingga',
]);

function walk(node, path, errors) {
  if (Array.isArray(node)) {
    for (let i = 0; i < node.length; i++) walk(node[i], `${path}[${i}]`, errors);
    return;
  }
  if (node !== null && typeof node === 'object') {
    const inFields = path.endsWith('.fields') || /\.fields\[\d+\]$/.test(path);
    for (const [k, v] of Object.entries(node)) {
      if (inFields && !FIELD_KEYS.has(k)) errors.push(`$.${path}.${k}: unexpected field name`);
      if (!inFields && FORBIDDEN_KEYS.has(k)) errors.push(`${path}.${k}: forbidden key`);
      walk(v, `${path}.${k}`, errors);
    }
    return;
  }
  if (typeof node === 'string') {
    // Free strings are only ever categories or ISO timestamps; anything long
    // enough to carry text is rejected outright.
    if (node.length > 40) errors.push(`${path}: string too long to be a category or timestamp`);
  }
}

export function validateReport(report) {
  const errors = [];
  if (report === null || typeof report !== 'object' || Array.isArray(report)) {
    return ['report must be an object'];
  }
  walk(report, '$', errors);
  for (const k of Object.keys(report)) {
    if (!TOP_KEYS.includes(k)) errors.push(`$.${k}: unexpected top-level key`);
  }
  if (!Number.isInteger(report.schemaVersion)) errors.push('$.schemaVersion: must be an integer');
  if (typeof report.generatedAt !== 'string' || Number.isNaN(Date.parse(report.generatedAt))) {
    errors.push('$.generatedAt: must be an ISO timestamp');
  }
  if (!Array.isArray(report.samples)) {
    errors.push('$.samples: must be an array');
  } else if (report.samples.length === 0) {
    errors.push('$.samples: must not be empty');
  } else {
    report.samples.forEach((s, i) => {
      const at = `$.samples[${i}]`;
      if (s === null || typeof s !== 'object' || Array.isArray(s)) {
        errors.push(`${at}: must be an object`);
        return;
      }
      for (const k of Object.keys(s)) {
        if (!SAMPLE_KEYS.includes(k)) errors.push(`${at}.${k}: unexpected key`);
      }
      if (!Number.isInteger(s.sample) || s.sample < 0) {
        errors.push(`${at}.sample: must be a non-negative integer index, never a filename`);
      }
      if (typeof s.holdout !== 'boolean') errors.push(`${at}.holdout: must be a boolean`);
      for (const side of ['ours', 'ktpkit']) {
        const c = s[side];
        if (c === null || typeof c !== 'object' || Array.isArray(c)) {
          errors.push(`${at}.${side}: must be an object`);
          continue;
        }
        for (const k of Object.keys(c)) {
          if (!COUNT_KEYS.includes(k)) errors.push(`${at}.${side}.${k}: unexpected key`);
        }
        if (!Number.isInteger(c.ok) || c.ok < 0) errors.push(`${at}.${side}.ok: must be a count`);
        if (!Number.isInteger(c.nikOk) || c.nikOk < 0) {
          errors.push(`${at}.${side}.nikOk: must be a count`);
        }
      }
      if (s.nikDigitsSame !== null && typeof s.nikDigitsSame !== 'boolean') {
        errors.push(`${at}.nikDigitsSame: must be a boolean or null`);
      }
      if (!Number.isInteger(s.differ) || s.differ < 0) {
        errors.push(`${at}.differ: must be a count`);
      }
      if (s.fields === null || typeof s.fields !== 'object' || Array.isArray(s.fields)) {
        errors.push(`${at}.fields: must be an object`);
      } else {
        for (const [f, cat] of Object.entries(s.fields)) {
          if (!CATEGORIES.includes(cat)) {
            errors.push(`${at}.fields.${f}: category must be one of ${CATEGORIES.join('|')}`);
          }
        }
      }
    });
  }
  const g = report.gate;
  if (g === null || typeof g !== 'object' || Array.isArray(g)) {
    errors.push('$.gate: must be an object');
  } else {
    for (const k of Object.keys(g)) {
      if (!GATE_KEYS.includes(k)) errors.push(`$.gate.${k}: unexpected key`);
    }
    if (typeof g.enabled !== 'boolean') errors.push('$.gate.enabled: must be a boolean');
    if (typeof g.passed !== 'boolean') errors.push('$.gate.passed: must be a boolean');
  }
  return errors;
}
