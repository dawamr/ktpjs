import { describe, expect, it } from 'vitest';
import type { WorkerInboundMessage, WorkerOutboundMessage } from '../src/protocol';
import { parseWorkerInbound, parseWorkerOutbound } from '../src/protocol';
import { makeKtpResult } from './helpers';

describe('worker protocol', () => {
  it('parses valid inbound messages', () => {
    const init: WorkerInboundMessage = parseWorkerInbound({ type: 'init' });
    expect(init).toEqual({ type: 'init' });

    const buffer = new ArrayBuffer(4);
    const recognize: WorkerInboundMessage = parseWorkerInbound({
      type: 'recognize',
      id: 7,
      buffer,
      width: 64,
      height: 32,
    });
    expect(recognize).toEqual({ type: 'recognize', id: 7, buffer, width: 64, height: 32 });
    expect(parseWorkerInbound({ type: 'cancel', id: 7 })).toEqual({ type: 'cancel', id: 7 });
    expect(parseWorkerInbound({ type: 'dispose' })).toEqual({ type: 'dispose' });
  });

  it('rejects malformed inbound messages', () => {
    expect(() => parseWorkerInbound(null)).toThrow(/not an object/);
    expect(() => parseWorkerInbound({ type: 'nope' })).toThrow(/unknown inbound/);
    expect(() => parseWorkerInbound({ type: 'recognize', id: 1 })).toThrow(/id and buffer/);
    expect(() => parseWorkerInbound({ type: 'cancel' })).toThrow(/needs id/);
  });

  it('parses valid outbound messages', () => {
    expect(parseWorkerOutbound({ type: 'ready' })).toEqual({ type: 'ready' });
    const initError: WorkerOutboundMessage = parseWorkerOutbound({
      type: 'initError',
      error: { code: 'INTEGRITY', message: 'mismatch' },
    });
    expect(initError).toMatchObject({ type: 'initError', error: { code: 'INTEGRITY' } });
    const result: WorkerOutboundMessage = parseWorkerOutbound({
      type: 'result',
      id: 3,
      result: makeKtpResult(),
    });
    expect(result).toMatchObject({ type: 'result', id: 3 });
    expect(
      parseWorkerOutbound({ type: 'error', id: 3, error: { code: 'RECOGNITION', message: 'x' } }),
    ).toMatchObject({
      type: 'error',
      id: 3,
    });
  });

  it('rejects malformed outbound messages', () => {
    expect(() => parseWorkerOutbound('ready')).toThrow(/not an object/);
    expect(() => parseWorkerOutbound({ type: 'initError' })).toThrow(/error info/);
    expect(() => parseWorkerOutbound({ type: 'result', id: 1 })).toThrow(/id and result/);
    expect(() => parseWorkerOutbound({ type: 'error', id: 1, error: { code: 'X' } })).toThrow(
      /error info/,
    );
    expect(() => parseWorkerOutbound({ type: 'other' })).toThrow(/unknown outbound/);
  });
});
