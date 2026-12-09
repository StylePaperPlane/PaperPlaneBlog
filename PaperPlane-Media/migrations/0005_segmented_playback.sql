-- Coordinated breaking cutover. Legacy assets remain unavailable until the
-- offline converter has populated and verified their PPM2 manifest.
DELETE FROM media.playback_sessions;
DROP TABLE media.playback_sessions;
ALTER TABLE media.assets RENAME COLUMN cipher_sha256 TO manifest_sha256;
ALTER TABLE media.assets DROP COLUMN plaintext_size, DROP COLUMN chunk_size,
    DROP COLUMN chunk_count, DROP COLUMN nonce_prefix;
ALTER TABLE media.assets ADD COLUMN manifest JSONB;
ALTER TABLE media.tracks ADD COLUMN authorization_epoch BIGINT NOT NULL DEFAULT 1;

CREATE TABLE media.risk_devices (
    device BYTEA PRIMARY KEY CHECK (octet_length(device)=32),
    audio_tokens DOUBLE PRECISION NOT NULL DEFAULT 60 CHECK(audio_tokens>=0 AND audio_tokens<=60),
    budget_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    verified_at TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    cooldown_until TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    blocked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE media.playback_sessions (
    session_id UUID PRIMARY KEY,
    session_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(session_hash)=32),
    device BYTEA NOT NULL REFERENCES media.risk_devices(device),
    fingerprint_hash BYTEA NOT NULL,
    ip_hash BYTEA NOT NULL,
    public_jwk JSONB NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX playback_device_created ON media.playback_sessions(device,created_at);
CREATE INDEX playback_ip_created ON media.playback_sessions(ip_hash,created_at);
CREATE TABLE media.playback_leases (
    lease_id UUID PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES media.playback_sessions ON DELETE CASCADE,
    device BYTEA NOT NULL REFERENCES media.risk_devices,
    asset_id UUID NOT NULL REFERENCES media.assets ON DELETE CASCADE,
    authorization_epoch BIGINT NOT NULL,
    anchor_ms BIGINT NOT NULL CHECK(anchor_ms>=0),
    anchor_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX one_active_lease ON media.playback_leases(device) WHERE NOT revoked;
CREATE TABLE media.segment_grants (
    device BYTEA NOT NULL REFERENCES media.risk_devices,
    asset_id UUID NOT NULL REFERENCES media.assets ON DELETE CASCADE,
    asset_version UUID NOT NULL,
    segment_index INTEGER NOT NULL,
    PRIMARY KEY(device,asset_id,asset_version,segment_index)
);
CREATE TABLE media.risk_events (
    event_id BIGSERIAL PRIMARY KEY,
    device BYTEA NOT NULL REFERENCES media.risk_devices,
    session_id UUID,
    asset_id UUID,
    action TEXT NOT NULL,
    reason TEXT NOT NULL,
    violation BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX risk_device_time ON media.risk_events(device,created_at);
CREATE INDEX risk_session_time ON media.risk_events(session_id,created_at);
CREATE INDEX risk_retention ON media.risk_events(created_at);
CREATE TABLE media.playback_challenges (
    challenge_id UUID PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES media.playback_sessions ON DELETE CASCADE,
    device BYTEA NOT NULL REFERENCES media.risk_devices,
    consumed BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()+interval '5 minutes',
    UNIQUE(session_id)
);
