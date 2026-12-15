import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { env, InferenceSession, Tensor } from 'onnxruntime-web/wasm';
import { describe, expect, it } from 'vitest';

const repoRoot = fileURLToPath(new URL('../../..', import.meta.url));
const DET_PATH = `${repoRoot}/models/detection/PP-OCRv6_det_small.onnx`;
const REC_PATH = `${repoRoot}/models/recognition/PP-OCRv6_rec_small.onnx`;
const manifest = JSON.parse(readFileSync(`${repoRoot}/models/manifest.json`, 'utf8')) as {
  models: Array<{ id: string; sha256: string }>;
};

const modelsAvailable = existsSync(DET_PATH) && existsSync(REC_PATH);
const sha256 = (buf: Buffer) => createHash('sha256').update(buf).digest('hex');

describe.skipIf(!modelsAvailable)('ORT Node smoke (real models, wasm EP)', () => {
  it('loads both verified models and runs a forward pass end to end', async () => {
    env.wasm.numThreads = 1;

    const detBuf = readFileSync(DET_PATH);
    const recBuf = readFileSync(REC_PATH);
    const detDigest = sha256(detBuf);
    const recDigest = sha256(recBuf);
    expect(detDigest).toBe(manifest.models.find((m) => m.id === 'pp-ocrv6-det-small')?.sha256);
    expect(recDigest).toBe(manifest.models.find((m) => m.id === 'pp-ocrv6-rec-small')?.sha256);

    const sessionOptions = { executionProviders: ['wasm'] as const };
    const det = await InferenceSession.create(new Uint8Array(detBuf), sessionOptions);
    const rec = await InferenceSession.create(new Uint8Array(recBuf), sessionOptions);
    try {
      console.log('det inputNames:', det.inputNames, 'outputNames:', det.outputNames);
      console.log('rec inputNames:', rec.inputNames, 'outputNames:', rec.outputNames);

      const detIn = new Tensor('float32', new Float32Array(1 * 3 * 64 * 64), [1, 3, 64, 64]);
      const detOut = await det.run({ x: detIn });
      const detTensor = detOut[det.outputNames[0] as string];
      console.log('det output dims:', detTensor?.dims, 'dtype:', detTensor?.type);
      expect(detTensor?.dims).toEqual([1, 1, 64, 64]);

      const recIn = new Tensor('float32', new Float32Array(1 * 3 * 48 * 320), [1, 3, 48, 320]);
      const recOut = await rec.run({ x: recIn });
      const recTensor = recOut[rec.outputNames[0] as string];
      console.log('rec output dims:', recTensor?.dims, 'dtype:', recTensor?.type);
      expect(recTensor?.dims[0]).toBe(1);
      expect(recTensor?.dims[1]).toBe(320 / 8);
      expect(recTensor?.dims[2]).toBe(18710);
    } finally {
      await det.release();
      await rec.release();
    }
  }, 120_000);

  it('det: BGR input puts activations on a synthetic text region', async () => {
    env.wasm.numThreads = 1;
    const det = await InferenceSession.create(new Uint8Array(readFileSync(DET_PATH)), {
      executionProviders: ['wasm'] as const,
    });
    try {
      // 128x64 RGB synthetic image: light background, one dark text line
      // rendered from a tiny 5x7 bitmap font ("NIK"), scaled 3x.
      const W = 128;
      const H = 64;
      const rgb = new Uint8Array(W * H * 3).fill(235);
      const FONT: Record<string, string[]> = {
        N: ['10001', '11001', '10101', '10011', '10001', '10001', '10001'],
        I: ['11111', '00100', '00100', '00100', '00100', '00100', '11111'],
        K: ['10001', '10010', '10100', '11000', '10100', '10010', '10001'],
      };
      const scale = 3;
      const word = 'NIK';
      let cx = 12;
      for (const ch of word) {
        const glyph = (FONT[ch] ?? FONT.N) as string[];
        for (let gy = 0; gy < 7; gy++) {
          for (let gx = 0; gx < 5; gx++) {
            const row = glyph[gy] as string;
            if (row[gx] !== '1') continue;
            for (let sy = 0; sy < scale; sy++) {
              for (let sx = 0; sx < scale; sx++) {
                const x = cx + gx * scale + sx;
                const y = 24 + gy * scale + sy;
                if (x < W && y < H) {
                  const i = (y * W + x) * 3;
                  rgb[i] = 30;
                  rgb[i + 1] = 30;
                  rgb[i + 2] = 30;
                }
              }
            }
          }
        }
        cx += 6 * scale;
      }
      const textBox = { x0: 12, y0: 24, x1: 12 + 18 * scale, y1: 24 + 7 * scale };

      // Det preprocessing, matching the verified spec (see
      // docs/research/phase4-model-candidates.md): resize so min side is 736,
      // round to multiples of 32, bilinear, normalize (x/255-0.5)/0.5, CHW
      // with B,G,R plane order (upstream feeds cv2-loaded BGR).
      const min = Math.min(W, H);
      const ratio = 736 / min;
      const rh = Math.round((H * ratio) / 32) * 32;
      const rw = Math.round((W * ratio) / 32) * 32;
      const resized = bilinearResize(rgb, W, H, rw, rh);
      const plane = rw * rh;
      const data = new Float32Array(3 * plane);
      for (let i = 0; i < plane; i++) {
        // resized is RGB; planes B, G, R.
        data[i] = ((resized[i * 3 + 2] as number) / 255 - 0.5) / 0.5;
        data[plane + i] = ((resized[i * 3 + 1] as number) / 255 - 0.5) / 0.5;
        data[2 * plane + i] = ((resized[i * 3] as number) / 255 - 0.5) / 0.5;
      }
      const probOut = await det.run({
        x: new Tensor('float32', data, [1, 3, rh, rw]),
      });
      const out = probOut[det.outputNames[0] as string];
      const prob = out as unknown as { dims: readonly number[]; data: Float32Array };
      expect(prob.dims).toEqual([1, 1, rh, rw]);

      // The prob map is [1,1,rh,rw]; the text region scales with the image.
      const sx = rw / W;
      const sy = rh / H;
      const rx0 = Math.floor(textBox.x0 * sx);
      const rx1 = Math.ceil(textBox.x1 * sx);
      const ry0 = Math.floor(textBox.y0 * sy);
      const ry1 = Math.ceil(textBox.y1 * sy);
      let regionSum = 0;
      let regionMax = 0;
      let regionN = 0;
      let bgSum = 0;
      let bgN = 0;
      for (let y = 0; y < rh; y += 4) {
        for (let x = 0; x < rw; x += 4) {
          const v = prob.data[y * rw + x] as number;
          if (x >= rx0 && x < rx1 && y >= ry0 && y < ry1) {
            regionSum += v;
            regionMax = Math.max(regionMax, v);
            regionN++;
          } else {
            bgSum += v;
            bgN++;
          }
        }
      }
      const regionMean = regionSum / regionN;
      const bgMean = bgSum / bgN;
      console.log(
        `det synthetic: text region mean ${regionMean.toFixed(4)} max ${regionMax.toFixed(4)}, background mean ${bgMean.toFixed(4)}`,
      );
      expect(regionMax).toBeGreaterThan(0.5);
      expect(regionMean).toBeGreaterThan(bgMean * 3);
    } finally {
      await det.release();
    }
  }, 120_000);
});

function bilinearResize(rgb: Uint8Array, w: number, h: number, nw: number, nh: number): Uint8Array {
  const out = new Uint8Array(nw * nh * 3);
  for (let y = 0; y < nh; y++) {
    const fy = Math.min(Math.max(((y + 0.5) * h) / nh - 0.5, 0), h - 1);
    const y0 = Math.floor(fy);
    const y1 = Math.min(y0 + 1, h - 1);
    const ly = fy - y0;
    for (let x = 0; x < nw; x++) {
      const fx = Math.min(Math.max(((x + 0.5) * w) / nw - 0.5, 0), w - 1);
      const x0 = Math.floor(fx);
      const x1 = Math.min(x0 + 1, w - 1);
      const lx = fx - x0;
      for (let c = 0; c < 3; c++) {
        const v00 = rgb[(y0 * w + x0) * 3 + c] as number;
        const v01 = rgb[(y0 * w + x1) * 3 + c] as number;
        const v10 = rgb[(y1 * w + x0) * 3 + c] as number;
        const v11 = rgb[(y1 * w + x1) * 3 + c] as number;
        const top = v00 + (v01 - v00) * lx;
        const bot = v10 + (v11 - v10) * lx;
        out[(y * nw + x) * 3 + c] = top + (bot - top) * ly;
      }
    }
  }
  return out;
}
