package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

// Group pricing is stored as JSONB rather than in either channel interval table.
func TestPricingIntervalDurationJSON(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		ranged       bool
	}{
		{"legacy", "", false},
		{"explicit nulls", `,"start_seconds":null,"end_seconds":null`, false},
		{"closed singleton", `,"start_seconds":5,"end_seconds":5`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var card ModelPricing
			body := `{"billing_mode":"video_per_request","intervals":[{"tier_label":"720p","per_request_price":0` + tc.fields + `}]}`
			if err := json.Unmarshal([]byte(body), &card); err != nil {
				t.Fatal(err)
			}
			iv := card.Clone().Intervals[0]
			if tc.ranged {
				if iv.StartSeconds == nil || iv.EndSeconds == nil || *iv.StartSeconds != 5 || *iv.EndSeconds != 5 {
					t.Fatalf("lost duration bounds: %+v", iv)
				}
			} else if iv.StartSeconds != nil || iv.EndSeconds != nil {
				t.Fatal("legacy tier acquired duration bounds")
			}
			b, err := json.Marshal(iv)
			if err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"start_seconds", "end_seconds"} {
				if strings.Contains(string(b), field) != tc.ranged {
					t.Errorf("unexpected presence of %s in %s", field, b)
				}
			}
		})
	}
}
