ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS workflow_status TEXT NOT NULL DEFAULT 'collected';

ALTER TABLE articles
    ADD CONSTRAINT articles_workflow_status_ck
    CHECK (workflow_status IN ('collected','eligible','generating','generated','approved','blocked','published'));

CREATE INDEX IF NOT EXISTS idx_articles_workflow_status ON articles(workflow_status, published_at DESC NULLS LAST);

ALTER TABLE content_outputs
    ADD COLUMN IF NOT EXISTS model_provider TEXT,
    ADD COLUMN IF NOT EXISTS model_name TEXT,
    ADD COLUMN IF NOT EXISTS prompt_version TEXT,
    ADD COLUMN IF NOT EXISTS generation_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS generation_finished_at TIMESTAMPTZ;
