CREATE UNIQUE INDEX IF NOT EXISTS uq_articles_source_content_hash
    ON articles(source_id, content_hash);

CREATE INDEX IF NOT EXISTS idx_source_images_sha256 ON source_images(sha256) WHERE sha256 IS NOT NULL;
