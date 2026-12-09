BEGIN;

CREATE SCHEMA IF NOT EXISTS blog_analytics;

CREATE TABLE IF NOT EXISTS blog_analytics.totals (
    subject text PRIMARY KEY,
    count bigint NOT NULL CHECK (count >= 0)
);

CREATE TABLE IF NOT EXISTS blog_analytics.daily (
    day date NOT NULL,
    subject text NOT NULL,
    count bigint NOT NULL CHECK (count >= 0),
    PRIMARY KEY (day, subject)
);

CREATE TABLE IF NOT EXISTS blog_analytics.play_events (
    lease_digest bytea PRIMARY KEY CHECK (octet_length(lease_digest) = 32),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX IF NOT EXISTS play_events_recorded_at_idx ON blog_analytics.play_events (recorded_at);

COMMIT;
