-- +goose Up
-- laterality replaces the is_bilateral boolean with a named value. An exercise
-- is 'bilateral' (both sides together) or 'unilateral' (one side at a time); a
-- workout exercise may also pin the side it trains, 'left' or 'right'.
-- is_bilateral stays: the API keeps both columns in sync, so the backfill below
-- is safe to re-run. It leaves updated_at alone so sync clients don't see every
-- row as changed.
ALTER TABLE exercises ADD COLUMN IF NOT EXISTS laterality TEXT NOT NULL DEFAULT 'bilateral';
ALTER TABLE workout_exercises ADD COLUMN IF NOT EXISTS laterality TEXT NOT NULL DEFAULT 'bilateral';

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'exercises'::regclass
          AND conname = 'exercises_laterality_check'
    ) THEN
        ALTER TABLE exercises ADD CONSTRAINT exercises_laterality_check
            CHECK (laterality IN ('bilateral', 'unilateral'));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'workout_exercises'::regclass
          AND conname = 'workout_exercises_laterality_check'
    ) THEN
        ALTER TABLE workout_exercises ADD CONSTRAINT workout_exercises_laterality_check
            CHECK (laterality IN ('bilateral', 'unilateral', 'left', 'right'));
    END IF;
END $$;
-- +goose StatementEnd

UPDATE exercises SET laterality = 'unilateral'
WHERE is_bilateral = false AND laterality = 'bilateral';

UPDATE workout_exercises SET laterality = 'unilateral'
WHERE is_bilateral = false AND laterality = 'bilateral';

-- +goose Down
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_laterality_check;
ALTER TABLE exercises DROP CONSTRAINT IF EXISTS exercises_laterality_check;
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS laterality;
ALTER TABLE exercises DROP COLUMN IF EXISTS laterality;
