BEGIN;
CREATE TABLE otel_checkpoints (
    collector_id uuid NOT NULL REFERENCES collectors(id) ON DELETE CASCADE,
    series_key bytea NOT NULL,
    last_value bigint NOT NULL,
    last_timestamp timestamptz NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(collector_id, series_key)
);
COMMIT;
