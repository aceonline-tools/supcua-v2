import fs from 'node:fs';
import path from 'node:path';
import { seedMockSource } from './seed.mjs';

/** Vite plugin: applies the 18-script simulator seed to frontend/src/api/mock.ts at transform time (the file on disk is untouched). */
export function seedMockPlugin(frontendDir, version) {
  const target = path.join(frontendDir, 'src/api/mock.ts');
  const canon = JSON.parse(fs.readFileSync(path.join(frontendDir, 'sim/e2e/fixtures.json'), 'utf8'));
  // Defense buff (b1): the canonical 30-action fixture; Shield refresh (b2): its first 5 actions.
  const bodies = { b1: [0, 1, 2].flatMap(() => canon), b2: canon.slice(0, 5) };
  return {
    name: 'sim-seed-mock',
    enforce: 'pre',
    transform(code, id) {
      if (id.split('?')[0] !== target) return null;
      return { code: seedMockSource(code, version, target, bodies), map: null };
    },
  };
}
