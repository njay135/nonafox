package system_setting

import (
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

type NonaSettings struct {
	Enabled    bool   `json:"enabled"`
	AutoLogin  bool   `json:"auto_login"`
	AutoCreate bool   `json:"auto_create"`
	BaseURL    string `json:"base_url"`
	LoginURL   string `json:"login_url"`
	CookieName string `json:"cookie_name"`
}

var nonaSettings = NonaSettings{
	AutoCreate: true,
	BaseURL:    "https://redfox.hk/story/web",
	LoginURL:   "https://redfox.hk/login",
	CookieName: "red_hu_key",
}

func init() { config.GlobalConfig.Register("nona", &nonaSettings) }

func NonaSettingsSnapshot() NonaSettings {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return nonaSettings
}

// Settings may change paths, never the authority trusted with the shared cookie.
func ValidNonaOption(key, value string) bool {
	switch key {
	case "nona.enabled", "nona.auto_login", "nona.auto_create":
		return value == "true" || value == "false"
	case "nona.cookie_name":
		return value == "red_hu_key" || value == "__Secure-red_hu_key"
	case "nona.base_url", "nona.login_url":
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Host != "redfox.hk" || u.User != nil {
			return false
		}
		return u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
			!strings.ContainsAny(value, "\\%#") && strings.HasPrefix(u.Path, "/") &&
			!strings.Contains(u.Path, "..") && !strings.Contains(u.Path, "//")
	}
	return false
}

func (s NonaSettings) Valid() bool {
	return ValidNonaOption("nona.base_url", s.BaseURL) && ValidNonaOption("nona.login_url", s.LoginURL) && ValidNonaOption("nona.cookie_name", s.CookieName)
}

func (s NonaSettings) Available() bool {
	return s.Enabled && common.SessionCookieSecure && len(common.SessionCookieTrustedURLs) > 0 && s.Valid()
}
