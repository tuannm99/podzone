package outputport

import (
	"context"
	"time"

	"golang.org/x/oauth2"
)

type GoogleUserInfo struct {
	Sub           string `json:"sub"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Profile       string `json:"profile"`
	Picture       string `json:"picture"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Locale        string `json:"locale"`
}

type GoogleOauthExternal interface {
	GetConfig() *oauth2.Config
	ExchangeCode(ctx context.Context, code string) (*oauth2.Token, error)
	FetchUserInfo(accessToken string) (*GoogleUserInfo, error)
}

type OauthStateRepository interface {
	// Take reads and deletes the key in one step, so a value is used once.
	// It returns entity.ErrOAuthSessionExpired when the key does not exist.
	Take(key string) (string, error)
	Set(key string, duration time.Duration) error
	SetValue(key, value string, duration time.Duration) error
}
