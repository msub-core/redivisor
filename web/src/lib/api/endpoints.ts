import { apiFetch } from './client';
import type {
  BackupRun,
  BackupRunResult,
  CommandStat,
  CompleteSetupRequest,
  CreateInstanceRequest,
  CurrentUser,
  Instance,
  KeyDetail,
  KeyList,
  LoginRequest,
  PingResult,
  RetentionPolicy,
  RetentionPreview,
  Schedule,
  SetupStatus,
  SlowLogEntry,
  UpdateInstanceRequest,
  UpsertRetentionRequest,
  UpsertScheduleRequest,
  VerifyResult,
  VersionInfo,
} from './types';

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
    update: (id: string, body: UpdateInstanceRequest) =>
      apiFetch<Instance>(`/api/v1/instances/${encodeURIComponent(id)}`, {
        method: 'PUT',
        body,
      }),
    remove: (id: string) =>
      apiFetch<void>(`/api/v1/instances/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    ping: (id: string) =>
      apiFetch<PingResult>(`/api/v1/instances/${encodeURIComponent(id)}/ping`, {
        method: 'POST',
      }),
    preflight: (body: { addr: string; db?: number; username?: string; password?: string }) =>
      apiFetch<PingResult>('/api/v1/instances/preflight', { method: 'POST', body }),
  },

  stats: {
    commandStats: (instanceID: string) =>
      apiFetch<CommandStat[]>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/commandstats`,
      ),
    slowLog: (instanceID: string, count?: number) => {
      const qs = new URLSearchParams();
      if (count !== undefined) qs.set('count', String(count));
      const suffix = qs.toString() ? `?${qs.toString()}` : '';
      return apiFetch<SlowLogEntry[]>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/slowlog${suffix}`,
      );
    },
  },

  keys: {
    list: (
      instanceID: string,
      params?: { cursor?: number; match?: string; count?: number },
    ) => {
      const qs = new URLSearchParams();
      if (params?.cursor !== undefined) qs.set('cursor', String(params.cursor));
      if (params?.match) qs.set('match', params.match);
      if (params?.count !== undefined) qs.set('count', String(params.count));
      const suffix = qs.toString() ? `?${qs.toString()}` : '';
      return apiFetch<KeyList>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/keys${suffix}`,
      );
    },
    lookup: (instanceID: string, key: string) => {
      const qs = new URLSearchParams({ key });
      return apiFetch<KeyDetail>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/keys/lookup?${qs.toString()}`,
      );
    },
  },

  retention: {
    get: (instanceID: string) =>
      apiFetch<RetentionPolicy>(`/api/v1/instances/${encodeURIComponent(instanceID)}/retention`),
    upsert: (instanceID: string, body: UpsertRetentionRequest) =>
      apiFetch<RetentionPolicy>(`/api/v1/instances/${encodeURIComponent(instanceID)}/retention`, {
        method: 'PUT',
        body,
      }),
    remove: (instanceID: string) =>
      apiFetch<void>(`/api/v1/instances/${encodeURIComponent(instanceID)}/retention`, {
        method: 'DELETE',
      }),
    preview: (instanceID: string, body: UpsertRetentionRequest) =>
      apiFetch<RetentionPreview>(
        `/api/v1/instances/${encodeURIComponent(instanceID)}/retention/preview`,
        { method: 'POST', body },
      ),
  },

  schedules: {
    get: (instanceID: string) =>
      apiFetch<Schedule>(`/api/v1/instances/${encodeURIComponent(instanceID)}/schedule`),
    upsert: (instanceID: string, body: UpsertScheduleRequest) =>
      apiFetch<Schedule>(`/api/v1/instances/${encodeURIComponent(instanceID)}/schedule`, {
        method: 'PUT',
        body,
      }),
    remove: (instanceID: string) =>
      apiFetch<void>(`/api/v1/instances/${encodeURIComponent(instanceID)}/schedule`, {
        method: 'DELETE',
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
    verify: (id: string) =>
      apiFetch<VerifyResult>(`/api/v1/backups/${encodeURIComponent(id)}/verify`, {
        method: 'POST',
      }),
  },
};
