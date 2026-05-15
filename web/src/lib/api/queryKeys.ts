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
} as const;
