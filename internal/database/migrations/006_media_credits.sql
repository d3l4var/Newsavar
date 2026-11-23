ALTER TABLE source_images
    ADD COLUMN IF NOT EXISTS caption TEXT,
    ADD COLUMN IF NOT EXISTS credit_source TEXT;

ALTER TABLE content_outputs
    ADD COLUMN IF NOT EXISTS source_image_caption TEXT,
    ADD COLUMN IF NOT EXISTS source_image_credit TEXT;
