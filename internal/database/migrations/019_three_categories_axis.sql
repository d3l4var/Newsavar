-- 019_three_categories_axis.sql
-- Complete overhaul: 3 editorial categories
--   iran              -> ایران
--   axis-of-resistance -> محور مقاومت
--   world             -> جهان
-- Sources: government / military / values-aligned Persian agencies
-- (all candidates vetted from the sandbox with the collector's egress;
--  Fars & Tasnim have no RSS reachable from here: Fars removed RSS
--  (every path returns SPA HTML/404), Tasnim connect-blocked)

-- 1) Wipe all content and operational data
TRUNCATE TABLE articles RESTART IDENTITY CASCADE;
TRUNCATE TABLE collector_runs RESTART IDENTITY;
TRUNCATE TABLE content_outputs RESTART IDENTITY CASCADE;
TRUNCATE TABLE telegram_publish_jobs RESTART IDENTITY CASCADE;
TRUNCATE TABLE publish_attempts RESTART IDENTITY CASCADE;
TRUNCATE TABLE source_images RESTART IDENTITY CASCADE;
TRUNCATE TABLE support_ticket_attachments RESTART IDENTITY CASCADE;
TRUNCATE TABLE support_ticket_messages RESTART IDENTITY CASCADE;
TRUNCATE TABLE support_tickets RESTART IDENTITY CASCADE;

-- 2) Replace the category tree with the 3 top-level editorial categories
DELETE FROM categories;

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('iran',              'ایران',       'اخبار سیاسی، اجتماعی، اقتصادی و فرهنگی ایران', 'flag',   NULL, 1),
('axis-of-resistance','محور مقاومت', 'اخبار جبهه مقاومت، منطقه و جهان اسلام',       'bolt',   NULL, 2),
('world',             'جهان',        'اخبار بین‌الملل و رویدادهای جهان',           'chart',  NULL, 3);

-- 3) Replace sources: 3 per category (government / military / values mix)
DELETE FROM sources;

INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
-- ایران (government + values)
('irna', 'IRNA - ایرنا', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.irna.ir/rss','collector','rss','image_policy','source_image_required'), 'iran'),
('tabnak', 'Tabnak - تابناک', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.tabnak.ir/fa/rss/allnews','collector','rss','image_policy','source_image_required'), 'iran'),
('isna', 'ISNA - ایسنا', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.isna.ir/rss','collector','rss','image_policy','source_image_required'), 'iran'),
-- محور مقاومت (military + values)
('mashregh', 'Mashregh - مشرق', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.mashreghnews.ir/rss','collector','rss','image_policy','source_image_required'), 'axis-of-resistance'),
('abna24', 'ABNA - ابنا', 'rss', TRUE,
 jsonb_build_object('feed_url','https://fa.abna24.com/rss','collector','rss','image_policy','source_image_required'), 'axis-of-resistance'),
('defapress', 'Defa Press - دفاع مقدس', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.defapress.ir/fa/rss/allnews','collector','rss','image_policy','source_image_required'), 'axis-of-resistance'),
-- جهان (government, world coverage)
('iribnews', 'IRIB News - خبرگزاری صدا و سیما', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.irib-news.ir/fa/rss/allnews','collector','rss','image_policy','source_image_required'), 'world'),
('mehrnews', 'Mehr - مهر', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.mehrnews.com/rss','collector','rss','image_policy','source_image_required'), 'world'),
('hamshahri', 'Hamshahri - همشهری', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.hamshahrionline.ir/rss','collector','rss','image_policy','source_image_required'), 'world')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name, kind = EXCLUDED.kind, enabled = TRUE,
    config = EXCLUDED.config, category = EXCLUDED.category, updated_at = now();

-- 4) Collector schedules: collect every 15 minutes
INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 900 FROM sources
WHERE slug IN ('irna','tabnak','isna','mashregh','abna24','defapress','iribnews','mehrnews','hamshahri')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

-- 5) Replace the general content profile (drop stale regional persona)
DELETE FROM content_profiles WHERE name = 'regional-editor';

INSERT INTO content_profiles (name, style, system_prompt, user_prompt, max_tokens, enabled, category) VALUES
('news-editor',
 '{}'::jsonb,
 'تو ویراستار ارشد و تحلیلگر خبر فارسی هستی. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری.\\n\\nتمام خروجی به فارسی روان. عنوان حداکثر ۱۰۰ کاراکتر. خلاصه ۷۰ تا ۹۰ کلمه. اخبار در یکی از سه حوزه ایران، محور مقاومت و جهان قرار می‌گیرند و باید لحن متناسب با همان حوزه را حفظ کنی.',
 'عنوان اصلی: {{title}}\\nمتن اصلی: {{body}}\\nتصویر: {{source_image_url}}',
 2000, TRUE, NULL)
ON CONFLICT (name) DO UPDATE SET
    system_prompt = EXCLUDED.system_prompt, user_prompt = EXCLUDED.user_prompt,
    max_tokens = EXCLUDED.max_tokens, enabled = TRUE, updated_at = now();

-- 6) (version is recorded by the embedded migrator / migrate.sh — do NOT
--    self-register here; a duplicate INSERT inside the migrator's own
--    transaction rolls the whole migration back.)