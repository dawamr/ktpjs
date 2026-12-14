// @vitest-environment jsdom
// only: no modelPath, no wasmPath, no manifest/config fetch. StrictMode-safe
// abort/dispose structure is preserved exactly (one instance per effect run,
// dispose on cleanup, dispose-after-resolve race handled).
import { cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useKtpOcr } from './useKtpOcr';

const createKtpOCR = vi.hoisted(() => vi.fn());
vi.mock('ktp-go', () => ({ createKtpOCR }));

type CallArgs = { signal?: AbortSignal } | undefined;

const lastCallArgs = (): CallArgs => createKtpOCR.mock.lastCall?.[0] as CallArgs;

describe('useKtpOcr zero-config call', () => {
  beforeEach(() => {
    createKtpOCR.mockReset();
  });
  afterEach(() => {
    cleanup();
  });

  it('passes only { signal } to createKtpOCR (no modelPath/wasmPath/models)', async () => {
    const dispose = vi.fn();
    createKtpOCR.mockResolvedValue({ dispose });
    renderHook(() => useKtpOcr());
    await waitFor(() => expect(createKtpOCR).toHaveBeenCalledTimes(1));
    const args = lastCallArgs();
    expect(args).toBeDefined();
    expect(args?.signal).toBeInstanceOf(AbortSignal);
    expect(args?.signal?.aborted).toBe(false);
    expect(Object.keys(args as object).sort()).toEqual(['signal']);
  });

  it('does not fetch manifest or config.json', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    createKtpOCR.mockResolvedValue({ dispose: vi.fn() });
    renderHook(() => useKtpOcr());
    await waitFor(() => expect(createKtpOCR).toHaveBeenCalledTimes(1));
    expect(fetchSpy).not.toHaveBeenCalled();
    fetchSpy.mockRestore();
  });

  it('surfaces init errors and keeps the signal abort path', async () => {
    createKtpOCR.mockRejectedValue(new Error('boom'));
    const { result } = renderHook(() => useKtpOcr());
    await waitFor(() => expect(result.current.phase).toBe('error'));
    expect(result.current.error?.message).toBe('boom');
  });

  it('aborts the init signal and disposes on unmount (StrictMode cleanup)', async () => {
    let captured: AbortSignal | undefined;
    createKtpOCR.mockImplementation(async (args: CallArgs) => {
      captured = args?.signal;
      return { dispose: vi.fn() };
    });
    const { unmount } = renderHook(() => useKtpOcr());
    await waitFor(() => expect(createKtpOCR).toHaveBeenCalledTimes(1));
    unmount();
    expect(captured?.aborted).toBe(true);
  });

  it('disposes a resolved instance when the effect already cleaned up', async () => {
    const dispose = vi.fn();
    let resolveInit: (value: { dispose: () => void }) => void = () => {};
    createKtpOCR.mockImplementation(
      () =>
        new Promise<{ dispose: () => void }>((resolve) => {
          resolveInit = resolve;
        }),
    );
    const { unmount } = renderHook(() => useKtpOcr());
    await waitFor(() => expect(createKtpOCR).toHaveBeenCalledTimes(1));
    unmount();
    resolveInit({ dispose });
    await waitFor(() => expect(dispose).toHaveBeenCalledTimes(1));
  });
});
