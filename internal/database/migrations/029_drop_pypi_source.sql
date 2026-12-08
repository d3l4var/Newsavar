-- Remove the PyPI source.
--
-- https://pypi.org/rss/updates.xml announces package releases ("version 1.5.25
-- of library X"), which the editorial pipeline has nothing to say about: every
-- rewrite came out as a paragraph explaining that the source text contains only
-- a version number. 61 outputs, none publishable in a news sense.
--
-- Deleting the row is not enough on a fresh install: migration 023 seeds it, so
-- a new database would bring it back. This migration removes the source and
-- everything hanging off it, in foreign-key order.

DELETE FROM publish_attempts WHERE job_id IN (
    SELECT j.id FROM telegram_publish_jobs j
    JOIN content_outputs co ON co.id = j.content_output_id
    JOIN articles a ON a.id = co.article_id
    JOIN sources s ON s.id = a.source_id
    WHERE s.slug = 'pypi');

DELETE FROM telegram_publish_jobs WHERE content_output_id IN (
    SELECT co.id FROM content_outputs co
    JOIN articles a ON a.id = co.article_id
    JOIN sources s ON s.id = a.source_id
    WHERE s.slug = 'pypi');

DELETE FROM content_outputs WHERE article_id IN (
    SELECT a.id FROM articles a JOIN sources s ON s.id = a.source_id WHERE s.slug = 'pypi');

DELETE FROM source_images WHERE article_id IN (
    SELECT a.id FROM articles a JOIN sources s ON s.id = a.source_id WHERE s.slug = 'pypi');

DELETE FROM articles WHERE source_id IN (SELECT id FROM sources WHERE slug = 'pypi');
DELETE FROM collector_runs WHERE source_id IN (SELECT id FROM sources WHERE slug = 'pypi');
DELETE FROM collector_schedules WHERE source_id IN (SELECT id FROM sources WHERE slug = 'pypi');
DELETE FROM sources WHERE slug = 'pypi';
