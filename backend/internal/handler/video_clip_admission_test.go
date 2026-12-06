//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	for _, tc := range []struct{ name, platform, protocol, model, payload, message string }{
		{"grok", service.PlatformGrok, "", "grok-imagine-video", `"duration":7,"resolution":"720p"`, "duration"},
		{"custom", service.PlatformCustom, "", "grok-imagine-video", `"duration":7,"resolution_name":"hd"`, "duration"},
		{"sora", service.PlatformCustom, "sora", "sora-2", `"seconds":"8","size":"1280x720"`, "duration"},
		{"8yes uses model not UI resolution", service.PlatformCustom, "8yes", "videos-mini-480p", `"duration":5,"resolution":"720p"`, "allowed: 720p"},
		{"Sora conflicting aliases", service.PlatformCustom, "sora", "relay-video", `"duration":4,"resolution":"480p","resolution_name":"720p"`, "conflicting video resolutions"},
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
			require.Contains(t, rec.Body.String(), tc.message)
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

func TestVideoClipWorkbenchPersistsAndSettlesAdaptedDimensions(t *testing.T) {
	const model = "videos-mini-720p"
	gw, ledger, key := newWorkbenchBillingHandler(t, service.PlatformCustom, &workbenchBillingUpstream{}, "8yes")
	configureClipCard(key, service.PlatformCustom, model)
	key.Group.VideoWorkbenchEnabled = true
	ledger.applied = make(chan service.UsageBillingCommand, 2)
	store := &videoHandlerStore{tasks: make(map[string]service.VideoWorkbenchRecord)}
	tasks := service.NewVideoWorkbenchServiceWithSettings(store, &videoHandlerStorage{files: make(map[string][]byte)}, func(context.Context) service.VideoWorkbenchRuntime {
		return service.VideoWorkbenchRuntime{Enabled: true, MaxConcurrent: 1, RetentionMinutes: 10}
	})
	h := NewVideoWorkbenchHandler(tasks, gw)
	h.SetAuthRefresh(func(*gin.Context) error { return nil })
	// Keep the provider at creation until the task and its original reservation have been inspected.
	deliver := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.execute = func(c *gin.Context, operation string) {
		switch operation {
		case "create":
			select {
			case <-deliver:
			case <-ctx.Done():
				c.Status(http.StatusServiceUnavailable)
				return
			}
			c.JSON(http.StatusOK, gin.H{"id": "provider-id", "status": "completed", "duration": 12, "resolution": "1080p"})
		case "content":
			c.Data(http.StatusOK, "video/mp4", []byte("delivered video"))
		}
	}
	c, rec := workbenchBillingContext(key, service.PlatformCustom, "")
	c.Request = httptest.NewRequest(http.MethodPost, "/workbench/videos", strings.NewReader(`{"model":"videos-mini-720p","prompt":"waves","duration":6,"resolution":"480p","ratio":"16:9"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	h.Submit(c)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	var accepted service.VideoWorkbenchTask
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &accepted))
	require.Equal(t, "720p", accepted.Workbench.Resolution)
	require.Equal(t, 6, accepted.Workbench.Duration)
	task, err := store.Get(ctx, accepted.ID)
	require.NoError(t, err)
	require.Equal(t, accepted.Workbench, task.Workbench)
	r := ledger.reservations[task.BillingID]
	require.NotNil(t, r)
	require.True(t, r.VideoClipQuoteLocked)
	require.Equal(t, task.ID, r.WorkbenchTaskID)
	require.Equal(t, 1, r.Quote.Usage.VideoCount)
	require.Equal(t, "720p", *r.Quote.Usage.VideoResolution)
	require.Equal(t, 6, *r.Quote.Usage.VideoDurationSeconds)
	require.Equal(t, 2.5, r.Quote.Usage.TotalCost)
	require.Empty(t, ledger.commands, "do not settle before delivery")
	close(deliver)
	select {
	case cmd := <-ledger.applied:
		require.Equal(t, r.ID, cmd.RequestID)
		require.Equal(t, 5.0, cmd.BalanceCost, "one clip at 2.5, group multiplier two")
	case <-time.After(5 * time.Second):
		t.Fatal("video was not settled on local delivery")
	}
	task, err = store.Get(ctx, accepted.ID)
	require.NoError(t, err)
	require.Equal(t, "completed", task.Status)
	require.NotNil(t, r.VideoOutcome)
	require.Equal(t, r.Quote.Command.BalanceCost, r.VideoOutcome.Command.BalanceCost)
	require.Equal(t, r.Quote.Usage.VideoDurationSeconds, r.VideoOutcome.Usage.VideoDurationSeconds)
	require.Equal(t, r.Quote.Usage.VideoResolution, r.VideoOutcome.Usage.VideoResolution)
	require.Len(t, ledger.commands, 1)
}

func TestGrokVideoCreationIsNotReplayedAfterUpstreamError(t *testing.T) {
	const model = "grok-imagine-video"
	upstream := &workbenchBillingUpstream{statuses: []int{503, 200}}
	h, ledger, key := newWorkbenchBillingHandler(t, service.PlatformGrok, upstream)
	configureClipCard(key, service.PlatformGrok, model)
	c, w := workbenchBillingContext(key, service.PlatformGrok, "")
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"grok-imagine-video","prompt":"waves","resolution":"720p","duration":5}`)).WithContext(c.Request.Context())
	c.Request.Header.Set("Content-Type", "application/json")
	h.GrokVideoGeneration(c)
	require.GreaterOrEqual(t, w.Code, 400, w.Body.String())
	require.Equal(t, 1, upstream.calls)
	require.Empty(t, ledger.commands)
	require.Equal(t, 1, ledger.refunded)
}

func TestSeedanceMissingIDRetainsAcceptedHoldButRefundsConfirmedFailure(t *testing.T) {
	for _, tc := range []struct {
		state   string
		refunds int
	}{{"queued", 0}, {"failed", 1}} {
		t.Run(tc.state, func(t *testing.T) {
			upstream := &workbenchBillingUpstream{statuses: []int{200}, body: `{"status":"` + tc.state + `"}`}
			h, ledger, key := newWorkbenchBillingHandler(t, service.PlatformCustom, upstream)
			const model = "seedance-720p"
			configureClipCard(key, service.PlatformCustom, model)
			c, w := workbenchBillingContext(key, service.PlatformCustom, "")
			ctx := service.WithCompositeRouteDecision(c.Request.Context(), service.CompositeRouteDecision{Matched: true, GroupID: key.Group.ID, PublicModel: model, TargetPlatform: service.PlatformCustom, UpstreamModel: model})
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", strings.NewReader(`{"model":"seedance-720p","content":[{"type":"text","text":"waves"}],"resolution":"720p","duration":5}`)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			h.SeedanceTasks(c)
			require.Equal(t, 502, w.Code, w.Body.String())
			require.Equal(t, 1, upstream.calls)
			require.Equal(t, tc.refunds, ledger.refunded)
			require.Len(t, ledger.reservations, 1-tc.refunds)
			require.Empty(t, ledger.commands)
		})
	}
}
