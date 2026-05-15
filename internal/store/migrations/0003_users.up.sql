-- 0003 · Users and sessions.
--
-- M1 ships a single local-account role model (viewer/operator/admin).
-- The full RBAC matrix (per-resource permissions, API tokens with
-- scopes) lands in M4; this migration only adds the foundation.

CREATE TABLE users (
    id              TEXT NOT NULL PRIMARY KEY,
    email           TEXT NOT NULL UNIQUE,
    display_name    TEXT NOT NULL,
    password_hash   TEXT NOT NULL,                          -- bcrypt
    role            TEXT NOT NULL CHECK (role IN ('viewer', 'operator', 'admin')),
    is_active       INTEGER NOT NULL DEFAULT 1,
    locale          TEXT,                                   -- preferred ui locale
    timezone        TEXT,                                   -- IANA tz
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    last_login_at   TEXT
);

CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_users_is_active ON users(is_active);

-- sessions backs the dashboard login. Tokens are kept server-side
-- (token_hash) so the operator can revoke them; the plaintext value
-- only ever lives in the response cookie.
CREATE TABLE sessions (
    id              TEXT NOT NULL PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      TEXT NOT NULL UNIQUE,                   -- sha256(token)
    expires_at      TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    last_used_at    TEXT,
    revoked_at      TEXT,
    ip_address      TEXT,
    user_agent      TEXT
);

CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);
