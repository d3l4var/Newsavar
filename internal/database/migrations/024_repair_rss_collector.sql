-- 024: make the RSS collector wiring explicit for every feed-backed source.
--
-- The registry migration stores feed_url in sources.config; the server builds
-- one RSS collector per enabled source that has a feed. Earlier rows written
-- before the collector key existed must be repaired so a redeploy of the
-- already-migrated database keeps collecting. Idempotent by construction.
UPDATE sources
SET config = jsonb_set(config, '{collector}', '"rss"'::jsonb, true),
    updated_at = now()
WHERE kind = 'rss'
  AND config ? 'feed_url'
  AND NOT (config ? 'collector');
