//go:build unit

package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeRechargeChannelsTrimsAndDropsFullyEmptyRows(t *testing.T) {
	channels, err := NormalizeRechargeChannels([]RechargeChannel{
		{Name: "  Channel A  ", URL: "  https://pay.example.com/a  ", Description: "  fast  "},
		{},
		{Name: "   ", URL: " ", Description: ""},
	})
	require.NoError(t, err)
	require.Equal(t, []RechargeChannel{{
		Name:        "Channel A",
		URL:         "https://pay.example.com/a",
		Description: "fast",
	}}, channels)
}

func TestNormalizeRechargeChannelsRejectsInvalidRows(t *testing.T) {
	cases := []struct {
		name     string
		channels []RechargeChannel
		contains string
	}{
		{name: "missing name", channels: []RechargeChannel{{URL: "https://pay.example.com"}}, contains: "name is required"},
		{name: "missing url", channels: []RechargeChannel{{Name: "A", Description: "desc"}}, contains: "URL is required"},
		{name: "javascript scheme", channels: []RechargeChannel{{Name: "A", URL: "javascript:alert(1)"}}, contains: "absolute http(s) URL"},
		{name: "relative url", channels: []RechargeChannel{{Name: "A", URL: "/pay"}}, contains: "absolute http(s) URL"},
		{name: "control character", channels: []RechargeChannel{{Name: "A", URL: "https://pay.example.com\n/x"}}, contains: "absolute http(s) URL"},
		{name: "long name", channels: []RechargeChannel{{Name: strings.Repeat("名", rechargeEntryNameMaxRunes+1), URL: "https://pay.example.com"}}, contains: "name is too long"},
		{name: "long description", channels: []RechargeChannel{{Name: "A", URL: "https://pay.example.com", Description: strings.Repeat("长", rechargeEntryDescriptionMaxRunes+1)}}, contains: "description is too long"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeRechargeChannels(tc.channels)
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.contains)
		})
	}
}

func TestNormalizeRechargeChannelsEnforcesLimit(t *testing.T) {
	channels := make([]RechargeChannel, 0, RechargeEntryMaxChannels+1)
	for i := 0; i <= RechargeEntryMaxChannels; i++ {
		channels = append(channels, RechargeChannel{Name: "A", URL: "https://pay.example.com"})
	}
	_, err := NormalizeRechargeChannels(channels)
	require.Error(t, err)
	require.Contains(t, err.Error(), "at most")
}

func TestMarshalAndParseRechargeChannels(t *testing.T) {
	raw, err := MarshalRechargeChannels([]RechargeChannel{{Name: "A", URL: "https://pay.example.com", Description: ""}})
	require.NoError(t, err)
	require.JSONEq(t, `[{"name":"A","url":"https://pay.example.com"}]`, raw)

	parsed := ParseRechargeChannels(raw)
	require.Equal(t, []RechargeChannel{{Name: "A", URL: "https://pay.example.com"}}, parsed)
	require.Equal(t, []RechargeChannel{}, ParseRechargeChannels("not-json"))
	require.Equal(t, []RechargeChannel{}, ParseRechargeChannels(""))
	require.Equal(t, []RechargeChannel{}, ParseRechargeChannels("null"))
}
