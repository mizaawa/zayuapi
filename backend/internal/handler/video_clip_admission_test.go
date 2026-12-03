//go:build unit

package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func configureClipCard(key *service.APIKey, platform, model string) {
	lo, hi, price, fallback := 4, 6, 2.5, 0.1
	key.Group.ModelPricing = []service.ChannelModelPricing{{Platform: platform, Models: []string{model}, BillingMode: service.BillingModeVideoPerRequest, PerRequestPrice: &fallback, Intervals: []service.PricingInterval{{TierLabel: "720p", StartSeconds: &lo, EndSeconds: &hi, PerRequestPrice: &price}}}}
	key.Group.VideoPrice720P = &fallback
}

func TestVideoClipGatewayRejectsBeforeReserveOrUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ name, platform, protocol, model, payload string }{
		{"grok", service.PlatformGrok, "", "grok-imagine-video", `"duration":7,"resolution":"720p"`},
		{"custom", service.PlatformCustom, "", "grok-imagine-video", `"duration":7,"resolution_name":"hd"`},
		{"sora", service.PlatformCustom, "sora", "sora-2", `"seconds":"8","size":"1280x720"`},
		{"8yes uses model not UI resolution", service.PlatformCustom, "8yes", "videos-mini-480p", `"duration":5,"resolution":"720p"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &workbenchBillingUpstream{statuses: []int{200}, body: `{"id":"unexpected-task"}`}
			h, ledger, key := newWorkbenchBillingHandler(t, tc.platform, upstream, tc.protocol)
			configureClipCard(key, tc.platform, tc.model)
			c, rec := workbenchBillingContext(key, tc.platform, "")
			ctx := c.Request.Context()
			if tc.platform == service.PlatformCustom {
				ctx = service.WithCompositeRouteDecision(ctx, service.CompositeRouteDecision{Matched: true, GroupID: key.Group.ID, PublicModel: tc.model, TargetPlatform: tc.platform, UpstreamModel: tc.model})
			}
			body := fmt.Sprintf(`{"model":%q,"prompt":"waves",%s}`, tc.model, tc.payload)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(body)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.platform == service.PlatformCustom {
				h.CustomVideoGeneration(c)
			} else {
				h.GrokVideoGeneration(c)
			}
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "invalid_request_error")
			require.Contains(t, rec.Body.String(), "duration")
			require.Zero(t, upstream.calls)
			require.Empty(t, ledger.reservations)
			require.Empty(t, ledger.commands)
			require.Zero(t, ledger.refunded)
		})
	}
}

func TestVideoClipWorkbenchRejectsBeforeTaskCreation(t *testing.T) {
	const model = "MiniMax-Hailuo-2.3"
	upstream := &workbenchBillingUpstream{statuses: []int{200}}
	gw, ledger, key := newWorkbenchBillingHandler(t, service.PlatformCustom, upstream)
	configureClipCard(key, service.PlatformCustom, model)
	key.Group.VideoWorkbenchEnabled = true
	store := &videoHandlerStore{tasks: make(map[string]service.VideoWorkbenchRecord)}
	tasks := service.NewVideoWorkbenchServiceWithSettings(store, &videoHandlerStorage{}, func(context.Context) service.VideoWorkbenchRuntime {
		return service.VideoWorkbenchRuntime{Enabled: true, MaxConcurrent: 1, RetentionMinutes: 10}
	})
	h := NewVideoWorkbenchHandler(tasks, gw)
	h.SetAuthRefresh(func(*gin.Context) error { return nil })
	// Ten seconds is valid for this provider model, but only [4,6]s was priced.
	c, rec := workbenchBillingContext(key, service.PlatformCustom, "")
	body := fmt.Sprintf(`{"model":%q,"prompt":"waves","duration":10,"resolution":"720p","ratio":"16:9"}`, model)
	c.Request = httptest.NewRequest(http.MethodPost, "/workbench/videos", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Submit(c)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "10s")
	require.Empty(t, store.tasks)
	require.Empty(t, ledger.reservations)
	require.Empty(t, ledger.commands)
	require.Zero(t, ledger.refunded)
	require.Zero(t, upstream.calls)
}
