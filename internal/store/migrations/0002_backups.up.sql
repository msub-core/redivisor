-- 0002 · Backup execution records and the artifacts produced by them.
--
-- The schedule_id and storage_target_id columns are NULLABLE because the
-- corresponding tables (schedules, storage_targets) land in M2. Treating
-- them as forward-references — typed but not constrained — keeps the
-- migrations additive and the API stable.

CREATE TABLE backup_runs (
    id              TEXT NOT NULL PRIMARY KEY,
    instance_id     TEXT NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    schedule_id     TEXT,                                       -- M2: schedules(id)
    storage_target_id TEXT,                                     -- M2: storage_targets(id)
    mode            TEXT NOT NULL CHECK (mode IN ('rdb', 'dump')),
    status          TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'canceled')),
    started_at      TEXT,
    finished_at     TEXT,
    bytes_total     INTEGER,
    artifacts_count INTEGER NOT NULL DEFAULT 0,
    error_message   TEXT,
    triggered_by    TEXT NOT NULL,                              -- cli / api / schedule:... / user:...
    metadata_json   TEXT,
    created_at      TEXT NOT NULL
);

CREATE INDEX idx_backup_runs_instance_created
    ON backup_runs(instance_id, created_at DESC);
CREATE INDEX idx_backup_runs_status_created
    ON backup_runs(status, created_at DESC);

CREATE TABLE backup_artifacts (
    id              TEXT NOT NULL PRIMARY KEY,
    run_id          TEXT NOT NULL REFERENCES backup_runs(id) ON DELETE CASCADE,
    node_label      TEXT,                                       -- cluster only
    storage_kind    TEXT NOT NULL,                              -- local / s3 / sftp / webdav
    storage_target_id TEXT,                                     -- M2: storage_targets(id)
    object_key      TEXT NOT NULL,
    size_bytes      INTEGER NOT NULL,
    checksum_algo   TEXT NOT NULL,
    checksum_hex    TEXT NOT NULL,
    compression     TEXT NOT NULL CHECK (compression IN ('none', 'zstd')),
    created_at      TEXT NOT NULL
);

CREATE INDEX idx_backup_artifacts_run ON backup_artifacts(run_id);
