-- 015: repair the category tree on databases where migration 014 seeded it
-- with NULL parents (a subquery inside INSERT ... VALUES cannot see rows
-- written by the SAME INSERT statement, so the original single-statement
-- seed flattened every node to the top level). This migration re-seeds the
-- categories table level by level, exactly like the fixed 014. On fresh
-- databases 014 already seeds correctly and this is a harmless re-seed.
-- Sources and personas (also part of 014) are untouched here.

DELETE FROM categories;

-- Level 0: the 7 top-level sections.
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('economy',      'سرمایه و اقتصاد',  'بازارها، پول و جریان سرمایه', 'chart',   NULL, 1),
('war-politics', 'جنگ و سیاست',      'تحولات سیاسی، درگیری‌ها و روابط بین‌الملل', 'flag', NULL, 2),
('lifestyle',    'سبک زندگی',        'سلامت، روابط، استایل و زندگی روزمره', 'heart', NULL, 3),
('culture-art',  'فرهنگ و هنر',      'هنرهای تجسمی، موسیقی، سینما و صنایع دستی', 'palette', NULL, 4),
('travel',       'توریسم و گردشگری', 'سفر، مقاصد و صنعت گردشگری',  'plane',   NULL, 5),
('technology',   'تکنولوژی',         'دستگاه‌ها، نرم‌افزار و نوآوری', 'gauge', NULL, 6),
('income',       'منابع درآمدی',     'مسیرهای درآمد و توسعه کسب‌وکار', 'bolt', NULL, 7);

-- Level 1: children of the top-level sections.
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('currency',   'ارز',                     'نرخ ارز، اسکناس و حواله', '', (SELECT id FROM categories WHERE slug='economy'), 1),
('energy',     'انرژی',                   'نفت، گاز، برق و انرژی', '', (SELECT id FROM categories WHERE slug='economy'), 2),
('crypto',     'کریپتو',                  'رمزارزها و دارایی دیجیتال', '', (SELECT id FROM categories WHERE slug='economy'), 3),
('gold',       'طلا',                     'طلا، سکه و فلزات گران‌بها', '', (SELECT id FROM categories WHERE slug='economy'), 4),
('banking',    'بانک',                    'بانک، نظام پولی و نرخ بهره', '', (SELECT id FROM categories WHERE slug='economy'), 5),
('logistics',  'جابجایی و لجستیک',        'حمل‌ونقل، زنجیره تأمین و جابجایی کالا', '', (SELECT id FROM categories WHERE slug='economy'), 6),
('commodities','کالا',                    'کالاهای اساسی، بورس کالا و مواد اولیه', '', (SELECT id FROM categories WHERE slug='economy'), 7),
('international', 'بین‌الملل',            'رویدادهای جهانی و سیاست خارجی', '', (SELECT id FROM categories WHERE slug='war-politics'), 1),
('territorial',   'سرزمینی',              'ایران، خاورمیانه و خلیج فارس', '', (SELECT id FROM categories WHERE slug='war-politics'), 2),
('personal-care', 'مراقبت فردی',          'پوست و مو، دارو و مکمل، مراقبت روانی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 1),
('social-psy',    'ارتباطات اجتماعی و روان‌شناسی زرد', 'روان‌شناسی عامه‌پسند و روابط اجتماعی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 2),
('fashion',       'پوشاک و استایل',       'مد و پوشاک', '', (SELECT id FROM categories WHERE slug='lifestyle'), 3),
('pet',           'پت',                   'حیوانات خانگی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 4),
('sports',        'ورزش',                 'رشته‌های ورزشی', '', (SELECT id FROM categories WHERE slug='lifestyle'), 5),
('painting',      'نقاشی',                'نقاشی و هنرهای تجسمی', '', (SELECT id FROM categories WHERE slug='culture-art'), 1),
('music',         'موزیک',                'موسیقی و اجراها', '', (SELECT id FROM categories WHERE slug='culture-art'), 2),
('film-theater',  'فیلم و تئاتر',         'سینما، فیلم و تئاتر', '', (SELECT id FROM categories WHERE slug='culture-art'), 3),
('handicrafts',   'صنایع دستی',           'صنایع دستی و هنرهای سنتی', '', (SELECT id FROM categories WHERE slug='culture-art'), 4),
('food-drink',        'غذا و نوشیدنی',    'غذا، نوشیدنی و تجربه‌های سفر', '', (SELECT id FROM categories WHERE slug='travel'), 1),
('nature-tourism',    'طبیعت‌گردی',       'طبیعت‌گردی و اکوتوریسم', '', (SELECT id FROM categories WHERE slug='travel'), 2),
('recreation',        'ورزشی تفریحی',     'گردشگری ورزشی و تفریحی', '', (SELECT id FROM categories WHERE slug='travel'), 3),
('health-tourism',    'بهداشتی درمانی',   'گردشگری سلامت و درمان', '', (SELECT id FROM categories WHERE slug='travel'), 4),
('historical-sites',  'بناهای تاریخی',    'بناهای تاریخی و میراث فرهنگی', '', (SELECT id FROM categories WHERE slug='travel'), 5),
('hardware',      'سخت‌افزاری',           'سخت‌افزار، دستگاه‌ها و تجهیزات', '', (SELECT id FROM categories WHERE slug='technology'), 1),
('software',      'نرم‌افزاری',           'نرم‌افزار، اپلیکیشن و سرویس‌های دیجیتال', '', (SELECT id FROM categories WHERE slug='technology'), 2),
('personal-income', 'به فرد',             'درآمد شخصی و مهارت‌محور', '', (SELECT id FROM categories WHERE slug='income'), 1),
('business-income', 'به کسب و کار',       'درآمد کسب‌وکار', '', (SELECT id FROM categories WHERE slug='income'), 2),
('business-growth', 'توسعه تجارت',        'رشد و توسعه کسب‌وکار', '', (SELECT id FROM categories WHERE slug='income'), 3);

-- Level 2: grandchildren.
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('iran',          'ایران',              'تحولات داخلی ایران', '', (SELECT id FROM categories WHERE slug='territorial'), 1),
('middle-east',   'خاورمیانه',          'رویدادهای منطقه خاورمیانه', '', (SELECT id FROM categories WHERE slug='territorial'), 2),
('persian-gulf',  'خلیج فارس',          'رویدادهای پیرامون خلیج فارس', '', (SELECT id FROM categories WHERE slug='territorial'), 3),
('skin-hair',            'پوست و مو',                    'مراقبت پوست و مو', '', (SELECT id FROM categories WHERE slug='personal-care'), 1),
('medicine-supplements', 'دارو و مکمل‌های مردان و زنان', 'داروها و مکمل‌های سلامت', '', (SELECT id FROM categories WHERE slug='personal-care'), 2),
('mental-care',          'مراقبت روانی',                'سلامت روان و آرامش ذهنی', '', (SELECT id FROM categories WHERE slug='personal-care'), 3),
('therapy',        'درمان',            'روش‌های درمان و بهبود', '', (SELECT id FROM categories WHERE slug='social-psy'), 1),
('public-health',  'سلامت عمومی',      'بهداشت همگانی و پیشگیری', '', (SELECT id FROM categories WHERE slug='social-psy'), 2),
('menswear',   'مردانه',  'پوشاک و استایل مردانه', '', (SELECT id FROM categories WHERE slug='fashion'), 1),
('womenswear', 'زنانه',   'پوشاک و استایل زنانه',   '', (SELECT id FROM categories WHERE slug='fashion'), 2),
('pet-care',    'نگهداری و آموزش', 'نگهداری و تربیت حیوانات خانگی', '', (SELECT id FROM categories WHERE slug='pet'), 1),
('pet-support', 'حمایتی',          'حمایت و مراقبت از حیوانات',     '', (SELECT id FROM categories WHERE slug='pet'), 2),
('polo',           'چوگان',        'چوگان و اسب‌سواری',        '', (SELECT id FROM categories WHERE slug='sports'), 1),
('diving',         'غواصی',        'غواصی و ورزش‌های آبی',     '', (SELECT id FROM categories WHERE slug='sports'), 2),
('fencing',        'شمشیرزنی',     'شمشیربازی',                '', (SELECT id FROM categories WHERE slug='sports'), 3),
('skiing',         'اسکی',         'اسکی و ورزش‌های زمستانی',  '', (SELECT id FROM categories WHERE slug='sports'), 4),
('rally',          'رالی',         'رالی و مسابقات اتومبیل‌رانی', '', (SELECT id FROM categories WHERE slug='sports'), 5),
('offroad',        'آفرود',        'آفرود و خودروهای ویژه',    '', (SELECT id FROM categories WHERE slug='sports'), 6),
('mountaineering', 'کوهنوردی',     'کوهنوردی و صعود',          '', (SELECT id FROM categories WHERE slug='sports'), 7),
('advertising',     'تبلیغات',              'تبلیغات و بازاریابی', '', (SELECT id FROM categories WHERE slug='business-growth'), 1),
('online-shop',     'فروش آنلاین شاپ شخصی', 'فروش آنلاین و فروشگاه شخصی', '', (SELECT id FROM categories WHERE slug='business-growth'), 2),
('market-analyst',  'تحلیلگر بازار',        'تحلیل بازار و سرمایه‌گذاری', '', (SELECT id FROM categories WHERE slug='business-growth'), 3),
('event-ticket',    'تیکت تور ایونت',       'تیکت، تور و رویداد', '', (SELECT id FROM categories WHERE slug='business-growth'), 4),
('courses-packages','پکیج و دوره',          'پکیج‌های آموزشی و دوره‌ها', '', (SELECT id FROM categories WHERE slug='business-growth'), 5);

-- Level 3: great-grandchildren (under تحلیلگر بازار).
INSERT INTO categories (slug, label, description, icon, parent_id, sort) VALUES
('trader',           'تریدر',           'معامله‌گری و ترید', '', (SELECT id FROM categories WHERE slug='market-analyst'), 1),
('capital-movement', 'جابجایی سرمایه',  'جابجایی و مدیریت سرمایه', '', (SELECT id FROM categories WHERE slug='market-analyst'), 2);
