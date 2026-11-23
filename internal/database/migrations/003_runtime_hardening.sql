-- Runtime state machine and idempotency safeguards.
ALTER TABLE telegram_publish_jobs
    ADD CONSTRAINT telegram_publish_jobs_status_ck
    CHECK (status IN ('scheduled','ready','processing','retry_wait','published','failed'));

ALTER TABLE telegram_publish_jobs
    ADD CONSTRAINT telegram_publish_jobs_attempts_ck
    CHECK (attempts >= 0 AND max_attempts > 0 AND attempts <= max_attempts);

CREATE UNIQUE INDEX IF NOT EXISTS uq_active_telegram_publication
    ON telegram_publish_jobs(content_output_id, channel_id)
    WHERE status IN ('scheduled','ready','processing','retry_wait','published');

CREATE INDEX IF NOT EXISTS idx_articles_recent
    ON articles(published_at DESC NULLS LAST, id DESC);

ALTER TABLE content_outputs
    ADD CONSTRAINT content_outputs_validation_ck
    CHECK (validation_status IN ('pending','approved','rejected','blocked'));
