package admin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChannelPricingConfigAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &handler.Handlers{Admin: &handler.AdminHandlers{}}
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
		} else {
			c.AbortWithStatus(http.StatusForbidden)
		}
	})
	routes.RegisterAdminRoutes(r.Group("/api/v1"), h, auth, func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() }, nil, nil)
	for _, m := range []string{http.MethodGet, http.MethodPut} {
		for _, tc := range []struct {
			path, auth string
			want       int
		}{
			{"/api/v1/admin/channels/73/pricing-config", "", 401}, {"/api/v1/admin/channels/73/pricing-config", "Bearer ordinary-user", 403}, {"/api/v1/channels/73/pricing-config", "", 404},
		} {
			req := httptest.NewRequest(m, tc.path, nil)
			req.Header.Set("Authorization", tc.auth)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.want, w.Code, "%s %s", m, tc.path)
		}
	}
}
