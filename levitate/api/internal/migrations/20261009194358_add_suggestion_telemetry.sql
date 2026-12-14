-- +goose Up
-- ADR 031 Task 21: the suggestion surface and its decision telemetry.
--
-- engine_suggestions holds the engine's decisions on workouts it may not write
-- to (not opted in): the proposed prescription for one exercise, with the
-- reason, the current and suggested values, and the user's answer. At most one
-- is open per exercise and rule.
CREATE TABLE IF NOT EXISTS engine_suggestions (
    id                  UUID             PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID             NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rule                TEXT             NOT NULL CHECK (rule IN ('load_progression', 'volume_escalation')),
    workout_id          UUID             NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    workout_exercise_id UUID             NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
    exercise_name       TEXT             NOT NULL,
    muscle_group        TEXT,
    reason              TEXT             NOT NULL CHECK (BTRIM(reason) <> ''),
    field               TEXT             NOT NULL CHECK (field IN ('target_weight', 'working_sets')),
    current_value       DOUBLE PRECISION NOT NULL,
    suggested_value     DOUBLE PRECISION NOT NULL,
    unit                TEXT,
    sets                JSONB            NOT NULL,
    decision            TEXT             CHECK (decision IN ('accept', 'reject', 'override')),
    chosen_value        DOUBLE PRECISION,
    decided_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ      NOT NULL DEFAULT now(),
    CHECK ((decision IS NULL) = (decided_at IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS engine_suggestions_one_open
    ON engine_suggestions (user_id, workout_exercise_id, rule) WHERE decision IS NULL;

CREATE INDEX IF NOT EXISTS engine_suggestions_user_workout_idx
    ON engine_suggestions (user_id, workout_id) WHERE decision IS NULL;

-- suggestion_decisions is the evaluation dataset: one row per answer to any
-- rule's suggestion, so accept, reject and override rates can be read per rule.
CREATE TABLE IF NOT EXISTS suggestion_decisions (
    id              UUID             PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID             NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rule            TEXT             NOT NULL CHECK (rule IN ('load_progression', 'volume_escalation', 'deload',
                                                              'pain_substitution', 'schedule_reshaping')),
    suggestion_ref  TEXT,
    decision        TEXT             NOT NULL CHECK (decision IN ('accept', 'reject', 'override')),
    reason          TEXT             NOT NULL CHECK (BTRIM(reason) <> ''),
    suggested_value DOUBLE PRECISION,
    chosen_value    DOUBLE PRECISION,
    created_at      TIMESTAMPTZ      NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS suggestion_decisions_rule_idx ON suggestion_decisions (rule, created_at DESC);

-- A pain-substitution suggestion can now be accepted as well as dismissed;
-- only a dismissal suppresses the next one.
ALTER TABLE pain_substitution_suggestions ADD COLUMN IF NOT EXISTS accepted_at TIMESTAMPTZ;
DROP INDEX IF EXISTS pain_substitution_suggestions_one_open;
CREATE UNIQUE INDEX IF NOT EXISTS pain_substitution_suggestions_one_open_v2
    ON pain_substitution_suggestions (user_id, movement_key) WHERE dismissed_at IS NULL AND accepted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS pain_substitution_suggestions_one_open_v2;
CREATE UNIQUE INDEX IF NOT EXISTS pain_substitution_suggestions_one_open
    ON pain_substitution_suggestions (user_id, movement_key) WHERE dismissed_at IS NULL;
ALTER TABLE pain_substitution_suggestions DROP COLUMN IF EXISTS accepted_at;
DROP TABLE IF EXISTS suggestion_decisions;
DROP TABLE IF EXISTS engine_suggestions;
