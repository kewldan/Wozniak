-- +goose Up
ALTER TABLE jobs
  ADD COLUMN finish_grace_seconds integer NOT NULL DEFAULT 0
  CHECK (finish_grace_seconds >= 0);

-- +goose Down
ALTER TABLE jobs DROP COLUMN finish_grace_seconds;
