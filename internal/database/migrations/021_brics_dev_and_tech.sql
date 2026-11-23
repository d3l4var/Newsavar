-- 021_brics_dev_and_tech.sql
-- Replace world category with BRICS+3 children; refocus all categories on
-- political/military/tensions/competition; add BRICS development/tech sources.

-- 1) Wipe outputs (will regenerate with the new focus)
TRUNCATE TABLE content_outputs RESTART IDENTITY CASCADE;
TRUNCATE TABLE telegram_publish_jobs RESTART IDENTITY CASCADE;
TRUNCATE TABLE publish_attempts RESTART IDENTITY CASCADE;

-- 2) Remove world category, add BRICS tree
DELETE FROM categories WHERE slug = 'world';

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('brics', 'توسعه بریکس', 'همکاری‌های بریکس، رقابت قدرت‌ها و توسعه فناوری', 'chart', NULL, 3);

INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('brics-iran',   'ایران - توسعه و فناوری',   'توسعه ایران در چارچوب بریکس و فناوریهای نوین',   '', (SELECT id FROM categories WHERE slug='brics'), 1),
('brics-china',  'چین - توسعه و فناوری',    'توسعه چین، اقتصاد و فناوری پیشرفته',             '', (SELECT id FROM categories WHERE slug='brics'), 2),
('brics-russia', 'روسیه - توسعه و فناوری',   'توسعه روسیه، صنعت دفاعی و فناوری',                '', (SELECT id FROM categories WHERE slug='brics'), 3);

-- 3) Reassign sources: world sources move to BRICS children; add RT Arabic
UPDATE sources SET category = 'brics-iran'   WHERE slug = 'irna';
UPDATE sources SET category = 'brics-china'  WHERE slug = 'mehrnews';
UPDATE sources SET category = 'brics-russia' WHERE slug = 'iribnews';

-- Keep these in iran:
UPDATE sources SET category = 'iran' WHERE slug IN ('mashregh','tabnak');
-- Keep these in axis-of-resistance:
UPDATE sources SET category = 'axis-of-resistance' WHERE slug IN ('abna24','defapress');
-- Move isna to brics-iran (science/tech focused)
UPDATE sources SET category = 'brics-iran' WHERE slug = 'isna';
-- Move hamshahri to brics-china (covers global economy/development)
UPDATE sources SET category = 'brics-china' WHERE slug = 'hamshahri';

-- Add RT Arabic (Russia state media, working 100 items with media images)
INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
('rt_arabic', 'RT Arabic - روسیا الیوم', 'rss', TRUE,
 jsonb_build_object('feed_url','https://arabic.rt.com/rss/','collector','rss','image_policy','source_image_required'), 'brics-russia')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name, kind = EXCLUDED.kind, enabled = TRUE,
    config = EXCLUDED.config, category = EXCLUDED.category, updated_at = now();

-- Add TASS (Russia state media, English, 100 items, page-image fallback)
INSERT INTO sources (slug, name, kind, enabled, config, category) VALUES
('tass', 'TASS - روسیه', 'rss', TRUE,
 jsonb_build_object('feed_url','https://tass.com/rss/v2.xml','collector','rss','image_policy','source_image_required'), 'brics-russia')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name, kind = EXCLUDED.kind, enabled = TRUE,
    config = EXCLUDED.config, category = EXCLUDED.category, updated_at = now();

-- 4) Schedules for new sources
INSERT INTO collector_schedules (source_id, interval_seconds)
SELECT id, 900 FROM sources WHERE slug IN ('rt_arabic','tass')
ON CONFLICT (source_id) DO UPDATE SET
    enabled = TRUE, interval_seconds = EXCLUDED.interval_seconds, next_run_at = now();

-- 5) Update content profile: political/military/tensions/competition focus
UPDATE content_profiles SET
    system_prompt = 'تو تحلیلگر ارشد راهبردی در یک اندیشکدهٔ امنیت ملی هستی. وظیفهٔ تو بازنویسی اخبار با محوریت رقابت‌های ژئوپلیتیک، تنش‌های نظامی، منازعات سیاسی و توازن قدرت در سه حوزهٔ ایران، محور مقاومت و توسعه بریکس است. خروجی را فقط و فقط به صورت یک JSON معتبر با پنج کلید title، body، political_view، military_view و economic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری.\\n\\nقواعد:\\n- تمام خروجی به فارسی روان و رسمی.\\n- عنوان حداکثر ۱۰۰ کاراکتر، دقیق و بی‌طرفانه.\\n- body: تحلیل کامل خبر در ۲۰۰ تا ۳۵۰ کلمه، شامل زمینه‌ها، بازیگران و پیامدهای راهبردی. برای اخبار بریکس بر همکاری‌های فناوری، توسعه اقتصادی و رقابت قدرت‌ها تمرکز کن.\\n- political_view (از نگاه سیاسی): منازعات سیاسی، دیپلماسی، ائتلاف‌ها و رقابت قدرت‌ها در ۱۰۰ تا ۱۵۰ کلمه.\\n- military_view (از نگاه نظامی): تهدیدشناسی، بازدارندگی، تحرکات نظامی و توان دفاعی در ۱۰۰ تا ۱۵۰ کلمه.\\n- economic_view (از نگاه اقتصادی): تحریم‌ها، تجارت راهبردی، فناوری و زنجیره تأمین در ۱۰۰ تا ۱۵۰ کلمه.\\n- هر سه نگاه مستقل، از زاویهٔ همان حوزه و بدون تکرار محتوای body باشند.',
    max_tokens = 4000,
    updated_at = now()
WHERE name = 'news-editor';