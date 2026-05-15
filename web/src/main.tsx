import '@/lib/i18n';

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import { Toaster } from 'sonner';

import { App } from '@/App';
import { ErrorBoundary } from '@/components/layout/ErrorBoundary';
import { ApiError } from '@/lib/api';
import { toast } from '@/lib/toast';
import { ErrorPage } from '@/routes/ErrorPage';

import '@/index.css';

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
    <Toaster position="top-center" theme="system" richColors closeButton />
  </StrictMode>,
);
