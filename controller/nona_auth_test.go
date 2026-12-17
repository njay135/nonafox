package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const nonaSubject = "0123456789abcdef0123456789abcdef"
const nonaOther = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const nonaOrigin = "https://nona.redfox.hk"

type nonaTransport func(*http.Request) (*http.Response, error)

func (f nonaTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func setupNonaTest(t *testing.T) (*model.User, service.AuthIdentity, *system_setting.NonaSettings) {
	t.Helper()
	user, identity := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.NonaUserBinding{}, &model.ExternalIdentityClaim{}))
	settings := config.GlobalConfig.Get("nona").(*system_setting.NonaSettings)
	original, secure, origins, transport := *settings, common.SessionCookieSecure, common.SessionCookieTrustedURLs, http.DefaultTransport
	register, password, bonus := common.RegisterEnabled, common.PasswordLoginEnabled, common.QuotaForNewUser
	t.Cleanup(func() {
		*settings, common.SessionCookieSecure, common.SessionCookieTrustedURLs, http.DefaultTransport = original, secure, origins, transport
		common.RegisterEnabled, common.PasswordLoginEnabled, common.QuotaForNewUser = register, password, bonus
	})
	common.RegisterEnabled, common.PasswordLoginEnabled, common.QuotaForNewUser = false, true, 0
	common.SessionCookieSecure, common.SessionCookieTrustedURLs = true, []string{nonaOrigin}
	settings.Enabled = true
	http.DefaultTransport = nonaTransport(func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "https://redfox.hk/story/web/user/nona/info", r.URL.String())
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Empty(t, r.Header.Get("Cookie"))
		assert.Empty(t, r.Header.Get("Authorization"))
		status, body := 200, ""
		switch cookie := r.Header.Get("red_hu_key"); cookie {
		case "active", "switched":
			subject := nonaSubject
			if cookie == "switched" {
				subject = nonaOther
			}
			body = fmt.Sprintf(`{"code":200,"data":{"userId":%q,"enabled":true,"username":"enrollment-user","email":"test@example.com","nickname":"Nona"}}`, subject)
		case "expired":
			status, body = 401, `{"code":401}`
		case "inactive":
			status, body = 403, `{"code":3012}`
		case "blocked":
			status, body = 403, `{"code":403}`
		case "down":
			status, body = 503, `{"code":503}`
		case "broken":
			body = `{"code":200,"data":{"userId":"bad"}}`
		case "redirect":
			status, body = 302, `{}`
		default:
			t.Fatalf("unexpected credential source")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return user, identity, settings
}

func nonaRequest(t *testing.T, router *gin.Engine, path, body, cookie, refresh, proof string) (*httptest.ResponseRecorder, securityEnrollmentResponse) {
	t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Origin", nonaOrigin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("red_hu_key", "forged")
	r.Header.Set("X-Security-Proof", proof)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "red_hu_key", Value: cookie})
	}
	if refresh != "" {
		r.AddCookie(&http.Cookie{Name: service.RefreshCookieName, Value: refresh})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var result securityEnrollmentResponse
	require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
	return w, result
}

func nonaRefreshCookie(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == service.RefreshCookieName {
			assert.True(t, cookie.Secure && cookie.HttpOnly)
			return cookie.Value
		}
	}
	t.Fatal("missing refresh cookie")
	return ""
}

func TestNonaLoginAndRefresh(t *testing.T) {
	existing, _, settings := setupNonaTest(t)
	r := gin.New()
	r.POST("/login", middleware.SessionCookieOriginGuard(), NonaGuard, NonaLogin)
	r.POST("/refresh", RefreshAuth)
	settings.Enabled = false
	w, result := nonaRequest(t, r, "/login", "{}", "active", "", "")
	assert.Equal(t, 403, w.Code)
	assert.False(t, result.Success)
	settings.Enabled = true
	for _, bad := range []string{"http://redfox.hk/api", "https://evil.invalid/", "https://redfox.hk@evil.invalid/", "https://redfox.hk/login?redirect=bad"} {
		assert.False(t, system_setting.ValidNonaOption("nona.base_url", bad))
	}
	req := httptest.NewRequest("POST", "/login", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://other.redfox.hk")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, 403, w.Code)
	for _, cookie := range []string{"", "expired"} {
		_, result = nonaRequest(t, r, "/login", `{"userId":"forged","redirect":"https://evil.invalid"}`, cookie, "", "")
		require.True(t, result.Success)
		var response struct {
			URL string `json:"login_url"`
		}
		require.NoError(t, common.Unmarshal(result.Data, &response))
		target, err := url.Parse(response.URL)
		require.NoError(t, err)
		assert.Equal(t, "redfox.hk", target.Host)
		assert.Equal(t, nonaOrigin+"/sign-in", target.Query().Get("redirect"))
		assert.Equal(t, "nona", target.Query().Get("source"))
	}
	for _, cookie := range []string{"inactive", "down", "blocked", "broken", "redirect"} {
		w, result = nonaRequest(t, r, "/login", "{}", cookie, "", "")
		assert.False(t, result.Success)
		assert.Empty(t, w.Result().Cookies())
		assert.NotContains(t, w.Body.String(), "login_url")
	}
	settings.AutoLogin = true
	w, result = nonaRequest(t, r, "/login", `{"auto":true}`, "active", "existing", "")
	assert.Contains(t, string(result.Data), "skipped")
	assert.Empty(t, w.Result().Cookies())
	settings.AutoCreate = false
	_, result = nonaRequest(t, r, "/login", "{}", "active", "", "")
	assert.False(t, result.Success)
	settings.AutoCreate = true
	w, result = nonaRequest(t, r, "/login", `{"auto":true}`, "active", "", "")
	require.True(t, result.Success, result.Code)
	var bundle service.AuthBundle
	require.NoError(t, common.Unmarshal(result.Data, &bundle))
	assert.Equal(t, "redfox", bundle.Session.LoginMethod)
	identity, err := service.ParseAccessToken(bundle.AccessToken)
	require.NoError(t, err)
	assert.NotEqual(t, existing.Id, identity.UserID)
	user, err := model.GetUserById(identity.UserID, true)
	require.NoError(t, err)
	assert.Equal(t, common.RoleCommonUser, user.Role)
	assert.Empty(t, user.Password)
	assert.Empty(t, user.Email)
	assert.Equal(t, "Nona", user.DisplayName)
	refresh := nonaRefreshCookie(t, w)
	w, result = nonaRequest(t, r, "/refresh", "{}", "down", refresh, "")
	assert.Equal(t, 503, w.Code)
	assert.False(t, result.Success)
	assert.NotContains(t, w.Body.String(), "access_token")
	refresh = nonaRefreshCookie(t, w)
	w, result = nonaRequest(t, r, "/refresh", "{}", "active", refresh, "")
	require.True(t, result.Success)
	refresh = nonaRefreshCookie(t, w)
	_, result = nonaRequest(t, r, "/refresh", "{}", "switched", bundle.Session.SID+".invalid", "")
	assert.False(t, result.Success)
	_, _, err = service.ValidateLoginSession(identity)
	require.NoError(t, err)
	w, result = nonaRequest(t, r, "/refresh", "{}", "switched", refresh, "")
	assert.Equal(t, 401, w.Code)
	assert.False(t, result.Success)
	_, _, err = service.ValidateLoginSession(identity)
	assert.ErrorIs(t, err, service.ErrLoginSessionRevoked)
	local, err := service.CreateLoginSession(existing.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)
	_, result = nonaRequest(t, r, "/refresh", "{}", "down", local.RefreshToken, "")
	assert.True(t, result.Success)
	require.NoError(t, model.DB.Model(user).Update("status", common.UserStatusDisabled).Error)
	_, result = nonaRequest(t, r, "/login", "{}", "active", "", "")
	assert.False(t, result.Success)
}

func TestNonaBindingProofAndMFA(t *testing.T) {
	user, identity, _ := setupNonaTest(t)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("id", identity.UserID)
		c.Set("role", common.RoleCommonUser)
		c.Set("session_id", identity.SessionID)
		c.Set("auth_version", identity.UserAuthVersion)
		c.Set("session_version", identity.SessionVersion)
	})
	r.POST("/bind", NonaGuard, NonaChangeBinding)
	r.POST("/unbind", NonaGuard, NonaChangeBinding)
	r.POST("/verify", VerifyLogin)
	op := service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: []byte(`{"redfox_subject":"` + nonaSubject + `"}`)}
	proof := issueSecurityEnrollmentProof(t, identity, op, service.VerificationMethodPassword)
	_, result := nonaRequest(t, r, "/bind", "{}", "switched", "", proof)
	assert.False(t, result.Success)
	assert.Equal(t, "SECURITY_PROOF_CONTEXT_MISMATCH", result.Code)
	proof = issueSecurityEnrollmentProof(t, identity, op, service.VerificationMethodPassword)
	_, result = nonaRequest(t, r, "/bind", "{}", "active", "", proof)
	require.True(t, result.Success, result.Code)
	var rotation service.AuthBundle
	require.NoError(t, common.Unmarshal(result.Data, &rotation))
	newIdentity, err := service.ParseAccessToken(rotation.AccessToken)
	require.NoError(t, err)
	_, result = nonaRequest(t, r, "/bind", "{}", "active", "", proof)
	assert.False(t, result.Success)
	identity = newIdentity
	assert.ErrorIs(t, model.ChangeNonaBinding(identity, nonaSubject, true, model.AccountLoginMethods{}), model.ErrLastLoginMethod)
	linked, err := model.FindOrCreateNonaUser(nonaSubject, "ignored", false)
	require.NoError(t, err)
	assert.Equal(t, user.Id, linked.Id)
	factor := &model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
	require.NoError(t, model.DB.Create(factor).Error)
	challenge, err := service.StartLoginVerification(linked, service.NonaLoginMethod, nil)
	require.NoError(t, err)
	require.NotNil(t, challenge)
	code, err := totp.GenerateCode(factor.Secret, time.Now())
	require.NoError(t, err)
	body, err := common.Marshal(map[string]string{"flow_token": challenge.FlowToken, "code": code})
	require.NoError(t, err)
	w, result := nonaRequest(t, r, "/verify", string(body), "switched", "", "")
	assert.False(t, result.Success)
	assert.Empty(t, w.Result().Cookies())
	op.Scope = service.VerificationScopeAccountUnbind
	proof = issueSecurityEnrollmentProof(t, identity, op, service.VerificationMethodTwoFA)
	_, result = nonaRequest(t, r, "/unbind", "{}", "", "", proof)
	require.True(t, result.Success, result.Code)
	subject, err := model.NonaSubject(user.Id)
	require.NoError(t, err)
	assert.Empty(t, subject)
}

func TestNonaConcurrentFirstLogin(t *testing.T) {
	_, _, _ = setupNonaTest(t)
	var users [2]*model.User
	var errs [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range users {
		wg.Go(func() { <-start; users[i], errs[i] = model.FindOrCreateNonaUser(nonaSubject, "Nona", true) })
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, users[0].Id, users[1].Id)
	var count int64
	require.NoError(t, model.DB.Model(&model.User{}).Count(&count).Error)
	assert.EqualValues(t, 2, count)
	require.NoError(t, model.DB.AutoMigrate(&model.NonaUserBinding{}))
	assert.Error(t, model.DB.Create(&model.NonaUserBinding{UserID: users[0].Id, RedfoxUserID: nonaOther}).Error)
	assert.Error(t, model.DB.Create(&model.NonaUserBinding{UserID: users[0].Id + 1, RedfoxUserID: nonaSubject}).Error)
}

func TestNonaSensitiveActionChecksSessionSource(t *testing.T) {
	user, _, settings := setupNonaTest(t)
	require.NoError(t, model.DB.Create(&model.NonaUserBinding{UserID: user.Id, RedfoxUserID: nonaSubject}).Error)
	op := service.VerificationOperation{Scope: service.VerificationScopeAccountDelete}
	router := gin.New()
	router.POST("/sensitive", middleware.UserAuth(), func(c *gin.Context) {
		if middleware.RequireSecurityProof(c, op) != nil {
			c.Status(http.StatusNoContent)
		}
	})
	for _, tc := range []struct {
		method, cookie string
		status         int
		revoked        bool
	}{
		{"password", "down", 204, false},
		{service.NonaLoginMethod, "active", 204, false},
		{service.NonaLoginMethod, "down", 503, false},
		{service.NonaLoginMethod, "blocked", 503, false},
		{service.NonaLoginMethod, "expired", 401, true},
		{service.NonaLoginMethod, "inactive", 401, true},
		{service.NonaLoginMethod, "switched", 401, true},
		{service.NonaLoginMethod, "", 401, true},
		{service.NonaLoginMethod, "disabled", 401, true},
	} {
		t.Run(tc.method+"/"+tc.cookie, func(t *testing.T) {
			settings.Enabled = tc.cookie != "disabled"
			bundle, err := service.CreateLoginSession(user.Id, tc.method, "127.0.0.1", "nona-test")
			require.NoError(t, err)
			identity, err := service.ParseAccessToken(bundle.AccessToken)
			require.NoError(t, err)
			proof := issueSecurityEnrollmentProof(t, identity, op, service.VerificationMethodPassword)
			request := func(cookie string) *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", "/sensitive", nil)
				r.Header.Set("Authorization", "Bearer "+bundle.AccessToken)
				r.Header.Set("X-Security-Proof", proof)
				if cookie != "" {
					r.AddCookie(&http.Cookie{Name: "red_hu_key", Value: cookie})
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				return w
			}
			w := request(tc.cookie)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			_, _, err = service.ValidateLoginSession(identity)
			if tc.revoked {
				assert.ErrorIs(t, err, service.ErrLoginSessionRevoked)
				return
			}
			require.NoError(t, err)
			if tc.status == 503 {
				require.Equal(t, 204, request("active").Code)
			}
			assert.Equal(t, 403, request("active").Code)
			_, err = model.RevokeUserSession(user.Id, identity.SessionID, "test_done")
			require.NoError(t, err)
		})
	}
}

func TestNonaOptionsIndependentOfLocalLogin(t *testing.T) {
	user, _, settings := setupNonaTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.SystemTask{}))
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = previousMap })
	settings.Enabled = false
	router := gin.New()
	router.POST("/option", func(c *gin.Context) { c.Set("id", user.Id); c.Set("role", common.RoleRootUser) }, UpdateOption)
	router.POST("/status", GetStatus)
	common.SessionCookieSecure = false
	_, result := nonaRequest(t, router, "/option", `{"key":"nona.enabled","value":true}`, "", "", "")
	assert.False(t, result.Success)
	common.SessionCookieSecure = true
	_, result = nonaRequest(t, router, "/option", `{"key":"nona.base_url","value":"https://other.invalid/"}`, "", "", "")
	assert.False(t, result.Success)
	for _, enabled := range []bool{true, false} {
		_, result = nonaRequest(t, router, "/option", fmt.Sprintf(`{"key":"nona.enabled","value":%t}`, enabled), "", "", "")
		require.True(t, result.Success)
		_, result = nonaRequest(t, router, "/status", "{}", "", "", "")
		var status map[string]any
		require.NoError(t, common.Unmarshal(result.Data, &status))
		assert.Equal(t, enabled, status["nona_login"])
		assert.Equal(t, false, status["nona_auto_login"])
		assert.Equal(t, true, status["password_login_enabled"])
		assert.Equal(t, false, status["register_enabled"])
		assert.NotContains(t, string(result.Data), "red_hu_key")
	}
}
