package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageUnrestrictedIncludesWeeklyWindowStart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)

	weeklyWindowStart := time.Date(2026, time.July, 13, 0, 30, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	c.Set(string(middleware.ContextKeySubscription), &service.UserSubscription{
		WeeklyWindowStart: &weeklyWindowStart,
	})

	handler := &GatewayHandler{}
	handler.usageUnrestricted(
		c,
		context.Background(),
		&service.APIKey{Group: &service.Group{
			Name:             "Weekly plan",
			SubscriptionType: service.SubscriptionTypeSubscription,
		}},
		middleware.AuthSubject{},
		nil,
		nil,
		nil,
	)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Subscription struct {
			WeeklyWindowStart *time.Time `json:"weekly_window_start"`
		} `json:"subscription"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.NotNil(t, response.Subscription.WeeklyWindowStart)
	require.True(t, weeklyWindowStart.Equal(*response.Subscription.WeeklyWindowStart))
}

type keyUsageRepo struct {
	userUsageRepoCapture
}

func (*keyUsageRepo) GetAPIKeyDashboardStats(context.Context, int64) (*usagestats.UserDashboardStats, error) {
	return &usagestats.UserDashboardStats{}, nil
}

func TestGatewayUsageModelStatsExcludeAccountCost(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		mode  string
		quota float64
	}{
		{"quota_limited", 1},
		{"unrestricted", 0},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			repo := &keyUsageRepo{}
			repo.modelStats = []usagestats.ModelStat{{
				Model: "test-model", Requests: 3, TotalTokens: 100, Cost: 0.75, ActualCost: 0.5, AccountCost: 0.125,
			}}
			h := &GatewayHandler{usageService: service.NewUsageService(repo, nil, nil, nil)}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{
				ID: 3, UserID: 42, Quota: tc.quota, Group: &service.Group{SubscriptionType: service.SubscriptionTypeSubscription},
			})
			h.Usage(c)

			require.Equal(t, http.StatusOK, rec.Code)
			var payload struct {
				Mode  string           `json:"mode"`
				Stats []map[string]any `json:"model_stats"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
			require.Equal(t, tc.mode, payload.Mode)
			require.Len(t, payload.Stats, 1)
			stat := payload.Stats[0]
			require.NotContains(t, stat, "account_cost")
			require.Equal(t, "test-model", stat["model"])
			require.Equal(t, 100.0, stat["total_tokens"])
			require.Equal(t, 0.75, stat["cost"])
			require.Equal(t, 0.5, stat["actual_cost"])
		})
	}
}
