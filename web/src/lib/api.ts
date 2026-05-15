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
  /**
   * Whether the caller must provide the setup token to complete the
   * wizard. The backend returns false when the request originates from
   * a loopback address — operators running redivisor locally don't
   * need to copy the token out of the server log.
   */
  token_required: boolean;
}

export interface CompleteSetupRequest {
  /** Optional when `SetupStatus.token_required` is false. */
  token?: string;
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

// --- Backups ---------------------------------------------------------

export type BackupMode = 'rdb' | 'dump';
export type BackupStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';

export interface BackupArtifact {
  id: string;
  object_key: string;
  storage_kind: string;
  size_bytes: number;
  checksum_algo: string;
  checksum_hex: string;
  compression: string;
  created_at: string;
}

export interface BackupRun {
  id: string;
  instance_id: string;
  mode: BackupMode;
  status: BackupStatus;
  bytes_total: number;
  artifacts_count: number;
  started_at?: string;
  finished_at?: string;
  error_message?: string;
  triggered_by: string;
  created_at: string;
  artifacts?: BackupArtifact[];
}

export interface BackupRunResult {
  run_id: string;
  artifact_id: string;
  object_key: string;
  size_bytes: number;
  checksum: string;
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

  backups: {
    list: (params?: { instance?: string; limit?: number }) => {
      const qs = new URLSearchParams();
      if (params?.instance) qs.set('instance', params.instance);
      if (params?.limit !== undefined) qs.set('limit', String(params.limit));
      const suffix = qs.toString() ? `?${qs.toString()}` : '';
      return apiFetch<BackupRun[]>(`/api/v1/backups${suffix}`);
    },
    get: (id: string) => apiFetch<BackupRun>(`/api/v1/backups/${encodeURIComponent(id)}`),
    runForInstance: (instanceID: string, body?: { triggered_by?: string }) =>
      apiFetch<BackupRunResult>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/backups`,
        body ? { method: 'POST', body } : { method: 'POST' },
      ),
  },
};
