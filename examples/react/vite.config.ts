import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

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
        if (!url.pathname.startsWith('/wasm/ort/')) return next();
        const name = path.basename(url.pathname);
        if (!/^ort-wasm-[\w.-]+\.(mjs|wasm)$/.test(name)) return next();
        const file = path.join(APP, 'public', 'wasm', 'ort', name);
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

export default defineConfig({
  plugins: [react(), rawOrtAssets()],
  server: {
    host: '127.0.0.1',
    port: 5180,
    strictPort: true,
  },
  preview: {
    host: '127.0.0.1',
    port: 5181,
    strictPort: true,
  },
  optimizeDeps: {
    exclude: ['@internal/ktp-ocr'],
  },
});
