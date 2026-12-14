import { afterEach, describe, expect, it, vi } from 'vitest';
import { defaultAssetsError, loadDefaultManifest } from '../src/defaultAssets';

afterEach(() => {
  vi.resetModules();
});

describe('loadDefaultManifest', () => {
  it('returns the installed ktp-go-models manifest', async () => {
    const manifest = await loadDefaultManifest();
    expect(manifest.schemaVersion).toBe(1);
    expect(manifest.base).toBe('/ktp-go/');
    expect(manifest.models).toHaveLength(2);
  });

  it('throws the actionable error when ktp-go-models is absent', async () => {
    vi.doMock('ktp-go-models', () => {
      throw new Error("Cannot find module 'ktp-go-models'");
    });
    await expect(loadDefaultManifest()).rejects.toMatchObject({
      name: 'KtpModelLoadError',
      message: expect.stringContaining('ktp-go: no models available'),
    });
  });
});

describe('defaultAssetsError', () => {
  it('names both fixes: npm i ktp-go or explicit models/modelPath', () => {
    const error = defaultAssetsError();
    expect(error.name).toBe('KtpModelLoadError');
    expect(error.message).toContain('npm i ktp-go');
    expect(error.message).toContain('models');
    expect(error.message).toContain('modelPath');
  });
});
