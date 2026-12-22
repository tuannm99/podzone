package grpchandler

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
)

func TestGoogleCallback_FailureRedirectsWithCode(t *testing.T) {
	cases := map[string]error{
		"session_expired":  entity.ErrOAuthSessionExpired,
		"email_unverified": entity.ErrOAuthEmailUnverified,
		"account_exists":   fmt.Errorf("failed to create new user: %w", entity.ErrOAuthAccountExists),
		"google_failed":    errors.New("secret detail"),
	}
	for code, cause := range cases {
		t.Run(code, func(t *testing.T) {
			srv, authUC, _, _, _ := newAuthServer(t)
			authUC.EXPECT().HandleOAuthCallback(mock.Anything, "C", "S").Return(nil, cause)

			res, err := srv.GoogleCallback(
				context.Background(),
				&pbauthv1.GoogleCallbackRequest{Code: "C", State: "S"},
			)
			require.NoError(t, err)
			require.Equal(t, testAuthCfg.AppRedirectURL+"?error="+code, res.RedirectUrl)
			require.Empty(t, res.ExchangeCode)
		})
	}
}

func TestGoogleCallback_FailureWithoutAppURLIsAnError(t *testing.T) {
	srv, authUC, _, _, _ := newAuthServer(t)
	srv.appRedirectURL = ""
	authUC.EXPECT().HandleOAuthCallback(mock.Anything, "", "").Return(nil, entity.ErrOAuthSessionExpired)

	_, err := srv.GoogleCallback(context.Background(), &pbauthv1.GoogleCallbackRequest{})
	require.Error(t, err)
}
