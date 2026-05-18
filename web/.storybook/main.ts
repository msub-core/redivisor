import path from 'node:path';

import type { StorybookConfig } from '@storybook/react-vite';

// Storybook reuses the project's vite.config.ts (including the
// @tailwindcss/vite plugin and the `@` alias) when the framework is
// @storybook/react-vite. We only override the parts that Storybook
// needs to know about — story discovery, addons, react-docgen.
const config: StorybookConfig = {
  framework: '@storybook/react-vite',
  stories: ['../src/**/*.stories.@(ts|tsx|mdx)'],
  addons: ['@storybook/addon-a11y', '@storybook/addon-themes'],
  typescript: {
    reactDocgen: 'react-docgen-typescript',
  },
  viteFinal: async (cfg) => {
    cfg.resolve = cfg.resolve ?? {};
    cfg.resolve.alias = {
      ...(cfg.resolve.alias ?? {}),
      '@': path.resolve(__dirname, '../src'),
    };
    return cfg;
  },
};

export default config;
