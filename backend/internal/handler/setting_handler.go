package handler

import (
	"html"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// SettingHandler 公开设置处理器（无需认证）
type SettingHandler struct {
	settingService           *service.SettingService
	notificationEmailService *service.NotificationEmailService
	version                  string
}

// NewSettingHandler 创建公开设置处理器
func NewSettingHandler(settingService *service.SettingService, version string) *SettingHandler {
	return &SettingHandler{
		settingService: settingService,
		version:        version,
	}
}

// SetNotificationEmailService attaches the public notification email service without
// changing the constructor signature used by existing tests.
func (h *SettingHandler) SetNotificationEmailService(notificationEmailService *service.NotificationEmailService) {
	h.notificationEmailService = notificationEmailService
}

// GetPublicSettings 获取公开设置
// GET /api/v1/settings/public
func (h *SettingHandler) GetPublicSettings(c *gin.Context) {
	// Public settings are consumed by the unauthenticated shell, but a global
	// wildcard CORS policy must not make this configuration endpoint readable by
	// arbitrary origins. Keep explicitly configured origins intact.
	if c.Writer.Header().Get("Access-Control-Allow-Origin") == "*" {
		c.Writer.Header().Del("Access-Control-Allow-Origin")
		c.Writer.Header().Del("Access-Control-Allow-Credentials")
	}
	// Public settings include feature flags that can change at runtime. Do not
	// let a browser, CDN, or shared proxy retain stale runtime configuration.
	c.Header("Cache-Control", "no-store")
	settings, err := h.settingService.GetPublicSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.PublicSettings{
		RegistrationEnabled:              settings.RegistrationEnabled,
		RegistrationAnnouncementEnabled:  settings.RegistrationAnnouncementEnabled,
		RegistrationAnnouncementContent:  settings.RegistrationAnnouncementContent,
		EmailVerifyEnabled:               settings.EmailVerifyEnabled,
		ForceEmailOnThirdPartySignup:     settings.ForceEmailOnThirdPartySignup,
		RegistrationEmailSuffixWhitelist: settings.RegistrationEmailSuffixWhitelist,
		PromoCodeEnabled:                 settings.PromoCodeEnabled,
		PasswordResetEnabled:             settings.PasswordResetEnabled,
		InvitationCodeEnabled:            settings.InvitationCodeEnabled,
		TotpEnabled:                      settings.TotpEnabled,
		PasskeyEnabled:                   settings.PasskeyEnabled,
		LoginAgreementEnabled:            settings.LoginAgreementEnabled,
		LoginAgreementMode:               settings.LoginAgreementMode,
		LoginAgreementUpdatedAt:          settings.LoginAgreementUpdatedAt,
		LoginAgreementRevision:           settings.LoginAgreementRevision,
		LoginAgreementDocuments:          publicLoginAgreementDocumentsToDTO(settings.LoginAgreementDocuments),
		TurnstileEnabled:                 settings.TurnstileEnabled,
		TurnstileSiteKey:                 settings.TurnstileSiteKey,
		TencentCaptchaEnabled:            settings.TencentCaptchaEnabled,
		TencentCaptchaAppID:              settings.TencentCaptchaAppID,
		TencentCaptchaRegion:             settings.TencentCaptchaRegion,
		AliyunCaptchaEnabled:             settings.AliyunCaptchaEnabled,
		AliyunCaptchaSceneID:             settings.AliyunCaptchaSceneID,
		AliyunCaptchaPrefix:              settings.AliyunCaptchaPrefix,
		AliyunCaptchaRegion:              settings.AliyunCaptchaRegion,
		UIAccessDomain:                   settings.UIAccessDomain,
		UIAccessDomainEnabled:            settings.UIAccessDomainEnabled,
		UICountryRestrictionEnabled:      settings.UICountryRestrictionEnabled,
		UIBlockedCountries:               settings.UIBlockedCountries,
		SiteName:                         settings.SiteName,
		SiteLogo:                         settings.SiteLogo,
		SiteSubtitle:                     settings.SiteSubtitle,
		APIBaseURL:                       settings.APIBaseURL,
		ContactInfo:                      settings.ContactInfo,
		DocURL:                           settings.DocURL,
		HomeContent:                      settings.HomeContent,
		CompactHomeEnabled:               settings.CompactHomeEnabled,
		HideCcsImportButton:              settings.HideCcsImportButton,
		PurchaseSubscriptionEnabled:      settings.PurchaseSubscriptionEnabled,
		PurchaseSubscriptionURL:          settings.PurchaseSubscriptionURL,
		TableDefaultPageSize:             settings.TableDefaultPageSize,
		TablePageSizeOptions:             settings.TablePageSizeOptions,
		CustomMenuItems:                  dto.ParseUserVisibleMenuItems(settings.CustomMenuItems),
		CustomMenuForceNewTab:            settings.CustomMenuForceNewTab,
		// Custom endpoints may point at private relay infrastructure. They are
		// available from the authenticated settings surface only.
		CustomEndpoints:             nil,
		DingTalkOAuthEnabled:        settings.DingTalkOAuthEnabled,
		LinuxDoOAuthEnabled:         settings.LinuxDoOAuthEnabled,
		WeChatOAuthEnabled:          settings.WeChatOAuthEnabled,
		WeChatOAuthOpenEnabled:      settings.WeChatOAuthOpenEnabled,
		WeChatOAuthMPEnabled:        settings.WeChatOAuthMPEnabled,
		WeChatOAuthMobileEnabled:    settings.WeChatOAuthMobileEnabled,
		OIDCOAuthEnabled:            settings.OIDCOAuthEnabled,
		OIDCOAuthProviderName:       settings.OIDCOAuthProviderName,
		GitHubOAuthEnabled:          settings.GitHubOAuthEnabled,
		GoogleOAuthEnabled:          settings.GoogleOAuthEnabled,
		BackendModeEnabled:          settings.BackendModeEnabled,
		PaymentEnabled:              settings.PaymentEnabled,
		PaymentExclusiveEnabled:     settings.PaymentExclusiveEnabled,
		Version:                     h.version,
		ServerTimezone:              timezone.Name(),
		ServerUTCOffset:             timezone.UTCOffset(),
		BalanceLowNotifyEnabled:     settings.BalanceLowNotifyEnabled,
		AccountQuotaNotifyEnabled:   settings.AccountQuotaNotifyEnabled,
		BalanceLowNotifyThreshold:   settings.BalanceLowNotifyThreshold,
		BalanceLowNotifyRechargeURL: settings.BalanceLowNotifyRechargeURL,

		ChannelMonitorEnabled:                settings.ChannelMonitorEnabled,
		ChannelMonitorDefaultIntervalSeconds: settings.ChannelMonitorDefaultIntervalSeconds,
		ChannelMonitorAnnouncement:           settings.ChannelMonitorAnnouncement,
		ImageWorkbenchEnabled:                settings.ImageWorkbenchEnabled,
		ImageWorkbenchMaxConcurrent:          settings.ImageWorkbenchMaxConcurrent,
		ImageWorkbenchMaxImageSizeMB:         settings.ImageWorkbenchMaxImageSizeMB,
		ImageWorkbenchMaxReferenceImages:     settings.ImageWorkbenchMaxReferenceImages,
		ImageWorkbenchAdminExempt:            settings.ImageWorkbenchAdminExempt,
		ImageWorkbenchCustomRetentionEnabled: settings.ImageWorkbenchCustomRetentionEnabled,
		ImageWorkbenchRetentionMinutes:       settings.ImageWorkbenchRetentionMinutes,
		ImageWorkbenchTutorialURL:            settings.ImageWorkbenchTutorialURL,
		ImageWorkbenchDocumentationURL:       settings.ImageWorkbenchDocumentationURL,
		VideoWorkbenchEnabled:                settings.VideoWorkbenchEnabled,
		VideoWorkbenchMaxConcurrent:          settings.VideoWorkbenchMaxConcurrent,
		VideoWorkbenchMaxReferenceImages:     settings.VideoWorkbenchMaxReferenceImages,
		VideoWorkbenchMaxReferenceVideos:     settings.VideoWorkbenchMaxReferenceVideos,
		VideoWorkbenchMaxReferenceAudios:     settings.VideoWorkbenchMaxReferenceAudios,
		VideoWorkbenchRetentionMinutes:       settings.VideoWorkbenchRetentionMinutes,
		VideoWorkbenchTutorialURL:            settings.VideoWorkbenchTutorialURL,
		VideoWorkbenchDocumentationURL:       settings.VideoWorkbenchDocumentationURL,
		VideoWorkbenchAnnouncement:           settings.VideoWorkbenchAnnouncement,

		AvailableChannelsEnabled: settings.AvailableChannelsEnabled,
		LeaderboardEnabled:       settings.LeaderboardEnabled,

		RechargeEntryEnabled:      settings.RechargeEntryEnabled,
		RechargeEntryAnnouncement: settings.RechargeEntryAnnouncement,
		RechargeEntryChannels:     dto.RechargeChannelsFromService(settings.RechargeEntryChannels),

		DegradationMonitorEnabled: settings.DegradationMonitorEnabled,

		ModelPlazaEnabled:     settings.ModelPlazaEnabled,
		ModelPlazaRequireAuth: settings.ModelPlazaRequireAuth,

		AffiliateEnabled: settings.AffiliateEnabled,

		RiskControlEnabled: settings.RiskControlEnabled,

		AllowUserViewErrorRequests: settings.AllowUserViewErrorRequests,
	})
}

// GetUserEndpointSettings supplies the API key page without adding private
// relay endpoints to the anonymous settings response or injected app config.
// GET /api/v1/settings/endpoints
func (h *SettingHandler) GetUserEndpointSettings(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	settings, err := h.settingService.GetPublicSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, struct {
		CustomEndpoints []dto.CustomEndpoint `json:"custom_endpoints"`
	}{CustomEndpoints: dto.ParseCustomEndpoints(settings.CustomEndpoints)})
}

// UnsubscribeNotificationEmail handles optional notification email opt-outs.
// GET /api/v1/settings/email-unsubscribe?token=...
func (h *SettingHandler) UnsubscribeNotificationEmail(c *gin.Context) {
	if h.notificationEmailService == nil {
		response.InternalError(c, "notification email service is not configured")
		return
	}
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		response.BadRequest(c, "token is required")
		return
	}
	result, err := h.notificationEmailService.Unsubscribe(c.Request.Context(), token)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	body := "<!doctype html><html><head><meta charset=\"utf-8\"><title>Unsubscribed</title></head><body style=\"font-family:-apple-system,BlinkMacSystemFont,Segoe UI,sans-serif;padding:32px;\"><h1>Unsubscribed</h1><p>You have unsubscribed <strong>" + html.EscapeString(result.Email) + "</strong> from <strong>" + html.EscapeString(result.Event) + "</strong> emails.</p></body></html>"
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(body))
}

func publicLoginAgreementDocumentsToDTO(items []service.LoginAgreementDocument) []dto.LoginAgreementDocument {
	result := make([]dto.LoginAgreementDocument, 0, len(items))
	for _, item := range items {
		result = append(result, dto.LoginAgreementDocument{
			ID:        item.ID,
			Title:     item.Title,
			ContentMD: item.ContentMD,
		})
	}
	return result
}
