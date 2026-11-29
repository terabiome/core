-- +goose Up
-- The log is an append-only journal: consumer_event_id identifies the event
-- but is deliberately not unique. Redelivery adds rows; readers fold them
-- idempotently through dispatch_events.
ALTER TABLE dispatch_event_logs
    ADD COLUMN IF NOT EXISTS consumer_event_id UUID;

UPDATE dispatch_event_logs
    SET consumer_event_id = gen_random_uuid()
    WHERE consumer_event_id IS NULL;

ALTER TABLE dispatch_event_logs
    ALTER COLUMN consumer_event_id SET NOT NULL;

ALTER TABLE dispatch_event_logs
    ADD COLUMN IF NOT EXISTS event_version SMALLINT NOT NULL DEFAULT 1;

CREATE INDEX IF NOT EXISTS idx_event_logs_consumer_event_id
    ON dispatch_event_logs(consumer_event_id, id);

CREATE INDEX IF NOT EXISTS idx_event_logs_dispatch_generated_at
    ON dispatch_event_logs(dispatch_uuid, generated_at);

CREATE OR REPLACE VIEW dispatch_events AS
SELECT DISTINCT ON (consumer_event_id) *
FROM dispatch_event_logs
ORDER BY consumer_event_id, id;

-- +goose Down
DROP VIEW IF EXISTS dispatch_events;
DROP INDEX IF EXISTS idx_event_logs_dispatch_generated_at;
DROP INDEX IF EXISTS idx_event_logs_consumer_event_id;
ALTER TABLE dispatch_event_logs DROP COLUMN IF EXISTS event_version;
ALTER TABLE dispatch_event_logs DROP COLUMN IF EXISTS consumer_event_id;
