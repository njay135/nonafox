package controller

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func NonaGuard(c *gin.Context) {
	settings := system_setting.NonaSettingsSnapshot()
	origin, err := common.NormalizeOrigin(c.GetHeader("Origin"))
	if !settings.Available() || err != nil || !slices.Contains(common.SessionCookieTrustedURLs, origin) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "message": "Unauthorized, insufficient privileges"})
		return
	}
	c.Set("nona_origin", origin)
	c.Next()
}

// The return origin comes from the server's explicit HTTPS allowlist. The
// client can neither supply a redirect URL nor pass an identity in the URL.
func nonaSignInURL(c *gin.Context, settings system_setting.NonaSettings, path string) string {
	return settings.LoginURL + "?" + url.Values{"redirect": {c.GetString("nona_origin") + path}, "source": {"nona"}}.Encode()
}

func NonaLogin(c *gin.Context) {
	var input struct {
		Auto bool `json:"auto"`
	}
	if common.DecodeJson(c.Request.Body, &input) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	settings := system_setting.NonaSettingsSnapshot()
	common.OptionMapRWMutex.RLock()
	legal := system_setting.GetLegalSettings()
	requiresConsent := legal.UserAgreement != "" || legal.PrivacyPolicy != ""
	common.OptionMapRWMutex.RUnlock()
	hasLocalCredentials := len(c.Request.CookiesNamed(service.RefreshCookieName)) != 0 || c.GetHeader("Authorization") != ""
	if input.Auto && (requiresConsent || !settings.AutoLogin || hasLocalCredentials) {
		common.ApiSuccess(c, gin.H{"skipped": true})
		return
	}
	account, err := service.NonaIdentityForRequest(c.Request, settings)
	if errors.Is(err, service.ErrNonaSignedOut) && !input.Auto {
		common.ApiSuccess(c, gin.H{"login_url": nonaSignInURL(c, settings, "/sign-in")})
		return
	}
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	displayName := strings.TrimSpace(account.Nickname)
	if displayName == "" {
		displayName = strings.TrimSpace(account.Username)
	}
	name := []rune(displayName)
	user, err := model.FindOrCreateNonaUser(account.Subject, string(name[:min(len(name), 20)]), settings.AutoCreate)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && user.Status != common.UserStatusEnabled) {
		common.ApiErrorT(c, "User has been banned")
		return
	}
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	c.Set("login_method", service.NonaLoginMethod)
	setupLogin(user, nil, c)
}

func NonaBinding(c *gin.Context) {
	identity, ok := requireBrowserSession(c)
	if !ok {
		return
	}
	subject, err := model.NonaSubject(identity.UserID)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	// Listing bindings is a local operation. Contact RedFox only when the user
	// explicitly requests to preview the account they are about to link.
	if subject != "" || c.Query("preview") != "true" {
		common.ApiSuccess(c, gin.H{"bound": subject != "", "subject": subject})
		return
	}
	settings := system_setting.NonaSettingsSnapshot()
	account, err := service.NonaIdentityForRequest(c.Request, settings)
	if errors.Is(err, service.ErrNonaSignedOut) {
		common.ApiSuccess(c, gin.H{"bound": false, "login_url": nonaSignInURL(c, settings, "/security")})
		return
	}
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"bound": false, "subject": account.Subject, "username": account.Username})
}

func NonaChangeBinding(c *gin.Context) {
	identity, ok := requireBrowserSession(c)
	if !ok {
		return
	}
	unlink := strings.HasSuffix(c.FullPath(), "/unbind")
	action, scope, event := "user.binding_bind", service.VerificationScopeAccountBind, i18n.MsgSecurityEventLoginLinked
	if unlink {
		action, scope, event = "user.binding_unbind", service.VerificationScopeAccountUnbind, i18n.MsgSecurityEventLoginUnlinked
	}
	succeeded, notificationFailed := false, false
	defer func() {
		recordUserSecurityAudit(c, identity.UserID, action, map[string]any{"provider": service.NonaLoginMethod, "success": succeeded, "notification_failed": notificationFailed})
	}()
	var subject string
	var err error
	if unlink {
		subject, err = model.NonaSubject(identity.UserID)
		if err == nil && subject == "" {
			err = model.ErrAccountBindingChanged
		}
	} else {
		var account *service.NonaIdentity
		account, err = service.NonaIdentityForRequest(c.Request, system_setting.NonaSettingsSnapshot())
		if err == nil {
			subject = account.Subject
		}
	}
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	context, err := common.Marshal(service.NonaBindingContext{RedfoxSubject: subject})
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: scope, Context: context}) == nil {
		return
	}
	user, err := model.GetUserById(identity.UserID, false)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	if err := model.ChangeNonaBinding(identity, subject, unlink, service.EnabledAccountLoginMethods()); err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	succeeded = true
	notificationFailed = service.NotifyAccountSecurityChange(service.AccountMailLanguage(c, user.Id), user.Email, event, map[string]any{"Provider": "RedFox"}) != nil
	if unlink && c.GetString("session_login_method") == service.NonaLoginMethod {
		if _, err := model.RevokeAllUserSessions(user.Id, "redfox_unlinked"); err != nil {
			writeAuthSessionError(c, err)
			return
		}
		service.ClearRefreshCookie(c)
		common.ApiSuccess(c, gin.H{"signed_out": true, "notification_warning": notificationFailed})
		return
	}
	bundle, err := service.AdvanceCurrentSessionToUserVersion(identity, "redfox_binding_changed")
	if err != nil {
		writeAuthSessionError(c, err)
		return
	}
	data := authRotationData(bundle)
	data["notification_warning"] = notificationFailed
	common.ApiSuccess(c, data)
}
