-- +goose Up
-- When the remembered problem began; NULL for rows of older versions.
ALTER TABLE job_notification_state ADD COLUMN problem_since timestamptz;

ALTER TABLE telegram_outbox
  ADD COLUMN since timestamptz,
  ADD COLUMN run_id uuid,
  ADD COLUMN exit_code smallint,
  -- Attempts that certainly did not reach Telegram; they only set the pause.
  ADD COLUMN unsent_attempts integer NOT NULL DEFAULT 0,
  -- Attempts with an unknown outcome; repeats may duplicate the message.
  ADD COLUMN unconfirmed_attempts integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE telegram_outbox
  DROP COLUMN unconfirmed_attempts,
  DROP COLUMN unsent_attempts,
  DROP COLUMN exit_code,
  DROP COLUMN run_id,
  DROP COLUMN since;
ALTER TABLE job_notification_state DROP COLUMN problem_since;
