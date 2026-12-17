-- +goose Up
CREATE TABLE hosts (
  name             text PRIMARY KEY
                     CHECK (name ~ '^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$'),
  state            text NOT NULL DEFAULT 'unknown'
                     CHECK (state IN ('unknown', 'online', 'agent_down', 'unreachable')),
  state_since      timestamptz NOT NULL,
  last_checked_at  timestamptz,
  last_seen_at     timestamptz,
  agent_version    text CHECK (char_length(agent_version) <= 64),
  agent_started_at timestamptz,
  last_error       text CHECK (char_length(last_error) <= 200),
  removed_at       timestamptz
);

-- +goose Down
DROP TABLE hosts;
