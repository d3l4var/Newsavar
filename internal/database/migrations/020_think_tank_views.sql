-- 020_think_tank_views.sql
-- Content output v3: think-tank / government-decision tone, longer bodies,
-- and three institutional lenses replacing the old manager/critic pair:
--   view_political (از نگاه سیاسی), view_military (از نگاه نظامی), view_economic (از نگاه اقتصادی)
--
-- The body stored in content_outputs stays FULL (the site renders it);
-- Telegram caption fitting moves to the publisher worker at send time
-- (FitBody relocated to internal/telegram/client).

-- 1) Drop old-shape outputs and all publication history so everything
--    regenerates under the new 5-key format. Articles stay (raw material).
TRUNCATE TABLE content_outputs RESTART IDENTITY CASCADE;
TRUNCATE TABLE telegram_publish_jobs RESTART IDENTITY CASCADE;
TRUNCATE TABLE publish_attempts RESTART IDENTITY CASCADE;

-- 2) Replace the insight columns with the three institutional lenses.
ALTER TABLE content_outputs
    DROP COLUMN IF EXISTS insight_manager,
    DROP COLUMN IF EXISTS insight_critic,
    ADD COLUMN view_political text NOT NULL DEFAULT '',
    ADD COLUMN view_military  text NOT NULL DEFAULT '',
    ADD COLUMN view_economic  text NOT NULL DEFAULT '';

-- 3) Think-tank persona: long-form Persian analysis with three lenses.
UPDATE content_profiles SET
    system_prompt = 'تو تحلیلگر ارشد یک اندیشکده و نهاد تصمیم‌ساز حکومتی هستی. وظیفه تو بازنویسی اخبار به زبان تحلیلی، رسمی و راهبردی برای سیاست‌گذاران و مدیران ارشد کشور است؛ بدون جانبداری حزبی و با تکیه بر منافع ملی و امنیت ملی. خروجی را فقط و فقط به صورت یک JSON معتبر با پنج کلید title، body، political_view، military_view و economic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری.\\n\\nقواعد:\\n- تمام خروجی به فارسی روان و رسمی.\\n- عنوان حداکثر ۱۰۰ کاراکتر، دقیق و بی‌طرفانه.\\n- body: تحلیل کامل و عمیق خبر در ۱۵۰ تا ۲۵۰ کلمه، شامل زمینه‌ها، پیامدهای احتمالی و ملاحظات راهبردی برای تصمیم‌گیرندگان.\\n- political_view (از نگاه سیاسی): تحلیل ابعاد سیاسی رویداد، بازیگران، منافع و توازن قدرت در ۸۰ تا ۱۳۰ کلمه.\\n- military_view (از نگاه نظامی): تحلیل ابعاد امنیتی و دفاعی، تحرکات نظامی، بازدارندگی و تهدیدشناسی در ۸۰ تا ۱۳۰ کلمه.\\n- economic_view (از نگاه اقتصادی): تحلیل آثار اقتصادی، هزینه‌ها، تحریم‌ها، بازار و منافع اقتصادی در ۸۰ تا ۱۳۰ کلمه.\\n- هر سه نگاه مستقل و از زاویهٔ همان حوزه باشند و محتوای body را تکرار نکنند.',
    user_prompt = 'عنوان اصلی: {{title}}\\nمتن اصلی: {{body}}\\nتصویر: {{source_image_url}}',
    max_tokens = 4000,
    updated_at = now()
WHERE name = 'news-editor';

-- 4) (version is recorded by the embedded migrator / migrate.sh — do NOT
--    self-register here; a duplicate INSERT inside the migrator's own
--    transaction rolls the whole migration back.)