-- +goose Up
-- A scheduled workout's start time, a time of day in the user's time zone;
-- NULL is a workout for the day as a whole.
ALTER TABLE scheduled_workouts ADD COLUMN IF NOT EXISTS start_time TIME;

CREATE INDEX IF NOT EXISTS scheduled_workouts_workout_id_idx ON scheduled_workouts (workout_id);

-- The Google Calendar event written for each scheduled workout, on the
-- calendar it was written to: content_hash is what was last written, so an
-- unchanged workout is not written again, and event_date the date it was
-- written for. No foreign key to scheduled_workouts: the row outlives an
-- unscheduled workout until its event is deleted.
CREATE TABLE IF NOT EXISTS google_calendar_events (
    connection_id        UUID        NOT NULL REFERENCES integration_connections(id) ON DELETE CASCADE,
    scheduled_workout_id UUID        NOT NULL,
    calendar_id          TEXT        NOT NULL,
    event_id             TEXT        NOT NULL,
    etag                 TEXT,
    content_hash         TEXT        NOT NULL,
    event_date           DATE        NOT NULL,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (connection_id, scheduled_workout_id)
);

-- Users whose Levitate calendar needs writing. version goes up with every
-- change, so a sync that read older data does not remove the row; due_at
-- moves out with each failed attempt; locked_until is a worker's lease. No
-- foreign key to users: deleting a user cascades to their scheduled workouts,
-- whose trigger queues them, and the row must not stop the delete. The worker
-- drops a row whose user has no connection.
CREATE TABLE IF NOT EXISTS google_calendar_sync_queue (
    user_id      UUID        PRIMARY KEY,
    version      BIGINT      NOT NULL DEFAULT 1,
    due_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    attempts     INT         NOT NULL DEFAULT 0,
    locked_until TIMESTAMPTZ
);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_enqueue(user_ids uuid[])
RETURNS void LANGUAGE sql AS $$
    INSERT INTO google_calendar_sync_queue (user_id)
    SELECT DISTINCT ic.user_id FROM integration_connections ic
    WHERE ic.user_id = ANY(user_ids) AND ic.provider = 'google_calendar' AND ic.status = 'connected'
    ON CONFLICT (user_id) DO UPDATE
        SET version = google_calendar_sync_queue.version + 1, due_at = now(), attempts = 0
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_enqueue_lineage(root uuid)
RETURNS void LANGUAGE sql AS $$
    SELECT google_calendar_enqueue(ARRAY(
        SELECT sw.user_id FROM workouts v JOIN scheduled_workouts sw ON sw.workout_id = v.id
        WHERE v.root_id = root))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_scheduled_changed()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM google_calendar_enqueue(ARRAY[OLD.user_id]);
    ELSE
        PERFORM google_calendar_enqueue(ARRAY[NEW.user_id]);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_workout_changed()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM google_calendar_enqueue_lineage(OLD.root_id);
    ELSE
        PERFORM google_calendar_enqueue_lineage(NEW.root_id);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_workout_part_changed()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    workout uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        workout := OLD.workout_id;
    ELSE
        workout := NEW.workout_id;
    END IF;
    PERFORM google_calendar_enqueue_lineage(w.root_id) FROM workouts w WHERE w.id = workout;
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION google_calendar_log_changed()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.scheduled_workout_id IS NOT NULL THEN
        PERFORM google_calendar_enqueue(ARRAY[OLD.created_by]);
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.scheduled_workout_id IS NOT NULL THEN
        PERFORM google_calendar_enqueue(ARRAY[NEW.created_by]);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS google_calendar_sync ON scheduled_workouts;
CREATE TRIGGER google_calendar_sync AFTER INSERT OR UPDATE OR DELETE ON scheduled_workouts
    FOR EACH ROW EXECUTE FUNCTION google_calendar_scheduled_changed();

DROP TRIGGER IF EXISTS google_calendar_sync ON workouts;
CREATE TRIGGER google_calendar_sync AFTER INSERT OR UPDATE OR DELETE ON workouts
    FOR EACH ROW EXECUTE FUNCTION google_calendar_workout_changed();

DROP TRIGGER IF EXISTS google_calendar_sync ON workout_exercises;
CREATE TRIGGER google_calendar_sync AFTER INSERT OR UPDATE OR DELETE ON workout_exercises
    FOR EACH ROW EXECUTE FUNCTION google_calendar_workout_part_changed();

DROP TRIGGER IF EXISTS google_calendar_sync ON workout_sections;
CREATE TRIGGER google_calendar_sync AFTER INSERT OR UPDATE OR DELETE ON workout_sections
    FOR EACH ROW EXECUTE FUNCTION google_calendar_workout_part_changed();

DROP TRIGGER IF EXISTS google_calendar_sync ON workout_logs;
CREATE TRIGGER google_calendar_sync AFTER INSERT OR UPDATE OF scheduled_workout_id OR DELETE ON workout_logs
    FOR EACH ROW EXECUTE FUNCTION google_calendar_log_changed();

-- +goose Down
DROP TRIGGER IF EXISTS google_calendar_sync ON workout_logs;
DROP TRIGGER IF EXISTS google_calendar_sync ON workout_sections;
DROP TRIGGER IF EXISTS google_calendar_sync ON workout_exercises;
DROP TRIGGER IF EXISTS google_calendar_sync ON workouts;
DROP TRIGGER IF EXISTS google_calendar_sync ON scheduled_workouts;
DROP FUNCTION IF EXISTS google_calendar_log_changed();
DROP FUNCTION IF EXISTS google_calendar_workout_part_changed();
DROP FUNCTION IF EXISTS google_calendar_workout_changed();
DROP FUNCTION IF EXISTS google_calendar_scheduled_changed();
DROP FUNCTION IF EXISTS google_calendar_enqueue_lineage(uuid);
DROP FUNCTION IF EXISTS google_calendar_enqueue(uuid[]);
DROP TABLE IF EXISTS google_calendar_sync_queue;
DROP TABLE IF EXISTS google_calendar_events;
DROP INDEX IF EXISTS scheduled_workouts_workout_id_idx;
ALTER TABLE scheduled_workouts DROP COLUMN IF EXISTS start_time;
