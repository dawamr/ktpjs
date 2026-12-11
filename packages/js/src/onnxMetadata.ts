import { KtpModelLoadError } from './errors';

/**
 * Minimal ONNX ModelProto metadata reader: extracts the rec charset from the
 * `character` custom metadata key. ONNX Runtime Web 1.26 does not expose
 * custom model metadata on its public InferenceSession API, so the charset
 * is read from the ONNX bytes the loader already verified (no second source
 * of truth, no hardcoded charset).
 *
 * Layout: ModelProto field 14 (wire type 2) repeats StringStringEntryProto
 * { key: field 1 (wire 2), value: field 2 (wire 2) }. Only this layout is
 * read; everything else is skipped. Anything unexpected is a controlled
 * `KtpModelLoadError` so worker init fails closed (MODEL_LOAD).
 */

/** Reads one protobuf base-128 varint at `pos`; returns [value, nextPos]. */
function readVarint(bytes: Uint8Array, pos: number): [number, number] {
  let value = 0;
  let shift = 0;
  for (let i = 0; i < 5; i++) {
    if (pos >= bytes.length) {
      throw new KtpModelLoadError('onnxMetadata: truncated varint');
    }
    const b = bytes[pos] as number;
    pos++;
    value += (b & 0x7f) * 2 ** shift;
    if ((b & 0x80) === 0) {
      // Protobuf lengths are never negative or above 2^31 for a charset.
      if (value > 0x7fffffff) {
        throw new KtpModelLoadError('onnxMetadata: varint exceeds int32 range');
      }
      return [value, pos];
    }
    shift += 7;
  }
  throw new KtpModelLoadError('onnxMetadata: varint too long');
}

/** Skips one field body of the given wire type; returns the next position. */
function skipField(bytes: Uint8Array, pos: number, wireType: number): number {
  switch (wireType) {
    case 0: {
      const [, next] = readVarint(bytes, pos);
      return next;
    }
    case 1:
      return pos + 8;
    case 5:
      return pos + 4;
    case 2: {
      const [len, next] = readVarint(bytes, pos);
      if (next + len > bytes.length) {
        throw new KtpModelLoadError('onnxMetadata: length-delimited field exceeds buffer');
      }
      return next + len;
    }
    default:
      throw new KtpModelLoadError(`onnxMetadata: unsupported wire type ${wireType}`);
  }
}

/**
 * Extracts the `character` metadata value (newline-separated rec labels,
 * excluding blank) from ONNX model bytes. Throws `KtpModelLoadError` when
 * the metadata entry is absent or malformed: init must fail closed, never
 * guess the charset.
 */
export function extractCharset(modelBytes: ArrayBuffer): string {
  const bytes = new Uint8Array(modelBytes);
  let pos = 0;
  while (pos < bytes.length) {
    const [key, afterKey] = readVarint(bytes, pos);
    pos = afterKey;
    const fieldNumber = key >>> 3;
    const wireType = key & 7;
    if (fieldNumber === 14 && wireType === 2) {
      const [len, bodyStart] = readVarint(bytes, pos);
      const bodyEnd = bodyStart + len;
      if (bodyEnd > bytes.length) {
        throw new KtpModelLoadError('onnxMetadata: metadata_props exceeds buffer');
      }
      const value = readMetadataEntry(bytes.subarray(bodyStart, bodyEnd));
      if (value !== null) {
        return value;
      }
      pos = bodyEnd;
      continue;
    }
    pos = skipField(bytes, pos, wireType);
  }
  throw new KtpModelLoadError('onnxMetadata: no `character` metadata entry in rec model');
}

/** Reads one StringStringEntryProto; returns the value for key `character`. */
function readMetadataEntry(entry: Uint8Array): string | null {
  let pos = 0;
  let key: string | null = null;
  let value: string | null = null;
  while (pos < entry.length) {
    const [tag, afterTag] = readVarint(entry, pos);
    pos = afterTag;
    const wireType = tag & 7;
    if (wireType !== 2) {
      pos = skipField(entry, pos, wireType);
      continue;
    }
    const [len, start] = readVarint(entry, pos);
    const end = start + len;
    if (end > entry.length) {
      throw new KtpModelLoadError('onnxMetadata: metadata string exceeds entry');
    }
    const text = new TextDecoder('utf-8').decode(entry.subarray(start, end));
    const field = tag >>> 3;
    if (field === 1) key = text;
    if (field === 2) value = text;
    pos = end;
  }
  if (key === null && value === null) {
    return null;
  }
  if (key !== 'character' || value === null) {
    return null;
  }
  return value;
}
