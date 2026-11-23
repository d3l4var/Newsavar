# کپی‌سازی صفحات (Clone Guide)

هر کدام از ۶ بخش حذفشده را میتوانید به‌عنوان یک پروژه مستقل کپی کنید:

## روش ۱: کپی کامل دیتابیس (توصیه می‌شود)

```
# ۱. دیتابیس جدید بساز
createdb -U news -h 127.0.0.1 news_economy

# ۲. دیتابیس فعلی را کپی کن
pg_dump -U news -h 127.0.0.1 -d news_platform --no-owner --no-acls | \
  psql -U news -h 127.0.0.1 -d news_economy

# ۳. seed مخصوص بخش را اجرا کن
psql -U news -h 127.0.0.1 -d news_economy -f scripts/seed-economy.sql

# ۴. TREE در site.js را با بخش جدید عوض کن (نگاه کن به فایل seed)

# ۵. register-page-channels.sql را برای بخش جدید به‌روز کن

# ۶. بیلد و اجرا با DATABASE_URL جدید
DATABASE_URL=postgres://news:news@127.0.0.1:5432/news_economy?sslmode=disable ./bin/news-platform
```

## روش ۲: فقط با فایل seed (دیتابیس خالی)

اگر دیتابیس خالی داری:
```
psql "$DATABASE_URL" -f scripts/seed-economy.sql
```

سپس migration‌ها را اجرا کن (در استارت خودکار اجرا می‌شوند).

## بخش‌های موجود

| بخش | فایل seed | تعداد دسته | تعداد منابع | آیکون |
|------|-----------|-----------|------------|-------|
| اقتصاد | seed-economy.sql | 8 | 11 | chart |
| سبک زندگی | seed-lifestyle.sql | 22 | 18 | heart |
| فرهنگ و هنر | seed-culture-art.sql | 5 | 5 | palette |
| توریسم | seed-travel.sql | 6 | 7 | plane |
| تکنولوژی | seed-technology.sql | 3 | 3 | gauge |
| درآمد | seed-income.sql | 11 | 12 | bolt |
