ALTER TABLE media.risk_devices ADD COLUMN restriction_reason TEXT NOT NULL DEFAULT 'none';
ALTER TABLE media.risk_events ADD COLUMN resolution TEXT NOT NULL DEFAULT '';
