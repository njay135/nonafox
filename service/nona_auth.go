package service

import (
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

const NonaLoginMethod = "redfox"

var (
	ErrNonaSignedOut   = errors.New("RedFox sign-in required.")
	ErrNonaUnavailable = errors.New("RedFox is temporarily unavailable.")
	ErrNonaInactive    = errors.New("This RedFox account is unavailable.")
	nonaClient         = &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type NonaBindingContext struct {
	RedfoxSubject string `json:"redfox_subject"`
}

type NonaIdentity struct {
	Subject  string `json:"userId"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Enabled  *bool  `json:"enabled"`
}

func ValidNonaSubject(subject string) bool {
	if len(subject) != 32 {
		return false
	}
	_, err := hex.DecodeString(subject)
	return err == nil
}

// Only the named HttpOnly credential is forwarded. Never propagate caller headers,
// response text, redirects or request errors that could contain a credential.
func NonaIdentityForRequest(r *http.Request, settings system_setting.NonaSettings) (*NonaIdentity, error) {
	if !settings.Available() || r == nil {
		return nil, ErrNonaSignedOut
	}
	cookies := r.CookiesNamed(settings.CookieName)
	if len(cookies) != 1 || strings.TrimSpace(cookies[0].Value) == "" || len(cookies[0].Value) > 4096 {
		return nil, ErrNonaSignedOut
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(settings.BaseURL, "/")+"/user/nona/info", nil)
	if err != nil {
		return nil, ErrNonaUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("red_hu_key", cookies[0].Value)
	resp, err := nonaClient.Do(req)
	if err != nil {
		return nil, ErrNonaUnavailable
	}
	defer resp.Body.Close()
	var result struct {
		Code int          `json:"code"`
		Data NonaIdentity `json:"data"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(body) > 65536 || common.Unmarshal(body, &result) != nil {
		return nil, ErrNonaUnavailable
	}
	switch {
	case resp.StatusCode == 401 && result.Code == 401:
		return nil, ErrNonaSignedOut
	case resp.StatusCode == 403 && result.Code == 3012:
		return nil, ErrNonaInactive
	case resp.StatusCode != 200 || result.Code != 200 || !ValidNonaSubject(result.Data.Subject) || strings.TrimSpace(result.Data.Username) == "" || result.Data.Enabled == nil:
		return nil, ErrNonaUnavailable
	case !*result.Data.Enabled:
		return nil, ErrNonaInactive
	}
	result.Data.Subject = strings.ToLower(result.Data.Subject)
	return &result.Data, nil
}

func verifyNonaSession(r *http.Request, userID int) error {
	account, err := NonaIdentityForRequest(r, system_setting.NonaSettingsSnapshot())
	if err != nil {
		return err
	}
	subject, err := model.NonaSubject(userID)
	if err != nil {
		return ErrNonaUnavailable
	}
	if subject != account.Subject {
		return ErrNonaSignedOut
	}
	return nil
}

// Recheck an authenticated browser session, never an unverified SID. A
// provider outage must neither authorize the request nor log the user out.
func RecheckNonaLogin(r *http.Request, userID int, sid string) error {
	err := verifyNonaSession(r, userID)
	if err == nil || errors.Is(err, ErrNonaUnavailable) {
		return err
	}
	if _, err := model.RevokeUserSession(userID, sid, "redfox_signed_out"); err != nil {
		return err
	}
	return ErrLoginSessionRevoked
}
