-- 012: replace Splash 24/7 with France 24 – Environment for commodities-energy.
-- Splash 24/7's feed works but its image CDN (wp-content on splash247.com)
-- hotlink-blocks the collector with HTTP 403, so every item fails image
-- validation. France 24 – Environment covers energy/climate/commodity-adjacent
-- stories and serves images from s.france24.com (verified reachable).

UPDATE sources SET enabled = FALSE, updated_at = now() WHERE slug = 'splash247';
DELETE FROM collector_schedules WHERE source_id = (SELECT id FROM sources WHERE slug = 'splash247');

INSERT INTO sources (slug, name, kind, enabled, config, category)
VALUES ('france24-environment', 'France 24 – Environment', 'rss', TRUE,
        jsonb_build_object('feed_url','https://www.france24.com/en/environment/rss','collector','rss','image_policy','source_image_required'), 'commodities-energy')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    kind = EXCLUDED.kind,
    enabled = TRUE,
    config = EXCLUDED.config,
    category = EXCLUDED.category,
    updated_at = now();

INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 300 FROM sources WHERE slug = 'france24-environment'
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE,
    interval_seconds = EXCLUDED.interval_seconds,
    next_run_at = now();
