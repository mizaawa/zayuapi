package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type announcementCategoryRepoStub struct {
	service.AnnouncementRepository
	result  *service.AnnouncementPinResult
	stats   *service.AnnouncementStats
	filters service.AnnouncementListFilters
	id      int64
}

func (r *announcementCategoryRepoStub) ToggleCategoryPin(_ context.Context, id int64) (*service.AnnouncementPinResult, error) {
	r.id = id
	return r.result, nil
}

func (r *announcementCategoryRepoStub) Stats(context.Context) (*service.AnnouncementStats, error) {
	return r.stats, nil
}

func (r *announcementCategoryRepoStub) List(_ context.Context, params pagination.PaginationParams, filters service.AnnouncementListFilters) ([]service.Announcement, *pagination.PaginationResult, error) {
	r.filters = filters
	return []service.Announcement{}, &pagination.PaginationResult{Page: params.Page, PageSize: params.PageSize}, nil
}

func TestAnnouncementToggleCategoryPinResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousID := int64(7)
	repo := &announcementCategoryRepoStub{result: &service.AnnouncementPinResult{
		Announcement: &service.Announcement{
			ID: 9, Title: "Board pinned", Category: "pricing", IsCategoryPinned: true,
		},
		Scope:                  service.AnnouncementPinScopeCategory,
		Category:               "pricing",
		ReplacedAnnouncementID: &previousID,
	}}
	handler := NewAnnouncementHandler(service.NewAnnouncementService(repo, nil, nil, nil))
	router := gin.New()
	router.POST("/announcements/:id/category-pin", handler.ToggleCategoryPin)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/announcements/9/category-pin", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, int64(9), repo.id)

	var body struct {
		Data struct {
			Announcement struct {
				ID               int64  `json:"id"`
				Category         string `json:"category"`
				IsCategoryPinned bool   `json:"is_category_pinned"`
			} `json:"announcement"`
			Scope                  string `json:"scope"`
			Category               string `json:"category"`
			ReplacedAnnouncementID int64  `json:"replaced_announcement_id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, int64(9), body.Data.Announcement.ID)
	require.Equal(t, "pricing", body.Data.Announcement.Category)
	require.True(t, body.Data.Announcement.IsCategoryPinned)
	require.Equal(t, service.AnnouncementPinScopeCategory, body.Data.Scope)
	require.Equal(t, previousID, body.Data.ReplacedAnnouncementID)
}

func TestAnnouncementStatsResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &announcementCategoryRepoStub{stats: &service.AnnouncementStats{
		Total:          6,
		ByCategory:     map[string]int64{"system": 2, "pricing": 3, "model": 1},
		ByStatus:       map[string]int64{"active": 4, "draft": 2},
		GlobalPinned:   1,
		CategoryPinned: 2,
	}}
	handler := NewAnnouncementHandler(service.NewAnnouncementService(repo, nil, nil, nil))
	router := gin.New()
	router.GET("/announcements/stats", handler.Stats)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/announcements/stats", nil))
	require.Equal(t, http.StatusOK, recorder.Code)

	var body struct {
		Data service.AnnouncementStats `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, int64(6), body.Data.Total)
	require.Equal(t, int64(3), body.Data.ByCategory["pricing"])
	require.Equal(t, int64(2), body.Data.CategoryPinned)
}

func TestAnnouncementListPassesCategoryFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &announcementCategoryRepoStub{}
	handler := NewAnnouncementHandler(service.NewAnnouncementService(repo, nil, nil, nil))
	router := gin.New()
	router.GET("/announcements", handler.List)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/announcements?category=model", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "model", repo.filters.Category)
}
