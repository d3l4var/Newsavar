-- Publication is allowed only when the source image was actually fetched and validated.
CREATE INDEX IF NOT EXISTS idx_source_images_validated ON source_images(article_id) WHERE validated_at IS NOT NULL;
