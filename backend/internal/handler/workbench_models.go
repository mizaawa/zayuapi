package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GatewayHandler) workbenchModels(c *gin.Context, group *service.Group, platform, kind string) {
	var models []string
	if kind == "video" {
		models = h.gatewayService.GetWorkbenchVideoAccountModels(c.Request.Context(), group, platform)
	} else {
		// Accounts, not the shared /v1/models cache, define the image catalogue:
		// a scheduling switch must take effect on the next panel refresh.
		models = h.gatewayService.GetWorkbenchImageAccountModels(c.Request.Context(), group, platform)
	}
	if len(models) == 0 {
		models = defaultModelIDsForPlatform(platform)
	}
	priced := h.gatewayService.GetWorkbenchPricedModels(c.Request.Context(), group, platform, kind)
	models = mergeModelIDs(models, priced)
	if kind == "video" && group.ModelsListConfig.Enabled && len(group.ModelsListConfig.Models) == 0 {
		models = nil
	} else if group.CustomModelsListEnabled() {
		models = filterModelsByCustomList(models, defaultModelIDsForPlatform(platform), group.ModelsListConfig.Models)
	}
	// A channel with restrict_models offers only priced models, like /v1/models.
	models = h.gatewayService.ModelListRestriction(c.Request.Context(), &group.ID, group).Filter(models)
	declarations := make(map[string]struct{}, len(priced))
	for _, model := range priced {
		declarations[model] = struct{}{}
	}
	items := make([]gin.H, 0, len(models))
	created := time.Now().Unix()
	for _, model := range models {
		// A pattern is a mapping rule, not a model anyone can request.
		if strings.ContainsAny(model, "*?") {
			continue
		}
		if kind == "video" && !h.gatewayService.WorkbenchGroupAllowsVideoModel(c.Request.Context(), group, model) {
			continue
		}
		item := gin.H{"id": model, "object": "model", "owned_by": platform, "created": created}
		if kind == "video" {
			if cap := h.gatewayService.WorkbenchMediaCapabilities(c.Request.Context(), group, model); cap != nil {
				item["media_capabilities"] = cap
			}
		}
		_, declared := declarations[model]
		if declared || (kind == "video" && service.GroupHasWorkbenchModelPricing(group, platform, kind)) {
			item["media_type"] = kind
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": items})
}
