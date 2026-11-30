package service

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const subscriptionPlansAvailabilityTTL = 30 * time.Second

// subscriptionPlansAvailabilityGeneration is bumped whenever plan CRUD changes
// the list, so every PaymentService drops its cached answer on the next read.
var subscriptionPlansAvailabilityGeneration atomic.Uint64

// InvalidateSubscriptionPlansAvailability forces the subscription-plan menu
// flag to be recomputed and wakes open payment-access long-polls.
func InvalidateSubscriptionPlansAvailability() {
	subscriptionPlansAvailabilityGeneration.Add(1)
	PaymentAccessChanged()
}

type PaymentAccess struct {
	Enabled          bool `json:"enabled"`
	Allowed          bool `json:"allowed"`
	ExclusiveEnabled bool `json:"exclusive_enabled"`
	// SubscriptionPlansAvailable tells the sidebar whether the administrator has
	// configured any subscription plan. When no plan exists the subscription-plan
	// tab has nothing to sell; transient read failures fail open so a database
	// hiccup never hides a working page.
	SubscriptionPlansAvailable bool `json:"subscription_plans_available"`
	// BalanceRechargeAvailable tells the sidebar whether the administrator still
	// sells balance top-ups. The purchase page carries both the top-up tab and the
	// subscription tab, so either offering keeps the entry reachable. Hiding the
	// whole entry when no plan exists locked exclusive-recharge users out of the
	// top-up page.
	BalanceRechargeAvailable bool `json:"balance_recharge_available"`
}

// ErrPaymentAccessDenied deliberately has no feature-specific public details.
// HTTP handlers render it exactly like an unknown route.
var ErrPaymentAccessDenied = infraerrors.NotFound("NOT_FOUND", "not found")

// GetPaymentAccess reads the current grant and settings without an auth cache.
// Revoking a grant must apply to already-issued sessions and resume tokens.
func (s *PaymentService) GetPaymentAccess(ctx context.Context, userID int64) (*PaymentAccess, error) {
	if s.configService == nil || s.configService.settingRepo == nil {
		return nil, fmt.Errorf("payment configuration is unavailable")
	}
	values, err := s.configService.settingRepo.GetMultiple(ctx, []string{
		SettingPaymentEnabled,
		SettingPaymentExclusiveEnabled,
		SettingBalancePayDisabled,
	})
	if err != nil {
		return nil, fmt.Errorf("get payment access settings: %w", err)
	}
	access := &PaymentAccess{
		Enabled:                    values[SettingPaymentEnabled] == "true",
		ExclusiveEnabled:           values[SettingPaymentExclusiveEnabled] == "true",
		SubscriptionPlansAvailable: s.subscriptionPlansAvailable(ctx),
		BalanceRechargeAvailable:   values[SettingBalancePayDisabled] != "true",
	}
	access.Allowed = !access.ExclusiveEnabled
	if !access.ExclusiveEnabled {
		return access, nil
	}
	if userID <= 0 {
		return &PaymentAccess{SubscriptionPlansAvailable: access.SubscriptionPlansAvailable}, nil
	}
	if s.entClient == nil {
		return nil, fmt.Errorf("payment user repository is unavailable")
	}
	user, err := s.entClient.User.Get(ctx, userID)
	if err != nil {
		if dbent.IsNotFound(err) {
			return &PaymentAccess{SubscriptionPlansAvailable: access.SubscriptionPlansAvailable}, nil
		}
		return nil, err
	}
	access.Allowed = user.Status == StatusActive && user.ExclusiveRechargeEnabled
	if !access.Allowed {
		// A refused probe keeps the same shape as an unknown resource; the
		// offering flags are only useful once the caller is allowed in.
		return &PaymentAccess{SubscriptionPlansAvailable: access.SubscriptionPlansAvailable}, nil
	}
	return access, nil
}

// subscriptionPlansAvailable counts the plans an administrator configured.
// The lookup is intentionally fail-open: hiding the user's subscription entry
// because of a transient database error would look like a product regression.
//
// The payment-access long-poll re-reads this value every few seconds, so the
// count is cached briefly; an administrator changing the plan list sees the
// menu update on the next cache expiry without a per-tick table scan.
func (s *PaymentService) subscriptionPlansAvailable(ctx context.Context) bool {
	if s == nil || s.entClient == nil {
		return true
	}
	now := time.Now()
	generation := subscriptionPlansAvailabilityGeneration.Load()
	s.plansAvailabilityMu.Lock()
	if now.Before(s.plansAvailabilityExpires) && s.plansAvailabilityGeneration == generation {
		value := s.plansAvailabilityValue
		s.plansAvailabilityMu.Unlock()
		return value
	}
	s.plansAvailabilityMu.Unlock()

	count, err := s.entClient.SubscriptionPlan.Query().Count(ctx)
	if err != nil {
		return true
	}
	available := count > 0
	s.plansAvailabilityMu.Lock()
	s.plansAvailabilityValue = available
	s.plansAvailabilityGeneration = generation
	s.plansAvailabilityExpires = now.Add(subscriptionPlansAvailabilityTTL)
	s.plansAvailabilityMu.Unlock()
	return available
}

func (s *PaymentService) RequirePaymentAccess(ctx context.Context, userID int64) error {
	access, err := s.GetPaymentAccess(ctx, userID)
	if err != nil {
		return err
	}
	if !access.Allowed {
		return ErrPaymentAccessDenied
	}
	return nil
}
