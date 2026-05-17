-- Roll back 0004: drop the username column and restore the NOT NULL
-- constraint on email. Rows whose email was left NULL are filled with a
-- synthetic local-domain address so the constraint can be satisfied.

PRAGMA foreign_keys = OFF;

CREATE TABLE users_old (
    id              TEXT NOT NULL PRIMARY KEY,
    email           TEXT NOT NULL UNIQUE,
    display_name    TEXT NOT NULL,
    password_hash   TEXT NOT NULL,
    role            TEXT NOT NULL CHECK (role IN ('viewer', 'operator', 'admin')),
    is_active       INTEGER NOT NULL DEFAULT 1,
    locale          TEXT,
    timezone        TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    last_login_at   TEXT
);

INSERT INTO users_old (
    id, email, display_name, password_hash, role, is_active,
    locale, timezone, created_at, updated_at, last_login_at
)
SELECT
    id,
    COALESCE(email, username || '@local'),
    display_name, password_hash, role, is_active,
    locale, timezone, created_at, updated_at, last_login_at
FROM users;

DROP TABLE users;
ALTER TABLE users_old RENAME TO users;

CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_users_is_active ON users(is_active);

PRAGMA foreign_keys = ON;
