-- 018_regional_persian_platform.sql
-- Complete overhaul: 3-region structure (مازندران، تهران، کیش)
-- Each region: اجتماعی، اقتصادی، فرهنگی، گردشگری
-- Sources: 4 major Persian news agencies with image-bearing RSS feeds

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

-- 2) Remove old categories
DELETE FROM categories;

-- 3) Seed new category tree: 3 regions x 4 topics each
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('mazandaran', 'مازندران', 'اخبار استان مازندران', 'map', NULL, 1),
('tehran',     'تهران',     'اخبار استان تهران', 'map', NULL, 2),
('kish',       'کیش',       'اخبار جزیره کیش', 'map', NULL, 3);

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('mazandaran-social',    'اجتماعی',   'مازندران -- اجتماعی', '', (SELECT id FROM categories WHERE slug='mazandaran'), 1),
('mazandaran-economic',  'اقتصادی',   'مازندران -- اقتصادی', '', (SELECT id FROM categories WHERE slug='mazandaran'), 2),
('mazandaran-cultural',  'فرهنگی',    'مازندران -- فرهنگی', '', (SELECT id FROM categories WHERE slug='mazandaran'), 3),
('mazandaran-tourism',   'گردشگری',   'مازندران -- گردشگری', '', (SELECT id FROM categories WHERE slug='mazandaran'), 4);

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('tehran-social',    'اجتماعی',   'تهران -- اجتماعی', '', (SELECT id FROM categories WHERE slug='tehran'), 1),
('tehran-economic',  'اقتصادی',   'تهران -- اقتصادی', '', (SELECT id FROM categories WHERE slug='tehran'), 2),
('tehran-cultural',  'فرهنگی',    'تهران -- فرهنگی', '', (SELECT id FROM categories WHERE slug='tehran'), 3),
('tehran-tourism',   'گردشگری',   'تهران -- گردشگری', '', (SELECT id FROM categories WHERE slug='tehran'), 4);

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('kish-social',    'اجتماعی',   'کیش -- اجتماعی', '', (SELECT id FROM categories WHERE slug='kish'), 1),
('kish-economic',  'اقتصادی',   'کیش -- اقتصادی', '', (SELECT id FROM categories WHERE slug='kish'), 2),
('kish-cultural',  'فرهنگی',    'کیش -- فرهنگی', '', (SELECT id FROM categories WHERE slug='kish'), 3),
('kish-tourism',   'گردشگری',   'کیش -- گردشگری', '', (SELECT id FROM categories WHERE slug='kish'), 4);

-- 4) Add Persian news sources
DELETE FROM sources;

INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
('isna', 'ISNA - ایسنا', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.isna.ir/rss','collector','rss','image_policy','source_image_required'), 'mazandaran'),
('mehrnews', 'Mehr - مهر', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.mehrnews.com/rss','collector','rss','image_policy','source_image_required'), 'tehran'),
('irna', 'IRNA - ایرنا', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.irna.ir/rss','collector','rss','image_policy','source_image_required'), 'kish'),
('hamshahri', 'Hamshahri - همشهری', 'rss', TRUE,
 jsonb_build_object('feed_url','https://www.hamshahrionline.ir/rss','collector','rss','image_policy','source_image_required'), 'tehran')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name, kind = EXCLUDED.kind, enabled = TRUE,
    config = EXCLUDED.config, category = EXCLUDED.category, updated_at = now();

-- 5) Collector schedules: collect every 15 minutes
INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 900 FROM sources
WHERE slug IN ('isna','mehrnews','irna','hamshahri')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

-- 6) Remove old content profiles, add general profile
DELETE FROM content_profiles WHERE category IS NOT NULL;

INSERT INTO content_profiles (name, style, system_prompt, user_prompt, max_tokens, enabled, category) VALUES
('regional-editor',
 '{}'::jsonb,
 'تو ویراستار ارشد و تحلیلگر خبر فارسی منطقه‌ای ایران هستی. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری.\n\nتمام خروجی به فارسی روان. عنوان حداکثر ۱۰۰ کاراکتر. خلاصه ۷۰ تا ۹۰ کلمه.',
 'عنوان اصلی: {{title}}\nمتن اصلی: {{body}}\nتصویر: {{source_image_url}}',
 2000, TRUE, NULL)
ON CONFLICT (name) DO UPDATE SET
    system_prompt = EXCLUDED.system_prompt, user_prompt = EXCLUDED.user_prompt,
    max_tokens = EXCLUDED.max_tokens, enabled = TRUE, updated_at = now();

-- 7) Register migration
INSERT INTO schema_migrations (version) VALUES ('018_regional_persian_platform')
ON CONFLICT (version) DO UPDATE SET applied_at = now();
