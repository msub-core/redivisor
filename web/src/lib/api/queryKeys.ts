// Centralized TanStack Query key factories.
//
// Each entity gets a hierarchy:
//   - .all() — the bare prefix; invalidate to nuke every cached
//     read for the entity.
//   - .list() / .list(params) — the listing endpoint cache.
//   - .detail(id) — a single record's cache.
//
// Mutations should invalidate at the level whose state they affect:
// create / delete usually use .all() so both the list and the detail
// caches refresh; updates can setQueryData on detail and invalidate
// list separately.
export const qk = {
  version: () => ['version'] as const,

  setup: {
    status: () => ['setup', 'status'] as const,
  },

  auth: {
    me: () => ['auth', 'me'] as const,
  },

  instances: {
    all: () => ['instances'] as const,
    list: () => ['instances', 'list'] as const,
    detail: (id: string) => ['instances', 'detail', id] as const,
  },

  backups: {
    all: () => ['backups'] as const,
    list: (params?: { instance?: string }) => ['backups', 'list', params ?? {}] as const,
    detail: (id: string) => ['backups', 'detail', id] as const,
  },

  keys: {
    all: (instanceID: string) => ['keys', instanceID] as const,
    // Each cursor+match+count combo gets its own cache entry so
    // re-visiting a page is instant.
    list: (instanceID: string, params: { cursor: number; match: string; count: number }) =>
      ['keys', instanceID, 'list', params] as const,
    detail: (instanceID: string, key: string) =>
      ['keys', instanceID, 'detail', key] as const,
  },

  stats: {
    commandStats: (instanceID: string) => ['stats', instanceID, 'commandstats'] as const,
    slowLog: (instanceID: string, count: number) =>
      ['stats', instanceID, 'slowlog', count] as const,
  },

  schedules: {
    detail: (instanceID: string) => ['schedules', instanceID] as const,
  },

  retention: {
    detail: (instanceID: string) => ['retention', instanceID] as const,
  },
} as const;
