-- Preserve balances and permit a larger burst without changing the refill rate.
ALTER TABLE media.risk_devices
    DROP CONSTRAINT risk_devices_audio_tokens_check,
    ALTER COLUMN audio_tokens SET DEFAULT 120,
    ADD CONSTRAINT risk_devices_audio_tokens_check CHECK (audio_tokens >= 0 AND audio_tokens <= 120);
