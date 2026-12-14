import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    include: ['test/**/*.test.ts', 'test/*.test.mjs'],
    // genWasmSha256.test.mjs temporarily swaps wasm/ktp-core.wasm; run test
    // files one at a time so the CLI tests never read the placeholder.
    fileParallelism: false,
  },
});
