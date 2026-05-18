// Domain types matching the Go backend DTOs. Manually kept in sync —
// no codegen. When the backend changes a payload shape, update this
// file in the same PR.

export interface VersionInfo {
  version: string;
  commit: string;
  build_date: string;
  go_version: string;
  os: string;
  arch: string;
}

// --- Setup / auth ----------------------------------------------------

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
  username: string;
  /** Optional metadata — accounts log in by username, email is for contact. */
  email?: string;
  display_name: string;
  password: string;
  locale?: string;
  timezone?: string;
}

export interface CurrentUser {
  id: string;
  username: string;
  email?: string;
  display_name: string;
  role: 'viewer' | 'operator' | 'admin';
  locale?: string;
  timezone?: string;
  last_login_at?: string;
  created_at: string;
}

export interface LoginRequest {
  /** Username or email — the backend resolves either. */
  identifier: string;
  password: string;
}

// --- Instances -------------------------------------------------------

export type Topology = 'standalone' | 'sentinel' | 'cluster';

export interface Instance {
  id: string;
  name: string;
  topology: Topology;
  address: string;
  /** Standalone only — undefined for sentinel/cluster. */
  db?: number;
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

// UpdateInstanceRequest carries only the fields the user actually
// changed — every omitted key tells the backend to leave that field
// alone. The `credentials` envelope is similarly optional: omit it to
// keep the stored secret, or include it to replace username+password.
export interface UpdateInstanceRequest {
  name?: string;
  addr?: string;
  db?: number;
  tags?: string[];
  credentials?: {
    username: string;
    password: string;
  };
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

export interface VerifyResult {
  run_id: string;
  object_key: string;
  expected_sha256: string;
  computed_sha256: string;
  checksum_match: boolean;
  stored_bytes: number;
  read_bytes: number;
  compression: 'none' | 'zstd';
}

// --- Key browser -----------------------------------------------------

export type RedisKeyType = 'string' | 'list' | 'hash' | 'set' | 'zset' | 'stream' | 'none';

export interface KeyListEntry {
  key: string;
  type: RedisKeyType;
  /** -1: no expiry, -2: vanished mid-scan, otherwise seconds. */
  ttl_seconds: number;
}

export interface KeyList {
  /** Next SCAN cursor; 0 means the walk is complete. */
  cursor: number;
  keys: KeyListEntry[];
}

export interface KeyPreviewElement {
  field?: string;
  value: string;
  score?: number;
}

export interface KeyDetail {
  key: string;
  type: Exclude<RedisKeyType, 'none'>;
  ttl_seconds: number;
  /** Byte length for strings, element count for collections. */
  length: number;
  elements: KeyPreviewElement[];
  truncated: boolean;
}

// --- Backup schedules ------------------------------------------------

export interface Schedule {
  id: string;
  instance_id: string;
  cron_expr: string;
  enabled: boolean;
  triggered_by: string;
  created_at: string;
  updated_at: string;
  last_run_at?: string;
  last_run_status?: 'succeeded' | 'failed';
  last_run_error?: string;
  /** Best-effort next-fire timestamp from the running cron. */
  next_run_at?: string;
}

export interface UpsertScheduleRequest {
  cron_expr: string;
  enabled?: boolean;
  triggered_by?: string;
}

// --- Backup retention -------------------------------------------------

export interface RetentionPolicy {
  id?: string;
  instance_id: string;
  keep_daily: number;
  keep_weekly: number;
  keep_monthly: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertRetentionRequest {
  keep_daily?: number;
  keep_weekly?: number;
  keep_monthly?: number;
}

export type RetentionReason = 'kept_daily' | 'kept_weekly' | 'kept_monthly' | 'delete';

export interface RetentionDecision {
  run_id: string;
  created_at: string;
  keep: boolean;
  reason: RetentionReason;
}

export interface RetentionPreview {
  considered: number;
  kept: number;
  would_drop: number;
  decisions: RetentionDecision[];
}

// --- Stats (INFO commandstats + SLOWLOG) -----------------------------

export interface CommandStat {
  command: string;
  calls: number;
  usec_total: number;
  usec_per_call: number;
  rejected_calls: number;
  failed_calls: number;
}

export interface SlowLogEntry {
  id: number;
  at_unix_millis: number;
  duration_micros: number;
  command: string;
  args: string[];
  client_addr?: string;
  client_name?: string;
}
