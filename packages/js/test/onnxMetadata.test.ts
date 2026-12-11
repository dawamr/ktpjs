import { describe, expect, it } from 'vitest';
import { KtpModelLoadError } from '../src/errors';
import { extractCharset } from '../src/onnxMetadata';

/** Encodes one protobuf StringStringEntryProto for key `character`. */
function metadataEntry(key: string, value: string): number[] {
  const enc = new TextEncoder();
  const k = Array.from(enc.encode(key));
  const v = Array.from(enc.encode(value));
  return [0x0a, k.length, ...k, 0x12, v.length, ...v];
}

/** Wraps entries in a ModelProto field 14 (metadata_props) record. */
function modelWithMetadata(entries: number[][]): ArrayBuffer {
  const body: number[] = [];
  for (const e of entries) {
    body.push(0x72, e.length, ...e);
  }
  return new Uint8Array(body).buffer;
}

describe('extractCharset', () => {
  it('reads the character metadata value', () => {
    const bytes = modelWithMetadata([metadataEntry('character', 'A\nB\nC')]);
    expect(extractCharset(bytes)).toBe('A\nB\nC');
  });

  it('skips unrelated fields and other metadata entries', () => {
    // field 1 (graph, wire 2) with a nested character-less entry, then the
    // character entry, then a field 5 varint... wait: field 5 is graph? Keep
    // to skipping: a wire-type-0 varint field and a second metadata entry.
    const other = metadataEntry('other', 'x');
    const body = [
      0x08,
      42, // field 1 varint (irrelevant top-level field)
      0x72,
      other.length,
      ...other,
    ];
    const character = metadataEntry('character', '!');
    body.push(0x72, character.length, ...character);
    expect(extractCharset(new Uint8Array(body).buffer)).toBe('!');
  });

  it('throws KtpModelLoadError when the character key is missing', () => {
    const bytes = modelWithMetadata([metadataEntry('other', 'x')]);
    expect(() => extractCharset(bytes)).toThrow(KtpModelLoadError);
  });

  it('throws KtpModelLoadError on empty metadata', () => {
    expect(() => extractCharset(new Uint8Array([0x08, 1]).buffer)).toThrow(KtpModelLoadError);
  });

  it('throws KtpModelLoadError on a truncated length-delimited field', () => {
    expect(() => extractCharset(new Uint8Array([0x72, 200]).buffer)).toThrow(KtpModelLoadError);
  });
});
