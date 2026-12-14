export type { ModelAsset, ModelsManifest } from './manifest.js';
export { DEFAULT_BASE, MODELS_MANIFEST } from './manifest.js';

import { DEFAULT_BASE, type ModelAsset } from './manifest.js';
/** Path of a model asset under the default base: `${DEFAULT_BASE}${kind}/${file}`. */
export function resolveAssetPath(asset: ModelAsset): string {
  return `${DEFAULT_BASE}${asset.kind}/${asset.file}`;
}
