-- NULL keeps existing price cards unrestricted by count, duration and aspect ratio.
ALTER TABLE channel_model_pricing ADD COLUMN IF NOT EXISTS media_limits JSONB;
ALTER TABLE channel_account_stats_model_pricing ADD COLUMN IF NOT EXISTS media_limits JSONB;
