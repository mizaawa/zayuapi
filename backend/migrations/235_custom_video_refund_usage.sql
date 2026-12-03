-- Net financial statistics, not a wallet migration. Never infer refunds from a
-- failed poll, a zero actual_cost, a model name or an upstream task ID alone.
CREATE OR REPLACE FUNCTION custom_video_wallet_owner(usr bigint, key_id bigint, grp bigint)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM groups WHERE id = grp AND platform = 'custom')
       AND EXISTS (SELECT 1 FROM api_keys WHERE id = key_id AND user_id = usr AND purpose = '');
$$;

CREATE OR REPLACE FUNCTION custom_video_full_refund(req text, key_id bigint, usr bigint, acct bigint, grp bigint)
RETURNS boolean LANGUAGE plpgsql STABLE AS $$
DECLARE
    refund_key text;
BEGIN
    IF NOT custom_video_wallet_owner(usr, key_id, grp) THEN RETURN FALSE; END IF;
    IF starts_with(req, 'video:') THEN
        refund_key := 'video-refund:' || substr(req, 7);
        -- The two keys may have been archived independently. The reversal
        -- fingerprint commits to the exact original command (including cost).
        RETURN EXISTS (
            SELECT 1 FROM (
                SELECT request_fingerprint FROM usage_billing_dedup WHERE request_id=req AND api_key_id=key_id
                UNION ALL SELECT request_fingerprint FROM usage_billing_dedup_archive WHERE request_id=req AND api_key_id=key_id
            ) charge JOIN (
                SELECT request_fingerprint FROM usage_billing_dedup WHERE request_id=refund_key AND api_key_id=key_id
                UNION ALL SELECT request_fingerprint FROM usage_billing_dedup_archive WHERE request_id=refund_key AND api_key_id=key_id
            ) refund ON refund.request_fingerprint = encode(sha256(convert_to(
                'reverse|' || req || '|' || charge.request_fingerprint, 'UTF8')), 'hex')
        );
    ELSIF starts_with(req, 'media:') THEN
        RETURN EXISTS (
            SELECT 1 FROM media_billing_reservations r
            LEFT JOIN media_billing_events paid ON paid.reservation_id=r.id AND paid.ordinal=2
            LEFT JOIN media_billing_events credit ON credit.reservation_id=r.id AND credit.ordinal=3
            WHERE r.id=req AND r.api_key_id=key_id AND r.user_id=usr AND r.account_id=acct AND r.group_id=grp
              AND r.state='refunded' AND r.workbench_kind='' AND r.final_quote IS NULL
              AND r.quote #>> '{quote,command,RequestID}' = r.id
              AND r.quote #> '{quote,command,SubscriptionCost}' = '0'::jsonb
              AND jsonb_typeof(r.quote #> '{quote,command,BalanceCost}') = 'number'
              AND r.quote #> '{quote,command,BalanceCost}' > '0'::jsonb
              AND ((credit.stage='refunded' AND credit.amount=paid.amount AND paid.stage='prepaid'
                    AND to_jsonb(paid.amount)=r.quote #> '{quote,command,BalanceCost}')
                -- Before 216 the committed terminal reservation and original
                -- wallet quote were the only receipt. Never accept a missing
                -- event from an event-era refund, or a partial event pair.
                OR (NOT EXISTS (SELECT 1 FROM media_billing_events e WHERE e.reservation_id=r.id)
                    AND r.updated_at < (SELECT applied_at FROM schema_migrations WHERE filename='216_media_payment_lifecycle.sql')))
        );
    END IF;
    RETURN FALSE;
END $$;

CREATE OR REPLACE FUNCTION net_refunded_video_usage() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='INSERT' THEN
        -- Use the same row lock as Reverse/refundMedia before testing proof.
        -- The separate SELECT below takes a fresh READ COMMITTED snapshot.
        IF starts_with(NEW.request_id, 'video:') THEN
            PERFORM 1 FROM usage_billing_dedup WHERE request_id=NEW.request_id AND api_key_id=NEW.api_key_id FOR UPDATE;
            IF NOT FOUND THEN
                PERFORM 1 FROM usage_billing_dedup_archive WHERE request_id=NEW.request_id AND api_key_id=NEW.api_key_id FOR UPDATE;
            END IF;
        ELSE
            PERFORM 1 FROM media_billing_reservations WHERE id=NEW.request_id FOR UPDATE;
        END IF;
    END IF;
    IF custom_video_full_refund(NEW.request_id, NEW.api_key_id, NEW.user_id, NEW.account_id, NEW.group_id) THEN
        NEW.actual_cost := 0; NEW.total_cost := 0; NEW.account_stats_cost := 0;
        NEW.input_cost := 0; NEW.output_cost := 0;
        NEW.image_input_cost := 0; NEW.image_output_cost := 0;
        NEW.cache_creation_cost := 0; NEW.cache_read_cost := 0;
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS usage_net_refunded_video ON usage_logs;
CREATE TRIGGER usage_net_refunded_video BEFORE INSERT OR UPDATE OF
    actual_cost, total_cost, account_stats_cost, input_cost, output_cost,
    image_input_cost, image_output_cost, cache_creation_cost, cache_read_cost ON usage_logs
FOR EACH ROW WHEN (NEW.billing_type=0 AND (NEW.video_count>0 OR NEW.billing_mode IN ('video','video_per_request'))
    AND (NEW.request_id LIKE 'video:%' OR NEW.request_id LIKE 'media:%')) EXECUTE FUNCTION net_refunded_video_usage();

-- Keep exact amounts for retention, including the NULL upstream-price fallback.
ALTER TABLE usage_counter_refunds ADD COLUMN IF NOT EXISTS wallet_video_total_cost numeric(30,10);

CREATE OR REPLACE FUNCTION maintain_usage_counters() RETURNS TRIGGER AS $$
DECLARE
    already_counted BOOLEAN;
    wallet_video BOOLEAN;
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
    wallet_video := NEW.billing_type = 0 AND (NEW.video_count > 0 OR NEW.billing_mode IN ('video', 'video_per_request'))
        AND (NEW.request_id LIKE 'video:%' OR NEW.request_id LIKE 'media:%')
        AND custom_video_wallet_owner(NEW.user_id, NEW.api_key_id, NEW.group_id);
    IF (wallet_video OR NEW.billing_mode IN ('video', 'video_per_request') OR NEW.request_id LIKE 'video:%') AND NEW.request_id <> '' THEN
        IF NEW.actual_cost > 0 THEN
            INSERT INTO usage_counter_refunds (request_id, api_key_id, user_id, group_id, account_id,
                bucket_date, actual_cost, account_cost, billable_tokens, wallet_video_total_cost)
            VALUES (NEW.request_id, NEW.api_key_id, NEW.user_id, COALESCE(NEW.group_id, 0), NEW.account_id,
                NEW.created_at::date, NEW.actual_cost,
                COALESCE(NEW.account_stats_cost, CASE WHEN wallet_video THEN NEW.total_cost ELSE 0 END) * COALESCE(NEW.account_rate_multiplier, 1),
                NEW.input_tokens::bigint + NEW.output_tokens + NEW.cache_creation_tokens + NEW.cache_read_tokens,
                CASE WHEN wallet_video THEN NEW.total_cost END)
            ON CONFLICT (request_id, api_key_id) DO UPDATE SET
                user_id = EXCLUDED.user_id, group_id = EXCLUDED.group_id,
                account_id = EXCLUDED.account_id, bucket_date = EXCLUDED.bucket_date,
                actual_cost = EXCLUDED.actual_cost, account_cost = EXCLUDED.account_cost,
                billable_tokens = EXCLUDED.billable_tokens, wallet_video_total_cost = EXCLUDED.wallet_video_total_cost;
        ELSE
            DELETE FROM usage_counter_refunds WHERE request_id = NEW.request_id AND api_key_id = NEW.api_key_id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION reverse_missing_usage_counters(request_key TEXT, key_id BIGINT) RETURNS VOID AS $$
DECLARE
    receipt usage_counter_refunds;
BEGIN
    SELECT * INTO receipt FROM usage_counter_refunds WHERE request_id = request_key AND api_key_id = key_id;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    -- Match the lifetime -> day -> receipt lock order used by log updates.
    PERFORM 1 FROM usage_counters
    WHERE user_id = receipt.user_id AND api_key_id = receipt.api_key_id
        AND group_id = receipt.group_id AND account_id = receipt.account_id
        AND bucket_date IN (DATE '0001-01-01', receipt.bucket_date)
    ORDER BY bucket_date FOR UPDATE;
    DELETE FROM usage_counter_refunds WHERE request_id = request_key AND api_key_id = key_id RETURNING * INTO receipt;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    UPDATE usage_counters SET
        total_cost = total_cost - COALESCE(receipt.wallet_video_total_cost, 0),
        actual_cost = actual_cost - receipt.actual_cost,
        account_cost = account_cost - receipt.account_cost,
        billable_cost = billable_cost - receipt.actual_cost,
        billable_requests = billable_requests - 1,
        billable_tokens = billable_tokens - receipt.billable_tokens
    WHERE user_id = receipt.user_id AND api_key_id = receipt.api_key_id
        AND group_id = receipt.group_id AND account_id = receipt.account_id
        AND bucket_date IN (DATE '0001-01-01', receipt.bucket_date);
END;
$$ LANGUAGE plpgsql;

-- Populate the extended receipt only from the original counted detail. An
-- uncounted replay or a current price is not evidence of the historical price.
UPDATE usage_counter_refunds f SET wallet_video_total_cost=l.total_cost,
    account_cost=COALESCE(l.account_stats_cost, l.total_cost) * COALESCE(l.account_rate_multiplier, 1)
FROM usage_logs l WHERE l.request_id=f.request_id AND l.api_key_id=f.api_key_id
    AND l.counters_recorded AND l.user_id=f.user_id AND l.account_id=f.account_id AND l.group_id=f.group_id
    AND l.actual_cost=f.actual_cost AND l.billing_type=0 AND f.wallet_video_total_cost IS NULL
    AND (l.video_count>0 OR l.billing_mode IN ('video','video_per_request'))
    AND (l.request_id LIKE 'video:%' OR l.request_id LIKE 'media:%')
    AND custom_video_wallet_owner(l.user_id, l.api_key_id, l.group_id);

-- Drive the repair from actual refund identities; the log index is on
-- (request_id,api_key_id). No balance, quota or payment event is replayed.
WITH candidates AS (
    SELECT 'video:' || substr(request_id, 14) AS req, api_key_id FROM usage_billing_dedup WHERE request_id LIKE 'video-refund:%'
    UNION ALL SELECT 'video:' || substr(request_id, 14), api_key_id FROM usage_billing_dedup_archive WHERE request_id LIKE 'video-refund:%'
    UNION ALL SELECT id,api_key_id FROM media_billing_reservations WHERE state='refunded' AND workbench_kind=''
)
UPDATE usage_logs l SET actual_cost=0 FROM candidates c
WHERE l.request_id=c.req AND l.api_key_id=c.api_key_id AND l.billing_type=0
    AND (l.video_count>0 OR l.billing_mode IN ('video','video_per_request'))
    AND (l.actual_cost<>0 OR l.total_cost<>0 OR l.account_stats_cost IS DISTINCT FROM 0
         OR l.input_cost<>0 OR l.output_cost<>0 OR l.image_input_cost<>0 OR l.image_output_cost<>0
         OR l.cache_creation_cost<>0 OR l.cache_read_cost<>0)
    AND custom_video_full_refund(l.request_id, l.api_key_id, l.user_id, l.account_id, l.group_id);

-- If the counted row was retained away, consume its receipt exactly once.
-- Old receipts lacking the price base cannot be reconstructed from a bucket.
SELECT reverse_missing_usage_counters(f.request_id, f.api_key_id) FROM usage_counter_refunds f
WHERE (f.wallet_video_total_cost IS NOT NULL OR f.request_id LIKE 'media:%')
    AND NOT EXISTS (SELECT 1 FROM usage_logs l WHERE l.request_id=f.request_id AND l.api_key_id=f.api_key_id AND l.counters_recorded)
    AND custom_video_full_refund(f.request_id, f.api_key_id, f.user_id, f.account_id, f.group_id);
