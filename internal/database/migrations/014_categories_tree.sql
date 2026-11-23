-- 014: category tree (3-4 levels, per user taxonomy), per-category content
-- personas, and re-mapping of existing sources into the new tree.
--
-- Top-level sections:
--   economy (سرمایه و اقتصاد), war-politics (جنگ و سیاست), lifestyle (سبک زندگی),
--   culture-art (فرهنگ و هنر), travel (توریسم و گردشگری), technology (تکنولوژی),
--   income (منابع درآمدی).
-- The tree drives: the drawer/footer menus (via /api/v1/categories), the
-- recursive article filter on category pages, the sitemap, the automation
-- driver's per-category content personas and the per-page Telegram channels.
--
-- NOTE on seeding: a subquery inside INSERT ... VALUES cannot see rows written
-- by the SAME INSERT statement, so the seed inserts level by level (each level
-- references parents committed by the previous statement).

CREATE TABLE IF NOT EXISTS categories (
    id          BIGSERIAL PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    label       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    icon        TEXT NOT NULL DEFAULT 'paper',
    parent_id   BIGINT REFERENCES categories(id) ON DELETE CASCADE,
    sort        INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_categories_parent ON categories(parent_id);

-- ---------------------------------------------------------------------------
-- Level 0: the 7 top-level sections.
-- ---------------------------------------------------------------------------
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('economy',      'سرمایه و اقتصاد',  'بازارها، پول و جریان سرمایه', 'chart',   NULL, 1),
('war-politics', 'جنگ و سیاست',      'تحولات سیاسی، درگیری‌ها و روابط بین‌الملل', 'flag', NULL, 2),
('lifestyle',    'سبک زندگی',        'سلامت، روابط، استایل و زندگی روزمره', 'heart', NULL, 3),
('culture-art',  'فرهنگ و هنر',      'هنرهای تجسمی، موسیقی، سینما و صنایع دستی', 'palette', NULL, 4),
('travel',       'توریسم و گردشگری', 'سفر، مقاصد و صنعت گردشگری',  'plane',   NULL, 5),
('technology',   'تکنولوژی',         'دستگاه‌ها، نرم‌افزار و نوآوری', 'gauge', NULL, 6),
('income',       'منابع درآمدی',     'مسیرهای درآمد و توسعه کسب‌وکار', 'bolt', NULL, 7);

-- ---------------------------------------------------------------------------
-- Level 1: children of the top-level sections (28 rows).
-- ---------------------------------------------------------------------------
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
-- سرمایه و اقتصاد
('currency',   'ارز',                     'نرخ ارز، اسکناس و حواله', '', (SELECT id FROM categories WHERE slug='economy'), 1),
('energy',     'انرژی',                   'نفت، گاز، برق و انرژی', '', (SELECT id FROM categories WHERE slug='economy'), 2),
('crypto',     'کریپتو',                  'رمزارزها و دارایی دیجیتال', '', (SELECT id FROM categories WHERE slug='economy'), 3),
('gold',       'طلا',                     'طلا، سکه و فلزات گران‌بها', '', (SELECT id FROM categories WHERE slug='economy'), 4),
('banking',    'بانک',                    'بانک، نظام پولی و نرخ بهره', '', (SELECT id FROM categories WHERE slug='economy'), 5),
('logistics',  'جابجایی و لجستیک',        'حمل‌ونقل، زنجیره تأمین و جابجایی کالا', '', (SELECT id FROM categories WHERE slug='economy'), 6),
('commodities','کالا',                    'کالاهای اساسی، بورس کالا و مواد اولیه', '', (SELECT id FROM categories WHERE slug='economy'), 7),
-- جنگ و سیاست
('international', 'بین‌الملل',            'رویدادهای جهانی و سیاست خارجی', '', (SELECT id FROM categories WHERE slug='war-politics'), 1),
('territorial',   'سرزمینی',              'ایران، خاورمیانه و خلیج فارس', '', (SELECT id FROM categories WHERE slug='war-politics'), 2),
-- سبک زندگی
('personal-care', 'مراقبت فردی',          'پوست و مو، دارو و مکمل، مراقبت روانی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 1),
('social-psy',    'ارتباطات اجتماعی و روان‌شناسی زرد', 'روان‌شناسی عامه‌پسند و روابط اجتماعی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 2),
('fashion',       'پوشاک و استایل',       'مد و پوشاک', '', (SELECT id FROM categories WHERE slug='lifestyle'), 3),
('pet',           'پت',                   'حیوانات خانگی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 4),
('sports',        'ورزش',                 'رشته‌های ورزشی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 5),
-- فرهنگ و هنر
('painting',      'نقاشی',                'نقاشی و هنرهای تجسمی', '', (SELECT id FROM categories WHERE slug='culture-art'), 1),
('music',         'موزیک',                'موسیقی و اجراها', '', (SELECT id FROM categories WHERE slug='culture-art'), 2),
('film-theater',  'فیلم و تئاتر',         'سینما، فیلم و تئاتر', '', (SELECT id FROM categories WHERE slug='culture-art'), 3),
('handicrafts',   'صنایع دستی',           'صنایع دستی و هنرهای سنتی', '', (SELECT id FROM categories WHERE slug='culture-art'), 4),
-- توریسم و گردشگری
('food-drink',        'غذا و نوشیدنی',    'غذا، نوشیدنی و تجربه‌های سفر', '', (SELECT id FROM categories WHERE slug='travel'), 1),
('nature-tourism',    'طبیعت‌گردی',       'طبیعت‌گردی و اکوتوریسم', '', (SELECT id FROM categories WHERE slug='travel'), 2),
('recreation',        'ورزشی تفریحی',     'گردشگری ورزشی و تفریحی', '', (SELECT id FROM categories WHERE slug='travel'), 3),
('health-tourism',    'بهداشتی درمانی',   'گردشگری سلامت و درمان', '', (SELECT id FROM categories WHERE slug='travel'), 4),
('historical-sites',  'بناهای تاریخی',    'بناهای تاریخی و میراث فرهنگی', '', (SELECT id FROM categories WHERE slug='travel'), 5),
-- تکنولوژی
('hardware',      'سخت‌افزاری',           'سخت‌افزار، دستگاه‌ها و تجهیزات', '', (SELECT id FROM categories WHERE slug='technology'), 1),
('software',      'نرم‌افزاری',           'نرم‌افزار، اپلیکیشن و سرویس‌های دیجیتال', '', (SELECT id FROM categories WHERE slug='technology'), 2),
-- منابع درآمدی
('personal-income', 'به فرد',             'درآمد شخصی و مهارت‌محور', '', (SELECT id FROM categories WHERE slug='income'), 1),
('business-income', 'به کسب و کار',       'درآمد کسب‌وکار', '', (SELECT id FROM categories WHERE slug='income'), 2),
('business-growth', 'توسعه تجارت',        'رشد و توسعه کسب‌وکار', '', (SELECT id FROM categories WHERE slug='income'), 3);

-- ---------------------------------------------------------------------------
-- Level 2: grandchildren (22 rows).
-- ---------------------------------------------------------------------------
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
-- سرزمینی
('iran',          'ایران',              'تحولات داخلی ایران', '', (SELECT id FROM categories WHERE slug='territorial'), 1),
('middle-east',   'خاورمیانه',          'رویدادهای منطقه خاورمیانه', '', (SELECT id FROM categories WHERE slug='territorial'), 2),
('persian-gulf',  'خلیج فارس',          'رویدادهای پیرامون خلیج فارس', '', (SELECT id FROM categories WHERE slug='territorial'), 3),
-- مراقبت فردی
('skin-hair',            'پوست و مو',                    'مراقبت پوست و مو', '', (SELECT id FROM categories WHERE slug='personal-care'), 1),
('medicine-supplements', 'دارو و مکمل‌های مردان و زنان', 'داروها و مکمل‌های سلامت', '', (SELECT id FROM categories WHERE slug='personal-care'), 2),
('mental-care',          'مراقبت روانی',                'سلامت روان و آرامش ذهنی', '', (SELECT id FROM categories WHERE slug='personal-care'), 3),
-- ارتباطات اجتماعی و روان‌شناسی زرد
('therapy',        'درمان',            'روش‌های درمان و بهبود', '', (SELECT id FROM categories WHERE slug='social-psy'), 1),
('public-health',  'سلامت عمومی',      'بهداشت همگانی و پیشگیری', '', (SELECT id FROM categories WHERE slug='social-psy'), 2),
-- پوشاک و استایل
('menswear',   'مردانه',  'پوشاک و استایل مردانه', '', (SELECT id FROM categories WHERE slug='fashion'), 1),
('womenswear', 'زنانه',   'پوشاک و استایل زنانه',   '', (SELECT id FROM categories WHERE slug='fashion'), 2),
-- پت
('pet-care',    'نگهداری و آموزش', 'نگهداری و تربیت حیوانات خانگی', '', (SELECT id FROM categories WHERE slug='pet'), 1),
('pet-support', 'حمایتی',          'حمایت و مراقبت از حیوانات',     '', (SELECT id FROM categories WHERE slug='pet'), 2),
-- ورزش
('polo',           'چوگان',        'چوگان و اسب‌سواری',        '', (SELECT id FROM categories WHERE slug='sports'), 1),
('diving',         'غواصی',        'غواصی و ورزش‌های آبی',     '', (SELECT id FROM categories WHERE slug='sports'), 2),
('fencing',        'شمشیرزنی',     'شمشیربازی',                '', (SELECT id FROM categories WHERE slug='sports'), 3),
('skiing',         'اسکی',         'اسکی و ورزش‌های زمستانی',  '', (SELECT id FROM categories WHERE slug='sports'), 4),
('rally',          'رالی',         'رالی و مسابقات اتومبیل‌رانی', '', (SELECT id FROM categories WHERE slug='sports'), 5),
('offroad',        'آفرود',        'آفرود و خودروهای ویژه',    '', (SELECT id FROM categories WHERE slug='sports'), 6),
('mountaineering', 'کوهنوردی',     'کوهنوردی و صعود',          '', (SELECT id FROM categories WHERE slug='sports'), 7),
-- توسعه تجارت
('advertising',     'تبلیغات',              'تبلیغات و بازاریابی', '', (SELECT id FROM categories WHERE slug='business-growth'), 1),
('online-shop',     'فروش آنلاین شاپ شخصی', 'فروش آنلاین و فروشگاه شخصی', '', (SELECT id FROM categories WHERE slug='business-growth'), 2),
('market-analyst',  'تحلیلگر بازار',        'تحلیل بازار و سرمایه‌گذاری', '', (SELECT id FROM categories WHERE slug='business-growth'), 3),
('event-ticket',    'تیکت تور ایونت',       'تیکت، تور و رویداد', '', (SELECT id FROM categories WHERE slug='business-growth'), 4),
('courses-packages','پکیج و دوره',          'پکیج‌های آموزشی و دوره‌ها', '', (SELECT id FROM categories WHERE slug='business-growth'), 5);

-- ---------------------------------------------------------------------------
-- Level 3: great-grandchildren (2 rows, under تحلیلگر بازار).
-- ---------------------------------------------------------------------------
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('trader',           'تریدر',           'معامله‌گری و ترید', '', (SELECT id FROM categories WHERE slug='market-analyst'), 1),
('capital-movement', 'جابجایی سرمایه',  'جابجایی و مدیریت سرمایه', '', (SELECT id FROM categories WHERE slug='market-analyst'), 2);

-- ---------------------------------------------------------------------------
-- Per-category content personas: content_profiles gains an optional category
-- (NULL = general profile). The automation driver resolves the persona for an
-- article's category, walking up the tree to the general profile when a
-- specific persona is absent.
-- ---------------------------------------------------------------------------
ALTER TABLE content_profiles
    ADD COLUMN IF NOT EXISTS category TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_content_profiles_category
    ON content_profiles(category) WHERE category IS NOT NULL;

-- Placeholder personas for the 7 top-level sections, tuned to the section
-- theme on top of the shared v2 output contract (4-key JSON, Persian-only).
-- Replace the system_prompt of each row when the owner supplies the final
-- persona/prompt text for that section.
INSERT INTO content_profiles (name, style, system_prompt, user_prompt, max_tokens, enabled, category) VALUES
('economy-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «سرمایه و اقتصاد» هستی: بازارهای پول، ارز، انرژی، کالا، بانک و جابجایی سرمایه. با نگاه حرفه‌ای یک خبرنگار اقتصادی به اعداد و روندها دقت کن. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'economy'),
('war-politics-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «جنگ و سیاست» هستی: روابط بین‌الملل، درگیری‌ها و تحولات سرزمینی ایران، خاورمیانه و خلیج فارس. بی‌طرف باش، به منابع و ادعاها دقت کن. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'war-politics'),
('lifestyle-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «سبک زندگی» هستی: مراقبت فردی، سلامت، روان‌شناسی، پوشاک، حیوانات خانگی و ورزش. نگاهت انسانی، کاربردی و قابل اتکا برای زندگی روزمره‌ست. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'lifestyle'),
('culture-art-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «فرهنگ و هنر» هستی: نقاشی، موسیقی، فیلم، تئاتر و صنایع دستی. با ذائقه هنری و آگاهی از بافت فرهنگی. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'culture-art'),
('travel-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «توریسم و گردشگری» هستی: سفر، غذا، طبیعت‌گردی، سلامت و بناهای تاریخی. با نگاه راهنمای سفر که اطلاعاتش دقیق و به‌دردبخور است. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'travel'),
('technology-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «تکنولوژی» هستی: سخت‌افزار، نرم‌افزار و نوآوری. با دقت فنی و توانایی ساده‌کردن مفاهیم برای مخاطب عام. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'technology'),
('income-editor',
 '{}'::jsonb,
 E'تو ویراستار ارشد و تحلیلگر خبر فارسی در حوزه «منابع درآمدی» هستی: درآمد فردی و کسب‌وکار، توسعه تجارت، تحلیل بازار، فروش آنلاین و دوره‌های آموزشی. با نگاه عمل‌گرایانه و عددی به فرصت‌های درآمد. خروجی را فقط و فقط به صورت یک JSON معتبر با چهار کلید title، body، manager_view و critic_view برگردان؛ بدون مارک‌داون و بدون هیچ متن دیگری خارج از JSON.\n\nقانون زبان: همه متن‌ها فقط و فقط به فارسی روان و طبیعی باشند. اگر متن منبع انگلیسی است آن را کامل و دقیق به فارسی ترجمه کن؛ هیچ جمله یا عبارت انگلیسی باقی نگذار (فقط نام خاص، برند و نام کشورها را می‌توانی لاتین بنویسی). اعداد فارسی.\n\n- title: عنوان خبر، حداکثر ۱۰۰ کاراکتر، جذاب و دقیق.\n- body: خلاصه خبر ۷۰ تا ۹۰ کلمه (حداکثر ۸۵۰ کاراکتر)؛ چون به عنوان کپشن تصویر در تلگرام منتشر می‌شود.\n- manager_view: تحلیل این خبر از دید یک مدیر کارآفرین/تاجر عمل‌گرا، ۴۰ تا ۶۰ کلمه. با نگاه سودمحور و فرصت‌طلبانه: این خبر چه فرصت، تهدید یا درس کسب‌وکاری برای یک تصمیم‌گیرنده دارد؟ لحن انگیزشی، کاربردی و رو به جلو.\n- critic_view: نقد سخت‌گیرانه این خبر از دید یک منتقد ایرادگیر اما منفعت‌طلب و کمال‌گرا، ۴۰ تا ۶۰ کلمه. اعداد و ادعاها را واکاوی کن، ابهامات و کاستی‌ها را زیر سؤال ببر؛ منصفانه اما بی‌رحم در جزئیات. اگر خبر ضعیف بود صریح بگو چرا.',
 E'عنوان اصلی: {{title}}\n\nمتن اصلی: {{body}}\n\nتصویر: {{source_image_url}}',
 2000, TRUE, 'income')
ON CONFLICT (name) DO UPDATE SET
    category    = EXCLUDED.category,
    system_prompt = EXCLUDED.system_prompt,
    user_prompt   = EXCLUDED.user_prompt,
    max_tokens    = EXCLUDED.max_tokens,
    enabled       = TRUE,
    updated_at    = now();

-- ---------------------------------------------------------------------------
-- Re-map existing sources into the new tree. Generic sources sit on top-level
-- nodes (their articles still surface on every descendant page via the
-- recursive filter); niche sources go to their specific leaf.
-- ---------------------------------------------------------------------------
UPDATE sources SET category = 'economy',   updated_at = now() WHERE slug IN ('guardian-business', 'marketwatch');
UPDATE sources SET category = 'energy',    updated_at = now() WHERE slug IN ('guardian-energy', 'france24-environment');
UPDATE sources SET category = 'international', updated_at = now() WHERE slug IN ('france24-english', 'scmp-world');
UPDATE sources SET category = 'iran',      updated_at = now() WHERE slug = 'tehrantimes';
UPDATE sources SET category = 'medicine-supplements', updated_at = now() WHERE slug = 'stat-news';
UPDATE sources SET category = 'personal-care', updated_at = now() WHERE slug = 'france24-health';
UPDATE sources SET category = 'culture-art', updated_at = now() WHERE slug = 'guardian-culture';
UPDATE sources SET category = 'painting',  updated_at = now() WHERE slug = 'the-art-newspaper';
UPDATE sources SET category = 'travel',    updated_at = now() WHERE slug IN ('guardian-travel', 'skift');
-- demo stays uncategorized (general/home channel).
