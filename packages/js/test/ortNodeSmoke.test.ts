import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { env, InferenceSession, Tensor } from 'onnxruntime-web';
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
});
