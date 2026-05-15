import path from 'node:path';

import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Vite configuration for redivisor-web.
//
//   - During `pnpm dev`, /api and /healthz proxy to the redivisor Go
//     server on the address pointed at by REDIVISOR_API_ORIGIN (or
//     http://127.0.0.1:8080 by default). This keeps the cookie-/cors-
//     less single-origin model we'll use in production.
//   - `pnpm build` writes the bundle into ./dist; the Go binary picks
//     it up via embed.FS in a follow-up commit.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': {
        target: process.env.REDIVISOR_API_ORIGIN ?? 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
      '/healthz': {
        target: process.env.REDIVISOR_API_ORIGIN ?? 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
      '/readyz': {
        target: process.env.REDIVISOR_API_ORIGIN ?? 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
    },
  },
  build: {
    // The Go binary embeds the built bundle via go:embed in
    // internal/webui — write directly there so `make build` doesn't
    // need a copy step.
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    sourcemap: true,
    target: 'es2022',
  },
});
