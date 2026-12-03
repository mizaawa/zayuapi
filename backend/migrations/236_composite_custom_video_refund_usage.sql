-- ensureCustomDefaultGroup persists (and repairs) custom-default as composite.
-- Match the billed account, not the group's editable name or current membership.
-- Do not exclude soft-deleted rows: they still identify the historical bill.
CREATE OR REPLACE FUNCTION custom_video_wallet_route(usr bigint, key_id bigint, acct bigint, grp bigint)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM api_keys WHERE id=key_id AND user_id=usr AND purpose='')
       AND EXISTS (SELECT 1 FROM groups g WHERE g.id=grp AND
           (g.platform='custom' OR (g.platform='composite' AND EXISTS
               (SELECT 1 FROM accounts a WHERE a.id=acct AND a.platform='custom'))));
$$;

-- Same exact charge/reversal and reservation/event proofs as 235. Only the
-- route discriminator changes, both here and when recording retention receipts.
CREATE OR REPLACE FUNCTION custom_video_full_refund(req text, key_id bigint, usr bigint, acct bigint, grp bigint)
RETURNS boolean LANGUAGE plpgsql STABLE AS $$
DECLARE
    refund_key text;
BEGIN
    IF NOT custom_video_wallet_route(usr, key_id, acct, grp) THEN RETURN FALSE; END IF;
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
            CROSS JOIN LATERAL (SELECT CASE WHEN jsonb_typeof(r.quote #> '{quote,command,BalanceCost}')='number'
                THEN round((r.quote #>> '{quote,command,BalanceCost}')::numeric, 8) END AS amount) wallet
            WHERE r.id=req AND r.api_key_id=key_id AND r.user_id=usr AND r.account_id=acct AND r.group_id=grp
              AND r.state='refunded' AND r.workbench_kind='' AND r.final_quote IS NULL
              AND r.quote #>> '{quote,command,RequestID}'=r.id
              AND r.quote #> '{quote,command,SubscriptionCost}'='0'::jsonb AND wallet.amount>0
              AND ((jsonb_typeof(r.quote #> '{quote,usage,VideoCount}')='number' AND r.quote #> '{quote,usage,VideoCount}'>'0'::jsonb)
                   OR r.quote #>> '{quote,usage,BillingMode}' IN ('video','video_per_request'))
              AND ((paid.stage='prepaid' AND credit.stage='refunded' AND credit.amount=paid.amount AND paid.amount=wallet.amount)
                   OR (r.updated_at < (SELECT applied_at FROM schema_migrations WHERE filename='216_media_payment_lifecycle.sql')
                       AND NOT EXISTS (SELECT 1 FROM media_billing_events e WHERE e.reservation_id=r.id)))
        );
    END IF;
    RETURN FALSE;
END $$;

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
        AND custom_video_wallet_route(NEW.user_id, NEW.api_key_id, NEW.account_id, NEW.group_id);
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

-- Seed retention receipts from the counted detail BEFORE it can be pruned.
-- Do not change amounts on any bill here, including unrefunded/successful ones.
INSERT INTO usage_counter_refunds AS f (request_id,api_key_id,user_id,group_id,account_id,bucket_date,
    actual_cost,account_cost,billable_tokens,wallet_video_total_cost)
SELECT l.request_id,l.api_key_id,l.user_id,l.group_id,l.account_id,l.created_at::date,l.actual_cost,
    COALESCE(l.account_stats_cost,l.total_cost)*COALESCE(l.account_rate_multiplier,1),
    l.input_tokens::bigint+l.output_tokens+l.cache_creation_tokens+l.cache_read_tokens,l.total_cost
FROM usage_logs l JOIN groups g ON g.id=l.group_id AND g.platform='composite'
WHERE l.counters_recorded AND l.actual_cost>0 AND l.billing_type=0
  AND (l.video_count>0 OR l.billing_mode IN ('video','video_per_request'))
  AND (l.request_id LIKE 'media:%' OR l.request_id LIKE 'video:%')
  AND custom_video_wallet_route(l.user_id,l.api_key_id,l.account_id,l.group_id)
ON CONFLICT (request_id,api_key_id) DO UPDATE SET wallet_video_total_cost=EXCLUDED.wallet_video_total_cost,
    account_cost=EXCLUDED.account_cost
WHERE f.wallet_video_total_cost IS NULL AND f.user_id=EXCLUDED.user_id AND f.group_id=EXCLUDED.group_id
  AND f.account_id=EXCLUDED.account_id AND f.actual_cost=EXCLUDED.actual_cost;

-- Zero only proven full refunds missed by 235. The existing BEFORE/AFTER log
-- triggers normalize all financial fields and adjust the original day/lifetime.
WITH candidates(req,api_key_id) AS (
    SELECT 'video:' || substr(request_id,14),api_key_id FROM usage_billing_dedup WHERE request_id LIKE 'video-refund:%'
    UNION ALL SELECT 'video:' || substr(request_id,14),api_key_id FROM usage_billing_dedup_archive WHERE request_id LIKE 'video-refund:%'
    UNION ALL SELECT id,api_key_id FROM media_billing_reservations WHERE state='refunded' AND workbench_kind=''
)
UPDATE usage_logs l SET actual_cost=0 FROM candidates c, groups g
WHERE l.request_id=c.req AND l.api_key_id=c.api_key_id AND g.id=l.group_id AND g.platform='composite'
  AND l.billing_type=0 AND (l.video_count>0 OR l.billing_mode IN ('video','video_per_request'))
  AND (l.actual_cost<>0 OR l.total_cost<>0 OR l.account_stats_cost IS DISTINCT FROM 0
       OR l.input_cost<>0 OR l.output_cost<>0 OR l.image_input_cost<>0 OR l.image_output_cost<>0
       OR l.cache_creation_cost<>0 OR l.cache_read_cost<>0)
  AND custom_video_full_refund(l.request_id,l.api_key_id,l.user_id,l.account_id,l.group_id);

-- With no counted detail, only reverse the retained per-request contribution.
-- A legacy video: receipt without a wallet/price snapshot is not sufficient.
SELECT reverse_missing_usage_counters(f.request_id,f.api_key_id)
FROM usage_counter_refunds f JOIN groups g ON g.id=f.group_id AND g.platform='composite'
WHERE (f.wallet_video_total_cost IS NOT NULL OR f.request_id LIKE 'media:%')
  AND NOT EXISTS (SELECT 1 FROM usage_logs l WHERE l.request_id=f.request_id AND l.api_key_id=f.api_key_id AND l.counters_recorded)
  AND custom_video_full_refund(f.request_id,f.api_key_id,f.user_id,f.account_id,f.group_id);
