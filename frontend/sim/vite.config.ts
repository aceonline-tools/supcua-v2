import path from 'node:path';
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { seedMockPlugin } from './seed-plugin.mjs';

export default defineConfig({
  root: path.join(import.meta.dirname, 'web'),
  cacheDir: path.join(import.meta.dirname, '.cache/.vite-shell'),
  plugins: [seedMockPlugin(path.dirname(import.meta.dirname), 'current'), svelte()],
  define: { __SIM_STATIC__: 'false', __SIM_PORTS__: process.env.SIM_PORTS ?? '{}' },
  server: { fs: { allow: [path.resolve(import.meta.dirname, '../..')] }, host: '127.0.0.1', port: 5700, strictPort: true, allowedHosts: ['localhost', '127.0.0.1'] },
});
