INSERT INTO sources (slug, name, kind, enabled, config)
VALUES (
    'dw-ar-gns',
    'Deutsche Welle Arabic - German News Service',
    'rss-site-dedicated',
    FALSE,
    jsonb_build_object(
        'feed_url', 'https://rss.dw.com/syndication/feeds/NMO-GNS_Sawaleif_CB_ar.21020-cb.html',
        'collector', 'dw_ar_gns',
        'image_policy', 'source_image_required',
        'notes', 'Enable only after confirming usage rights/terms for the intended publication workflow.'
    )
)
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    kind = EXCLUDED.kind,
    config = EXCLUDED.config,
    updated_at = now();
