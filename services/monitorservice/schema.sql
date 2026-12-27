CREATE TABLE IF NOT EXISTS alerts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    detail text NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS alerts_open ON alerts (name) WHERE ended_at IS NULL;
