-- 028: audit trail for mutating admin calls.
--
-- The admin API is guarded by one shared token, so "who changed this and when"
-- had no answer beyond journal lines. Every mutating /api/v1 request now records
-- method, path, resulting status and the caller, whether it succeeded or not.
CREATE TABLE IF NOT EXISTS admin_audit_log (
    id          BIGSERIAL PRIMARY KEY,
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    method      TEXT NOT NULL,
    path        TEXT NOT NULL,
    status      INTEGER NOT NULL,
    remote_addr TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_admin_audit_at ON admin_audit_log (at DESC);
