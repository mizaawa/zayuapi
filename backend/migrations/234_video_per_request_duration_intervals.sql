-- Existing rows keep NULL/NULL (all durations). Mode and per-resolution overlap
-- are validated on the whole price card before either set of children is written.
ALTER TABLE channel_pricing_intervals
    ADD COLUMN start_seconds INTEGER,
    ADD COLUMN end_seconds INTEGER,
    ADD CONSTRAINT channel_pricing_duration_bounds CHECK (
        (start_seconds IS NULL AND end_seconds IS NULL) OR
        (start_seconds IS NOT NULL AND end_seconds IS NOT NULL AND
         start_seconds > 0 AND end_seconds >= start_seconds)
    );

ALTER TABLE channel_account_stats_pricing_intervals
    ADD COLUMN start_seconds INTEGER,
    ADD COLUMN end_seconds INTEGER,
    ADD CONSTRAINT account_stats_pricing_duration_bounds CHECK (
        (start_seconds IS NULL AND end_seconds IS NULL) OR
        (start_seconds IS NOT NULL AND end_seconds IS NOT NULL AND
         start_seconds > 0 AND end_seconds >= start_seconds)
    );
