import { execFileSync } from 'node:child_process';
import path from 'node:path';

import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Resolved once per dev-server boot / build. Falls back to "dev" when
// the working tree is not a git checkout (e.g. inside the production
// Docker image where only the prebuilt bundle ships). execFile (not
// exec) keeps git's args fixed so there is no shell to interpolate.
function readAppVersion(): string {
  try {
    return execFileSync('git', ['describe', '--tags', '--always', '--dirty'], {
      cwd: path.resolve(__dirname, '..'),
      stdio: ['pipe', 'pipe', 'ignore'],
    })
      .toString()
      .trim();
  } catch {
    return 'dev';
  }
}

// Vite configuration for redivisor-web.
//
//   - During `pnpm dev`, /api and /healthz proxy to the redivisor Go
//     server on the address pointed at by REDIVISOR_API_ORIGIN (or
//     http://127.0.0.1:8080 by default). This keeps the cookie-/cors-
//     less single-origin model we'll use in production.
//   - `pnpm build` writes the bundle into ./dist; the Go binary picks
//     it up via embed.FS in a follow-up commit.
// Expose the resolved version through Vite's standard `import.meta.env`
// channel. Setting the variable on process.env before defineConfig
// runs means Vite's env-loading step picks it up like any other
// VITE_-prefixed value.
process.env.VITE_APP_VERSION = readAppVersion();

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
