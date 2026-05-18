import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';

// Theme resolution.
//
// The CSS in index.css already handles three states via classes on
// <html>:
//   - .dark            → forced dark
//   - .light           → forced light (suppresses the prefers-color-scheme dark block)
//   - neither          → follow OS via prefers-color-scheme
//
// This provider lets the user pick one of the three settings, persists
// the choice in localStorage, and keeps <html> in sync.
export type Theme = 'system' | 'light' | 'dark';

const STORAGE_KEY = 'redivisor.theme';
export const SUPPORTED_THEMES: readonly Theme[] = ['system', 'light', 'dark'];

function readStoredTheme(): Theme {
  if (typeof window === 'undefined') return 'system';
  const v = window.localStorage.getItem(STORAGE_KEY);
  return v === 'light' || v === 'dark' || v === 'system' ? v : 'system';
}

// applyTheme mutates <html> so the CSS rules in index.css resolve to
// the right palette. Exported so main.tsx can call it before the React
// tree mounts — avoids a flash of the wrong palette on first paint.
export function applyTheme(theme: Theme): void {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  root.classList.remove('light', 'dark');
  if (theme === 'light') root.classList.add('light');
  else if (theme === 'dark') root.classList.add('dark');
}

interface ThemeContextValue {
  theme: Theme;
  setTheme: (next: Theme) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => readStoredTheme());

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  // Cross-tab sync: if the user toggles the theme in another tab, mirror
  // the change here so the open tabs stay consistent.
  useEffect(() => {
    if (typeof window === 'undefined') return;
    const onStorage = (e: StorageEvent) => {
      if (e.key !== STORAGE_KEY) return;
      const next =
        e.newValue === 'light' || e.newValue === 'dark' || e.newValue === 'system'
          ? e.newValue
          : 'system';
      setThemeState(next);
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const setTheme = useCallback((next: Theme) => {
    setThemeState(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // localStorage can throw in private/locked-down browsing modes —
      // theme still applies for the current tab via the effect above.
    }
  }, []);

  const value = useMemo<ThemeContextValue>(() => ({ theme, setTheme }), [theme, setTheme]);

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error('useTheme must be called inside <ThemeProvider>');
  }
  return ctx;
}

// Read the stored theme without subscribing to the provider. Useful from
// the bootstrap path (main.tsx) to seed <html> before React mounts.
export function bootstrapTheme(): void {
  applyTheme(readStoredTheme());
}
