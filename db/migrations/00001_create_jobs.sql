-- +goose Up
CREATE TABLE jobs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name            text        NOT NULL UNIQUE,
    schedule        text        NOT NULL,
    timeout_seconds integer     NOT NULL DEFAULT 3600 CHECK (timeout_seconds > 0),
    observed_since  timestamptz NOT NULL DEFAULT now(),
    active          boolean     NOT NULL DEFAULT true,
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE jobs;