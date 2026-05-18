import { withThemeByClassName } from '@storybook/addon-themes';
import type { Preview } from '@storybook/react-vite';

import '../src/index.css';

// Storybook preview wires three things into every story:
//   1. our actual design tokens (via the index.css import above), so a
//      story is visually identical to the real app;
//   2. the .light / .dark class toggle on <html>, which our token CSS
//      already keys off — picked via the addon-themes toolbar;
//   3. backgrounds matched to --color-app so canvases don't render on
//      Storybook's default white.
const preview: Preview = {
  parameters: {
    layout: 'padded',
    controls: { expanded: true, sort: 'requiredFirst' },
    backgrounds: {
      default: 'app',
      values: [
        { name: 'app', value: 'hsl(240 6% 4%)' },
        { name: 'surface', value: 'hsl(240 5% 8%)' },
        { name: 'app-light', value: 'hsl(220 14% 99%)' },
      ],
    },
    a11y: { context: '#storybook-root' },
    docs: { toc: true },
  },
  decorators: [
    withThemeByClassName({
      themes: { light: 'light', dark: 'dark' },
      defaultTheme: 'dark',
    }),
  ],
};

export default preview;
