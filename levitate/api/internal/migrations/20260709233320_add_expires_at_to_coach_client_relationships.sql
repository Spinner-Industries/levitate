-- +goose Up

-- expires_at is computed inline in queries as (invited_at + INTERVAL '30 days').
-- GENERATED ALWAYS AS STORED requires an IMMUTABLE expression, but timestamptz + interval
-- is STABLE (timezone-dependent), so we derive it at query time instead.

-- +goose Down

-- no-op
