-- This small, transactional projection is the anonymous read boundary. No
-- test HTML, account metadata, or full settings blobs are read by visitors.
CREATE TABLE IF NOT EXISTS pelican_home_state (
    singleton BOOLEAN PRIMARY KEY CHECK (singleton), enabled BOOLEAN NOT NULL
);
INSERT INTO pelican_home_state VALUES (TRUE, FALSE) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS pelican_home_groups (
    group_id BIGINT PRIMARY KEY REFERENCES groups(id) ON DELETE CASCADE,
    grant_id BIGSERIAL NOT NULL UNIQUE,
    position INTEGER NOT NULL CHECK (position BETWEEN 1 AND 5)
);
CREATE TABLE IF NOT EXISTS pelican_home_cards (
    grant_id BIGINT NOT NULL REFERENCES pelican_home_groups(grant_id) ON DELETE CASCADE,
    model TEXT NOT NULL CHECK (model IN ('gpt-6.2-astra','gpt-6.2-sol')),
    plan_id BIGINT NOT NULL REFERENCES pelican_test_plans(id) ON DELETE CASCADE,
    result_id BIGINT NOT NULL, render_version TEXT NOT NULL,
    round_number BIGINT NOT NULL, tested_at TIMESTAMPTZ NOT NULL, latency_ms BIGINT NOT NULL,
    digest TEXT NOT NULL UNIQUE, png BYTEA NOT NULL CHECK (octet_length(png) BETWEEN 1 AND 2097152),
    PRIMARY KEY (grant_id,model)
);
CREATE INDEX IF NOT EXISTS pelican_home_latest_success ON pelican_test_results
    (group_id, model_id, finished_at DESC NULLS LAST, id DESC) WHERE status='success';

-- Run in the same commit as the admin settings write. Removal cascades the
-- thumbnails; re-approval allocates a NEW grant, fencing already-running jobs.
CREATE OR REPLACE FUNCTION pelican_home_sync_grants() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cfg JSONB; ids BIGINT[]; is_enabled BOOLEAN;
BEGIN
    IF TG_OP='DELETE' THEN cfg := '{}'::jsonb; ELSE cfg := NEW.value::jsonb; END IF;
    is_enabled := COALESCE((cfg->>'enabled')::boolean,TRUE) AND COALESCE((cfg->>'home_public_enabled')::boolean,FALSE);
    IF is_enabled THEN
        SELECT ARRAY(SELECT value::bigint FROM jsonb_array_elements_text(cfg->'home_public_group_ids') WITH ORDINALITY AS a(value,ord) ORDER BY ord) INTO ids;
        IF cardinality(ids)>5 OR cardinality(ids)<>(SELECT count(DISTINCT i) FROM unnest(ids) i) THEN
            RAISE EXCEPTION 'Invalid pelican home group selection';
        END IF;
    ELSE ids := '{}'::bigint[]; END IF;
    UPDATE pelican_home_state SET enabled=is_enabled WHERE singleton AND enabled<>is_enabled;
    DELETE FROM pelican_home_groups WHERE NOT (group_id=ANY(ids));
    INSERT INTO pelican_home_groups (group_id,position)
        SELECT a.id,a.ord FROM unnest(ids) WITH ORDINALITY a(id,ord) JOIN groups g ON g.id=a.id AND g.deleted_at IS NULL
        ON CONFLICT (group_id) DO UPDATE SET position=EXCLUDED.position WHERE pelican_home_groups.position<>EXCLUDED.position;
    RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS pelican_home_settings_write ON settings;
CREATE TRIGGER pelican_home_settings_write AFTER INSERT OR UPDATE ON settings FOR EACH ROW
    WHEN (NEW.key='pelican_test_settings') EXECUTE FUNCTION pelican_home_sync_grants();
DROP TRIGGER IF EXISTS pelican_home_settings_delete ON settings;
CREATE TRIGGER pelican_home_settings_delete AFTER DELETE ON settings FOR EACH ROW
    WHEN (OLD.key='pelican_test_settings') EXECUTE FUNCTION pelican_home_sync_grants();
