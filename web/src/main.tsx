import '@/lib/i18n';

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import { Toaster } from 'sonner';

import { App } from '@/App';
import { ErrorBoundary } from '@/components/layout/ErrorBoundary';
import { ApiError } from '@/lib/api';
import { bootstrapTheme } from '@/lib/theme';
import { toast } from '@/lib/toast';
import { ErrorPage } from '@/routes/ErrorPage';

import '@/index.css';

// Seed the saved theme onto <html> before React mounts so the first
// paint already uses the right palette.
bootstrapTheme();

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // Most redivisor reads are cheap to refetch, but the UI feels
      // best when we don't hammer the server on every focus event.
      refetchOnWindowFocus: false,
      // Don't retry on 4xx — those are deterministic client errors.
      // Retry once on 5xx / network issues.
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status < 500) return false;
        return failureCount < 2;
      },
      staleTime: 5_000,
    },
    mutations: {
      onError: (err) => {
        toast.error(err);
      },
    },
  },
});

const rootElement = document.getElementById('root');
if (!rootElement) {
  throw new Error('redivisor: #root element missing from index.html');
}

createRoot(rootElement).render(
  <StrictMode>
    <ErrorBoundary fallback={(error, reset) => <ErrorPage error={error} reset={reset} />}>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </QueryClientProvider>
    </ErrorBoundary>
    <Toaster
      position="top-right"
      theme="system"
      closeButton
      offset={16}
      toastOptions={{
        unstyled: false,
        classNames: {
          toast:
            'group !rounded-md !border !border-[color:var(--color-border-strong)] ' +
            '!bg-[var(--color-surface)] !text-[var(--color-app-fg)] !font-sans ' +
            '!shadow-lg !text-sm',
          title: '!font-medium',
          description: '!text-[var(--color-muted-fg)]',
          actionButton:
            '!bg-[var(--color-accent)] !text-[var(--color-accent-fg)] !rounded ' +
            '!px-2 !py-1 !text-xs !font-medium',
          cancelButton:
            '!bg-[var(--color-muted)] !text-[var(--color-app-fg)] !rounded ' +
            '!px-2 !py-1 !text-xs',
          closeButton:
            '!bg-[var(--color-surface)] !border-[color:var(--color-border)] ' +
            '!text-[var(--color-muted-fg)]',
          success:
            '!border-[color:var(--color-success)]/40 ' +
            '!bg-[color:var(--color-success)]/10',
          error:
            '!border-[color:var(--color-danger)]/40 ' +
            '!bg-[color:var(--color-danger)]/10',
          warning:
            '!border-[color:var(--color-warning)]/40 ' +
            '!bg-[color:var(--color-warning)]/10',
        },
      }}
    />
  </StrictMode>,
);
