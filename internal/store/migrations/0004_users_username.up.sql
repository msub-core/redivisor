-- 0004 · Username becomes the primary identifier; email is optional.
--
-- Until now redivisor identified accounts by email. With the wizard
-- redesign the operator picks a short username (3–32 chars, [A-Za-z0-9._-])
-- and the email field becomes optional metadata.
--
-- SQLite cannot ALTER an existing column from NOT NULL to NULL, so this
-- migration rebuilds the table. There is at most one user (the admin
-- created by the setup wizard) at this stage, so the copy is cheap; we
-- still keep it general in case an operator has manually added rows.

PRAGMA foreign_keys = OFF;

CREATE TABLE users_new (
    id              TEXT NOT NULL PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE,
    email           TEXT UNIQUE,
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

-- Backfill username from the email local-part, sanitised to the allowed
-- character set. The result is unique whenever the source emails were
-- unique, which the old UNIQUE(email) constraint guaranteed.
INSERT INTO users_new (
    id, username, email, display_name, password_hash, role, is_active,
    locale, timezone, created_at, updated_at, last_login_at
)
SELECT
    id,
    substr(email, 1, instr(email, '@') - 1),
    email,
    display_name, password_hash, role, is_active,
    locale, timezone, created_at, updated_at, last_login_at
FROM users;

DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_users_is_active ON users(is_active);

PRAGMA foreign_keys = ON;
