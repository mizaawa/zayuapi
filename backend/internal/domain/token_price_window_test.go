package domain

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestTokenPriceWindowBoundaries(t *testing.T) {
	base, override, free := 1., 2., 0.
	card := ModelPricing{BillingMode: BillingModeTokenPeak, InputPrice: &base, OutputPrice: &base, ImageInputPrice: &base,
		TimeWindows: []TokenPriceWindow{{Start: "23:30", End: "02:15", InputPrice: &override, ImageInputPrice: &free}, {Start: "02:15", End: "04:00", InputPrice: &free}}}
	if err := card.ValidateTimeWindows(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		utc          string
		input, image float64
	}{{"15:29", 1, 1}, {"15:30", 2, 0}, {"16:00", 2, 0}, {"18:14", 2, 0}, {"18:15", 0, 1}, {"20:00", 1, 1}} {
		at, err := time.Parse(time.RFC3339, "2026-11-25T"+tc.utc+":00Z")
		if err != nil {
			t.Fatal(err)
		}
		got := card.AtTime(at)
		if got.BillingMode != BillingModeToken || *got.InputPrice != tc.input || *got.ImageInputPrice != tc.image || *got.OutputPrice != base {
			t.Fatalf("%s: %+v", tc.utc, got)
		}
	}
	if len(card.TimeWindows) != 2 || card.BillingMode != BillingModeTokenPeak || *card.InputPrice != base {
		t.Fatal("cached card mutated")
	}
}
func TestTokenPriceWindowRejectsInvalidConfig(t *testing.T) {
	price, invalid := 1., math.Inf(1)
	good := TokenPriceWindow{Start: "23:00", End: "02:00", InputPrice: &price}
	for _, w := range []TokenPriceWindow{{Start: "01:59", End: "14:00", InputPrice: &price}, {Start: "24:00", End: "04:00", InputPrice: &price}, {Start: "9:30", End: "10:00", InputPrice: &price}, {Start: "09:60", End: "10:00", InputPrice: &price}, {Start: "09:00", End: "09:00", InputPrice: &price}, {Start: "06:00", End: "07:00"}, {Start: "06:00", End: "07:00", InputPrice: &invalid}} {
		p := ModelPricing{BillingMode: BillingModeTokenPeak, InputPrice: &price, OutputPrice: &price, TimeWindows: []TokenPriceWindow{good, w}}
		if p.ValidateTimeWindows() == nil {
			t.Errorf("accepted %+v", w)
		}
	}
	p := ModelPricing{BillingMode: BillingModeTokenPeak, InputPrice: &price}
	if p.ValidateTimeWindows() == nil {
		t.Fatal("missing fallback")
	}
	p.BillingMode = BillingModeToken
	p.TimeWindows = []TokenPriceWindow{good}
	if p.ValidateTimeWindows() == nil {
		t.Fatal("ignored schedule in non-scheduled mode")
	}
}

func TestWeekdayClockIntersectionEveryMinute(t *testing.T) {
	base, free, other := 5., 0., 2.
	p := ModelPricing{BillingMode: BillingModeTokenPeak, InputPrice: &base, OutputPrice: &base,
		TimeWindows: []TokenPriceWindow{
			{Start: "23:30", End: "02:15", Weekdays: []int{7, 1, 5}, InputPrice: &free},
			{Start: "23:30", End: "02:15", Weekdays: []int{2}, InputPrice: &other},
			{Start: "02:15", End: "02:16", Weekdays: []int{7}, InputPrice: &other},
		}}
	if err := p.ValidateTimeWindows(); err != nil {
		t.Fatal(err)
	}
	// UTC Sunday 16:00 is Shanghai Monday 00:00, not Sunday evening.
	start := time.Date(2026, 11, 29, 16, 0, 0, 0, time.UTC)
	for m := 0; m < 7*1440; m++ {
		day, minute := m/1440+1, m%1440
		want := base
		night := minute < 135 || minute >= 1410
		switch {
		case night && (day == 1 || day == 5 || day == 7):
			want = free
		case night && day == 2, day == 7 && minute == 135:
			want = other
		}
		got := p.AtTime(start.Add(time.Duration(m) * time.Minute))
		if *got.InputPrice != want || *got.OutputPrice != base {
			t.Fatalf("weekday %d minute %d: got %+v, want %v", day, minute, got, want)
		}
	}
	cp := p.Clone()
	cp.TimeWindows[0].Weekdays[0] = 2
	if p.TimeWindows[0].Weekdays[0] != 7 {
		t.Fatal("snapshot mutated original schedule")
	}
	if err := cp.ValidateTimeWindows(); err == nil {
		t.Fatal("overlapping weekdays accepted")
	}
}

func TestWeekdayJSONCompatibility(t *testing.T) {
	base := 1.
	for _, tc := range []struct {
		field string
		valid bool
	}{
		{"", true}, {`,"weekdays":[7,1]`, true}, {`,"weekdays":[1,2,3,4,5,6,7]`, true},
		{`,"weekdays":null`, false}, {`,"weekdays":[]`, false}, {`,"weekdays":[0]`, false}, {`,"weekdays":[8]`, false},
		{`,"weekdays":[1,1]`, false}, {`,"weekdays":[null]`, false}, {`,"weekdays":[1.5]`, false}, {`,"weekdays":"1,7"`, false},
	} {
		var w TokenPriceWindow
		err := json.Unmarshal([]byte(`{"start":"00:00","end":"23:59","input_price":0`+tc.field+`}`), &w)
		if err == nil {
			err = (ModelPricing{BillingMode: BillingModeTokenPeak, InputPrice: &base, OutputPrice: &base, TimeWindows: []TokenPriceWindow{w}}).ValidateTimeWindows()
		}
		if (err == nil) != tc.valid {
			t.Errorf("%q: err=%v", tc.field, err)
		}
	}
}
