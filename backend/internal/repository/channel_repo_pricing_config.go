package repository

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// ReplacePricingConfig never exposes uncommitted snapshots (including on commit
// failure). The parent lock serializes pricing writers; the child reads and the
// read-back of generated IDs, numeric rounding and timestamps all use the same tx.
func (r *channelRepository) ReplacePricingConfig(ctx context.Context, id int64, config *service.Channel) (before, after *service.Channel, changed bool, err error) {
	err = r.runInTx(ctx, func(tx *sql.Tx) error {
		var err error
		before, err = loadChannelByID(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := checkPricingReferencesTx(ctx, tx, id, config); err != nil {
			return err
		}
		changed, err = writePricingReplacement(ctx, tx, before, config)
		if err != nil {
			return err
		}
		after, err = loadChannelByID(ctx, tx, id, false)
		return err
	})
	if err != nil {
		return nil, nil, false, err
	}
	return before, after, changed, nil
}

func checkPricingReferencesTx(ctx context.Context, tx *sql.Tx, id int64, config *service.Channel) error {
	// Lock in ID order. Check the unique bindings in a separate statement *after*
	// acquiring the group locks; a join in the locking statement could see a stale
	// binding after waiting for another importer to commit (READ COMMITTED).
	groups, err := lockedPlatforms(ctx, tx,
		"SELECT id, platform FROM groups WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id FOR UPDATE", config.GroupIDs)
	if err != nil {
		return fmt.Errorf("lock pricing groups: %w", err)
	}
	accountSet := make(map[int64]struct{})
	for _, rule := range config.AccountStatsPricingRules {
		for _, aid := range rule.AccountIDs {
			accountSet[aid] = struct{}{}
		}
	}
	accounts, err := lockedPlatforms(ctx, tx,
		"SELECT id, platform FROM accounts WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id FOR SHARE", slices.Collect(maps.Keys(accountSet)))
	if err != nil {
		return fmt.Errorf("lock pricing accounts: %w", err)
	}
	occupied, err := groupsInOtherChannels(ctx, tx, id, config.GroupIDs)
	if err != nil {
		return err
	}
	return service.ValidatePricingConfigReferences(config, groups, accounts, occupied)
}

func lockedPlatforms(ctx context.Context, tx *sql.Tx, query string, ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, query, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var platform string
		if err := rows.Scan(&id, &platform); err != nil {
			return nil, err
		}
		result[id] = platform
	}
	return result, rows.Err()
}

func writePricingReplacement(ctx context.Context, tx *sql.Tx, old, c *service.Channel) (bool, error) {
	groupsChanged := !sameIDs(old.GroupIDs, c.GroupIDs)
	cardsChanged := !samePricingCards(old.ModelPricing, c.ModelPricing)
	rulesChanged := !samePricingRules(old.AccountStatsPricingRules, c.AccountStatsPricingRules)
	oldFeatures := make(map[string]any)
	keys := service.PricingConfigFeatureKeys()
	for _, k := range keys {
		if v, ok := old.FeaturesConfig[k]; ok {
			oldFeatures[k] = v
		}
	}
	source := old.BillingModelSource
	if source == "" {
		source = service.BillingModelSourceChannelMapped
	}
	headerChanged := source != c.BillingModelSource || old.RestrictModels != c.RestrictModels ||
		old.ApplyPricingToAccountStats != c.ApplyPricingToAccountStats || !reflect.DeepEqual(oldFeatures, c.FeaturesConfig) ||
		!reflect.DeepEqual(old.ModelMapping, c.ModelMapping)
	if !groupsChanged && !cardsChanged && !rulesChanged && !headerChanged {
		return false, nil
	}
	mapping, err := marshalModelMapping(c.ModelMapping)
	if err != nil {
		return false, err
	}
	features, err := marshalFeaturesConfig(c.FeaturesConfig)
	if err != nil {
		return false, err
	}
	// JSONB subtraction/merge preserves unrelated feature values exactly (including
	// numbers that a Go JSON decode/re-encode could not represent losslessly).
	_, err = tx.ExecContext(ctx,
		`UPDATE channels SET billing_model_source=$2, restrict_models=$3, apply_pricing_to_account_stats=$4,
      model_mapping=$5, features_config=(features_config - $6::text[]) || $7::jsonb, updated_at=clock_timestamp()
   WHERE id=$1`, old.ID, c.BillingModelSource, c.RestrictModels, c.ApplyPricingToAccountStats, mapping, pq.Array(keys), features)
	if err != nil {
		return false, fmt.Errorf("update channel pricing: %w", err)
	}
	if groupsChanged {
		if err := replaceLockedGroupIDs(ctx, tx, old.ID, c.GroupIDs); err != nil {
			if isUniqueViolation(err) {
				return false, service.ErrGroupAlreadyInChannel.WithMetadata(map[string]string{"path": "group_ids"})
			}
			return false, err
		}
	}
	if cardsChanged {
		if _, err := tx.ExecContext(ctx, "DELETE FROM channel_model_pricing WHERE channel_id=$1", old.ID); err != nil {
			return false, err
		}
		if err := insertConfigCards(ctx, tx, false, configCards(old.ID, c.ModelPricing)); err != nil {
			return false, err
		}
	}
	if rulesChanged {
		if err := replaceConfigRules(ctx, tx, old.ID, c.AccountStatsPricingRules); err != nil {
			return false, err
		}
	}
	return true, nil
}

func sameIDs(a, b []int64) bool {
	if slices.Equal(a, b) {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	a = slices.Clone(a)
	b = slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// The portable configuration has no database IDs/timestamps. Keep rule/card
// precedence, and compare supplied intervals in their persisted sort order.
func comparableCard(p service.ChannelModelPricing) service.ChannelModelPricing {
	p.ID, p.ChannelID = 0, 0
	p.CreatedAt, p.UpdatedAt = time.Time{}, time.Time{}
	if p.BillingMode == "" {
		p.BillingMode = service.BillingModeToken
	}
	if len(p.TimeWindows) == 0 {
		p.TimeWindows = nil
	}
	p.Intervals = slices.Clone(p.Intervals)
	if len(p.Intervals) == 0 {
		p.Intervals = nil
	}
	for i := range p.Intervals {
		iv := &p.Intervals[i]
		iv.ID, iv.PricingID = 0, 0
		iv.CreatedAt, iv.UpdatedAt = time.Time{}, time.Time{}
	}
	if p.BillingMode == service.BillingModeVideoPerRequest {
		slices.SortStableFunc(p.Intervals, service.ComparePricingConfigIntervals)
	} else {
		slices.SortStableFunc(p.Intervals, func(a, b service.PricingInterval) int { return cmp.Compare(a.SortOrder, b.SortOrder) })
	}
	return p
}

func samePricingCards(a, b []service.ChannelModelPricing) bool {
	return slices.EqualFunc(a, b, func(x, y service.ChannelModelPricing) bool {
		return reflect.DeepEqual(comparableCard(x), comparableCard(y))
	})
}
func samePricingRules(a, b []service.AccountStatsPricingRule) bool {
	return slices.EqualFunc(a, b, func(x, y service.AccountStatsPricingRule) bool {
		return x.Name == y.Name && sameIDs(x.GroupIDs, y.GroupIDs) && sameIDs(x.AccountIDs, y.AccountIDs) && samePricingCards(x.Pricing, y.Pricing)
	})
}

type configCardRow struct {
	ParentID int64 `json:"parent_id"`
	service.ChannelModelPricing
}

func configCards(parent int64, cards []service.ChannelModelPricing) []configCardRow {
	rows := make([]configCardRow, 0, len(cards))
	for _, p := range cards {
		if p.BillingMode == "" {
			p.BillingMode = service.BillingModeToken
		}
		rows = append(rows, configCardRow{parent, p})
	}
	return rows
}

// Allocate IDs in array order and carry each ID alongside its own input. Neither
// association of intervals nor first-match ordering depends on RETURNING order.
// The only identifiers substituted below are these two fixed sets of table names.
func insertConfigCards(ctx context.Context, tx *sql.Tx, stats bool, cards []configCardRow) error {
	if len(cards) == 0 {
		return nil
	}
	priceTable, intervalTable, parent := "channel_model_pricing", "channel_pricing_intervals", "channel_id"
	if stats {
		priceTable, intervalTable, parent = "channel_account_stats_model_pricing", "channel_account_stats_pricing_intervals", "rule_id"
	}
	data, err := json.Marshal(cards)
	if err != nil {
		return err
	}
	query := fmt.Sprintf(`WITH cards AS MATERIALIZED (
    SELECT nextval(pg_get_serial_sequence('%[1]s','id')) AS id, value AS card
    FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY ORDER BY ordinality
 ), inserted AS (
    INSERT INTO %[1]s (id, %[3]s, platform, models, billing_mode, input_price, output_price, cache_write_price,
       cache_read_price, image_input_price, image_output_price, per_request_price, time_windows, media_limits)
    SELECT cards.id, (cards.card->>'parent_id')::bigint, p.platform, p.models, p.billing_mode, p.input_price, p.output_price,
       p.cache_write_price, p.cache_read_price, p.image_input_price, p.image_output_price, p.per_request_price, COALESCE(p.time_windows,'[]'::jsonb), p.media_limits
    FROM cards CROSS JOIN LATERAL jsonb_populate_record(NULL::%[1]s, cards.card) p RETURNING id
 )
 INSERT INTO %[2]s (pricing_id, min_tokens, max_tokens, tier_label, start_seconds, end_seconds, input_price, output_price, cache_write_price, cache_read_price, per_request_price, sort_order)
 SELECT cards.id, iv.min_tokens, iv.max_tokens, iv.tier_label, iv.start_seconds, iv.end_seconds, iv.input_price, iv.output_price, iv.cache_write_price, iv.cache_read_price, iv.per_request_price, iv.sort_order
 FROM cards JOIN inserted USING (id)
 CROSS JOIN LATERAL jsonb_array_elements(NULLIF(cards.card->'intervals','null'::jsonb)) WITH ORDINALITY AS tier(body,pos)
 CROSS JOIN LATERAL jsonb_populate_record(NULL::%[2]s, tier.body) iv
 ORDER BY cards.id, tier.pos`, priceTable, intervalTable, parent)
	if _, err = tx.ExecContext(ctx, query, data); err != nil {
		return fmt.Errorf("insert %s and intervals: %w", priceTable, err)
	}
	return nil
}

func replaceConfigRules(ctx context.Context, tx *sql.Tx, id int64, rules []service.AccountStatsPricingRule) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM channel_account_stats_pricing_rules WHERE channel_id=$1", id); err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	type ruleRow struct {
		Name     string  `json:"name"`
		Groups   []int64 `json:"group_ids"`
		Accounts []int64 `json:"account_ids"`
		Order    int     `json:"sort_order"`
	}
	input := make([]ruleRow, len(rules))
	for i, r := range rules {
		input[i] = ruleRow{r.Name, r.GroupIDs, r.AccountIDs, i}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `INSERT INTO channel_account_stats_pricing_rules (channel_id,name,group_ids,account_ids,sort_order)
  SELECT $1, r.name, COALESCE(r.group_ids,'{}'), COALESCE(r.account_ids,'{}'), r.sort_order
  FROM jsonb_to_recordset($2::jsonb) AS r(name text,group_ids bigint[],account_ids bigint[],sort_order int)
  RETURNING id,sort_order`, id, raw)
	if err != nil {
		return fmt.Errorf("insert pricing rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var cards []configCardRow
	for rows.Next() {
		var ruleID int64
		var order int
		if err := rows.Scan(&ruleID, &order); err != nil {
			return err
		}
		cards = append(cards, configCards(ruleID, rules[order].Pricing)...)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return insertConfigCards(ctx, tx, true, cards)
}
