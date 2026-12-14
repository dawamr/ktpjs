import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import basicSsl from '@vitejs/plugin-basic-ssl';
import react from '@vitejs/plugin-react';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

const APP = path.dirname(fileURLToPath(import.meta.url));

// The SDK is a pre-bundled ESM dist that spawns its worker with
// `new Worker(new URL('./worker.js', import.meta.url), { type: 'module' })`.
// Keeping it out of dep optimization preserves that relative URL (the worker
// file sits next to the served dist/index.js), so no worker-plugin config is
// needed. .wasm is served as application/wasm by Vite out of the box.
//
// ONNX Runtime Web dynamic-imports its glue (`ort-wasm-*.jsep.mjs`) straight
// from wasmPaths; Vite's dev transform would append `?import` and fail on a
// public/ asset ("Assets in public cannot be imported from JavaScript"). This
// middleware serves those assets raw, before the transform pipeline; the
// production build/preview serves public/ statically already.
function rawOrtAssets(): Plugin {
  return {
    name: 'raw-ort-assets',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const url = new URL(req.url ?? '/', 'http://localhost');
        if (!url.pathname.startsWith('/ktp-go/ort/')) return next();
        const name = path.basename(url.pathname);
        if (!/^ort-wasm-[\w.-]+\.(mjs|wasm)$/.test(name)) return next();
        const file = path.join(APP, 'public', 'ktp-go', 'ort', name);
        if (!fs.existsSync(file)) {
          res.statusCode = 404;
          res.end(`not found: ${name}`);
          return;
        }
        res.setHeader(
          'Content-Type',
          name.endsWith('.wasm') ? 'application/wasm' : 'text/javascript',
        );
        fs.createReadStream(file).pipe(res);
      });
    },
  };
}

export default defineConfig(({ mode }) => ({
  // `--mode lan` (npm run dev:lan) serves HTTPS on all interfaces so phones
  // on the LAN get a secure context (crypto.subtle exists only in secure
  // contexts; the SDK's strict SHA-256 verification needs it). The
  // self-signed certificate triggers a one-time browser warning: open
  // https://<lan-ip>:5180/ and accept it. Hash verification stays on.
  plugins: [react(), rawOrtAssets(), ...(mode === 'lan' ? [basicSsl()] : [])],
  server: {
    host: mode === 'lan' || process.env.LAN ? true : '127.0.0.1',
    port: 5180,
    strictPort: true,
  },
  preview: {
    host: mode === 'lan' || process.env.LAN ? true : '127.0.0.1',
    port: 5181,
    strictPort: true,
  },
  optimizeDeps: {
    exclude: ['ktp-go'],
  },
  test: {
    // Unit tests mock the SDK; resolve it to source so they never need a
    // built packages/js/dist (absent on a clean checkout).
    alias: { 'ktp-go': path.resolve(APP, '../../packages/js/src/index.ts') },
  },
}));
