-- 022: replace the editorial taxonomy with the three domains (حوزه) and their
-- subcategories. Deleting the roots cascades to every child row, so the old
-- war-politics tree (iran / axis-of-resistance / brics-*) disappears in one go.
-- Slugs here must stay in sync with TREE in web/static/site.js.
DELETE FROM categories;

INSERT INTO categories (slug, label, description, icon, sort) VALUES
    ('tech',   'کامپیوتر و فناوری',            'هوش مصنوعی، سخت‌افزار، توسعه نرم‌افزار، گجت و امنیت سایبری', 'bolt',  10),
    ('health', 'سلامت و سبک زندگی',            'تغذیه، ایمنی غذا، آشپزی، تناسب اندام، پزشکی و سلامت روان',  'heart', 20),
    ('work',   'ابزارها و اکوسیستم‌های شغلی',  'کشف ابزار، پکیج‌ها، مدیریت کار، اتوماسیون، سیستم‌عامل، طراحی و ترند بازار', 'gauge', 30);

INSERT INTO categories (slug, label, description, icon, parent_id, sort)
SELECT v.slug, v.label, v.description, p.icon, p.id, v.sort
FROM (VALUES
    ('tech-ai',          'هوش مصنوعی و مدل‌ها',              'مدل‌ها، پژوهش‌ها، بنچمارک و ابزارهای هوش مصنوعی', 'tech',   1),
    ('tech-hardware',    'سخت‌افزار و زیرساخت',              'پردازنده، GPU، سرور، شبکه و ذخیره‌سازی',           'tech',   2),
    ('tech-software',    'نرم‌افزار و ابزارها',              'نرم‌افزار دسکتاپ، مخازن بسته و جایگزین‌ها',        'tech',   3),
    ('tech-dev',         'توسعه، کدنویسی و نوآوری',          'مهندسی نرم‌افزار، معماری، متن‌باز و استارتاپ',     'tech',   4),
    ('tech-devices',     'دیوایس، گجت و موبایل',             'گوشی، لپ‌تاپ، نمایشگر و محصولات مصرفی',            'tech',   5),
    ('tech-security',    'امنیت سایبری و آسیب‌پذیری',        'CVE، اکسپلویت، تهدید و هشدارهای امنیتی',           'tech',   6),

    ('health-nutrition',   'تغذیه و علم مواد غذایی',         'شواهد علمی تغذیه، مواد مغذی و رژیم',              'health', 1),
    ('health-food-safety', 'خرید خوراک سالم و ایمنی غذا',    'ایمنی غذا، فراخوان محصول و برچسب غذایی',          'health', 2),
    ('health-cooking',     'آشپزی، تکنیک و بارتندری',        'تکنیک آشپزی، دستور غذا و نوشیدنی',                'health', 3),
    ('health-fitness',     'تناسب اندام و عضله‌سازی',        'تمرین قدرتی، هایپرتروفی و برنامه‌ریزی ورزشی',      'health', 4),
    ('health-medical',     'نیازهای بدن، پزشکی و مکمل‌ها',   'مراجع پزشکی، مکمل‌ها و کارآزمایی بالینی',          'health', 5),
    ('health-lifestyle',   'لایف‌استایل سالم و سلامت روان',  'خواب، ذهن‌آگاهی، سلامت روان و سبک زندگی',          'health', 6),

    ('work-discovery',  'کشف ابزار و محصولات حرفه‌ای',       'عرضه و کشف محصولات و ابزارهای تازه',              'work', 1),
    ('work-packages',   'پکیج‌ها، کتابخانه‌ها و وابستگی‌ها', 'مخازن بسته، کتابخانه و زنجیره تأمین نرم‌افزار',    'work', 2),
    ('work-management', 'مدیریت کار، پروژه و دانش',          'مدیریت وظیفه، پروژه، دانش و مستندسازی',           'work', 3),
    ('work-automation', 'اتوماسیون، یکپارچه‌سازی و بدون‌کد', 'گردش کار، اتصال API و ابزارهای کم‌کد',             'work', 4),
    ('work-os',         'سیستم‌عامل‌ها و اکوسیستم‌ها',       'لینوکس، ویندوز، macOS و توزیع‌ها',                 'work', 5),
    ('work-design',     'طراحی، اپلیکیشن و الهام محصول',     'طراحی رابط، نمونه‌کار و الهام محصول',              'work', 6),
    ('work-trends',     'ترند، بازار، نوآوری و فرصت',        'روند بازار، تحلیل صنعت و فرصت‌های نوآوری',         'work', 7)
) AS v(slug, label, description, parent_slug, sort)
JOIN categories p ON p.slug = v.parent_slug;
