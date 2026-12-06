-- 027: terminal 'superseded' job state.
--
-- The unique partial index uq_active_telegram_publication (003) allows several
-- 'failed' rows for one (content_output_id, channel_id) — that history is
-- deliberate — but only one row of a pair may re-enter an active state. The
-- redrive pass used to revive every failed row of a pair in a single UPDATE,
-- which the index rejected, aborting the whole statement: transport-failed jobs
-- were therefore never recovered automatically.
--
-- redrive now collapses older duplicates into 'superseded' (terminal, excluded
-- from the active set) before reviving the newest row, so the index is never
-- violated. The status needs to be part of the CHECK constraint to be storable.
ALTER TABLE telegram_publish_jobs
    DROP CONSTRAINT IF EXISTS telegram_publish_jobs_status_ck;

ALTER TABLE telegram_publish_jobs
    ADD CONSTRAINT telegram_publish_jobs_status_ck
    CHECK (status IN ('scheduled','ready','processing','retry_wait','published','failed','superseded'));

-- Queue health is read by the admin endpoint; keep the scan cheap.
CREATE INDEX IF NOT EXISTS idx_publish_jobs_superseded
    ON telegram_publish_jobs(status) WHERE status = 'superseded';
