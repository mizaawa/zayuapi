-- Follow-up to the immutable 235 migration. Wallets and payment events store
-- numeric(20,8); never use a float epsilon or accept a partial refund.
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

-- RefundMedia holds the reservation lock. Pin any surviving detail against
-- concurrent retention; its normal UPDATE trigger will do the accounting.
-- Otherwise the exact receipt is the only remaining contribution to subtract.
CREATE OR REPLACE FUNCTION reverse_purged_media_video_usage(req text, key_id bigint) RETURNS boolean
LANGUAGE plpgsql AS $$
BEGIN
    IF NOT starts_with(req, 'media:') OR NOT EXISTS (
        SELECT 1 FROM usage_counter_refunds f WHERE f.request_id=req AND f.api_key_id=key_id
            AND custom_video_full_refund(req, key_id, f.user_id, f.account_id, f.group_id)
    ) THEN RETURN FALSE; END IF;
    PERFORM 1 FROM usage_logs WHERE request_id=req AND api_key_id=key_id FOR UPDATE;
    IF FOUND THEN RETURN FALSE; END IF;
    PERFORM reverse_missing_usage_counters(req, key_id);
    RETURN TRUE;
END $$;

-- Revisit previously missed full media refunds at the ledger's precision.
-- This fires the existing per-detail/counter triggers; no wallet write.
UPDATE usage_logs l SET actual_cost=0 FROM media_billing_reservations r
WHERE r.state='refunded' AND r.workbench_kind='' AND l.request_id=r.id AND l.api_key_id=r.api_key_id
  AND l.billing_type=0 AND (l.video_count>0 OR l.billing_mode IN ('video','video_per_request'))
  AND (l.actual_cost<>0 OR l.total_cost<>0 OR l.account_stats_cost IS DISTINCT FROM 0
       OR l.input_cost<>0 OR l.output_cost<>0 OR l.image_input_cost<>0 OR l.image_output_cost<>0
       OR l.cache_creation_cost<>0 OR l.cache_read_cost<>0)
  AND custom_video_full_refund(r.id, r.api_key_id, l.user_id, l.account_id, l.group_id);

SELECT reverse_purged_media_video_usage(r.id, r.api_key_id)
FROM media_billing_reservations r JOIN usage_counter_refunds f ON f.request_id=r.id AND f.api_key_id=r.api_key_id
WHERE r.state='refunded' AND r.workbench_kind='';
