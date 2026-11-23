-- 011: editorial source categories + 12 curated sources (2 per category).
-- Categories: economy (اقتصاد و سرمایه), war-politics (جنگ و سیاست),
-- commodities-energy (کالا و انرژی), culture-art (فرهنگ و هنر),
-- health (بهداشت و سلامت), travel (سفر و گردشگری).
-- All feeds are verified to carry publishable images (media:content/enclosure).

ALTER TABLE sources ADD COLUMN IF NOT EXISTS category TEXT;
CREATE INDEX IF NOT EXISTS idx_sources_category ON sources(category) WHERE category IS NOT NULL;

-- 12 curated sources, two per category. Idempotent upsert by slug.
INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
('guardian-business', 'The Guardian – Business', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/business/rss','collector','rss','image_policy','source_image_required'), 'economy'),
('marketwatch', 'MarketWatch – Top Stories', 'rss', TRUE,
 jsonb_build_object('feed_url','https://feeds.marketwatch.com/marketwatch/topstories/','collector','rss','image_policy','source_image_required'), 'economy'),
('france24-english', 'France 24 – English', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.france24.com/en/rss','collector','rss','image_policy','source_image_required'), 'war-politics'),
('scmp-world', 'South China Morning Post – World', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.scmp.com/rss/91/feed','collector','rss','image_policy','source_image_required'), 'war-politics'),
('guardian-energy', 'The Guardian – Energy', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/environment/energy/rss','collector','rss','image_policy','source_image_required'), 'commodities-energy'),
('france24-environment', 'France 24 – Environment', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.france24.com/en/environment/rss','collector','rss','image_policy','source_image_required'), 'commodities-energy'),
('guardian-culture', 'The Guardian – Culture', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/culture/rss','collector','rss','image_policy','source_image_required'), 'culture-art'),
('the-art-newspaper', 'The Art Newspaper', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theartnewspaper.com/rss.xml','collector','rss','image_policy','source_image_required'), 'culture-art'),
('stat-news', 'STAT News – Health & Medicine', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.statnews.com/feed/','collector','rss','image_policy','source_image_required'), 'health'),
('france24-health', 'France 24 – Health', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.france24.com/en/health/rss','collector','rss','image_policy','source_image_required'), 'health'),
('guardian-travel', 'The Guardian – Travel', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/travel/rss','collector','rss','image_policy','source_image_required'), 'travel'),
('skift', 'Skift – Travel News', 'rss', TRUE,
 jsonb_build_object('feed_url','https://skift.com/feed/','collector','rss','image_policy','source_image_required'), 'travel')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    kind = EXCLUDED.kind,
    enabled = TRUE,
    config = EXCLUDED.config,
    category = EXCLUDED.category,
    updated_at = now();

-- Collector schedules: every 5 minutes, matching the 6-minute publish cadence.
INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 300 FROM sources
WHERE slug IN ('guardian-business','marketwatch','france24-english','scmp-world',
               'guardian-energy','france24-environment','guardian-culture','the-art-newspaper',
               'stat-news','france24-health','guardian-travel','skift')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE,
    interval_seconds = EXCLUDED.interval_seconds,
    next_run_at = now();
