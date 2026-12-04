package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// Start is inclusive, End exclusive. An earlier end wraps over midnight.
type TokenPriceWindow struct {
	Weekdays         PriceWeekdays `json:"weekdays,omitzero"`
	Start            string        `json:"start"`
	End              string        `json:"end"`
	InputPrice       *float64      `json:"input_price"`
	OutputPrice      *float64      `json:"output_price"`
	CacheWritePrice  *float64      `json:"cache_write_price"`
	CacheReadPrice   *float64      `json:"cache_read_price"`
	ImageInputPrice  *float64      `json:"image_input_price"`
	ImageOutputPrice *float64      `json:"image_output_price"`
}

// PriceWeekdays uses ISO weekdays (Monday=1, Sunday=7). Only an omitted
// field means daily, for schedules written before weekday pricing existed.
type PriceWeekdays []int

func (days *PriceWeekdays) UnmarshalJSON(data []byte) error {
	var values []int
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	if values == nil {
		return fmt.Errorf("weekdays must be an array, not null")
	}
	*days = values
	return nil
}

func (days PriceWeekdays) mask() uint8 {
	if days == nil {
		return 0x7f
	}
	if len(days) > 7 {
		return 0
	}
	var mask uint8
	for _, day := range days {
		if day < 1 || day > 7 {
			return 0
		}
		bit := uint8(1 << (day - 1))
		if mask&bit != 0 {
			return 0
		}
		mask |= bit
	}
	return mask
}

// TokenWindowSchedule checks Shanghai weekday AND clock time for both the
// editor API and configuration import. Stop on the first conflicting window.
type TokenWindowSchedule [1440]uint8

func (s *TokenWindowSchedule) Add(w TokenPriceWindow) (string, error) {
	a, ok := clockMinute(w.Start)
	if !ok {
		return "start", fmt.Errorf("expected HH:MM")
	}
	b, ok := clockMinute(w.End)
	if !ok || a == b {
		return "end", fmt.Errorf("expected a distinct HH:MM endpoint")
	}
	days := w.Weekdays.mask()
	if days == 0 {
		return "weekdays", fmt.Errorf("weekdays must contain distinct integers from 1 to 7")
	}
	for m := a; m != b; m = (m + 1) % len(s) {
		if s[m]&days != 0 {
			return "start", fmt.Errorf("time window overlaps another window on the same weekday")
		}
		s[m] |= days
	}
	return "", nil
}

func clockMinute(clock string) (int, bool) {
	if len(clock) != 5 {
		return 0, false
	}
	t, err := time.Parse("15:04", clock)
	return t.Hour()*60 + t.Minute(), err == nil
}

func (p ModelPricing) ValidateTimeWindows() error {
	if p.BillingMode != BillingModeTokenPeak {
		if len(p.TimeWindows) > 0 {
			return fmt.Errorf("time windows require token_peak billing")
		}
		return nil
	}
	if len(p.Intervals) > 0 {
		return fmt.Errorf("time windows cannot be combined with context tiers")
	}
	// Require both directions on the fallback card, including explicit zero for free usage.
	if p.InputPrice == nil || p.OutputPrice == nil {
		return fmt.Errorf("fallback input and output token prices are required")
	}
	var schedule TokenWindowSchedule
	for i, w := range p.TimeWindows {
		if field, err := schedule.Add(w); err != nil {
			return fmt.Errorf("time window %d.%s: %w", i+1, field, err)
		}
		hasPrice := false
		for _, price := range []*float64{w.InputPrice, w.OutputPrice, w.CacheReadPrice, w.CacheWritePrice, w.ImageInputPrice, w.ImageOutputPrice} {
			if price == nil {
				continue
			}
			if math.IsNaN(*price) || math.IsInf(*price, 0) || *price < 0 || *price > 1000 {
				return fmt.Errorf("invalid price in time window %d", i+1)
			}
			hasPrice = true
		}
		if !hasPrice {
			return fmt.Errorf("time window %d needs a token price", i+1)
		}
	}
	return nil
}

var shanghaiPricingZone = func() *time.Location {
	if zone, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return zone
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}()

// AtTime projects a read-only schedule onto a normal token card before any billing-mode dispatch.
// Never modify the cached configuration or allow a missing override to replace an explicit zero.
func (p *ModelPricing) AtTime(at time.Time) *ModelPricing {
	if p == nil || p.BillingMode != BillingModeTokenPeak {
		return p
	}
	card := *p
	card.BillingMode = BillingModeToken
	card.TimeWindows = nil
	local := at.In(shanghaiPricingZone)
	now := local.Format("15:04")
	// Go numbers Sunday as zero; bit zero here represents Monday.
	dayBit := uint8(1 << ((int(local.Weekday()) + 6) % 7))
	for _, w := range p.TimeWindows {
		inWindow := (w.Start < w.End && now >= w.Start && now < w.End) ||
			(w.Start > w.End && (now >= w.Start || now < w.End))
		if !inWindow || w.Weekdays.mask()&dayBit == 0 {
			continue
		}
		if w.InputPrice != nil {
			card.InputPrice = w.InputPrice
		}
		if w.OutputPrice != nil {
			card.OutputPrice = w.OutputPrice
		}
		if w.CacheReadPrice != nil {
			card.CacheReadPrice = w.CacheReadPrice
		}
		if w.CacheWritePrice != nil {
			card.CacheWritePrice = w.CacheWritePrice
		}
		if w.ImageInputPrice != nil {
			card.ImageInputPrice = w.ImageInputPrice
		}
		if w.ImageOutputPrice != nil {
			card.ImageOutputPrice = w.ImageOutputPrice
		}
		break
	}
	return &card
}
