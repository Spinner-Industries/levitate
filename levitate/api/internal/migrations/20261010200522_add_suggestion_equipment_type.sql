-- +goose Up
-- ADR 039: a movement slot's loads progress per equipment type, so a load
-- progression suggestion names the equipment it steps, and one may be open per
-- exercise, rule and equipment.
ALTER TABLE engine_suggestions ADD COLUMN IF NOT EXISTS equipment_type TEXT;

DROP INDEX IF EXISTS engine_suggestions_one_open;
CREATE UNIQUE INDEX IF NOT EXISTS engine_suggestions_one_open_per_equipment
    ON engine_suggestions (user_id, workout_exercise_id, rule, (COALESCE(equipment_type, ''))) WHERE decision IS NULL;

-- +goose Down
DROP INDEX IF EXISTS engine_suggestions_one_open_per_equipment;
CREATE UNIQUE INDEX IF NOT EXISTS engine_suggestions_one_open
    ON engine_suggestions (user_id, workout_exercise_id, rule) WHERE decision IS NULL;
ALTER TABLE engine_suggestions DROP COLUMN IF EXISTS equipment_type;
