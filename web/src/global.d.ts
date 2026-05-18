/// <reference types="vite/client" />

// Build-time environment values exposed via Vite's import.meta.env.
//
// VITE_APP_VERSION is the `git describe --tags --always --dirty`
// output resolved at config load (see vite.config.ts). Used in the
// SetupWizard header and any other place that wants the running
// build's identifier.
interface ImportMetaEnv {
  readonly VITE_APP_VERSION: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
