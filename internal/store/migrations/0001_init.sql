-- Times are Unix milliseconds. Token and proof columns hold SHA-256 hashes.

CREATE TABLE settings (
  id                INTEGER PRIMARY KEY CHECK (id = 1),
  registration_open INTEGER NOT NULL CHECK (registration_open IN (0, 1)),
  max_seal_bytes    INTEGER NOT NULL,
  user_quota_bytes  INTEGER NOT NULL,
  server_quota_bytes INTEGER NOT NULL
) STRICT;

INSERT INTO settings VALUES (1, 0, 20971520, 524288000, 10737418240);

CREATE TABLE users (
  id                   TEXT PRIMARY KEY,
  username             TEXT NOT NULL UNIQUE,
  password_hash        TEXT NOT NULL,
  role                 TEXT NOT NULL CHECK (role IN ('admin', 'user')),
  disabled             INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
  must_change_password INTEGER NOT NULL DEFAULT 0 CHECK (must_change_password IN (0, 1)),
  temp_password_expires_at INTEGER,
  created_at           INTEGER NOT NULL,
  last_login_at        INTEGER
) STRICT;

CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

-- actor and target are names, not references, so entries outlive accounts.
CREATE TABLE audit (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     INTEGER NOT NULL,
  actor  TEXT NOT NULL,
  action TEXT NOT NULL,
  target TEXT NOT NULL,
  detail TEXT NOT NULL
) STRICT;
CREATE INDEX audit_at ON audit (at);

-- Burning sets burned_at and burn_reason and clears the salt and hashes.
-- has_blob stays 1 until the ciphertext file is gone: a seal whose views ran
-- out keeps it, and uses quota, while tickets are still valid.
CREATE TABLE seals (
  id              TEXT PRIMARY KEY,
  owner_id        TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  label           TEXT NOT NULL,
  access          TEXT NOT NULL CHECK (access IN ('public', 'login')),
  crypto_version  INTEGER NOT NULL,
  salt            BLOB,
  link_proof_hash BLOB,
  open_token_hash BLOB,
  size_bytes      INTEGER NOT NULL CHECK (size_bytes >= 0),
  has_blob        INTEGER NOT NULL DEFAULT 1 CHECK (has_blob IN (0, 1)),
  created_at      INTEGER NOT NULL,
  expires_at      INTEGER NOT NULL,
  max_views       INTEGER,
  view_count      INTEGER NOT NULL DEFAULT 0,
  failed_attempts INTEGER NOT NULL DEFAULT 0,
  locked_until    INTEGER,
  burned_at       INTEGER,
  burn_reason     TEXT CHECK (burn_reason IN ('expired', 'views', 'owner', 'admin')),
  CHECK (max_views IS NULL OR view_count <= max_views),
  CHECK ((burned_at IS NULL) = (burn_reason IS NULL)),
  CHECK (burned_at IS NOT NULL OR (salt IS NOT NULL AND link_proof_hash IS NOT NULL AND open_token_hash IS NOT NULL)),
  CHECK (burned_at IS NULL OR (salt IS NULL AND link_proof_hash IS NULL AND open_token_hash IS NULL))
) STRICT;
CREATE INDEX seals_owner ON seals (owner_id, created_at);
CREATE INDEX seals_active_expiry ON seals (expires_at) WHERE burned_at IS NULL;
CREATE INDEX seals_burned ON seals (burned_at) WHERE burned_at IS NOT NULL;

CREATE TABLE seal_events (
  id      INTEGER PRIMARY KEY,
  seal_id TEXT NOT NULL REFERENCES seals (id) ON DELETE CASCADE,
  at      INTEGER NOT NULL,
  type    TEXT NOT NULL,
  detail  TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX seal_events_seal ON seal_events (seal_id, id);

CREATE TABLE tickets (
  token_hash BLOB PRIMARY KEY,
  seal_id    TEXT NOT NULL REFERENCES seals (id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX tickets_seal ON tickets (seal_id, expires_at);
CREATE INDEX tickets_expiry ON tickets (expires_at);
