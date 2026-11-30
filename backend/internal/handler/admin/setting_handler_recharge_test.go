//go:build unit

package admin

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUpdateSettingsRechargeEntryPersistsAndPreservesOmitted(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	values := map[string]any{
		"recharge_entry_enabled":      true,
		"recharge_entry_announcement": "  **Pay safely**  ",
		"recharge_entry_channels": []map[string]any{
			{"name": "  Channel A  ", "url": "  https://pay.example.com/a  ", "description": "  fast  "},
			{},
			{"name": "Channel B", "url": "https://pay.example.org", "icon": "  https://cdn.example.com/b.png  "},
		},
	}
	rec := doUpdateSettings(t, h, values, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "true", repo.values[service.SettingKeyRechargeEntryEnabled])
	require.Equal(t, "**Pay safely**", repo.values[service.SettingKeyRechargeEntryAnnouncement])
	require.JSONEq(t, `[
		{"name":"Channel A","url":"https://pay.example.com/a","description":"fast"},
		{"name":"Channel B","url":"https://pay.example.org","icon":"https://cdn.example.com/b.png"}
	]`, repo.values[service.SettingKeyRechargeEntryChannels])
	require.Contains(t, rec.Body.String(), `"recharge_entry_enabled":true`)
	require.Contains(t, rec.Body.String(), `"recharge_entry_announcement":"**Pay safely**"`)
	require.Contains(t, rec.Body.String(), `"icon":"https://cdn.example.com/b.png"`)

	// A partial payload that omits the recharge fields must not clear them.
	rec = doUpdateSettings(t, h, map[string]any{"disable_redeem_code_creation_limit": true}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "true", repo.values[service.SettingKeyRechargeEntryEnabled])
	require.Equal(t, "**Pay safely**", repo.values[service.SettingKeyRechargeEntryAnnouncement])
	require.Contains(t, repo.values[service.SettingKeyRechargeEntryChannels], "Channel A")

	// An explicit empty list clears the channels.
	rec = doUpdateSettings(t, h, map[string]any{"recharge_entry_channels": []map[string]any{}}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "[]", repo.values[service.SettingKeyRechargeEntryChannels])
}

func TestUpdateSettingsRechargeEntryValidation(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	for _, values := range []map[string]any{
		{"recharge_entry_channels": []map[string]any{{"name": "", "url": "https://pay.example.com"}}},
		{"recharge_entry_channels": []map[string]any{{"name": "A", "url": ""}}},
		{"recharge_entry_channels": []map[string]any{{"name": "A", "url": "javascript:alert(1)"}}},
		{"recharge_entry_channels": []map[string]any{{"name": "A", "url": "https://pay.example.com\n/x"}}},
		{"recharge_entry_channels": []map[string]any{{"name": "A", "url": "https://pay.example.com", "icon": "javascript:alert(1)"}}},
		{"recharge_entry_channels": []map[string]any{{"name": "A", "url": "https://pay.example.com", "icon": "data:text/html;base64,PGgxPmhpPC9oMT4="}}},
	} {
		rec := doUpdateSettings(t, h, values, nil)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		require.NotContains(t, repo.values, service.SettingKeyRechargeEntryChannels)
	}
}
