//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestRetiredMenuCannotReachBootstrapOrFramePolicy(t *testing.T) {
	ctx := context.Background()
	const retiredOrigin = "https://retired.example"
	repo := &settingPublicRepoStub{values: map[string]string{
		"custom_menu_items":         `[{"label":"Legacy","url":"https://retired.example"}]`,
		"custom_menu_force_new_tab": "true",
	}}
	svc := NewSettingService(repo, &config.Config{})
	boot, err := svc.GetPublicSettingsForInjection(ctx)
	require.NoError(t, err)
	raw, err := json.Marshal(boot)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "custom_menu_")
	require.NotContains(t, string(raw), retiredOrigin)
	origins, err := svc.GetFrameSrcOrigins(ctx)
	require.NoError(t, err)
	require.NotContains(t, origins, retiredOrigin)
}
