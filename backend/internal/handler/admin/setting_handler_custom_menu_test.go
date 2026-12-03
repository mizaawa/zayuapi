//go:build unit

package admin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRetiredMenuIsNotWritableOrReturned(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{})
	rec := doUpdateSettings(t, h, map[string]any{"custom_menu_items": []any{}, "custom_menu_force_new_tab": true}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "custom_menu_")
	require.NotContains(t, repo.values, "custom_menu_items")
	require.NotContains(t, repo.values, "custom_menu_force_new_tab")
}
