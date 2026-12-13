-- Existing group grants cannot confer consent on individual plans. Only
-- disposable public projections cascade here, never private test results.
ALTER TABLE pelican_test_plans ADD COLUMN home_visible BOOLEAN NOT NULL DEFAULT FALSE;
DELETE FROM pelican_home_groups;
ALTER TABLE pelican_home_groups RENAME TO pelican_home_plans;
ALTER TABLE pelican_home_plans DROP CONSTRAINT pelican_home_groups_pkey,
    DROP COLUMN position, ADD COLUMN plan_id BIGINT PRIMARY KEY REFERENCES pelican_test_plans(id) ON DELETE CASCADE;
ALTER TABLE pelican_home_cards DROP CONSTRAINT pelican_home_cards_model_check;

-- Preserve the global switches. The legacy list of groups grants no access.
CREATE OR REPLACE FUNCTION pelican_home_sync_grants() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cfg JSONB; is_enabled BOOLEAN;
BEGIN
    IF TG_OP='DELETE' THEN cfg := '{}'::jsonb; ELSE cfg := NEW.value::jsonb; END IF;
    is_enabled := COALESCE((cfg->>'enabled')::boolean,TRUE) AND COALESCE((cfg->>'home_public_enabled')::boolean,FALSE);
    UPDATE pelican_home_state SET enabled=is_enabled WHERE singleton AND enabled<>is_enabled;
    IF FOUND THEN
        DELETE FROM pelican_home_plans;
        IF is_enabled THEN
            INSERT INTO pelican_home_plans(plan_id,group_id)
                SELECT id,group_id FROM pelican_test_plans WHERE home_visible;
        END IF;
    END IF;
    RETURN NULL;
END $$;

-- Scope changes invalidate queued render jobs and previously issued URLs.
CREATE FUNCTION pelican_sync_plan_grant() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='UPDATE' AND (OLD.home_visible,OLD.group_id,OLD.model_ids)
        IS NOT DISTINCT FROM (NEW.home_visible,NEW.group_id,NEW.model_ids) THEN
        RETURN NULL;
    END IF;
    PERFORM 1 FROM pelican_home_state WHERE singleton FOR SHARE;
    DELETE FROM pelican_home_plans WHERE plan_id=NEW.id;
    IF NEW.home_visible AND EXISTS(SELECT 1 FROM pelican_home_state WHERE singleton AND enabled) THEN
        INSERT INTO pelican_home_plans(plan_id,group_id) VALUES(NEW.id,NEW.group_id);
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER pelican_plan_publication AFTER INSERT OR UPDATE OF home_visible,group_id,model_ids
    ON pelican_test_plans FOR EACH ROW EXECUTE FUNCTION pelican_sync_plan_grant();
CREATE INDEX pelican_home_latest_plan_result ON pelican_test_results
    (plan_id, group_id, model_id, finished_at DESC NULLS LAST, id DESC);
