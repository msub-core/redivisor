-- 0001 · Initial M1 schema.
--
-- Only the tables strictly required to register and connect to a Redis
-- instance are created here. Later milestones add schedules, backup runs,
-- users, audit log, and so on through their own migrations.

CREATE TABLE instances (
    id              TEXT NOT NULL PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    topology        TEXT NOT NULL CHECK (topology IN ('standalone', 'sentinel', 'cluster')),
    config_json     TEXT NOT NULL,
    tls_config_json TEXT,
    tags            TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    deleted_at      TEXT
);

CREATE INDEX idx_instances_topology ON instances(topology);
CREATE INDEX idx_instances_deleted_at ON instances(deleted_at);

CREATE TABLE instance_credentials (
    instance_id     TEXT NOT NULL PRIMARY KEY
        REFERENCES instances(id) ON DELETE CASCADE,
    encrypted_blob  BLOB NOT NULL,
    key_id          TEXT NOT NULL,
    rotated_at      TEXT NOT NULL
);

CREATE TABLE settings (
    key             TEXT NOT NULL PRIMARY KEY,
    value_json      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
