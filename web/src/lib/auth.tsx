import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  type ReactNode,
} from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  api,
  ApiError,
  type CurrentUser,
  type LoginRequest,
} from '@/lib/api';

// AuthState bundles the dashboard-wide auth view. We expose three
// loadable signals: bootstrap status, the current user, and the helpers
// that mutate them. Keeping it on one context means components do not
// have to wire several queries by hand.
export interface AuthState {
  bootstrapComplete: boolean | undefined;
  /**
   * Whether the setup wizard must collect the bootstrap token from the
   * operator. Undefined until the first /setup/status response lands.
   */
  setupTokenRequired: boolean | undefined;
  user: CurrentUser | null;
  isLoading: boolean;
  refresh: () => Promise<void>;
  login: (body: LoginRequest) => Promise<CurrentUser>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState | undefined>(undefined);

// AuthProvider wires the React Query bindings that back AuthState.
// It is mounted near the root of the app so every screen can call
// useAuth().
export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();

  const setupQuery = useQuery({
    queryKey: ['setup', 'status'],
    queryFn: api.setup.status,
    staleTime: 60_000,
  });

  const meQuery = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: async (): Promise<CurrentUser | null> => {
      try {
        return await api.auth.me();
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          // Anonymous is a perfectly valid state, not a query error.
          return null;
        }
        throw err;
      }
    },
    // Only run /me after we know bootstrap is complete — otherwise the
    // bootstrap gate guarantees a 401 setup_required and we'd just be
    // noisy.
    enabled: setupQuery.data?.completed === true,
    staleTime: 30_000,
  });

  const loginMutation = useMutation({
    mutationFn: (body: LoginRequest) => api.auth.login(body),
    onSuccess: (user) => {
      queryClient.setQueryData(['auth', 'me'], user);
    },
  });

  const logoutMutation = useMutation({
    mutationFn: api.auth.logout,
    onSuccess: () => {
      queryClient.setQueryData(['auth', 'me'], null);
    },
  });

  const refresh = useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['setup', 'status'] }),
      queryClient.invalidateQueries({ queryKey: ['auth', 'me'] }),
    ]);
  }, [queryClient]);

  const value = useMemo<AuthState>(() => {
    return {
      bootstrapComplete: setupQuery.data?.completed,
      setupTokenRequired: setupQuery.data?.token_required,
      user: meQuery.data ?? null,
      isLoading: setupQuery.isPending || (setupQuery.data?.completed === true && meQuery.isPending),
      refresh,
      login: (body) => loginMutation.mutateAsync(body),
      logout: () => logoutMutation.mutateAsync(),
    };
  }, [
    setupQuery.data?.completed,
    setupQuery.data?.token_required,
    setupQuery.isPending,
    meQuery.data,
    meQuery.isPending,
    refresh,
    loginMutation,
    logoutMutation,
  ]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used inside <AuthProvider>');
  }
  return ctx;
}
