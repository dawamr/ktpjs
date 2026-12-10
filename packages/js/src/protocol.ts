import type { KtpResult } from './types';

/**
 * Worker message protocol (Phase 3). Main thread -> worker:
 *   { type: 'init' }
 *   { type: 'recognize', id, buffer: ArrayBuffer }
 *   { type: 'cancel', id }
 *   { type: 'dispose' }
 * Worker -> main thread:
 *   { type: 'ready' }
 *   { type: 'initError', error: { code, message } }
 *   { type: 'result', id, result: KtpResult }
 *   { type: 'error', id, error: { code, message } }
 */
export type WorkerInboundMessage =
  | { type: 'init' }
  | {
      type: 'recognize';
      id: number;
      buffer: ArrayBuffer;
      /** Pixel width of the raw RGBA buffer; present when the buffer is pixels. */
      width?: number;
      /** Pixel height of the raw RGBA buffer; present when the buffer is pixels. */
      height?: number;
    }
  | { type: 'cancel'; id: number }
  | { type: 'dispose' };

export type WorkerOutboundMessage =
  | { type: 'ready' }
  | { type: 'initError'; error: WorkerErrorInfo }
  | { type: 'result'; id: number; result: KtpResult }
  | { type: 'error'; id: number; error: WorkerErrorInfo };

export interface WorkerErrorInfo {
  code: string;
  message: string;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isWorkerErrorInfo(value: unknown): value is WorkerErrorInfo {
  return isRecord(value) && typeof value.code === 'string' && typeof value.message === 'string';
}

/** Runtime guard for main-thread -> worker messages. Throws on malformed input. */
export function parseWorkerInbound(data: unknown): WorkerInboundMessage {
  if (!isRecord(data)) throw new Error('protocol: message is not an object');
  switch (data.type) {
    case 'init':
      return { type: 'init' };
    case 'recognize': {
      if (typeof data.id !== 'number' || !(data.buffer instanceof ArrayBuffer)) {
        throw new Error('protocol: recognize message needs id and buffer');
      }
      return {
        type: 'recognize',
        id: data.id,
        buffer: data.buffer,
        ...(typeof data.width === 'number' ? { width: data.width } : {}),
        ...(typeof data.height === 'number' ? { height: data.height } : {}),
      };
    }
    case 'cancel':
      if (typeof data.id !== 'number') throw new Error('protocol: cancel message needs id');
      return { type: 'cancel', id: data.id };
    case 'dispose':
      return { type: 'dispose' };
    default:
      throw new Error('protocol: unknown inbound message type');
  }
}

/** Runtime guard for worker -> main-thread messages. Throws on malformed input. */
export function parseWorkerOutbound(data: unknown): WorkerOutboundMessage {
  if (!isRecord(data)) throw new Error('protocol: message is not an object');
  switch (data.type) {
    case 'ready':
      return { type: 'ready' };
    case 'initError':
      if (!isWorkerErrorInfo(data.error)) throw new Error('protocol: initError needs error info');
      return { type: 'initError', error: data.error };
    case 'result': {
      if (typeof data.id !== 'number' || !isRecord(data.result)) {
        throw new Error('protocol: result message needs id and result');
      }
      return { type: 'result', id: data.id, result: data.result as unknown as KtpResult };
    }
    case 'error': {
      if (typeof data.id !== 'number' || !isWorkerErrorInfo(data.error)) {
        throw new Error('protocol: error message needs id and error info');
      }
      return { type: 'error', id: data.id, error: data.error };
    }
    default:
      throw new Error('protocol: unknown outbound message type');
  }
}
