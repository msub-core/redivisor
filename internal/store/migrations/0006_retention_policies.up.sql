-- 0006 · Per-instance backup retention policies.
--
-- Implements GFS (grandfather-father-son) rotation: keep the most
-- recent N daily, weekly, and monthly snapshots per instance and
-- delete everything else after each successful run.
--
-- Policies are optional — when no row exists for an instance, every
-- backup is retained forever (the M1 behaviour). 0 in any keep_*
-- column means "this tier is disabled" rather than "delete every
-- backup in this tier" — operators can opt out of weekly/monthly
-- without losing dailies.

CREATE TABLE backup_retention_policies (
    id             TEXT NOT NULL PRIMARY KEY,
    instance_id    TEXT NOT NULL UNIQUE REFERENCES instances(id) ON DELETE CASCADE,
    keep_daily     INTEGER NOT NULL DEFAULT 7  CHECK (keep_daily   >= 0),
    keep_weekly    INTEGER NOT NULL DEFAULT 4  CHECK (keep_weekly  >= 0),
    keep_monthly   INTEGER NOT NULL DEFAULT 12 CHECK (keep_monthly >= 0),
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE INDEX idx_backup_retention_instance ON backup_retention_policies(instance_id);
