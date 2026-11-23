-- 016: full category-tree source coverage from credible global outlets (2026-09-03)
-- Goal: every one of the 61 category pages gets >=1 enabled source (direct or
-- descendant). Previous state: 13 sources across 8 categories; 53 pages empty.
--
-- Vetting (scripts/probe_feeds.sh + page og:image checks, collector-style UA):
--   feed HTTP 200, >=5-10 items, image declared width >=320 (media:content /
--   media:thumbnail width attr or URL convention like ?w= / -700x468.jpg), and
--   the image URL itself returned 200 with real image bytes. Feeds without feed
--   media elements rely on rss.go page fallback (og:image/twitter:image) — the
--   article page and its image were both fetch-verified for those.
--
-- Rejected during vetting (do not retry without a reason): BBC (DNS-sinkholed),
-- The Verge & Eater & Business Insider (Atom entries, parser is RSS-only), CNBC
-- feeds with images (og absent), Kitco/Mining.com/Mining Weekly/BullionVault/
-- GoldSeek (403/DNS — no accessible gold-only feed; Visual Capitalist covers
-- gold/markets), Finextra/Health Tourism Mag/Pollstar/Event Industry News/
-- Fencing.net/InsideTheGames (403/DNS/dead), DeeperBlue feed thumbs 295px
-- (article og:image is >=696px so page fallback stores them), Dotdash sites
-- (Byrdie/Verywell/Investopedia/TheBalance/Money — HTTP 402 bot wall),
-- Investing.com (media images 403 hotlink), Splash247 (images 403, kept disabled).

-- 1) Existing sources -> most relevant category
UPDATE sources SET category = 'public-health', updated_at = now() WHERE slug = 'france24-health'; -- general health news
UPDATE sources SET category = 'logistics',    updated_at = now() WHERE slug = 'splash247';        -- maritime trade; stays disabled

-- 2) New curated sources (46) — one (or more) credible global outlet per empty page.
INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
('aljazeera-english', 'Al Jazeera – English', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.aljazeera.com/xml/rss/all.xml','collector','rss','image_policy','source_image_required'), 'war-politics'),
('fxstreet', 'FXStreet – Markets News', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.fxstreet.com/rss','collector','rss','image_policy','source_image_required'), 'currency'),
('coindesk', 'CoinDesk', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.coindesk.com/arc/outboundfeeds/rss/','collector','rss','image_policy','source_image_required'), 'crypto'),
('visual-capitalist', 'Visual Capitalist – Markets', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.visualcapitalist.com/feed/','collector','rss','image_policy','source_image_required'), 'gold'),
('american-banker', 'American Banker', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.americanbanker.com/rss','collector','rss','image_policy','source_image_required'), 'banking'),
('the-loadstar', 'The Loadstar – Freight', 'rss', TRUE,
 jsonb_build_object('feed_url','https://theloadstar.com/feed/','collector','rss','image_policy','source_image_required'), 'logistics'),
('oilprice', 'OilPrice.com', 'rss', TRUE,
 jsonb_build_object('feed_url','https://oilprice.com/rss/main','collector','rss','image_policy','source_image_required'), 'commodities'),
('guardian-lifeandstyle', 'The Guardian – Life & Style', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/lifeandstyle/rss','collector','rss','image_policy','source_image_required'), 'lifestyle'),
('guardian-beauty', 'The Guardian – Beauty', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/fashion/beauty/rss','collector','rss','image_policy','source_image_required'), 'skin-hair'),
('guardian-psychology', 'The Guardian – Psychology', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/science/psychology/rss','collector','rss','image_policy','source_image_required'), 'mental-care'),
('sciencedaily-health', 'ScienceDaily – Health & Medicine', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.sciencedaily.com/rss/health_medicine.xml','collector','rss','image_policy','source_image_required'), 'therapy'),
('wwd', 'WWD – Fashion', 'rss', TRUE,
 jsonb_build_object('feed_url','https://wwd.com/feed/','collector','rss','image_policy','source_image_required'), 'fashion'),
('art-of-manliness', 'Art of Manliness', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.artofmanliness.com/feed/','collector','rss','image_policy','source_image_required'), 'menswear'),
('guardian-fashion', 'The Guardian – Fashion', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/fashion/rss','collector','rss','image_policy','source_image_required'), 'womenswear'),
('petmd', 'PetMD', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.petmd.com/feed','collector','rss','image_policy','source_image_required'), 'pet-care'),
('peta-news', 'PETA – Animals', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.peta.org/feed/','collector','rss','image_policy','source_image_required'), 'pet-support'),
('polo-plus10', 'Polo+10', 'rss', TRUE,
 jsonb_build_object('feed_url','https://poloplus10.com/feed/','collector','rss','image_policy','source_image_required'), 'polo'),
('deeperblue', 'DeeperBlue – Scuba Diving', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.deeperblue.com/feed/','collector','rss','image_policy','source_image_required'), 'diving'),
('guardian-sport', 'The Guardian – Sport', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/sport/rss','collector','rss','image_policy','source_image_required'), 'fencing'),
('snowbrains', 'SnowBrains – Skiing', 'rss', TRUE,
 jsonb_build_object('feed_url','https://snowbrains.com/feed/','collector','rss','image_policy','source_image_required'), 'skiing'),
('dirtfish', 'DirtFish – Rally', 'rss', TRUE,
 jsonb_build_object('feed_url','https://dirtfish.com/feed/','collector','rss','image_policy','source_image_required'), 'rally'),
('the-drive', 'The Drive – Motoring', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.thedrive.com/rss','collector','rss','image_policy','source_image_required'), 'offroad'),
('gripped', 'Gripped – Climbing', 'rss', TRUE,
 jsonb_build_object('feed_url','https://gripped.com/feed/','collector','rss','image_policy','source_image_required'), 'mountaineering'),
('music-business-worldwide', 'Music Business Worldwide', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.musicbusinessworldwide.com/feed/','collector','rss','image_policy','source_image_required'), 'music'),
('variety', 'Variety', 'rss', TRUE,
 jsonb_build_object('feed_url','https://variety.com/feed/','collector','rss','image_policy','source_image_required'), 'film-theater'),
('designboom', 'designboom', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.designboom.com/feed/','collector','rss','image_policy','source_image_required'), 'handicrafts'),
('guardian-food', 'The Guardian – Food', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/food/rss','collector','rss','image_policy','source_image_required'), 'food-drink'),
('explorersweb', 'ExplorersWeb – Adventure', 'rss', TRUE,
 jsonb_build_object('feed_url','https://explorersweb.com/feed/','collector','rss','image_policy','source_image_required'), 'nature-tourism'),
('outdoor-life', 'Outdoor Life', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.outdoorlife.com/rss','collector','rss','image_policy','source_image_required'), 'recreation'),
('guardian-health', 'The Guardian – Health', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/society/health/rss','collector','rss','image_policy','source_image_required'), 'health-tourism'),
('guardian-archaeology', 'The Guardian – Archaeology', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.theguardian.com/science/archaeology/rss','collector','rss','image_policy','source_image_required'), 'historical-sites'),
('arstechnica', 'Ars Technica', 'rss', TRUE,
 jsonb_build_object('feed_url','https://feeds.arstechnica.com/arstechnica/index','collector','rss','image_policy','source_image_required'), 'technology'),
('toms-hardware', 'Tom''s Hardware', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.tomshardware.com/feeds/all','collector','rss','image_policy','source_image_required'), 'hardware'),
('techcrunch', 'TechCrunch', 'rss', TRUE,
 jsonb_build_object('feed_url','https://techcrunch.com/feed/','collector','rss','image_policy','source_image_required'), 'software'),
('fortune', 'Fortune', 'rss', TRUE,
 jsonb_build_object('feed_url','https://fortune.com/feed/','collector','rss','image_policy','source_image_required'), 'income'),
('cnbc-personal-finance', 'CNBC – Personal Finance', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.cnbc.com/id/21324812/device/rss/rss.html','collector','rss','image_policy','source_image_required'), 'personal-income'),
('entrepreneur', 'Entrepreneur', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.entrepreneur.com/latest.rss','collector','rss','image_policy','source_image_required'), 'business-income'),
('inc', 'Inc.com', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.inc.com/rss','collector','rss','image_policy','source_image_required'), 'business-income'),
('fast-company', 'Fast Company', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.fastcompany.com/rss','collector','rss','image_policy','source_image_required'), 'business-growth'),
('adweek', 'Adweek', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.adweek.com/feed/','collector','rss','image_policy','source_image_required'), 'advertising'),
('digital-commerce-360', 'Digital Commerce 360', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.digitalcommerce360.com/feed/','collector','rss','image_policy','source_image_required'), 'online-shop'),
('benzinga', 'Benzinga – Markets', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.benzinga.com/feed','collector','rss','image_policy','source_image_required'), 'market-analyst'),
('skift-meetings', 'Skift Meetings', 'rss', TRUE,
 jsonb_build_object('feed_url','https://skift.com/meetings/feed/','collector','rss','image_policy','source_image_required'), 'event-ticket'),
('elearning-industry', 'eLearning Industry', 'rss', TRUE,
 jsonb_build_object('feed_url','https://elearningindustry.com/feed','collector','rss','image_policy','source_image_required'), 'courses-packages'),
('forex-live', 'ForexLive', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.forexlive.com/feed','collector','rss','image_policy','source_image_required'), 'trader'),
('euromoney', 'Euromoney', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.euromoney.com/rss','collector','rss','image_policy','source_image_required'), 'capital-movement')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    kind = EXCLUDED.kind,
    enabled = TRUE,
    config = EXCLUDED.config,
    category = EXCLUDED.category,
    updated_at = now();

-- 3) Collector schedules. Default 300s (like the original 12). Page-fallback
-- feeds (no feed media elements; every item costs one article-page fetch) get
-- a longer interval to stay polite to the upstream site: 600s for small feeds,
-- 900s for ~20-30 item feeds, 1800s for the 60-item ScienceDaily feed.
INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 300 FROM sources WHERE slug IN (
 'fxstreet','coindesk','visual-capitalist','american-banker','guardian-lifeandstyle',
 'guardian-beauty','guardian-psychology','guardian-fashion','petmd','peta-news',
 'guardian-sport','the-drive','variety','designboom','guardian-food','explorersweb',
 'guardian-health','guardian-archaeology','arstechnica','toms-hardware','fortune',
 'entrepreneur','inc','fast-company','skift-meetings','elearning-industry','euromoney')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 600 FROM sources WHERE slug IN (
 'the-loadstar','oilprice','wwd','art-of-manliness','polo-plus10','dirtfish',
 'gripped','music-business-worldwide','adweek','digital-commerce-360')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 900 FROM sources WHERE slug IN (
 'aljazeera-english','deeperblue','snowbrains','outdoor-life','techcrunch',
 'cnbc-personal-finance','benzinga','forex-live')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 1800 FROM sources WHERE slug IN ('sciencedaily-health')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

-- Verification (see SKILL.md): expect 60 enabled RSS sources; every category
-- slug in the 61-node tree appears in sources.category at least once (directly
-- or via a descendant).
