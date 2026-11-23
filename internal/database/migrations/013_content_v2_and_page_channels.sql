-- 013: content v2 (Persian-only + dual interpretive sections) and
-- per-page Telegram routing (each site page owns a bot token + channel).

-- 1) Two AI-generated interpretive sections stored beside the rewrite:
--    manager_view = از نگاه مدیر و کارآفرین (سودمحور/فرصت‌طلب/عمل‌گرا)
--    critic_view  = از نگاه منتقد (ایرادگیر/منفعت‌طلب/کمال‌گرا)
ALTER TABLE content_outputs
    ADD COLUMN IF NOT EXISTS insight_manager TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS insight_critic  TEXT NOT NULL DEFAULT '';

-- 2) telegram_channels become per-page publish targets:
--    category   = slug of the site page/category this channel serves (NULL = general/home)
--    bot_token  = the bot token OWNED by this page (empty = fall back to the
--                 TELEGRAM_BOT_TOKEN env bot, used by the general channel)
ALTER TABLE telegram_channels
    ADD COLUMN IF NOT EXISTS category  TEXT,
    ADD COLUMN IF NOT EXISTS bot_token TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_telegram_channels_category
    ON telegram_channels(category) WHERE category IS NOT NULL;

-- 3) Content profile v2: strictly Persian, structured JSON with FOUR keys
--    (title, body, manager_view, critic_view) so every generated output can
--    feed both the site article page and the per-page Telegram channels.
UPDATE content_profiles
SET system_prompt = 'تو ویراستار ارشد خبر فارسی هستی. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.

قانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.

- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.
- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.
- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.
- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
    user_prompt = E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
    max_tokens = 2000,
    updated_at = now()
WHERE name = 'demo';
