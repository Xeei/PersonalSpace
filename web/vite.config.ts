import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// In development the Go server runs separately (`personalspace serve`); the
// Vite dev server reloads the page on edits and forwards API calls to it.
const apiPort = process.env.PERSONALSPACE_PORT ?? '8765';

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': `http://127.0.0.1:${apiPort}`,
    },
  },
  build: {
    // Bundled into the Go binary by internal/webui.
    outDir: '../internal/webui/dist/app',
    emptyOutDir: true,
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
});
