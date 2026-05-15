// Tiny redivisor API client.
//
// We use the global fetch API rather than an HTTP library so the bundle
// stays small and the surface area matches what's documented in
// docs/api. Every request goes through one helper so error handling and
// envelope unwrapping live in one place.

export interface VersionInfo {
  version: string;
  commit: string;
  build_date: string;
  go_version: string;
  os: string;
  arch: string;
}

export interface ApiErrorPayload {
  code: string;
  message: string;
  details?: Record<string, string>;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: Record<string, string> | undefined;

  constructor(status: number, payload: ApiErrorPayload) {
    super(payload.message || `HTTP ${status}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = payload.code;
    this.details = payload.details;
  }
}

interface Envelope<T> {
  data?: T;
  error?: ApiErrorPayload;
  meta?: { request_id?: string };
}

interface FetchOptions {
  method?: string;
  body?: unknown;
  signal?: AbortSignal;
}

/** apiFetch wraps fetch with envelope decoding and typed errors. */
export async function apiFetch<T>(path: string, opts: FetchOptions = {}): Promise<T> {
  const init: RequestInit = {
    method: opts.method ?? 'GET',
    credentials: 'same-origin',
    headers: {
      Accept: 'application/json',
      ...(opts.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
    },
    ...(opts.body !== undefined ? { body: JSON.stringify(opts.body) } : {}),
    ...(opts.signal !== undefined ? { signal: opts.signal } : {}),
  };
  const res = await fetch(path, init);

  // 204 No Content carries no envelope.
  if (res.status === 204) {
    return undefined as T;
  }

  let body: Envelope<T> | null = null;
  try {
    body = (await res.json()) as Envelope<T>;
  } catch {
    if (!res.ok) {
      throw new ApiError(res.status, { code: 'http_error', message: res.statusText });
    }
    throw new ApiError(res.status, { code: 'invalid_response', message: 'response is not JSON' });
  }

  if (!res.ok || body.error) {
    const err = body.error ?? { code: 'http_error', message: res.statusText };
    throw new ApiError(res.status, err);
  }
  return body.data as T;
}

// --- Setup / auth types ----------------------------------------------

export interface SetupStatus {
  completed: boolean;
}

export interface CompleteSetupRequest {
  token: string;
  email: string;
  display_name: string;
  password: string;
  locale?: string;
  timezone?: string;
}

export interface CurrentUser {
  id: string;
  email: string;
  display_name: string;
  role: 'viewer' | 'operator' | 'admin';
  locale?: string;
  timezone?: string;
  last_login_at?: string;
  created_at: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

// --- Instances -------------------------------------------------------

export type Topology = 'standalone' | 'sentinel' | 'cluster';

export interface Instance {
  id: string;
  name: string;
  topology: Topology;
  address: string;
  tags: string[];
  created_at: string;
  updated_at: string;
}

export interface CreateInstanceRequest {
  name: string;
  addr: string;
  db?: number;
  username?: string;
  password?: string;
  tags?: string[];
}

export interface PingResult {
  ping: string;
  info: Record<string, string>;
}

// --- Endpoint helpers -------------------------------------------------

export const api = {
  version: () => apiFetch<VersionInfo>('/api/v1/version'),

  setup: {
    status: () => apiFetch<SetupStatus>('/api/v1/setup/status'),
    complete: (body: CompleteSetupRequest) =>
      apiFetch<{ user_id: string }>('/api/v1/setup', { method: 'POST', body }),
  },

  auth: {
    me: () => apiFetch<CurrentUser>('/api/v1/auth/me'),
    login: (body: LoginRequest) =>
      apiFetch<CurrentUser>('/api/v1/auth/login', { method: 'POST', body }),
    logout: () => apiFetch<void>('/api/v1/auth/logout', { method: 'POST' }),
  },

  instances: {
    list: () => apiFetch<Instance[]>('/api/v1/instances'),
    get: (id: string) => apiFetch<Instance>(`/api/v1/instances/${encodeURIComponent(id)}`),
    create: (body: CreateInstanceRequest) =>
      apiFetch<Instance>('/api/v1/instances', { method: 'POST', body }),
    remove: (id: string) =>
      apiFetch<void>(`/api/v1/instances/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    ping: (id: string) =>
      apiFetch<PingResult>(`/api/v1/instances/${encodeURIComponent(id)}/ping`, {
        method: 'POST',
      }),
  },
};
