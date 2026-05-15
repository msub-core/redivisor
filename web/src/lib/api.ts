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

/** apiFetch wraps fetch with envelope decoding and typed errors. */
export async function apiFetch<T>(
  path: string,
  init?: RequestInit,
): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
  });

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
  return (body.data as T);
}

// --- Endpoint helpers -------------------------------------------------

export const api = {
  version: () => apiFetch<VersionInfo>('/api/v1/version'),
};
