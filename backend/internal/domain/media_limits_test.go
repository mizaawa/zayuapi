package domain

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMediaLimitsMinimumSeconds(t *testing.T) {
	for _, tc := range []struct {
		name, limits string
		mode         BillingMode
		min          *int
		valid        bool
	}{
		{"legacy", `{"max_seconds":8}`, BillingModeVideo, nil, true},
		{"explicit null", `{"min_seconds":null}`, BillingModeVideo, nil, true},
		{"zero", `{"min_seconds":0}`, BillingModeVideo, new(0), true},
		{"lower only", `{"min_seconds":4}`, BillingModeVideo, new(4), true},
		{"exact duration", `{"min_seconds":5,"max_seconds":5}`, BillingModeVideo, new(5), true},
		{"inverted", `{"min_seconds":6,"max_seconds":5}`, BillingModeVideo, new(6), false},
		{"negative", `{"min_seconds":-1}`, BillingModeVideo, new(-1), false},
		{"per clip uses interval bounds", `{"min_seconds":4}`, BillingModeVideoPerRequest, new(4), false},
		{"per clip unchanged", `{"max_videos":0}`, BillingModeVideoPerRequest, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var limits MediaLimits
			require.NoError(t, json.Unmarshal([]byte(tc.limits), &limits))
			require.Equal(t, tc.min, limits.MinSeconds)
			err := (ModelPricing{BillingMode: tc.mode, MediaLimits: &limits}).ValidateMediaLimits()
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			raw, err := json.Marshal(limits.Clone())
			require.NoError(t, err)
			if tc.min == nil {
				require.NotContains(t, string(raw), `"min_seconds"`)
			} else {
				require.JSONEq(t, tc.limits, string(raw))
			}
		})
	}
}
