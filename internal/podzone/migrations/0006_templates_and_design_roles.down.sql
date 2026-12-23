DELETE FROM meta_policies
WHERE entity IN ('pod.pictures', 'pod.designs', 'pod.revisions', 'pod.images')
    AND roles IN ('["store_manager"]', '["designer"]', '["operator"]', '["viewer"]');

DROP TABLE IF EXISTS pod.mockup_templates;
