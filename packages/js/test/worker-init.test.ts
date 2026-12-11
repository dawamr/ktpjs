import { describe, expect, it, vi } from 'vitest';

/**
 * Worker one-shot init (ADR-0001 rule 7): a failure after `goInstance.run()`
 * must terminate the worker instead of allowing a retry that would
 * instantiate a SECOND Go instance on the same globalThis and overwrite
 * `__ktpInit`. Pre-instantiate failures stay retryable.
 *
 * The worker module reads `self` at import time and loads wasm_exec.js via a
 * dynamic `import(`${wasmPath}wasm_exec.js`)`. We point wasmPath at a
 * `data:text/javascript,//` URL so the appended `wasm_exec.js` is just a
 * JS comment, and define `globalThis.Go` ourselves before importing.
 */

const WASM_PATH = 'data:text/javascript,//';

const posts: Array<Record<string, unknown>> = [];
let closeCalls = 0;
let goConstructed = 0;
let goRun = 0;

interface FakeSelf {
  name: string;
  postMessage: (msg: unknown, transfer?: Transferable[]) => void;
  onmessage: ((event: MessageEvent) => void) | null;
  close: () => void;
}
const fakeSelf: FakeSelf = {
  name: JSON.stringify({ wasmPath: WASM_PATH, integrity: 'off' }),
  postMessage: (msg) => {
    posts.push(msg as Record<string, unknown>);
  },
  onmessage: null,
  close: () => {
    closeCalls++;
  },
};

class FakeGo {
  importObject: WebAssembly.Imports = {};
  run(_instance: WebAssembly.Instance): void {
    goRun++;
    (globalThis as Record<string, unknown>).__ktpInit = async () => {};
    (globalThis as Record<string, unknown>).__ktpRecognize = async () => '{}';
  }
}
function constructFakeGo(): FakeGo {
  goConstructed++;
  return new FakeGo();
}

vi.mock('../src/wasmLoader', () => ({
  resolveIntegrityMode: () => 'off',
  loadWasm: vi.fn(async () => ({
    // Minimal valid wasm module: magic + version 1.
    bytes: new Uint8Array([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]),
  })),
}));

vi.mock('../src/runnerSelection', () => ({
  selectRunner: vi.fn(async () => {
    throw new Error('runner boom');
  }),
}));

vi.stubGlobal('self', fakeSelf);
(globalThis as Record<string, unknown>).Go = constructFakeGo as unknown as new () => object;

function send(msg: unknown): void {
  fakeSelf.onmessage?.({ data: msg } as MessageEvent);
}
function flush(): Promise<void> {
  return new Promise((r) => setTimeout(r, 20));
}

describe('worker one-shot init', () => {
  it('retries a pre-run failure but terminates on a post-run failure', async () => {
    await import('../src/worker');

    // 1. Pre-run failure (invalid construction name): must stay retryable and
    // must not construct a Go instance.
    const savedName = fakeSelf.name;
    fakeSelf.name = 'not json';
    send({ type: 'init' });
    await flush();
    expect(posts.some((m) => m.type === 'initError')).toBe(true);
    expect(closeCalls).toBe(0);
    expect(goConstructed).toBe(0);
    fakeSelf.name = savedName;

    // 2. Post-run failure: selectRunner rejects after goInstance.run().
    send({ type: 'init' });
    await flush();
    expect(goConstructed).toBe(1);
    expect(goRun).toBe(1);
    expect(posts.filter((m) => m.type === 'initError').length).toBeGreaterThanOrEqual(1);
    expect(closeCalls).toBe(1); // terminated: one-shot after run()

    // 3. A second init is refused: no second Go instance, no ready.
    send({ type: 'init' });
    await flush();
    expect(goConstructed).toBe(1);
    expect(goRun).toBe(1);
    expect(posts.filter((m) => m.type === 'ready')).toHaveLength(0);
  });
});
