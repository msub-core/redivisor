-- 0005 · Per-instance backup schedules.
--
-- Each Redis instance can hold at most one schedule (UNIQUE
-- instance_id). The cron expression is stored verbatim; validation
-- happens at the application layer so we can give operators a friendly
-- error before the row lands in the database.
--
-- last_run_* columns are denormalised "most recent attempt" mirrors
-- maintained by the scheduler — convenient for the dashboard, but the
-- authoritative history still lives in the backup_runs table.

CREATE TABLE backup_schedules (
    id              TEXT NOT NULL PRIMARY KEY,
    instance_id     TEXT NOT NULL UNIQUE REFERENCES instances(id) ON DELETE CASCADE,
    cron_expr       TEXT NOT NULL,
    enabled         INTEGER NOT NULL DEFAULT 1,
    -- triggered_by is recorded on each scheduled run so audit / list
    -- views can distinguish operator-initiated backups from cron-driven
    -- ones.
    triggered_by    TEXT NOT NULL DEFAULT 'scheduler',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    last_run_at     TEXT,
    last_run_status TEXT,
    last_run_error  TEXT
);

CREATE INDEX idx_backup_schedules_instance ON backup_schedules(instance_id);
CREATE INDEX idx_backup_schedules_enabled ON backup_schedules(enabled);
