-- +goose Up
-- The CHECK from 050/055 allowed only study/article/expert/textbook, but the
-- web form offers website/journal/book/video/podcast/other, so no source the
-- form sent could be saved. Keep the originals for existing rows.
ALTER TABLE movement_sources DROP CONSTRAINT IF EXISTS movement_sources_type_check;
ALTER TABLE movement_sources ADD CONSTRAINT movement_sources_type_check
    CHECK (type IN ('website', 'journal', 'book', 'video', 'podcast', 'other',
                    'study', 'article', 'expert', 'textbook'));

-- +goose Down
ALTER TABLE movement_sources DROP CONSTRAINT IF EXISTS movement_sources_type_check;
ALTER TABLE movement_sources ADD CONSTRAINT movement_sources_type_check
    CHECK (type IN ('study', 'article', 'expert', 'textbook')) NOT VALID;
