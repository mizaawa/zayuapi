-- Per-clip videos may use a media: reservation ID. Keep their refund receipts
-- after usage-log cleanup just as for per-second videos (migration 213).
CREATE OR REPLACE FUNCTION maintain_usage_counters() RETURNS TRIGGER AS $$
DECLARE
    already_counted BOOLEAN;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NOT OLD.counters_recorded THEN
            RETURN NEW;
        END IF;
        PERFORM accumulate_usage_counters(OLD, -1);
    ELSE
        -- Reuse the durable billing identity after the detailed log is deleted.
        SELECT counters_recorded INTO already_counted FROM usage_billing_dedup
        WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id FOR UPDATE;
        IF FOUND THEN
            UPDATE usage_billing_dedup SET counters_recorded = TRUE
            WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id AND NOT counters_recorded;
        ELSE
            SELECT counters_recorded INTO already_counted FROM usage_billing_dedup_archive
            WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id FOR UPDATE;
            IF FOUND THEN
                UPDATE usage_billing_dedup_archive SET counters_recorded = TRUE
                WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id AND NOT counters_recorded;
            END IF;
        END IF;
        IF already_counted THEN
            UPDATE usage_logs SET counters_recorded = FALSE WHERE id = NEW.id;
            RETURN NEW;
        END IF;
    END IF;
    PERFORM accumulate_usage_counters(NEW, 1);
    IF (NEW.billing_mode IN ('video', 'video_per_request') OR NEW.request_id LIKE 'video:%') AND NEW.request_id <> '' THEN
        IF NEW.actual_cost > 0 THEN
            INSERT INTO usage_counter_refunds (request_id, api_key_id, user_id, group_id, account_id,
                bucket_date, actual_cost, account_cost, billable_tokens)
            VALUES (NEW.request_id, NEW.api_key_id, NEW.user_id, COALESCE(NEW.group_id, 0), NEW.account_id,
                NEW.created_at::date, NEW.actual_cost,
                COALESCE(NEW.account_stats_cost, 0) * COALESCE(NEW.account_rate_multiplier, 1),
                NEW.input_tokens::bigint + NEW.output_tokens + NEW.cache_creation_tokens + NEW.cache_read_tokens)
            ON CONFLICT (request_id, api_key_id) DO UPDATE SET
                user_id = EXCLUDED.user_id, group_id = EXCLUDED.group_id,
                account_id = EXCLUDED.account_id, bucket_date = EXCLUDED.bucket_date,
                actual_cost = EXCLUDED.actual_cost, account_cost = EXCLUDED.account_cost,
                billable_tokens = EXCLUDED.billable_tokens;
        ELSE
            DELETE FROM usage_counter_refunds WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
