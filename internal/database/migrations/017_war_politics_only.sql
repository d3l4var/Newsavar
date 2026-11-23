-- 017_war_politics_only.sql
-- Trim the platform to the "war-politics" page and its subtree only,
-- and wipe ALL collected content (articles, images, outputs, publish
-- jobs, run history). The deployment becomes an empty, single-section
-- template that can be copied per page.

-- 1) Wipe all content. TRUNCATE ... CASCADE also empties the dependent
--    chain: content_outputs -> telegram_publish_jobs -> publish_attempts
--    and source_images (FK on articles). Identity restarts at 1.
TRUNCATE TABLE articles RESTART IDENTITY CASCADE;
TRUNCATE TABLE collector_runs RESTART IDENTITY;

-- 2) Keep only the war-politics subtree:
--    war-politics -> international, territorial -> iran, middle-east, persian-gulf
DELETE FROM categories
WHERE slug NOT IN ('war-politics','international','territorial','iran','middle-east','persian-gulf');

-- 3) Keep only sources mapped to the kept categories.
--    NULL category rows (demo, dw-ar-gns) are general/home -> removed.
--    collector_schedules / collector_runs for deleted sources cascade away.
DELETE FROM sources
WHERE COALESCE(category,'') NOT IN ('war-politics','international','territorial','iran','middle-east','persian-gulf');

-- 4) Keep the general (home) content profile plus the war-politics one.
DELETE FROM content_profiles
WHERE category IS NOT NULL
  AND category NOT IN ('war-politics','international','territorial','iran','middle-east','persian-gulf');

-- 5) Keep the general (home) Telegram channel; drop per-page channels of
--    removed sections.
DELETE FROM telegram_channels
WHERE category IS NOT NULL
  AND category NOT IN ('war-politics','international','territorial','iran','middle-east','persian-gulf');

-- 6) Clear demo support tickets (leaf-first).
DELETE FROM support_ticket_attachments;
DELETE FROM support_ticket_messages;
DELETE FROM support_tickets;
