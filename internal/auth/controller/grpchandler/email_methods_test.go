package grpchandler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/inputport"
	inputmocks "github.com/tuannm99/podzone/internal/auth/domain/inputport/mocks"
	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

func newEmailServer(t *testing.T) (*AuthServer, *inputmocks.MockAccountEmailUsecase) {
	t.Helper()
	emailUC := inputmocks.NewMockAccountEmailUsecase(t)
	return NewAuthServer(nil, emailUC, nil, nil, nil, testAuthCfg, pdlog.NopLogger{}), emailUC
}

func TestVerificationNeedsASignedInUser(t *testing.T) {
	srv, _ := newEmailServer(t)
	_, err := srv.SendVerificationEmail(context.Background(), &pbauthv1.SendVerificationEmailRequest{})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = srv.VerifyEmail(context.Background(), &pbauthv1.VerifyEmailRequest{Token: "t"})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestVerificationActsOnTheSignedInUser(t *testing.T) {
	srv, emailUC := newEmailServer(t)
	emailUC.EXPECT().SendVerification(mock.Anything, uint(7)).Return(nil)
	emailUC.EXPECT().VerifyEmail(mock.Anything, uint(8), "t").Return(nil)

	_, err := srv.SendVerificationEmail(authContextForUser(t, 7), &pbauthv1.SendVerificationEmailRequest{})
	require.NoError(t, err)
	_, err = srv.VerifyEmail(authContextForUser(t, 8), &pbauthv1.VerifyEmailRequest{Token: "t"})
	require.NoError(t, err)
}

func TestResetPassword(t *testing.T) {
	cmd := inputport.ResetPasswordCmd{Token: "t", Password: "password", Username: "bob"}
	for err, code := range map[error]codes.Code{
		nil:                         codes.OK,
		entity.ErrEmailTokenInvalid: codes.InvalidArgument,
		entity.ErrInvalidPassword:   codes.InvalidArgument,
		entity.ErrUsernameExisted:   codes.InvalidArgument,
	} {
		srv, emailUC := newEmailServer(t)
		emailUC.EXPECT().ResetPassword(mock.Anything, cmd).Return(err)
		_, got := srv.ResetPassword(context.Background(), &pbauthv1.ResetPasswordRequest{
			Token: "t", Password: "password", Username: "bob",
		})
		require.Equal(t, code, status.Code(got), "%v", err)
	}
}

func TestMailErrors(t *testing.T) {
	for err, code := range map[error]codes.Code{
		nil:                       codes.OK,
		entity.ErrTooManyEmails:   codes.ResourceExhausted,
		entity.ErrMailUnavailable: codes.Unavailable,
	} {
		srv, emailUC := newEmailServer(t)
		emailUC.EXPECT().ForgotPassword(mock.Anything, "a@x.io").Return(err)
		_, got := srv.ForgotPassword(context.Background(), &pbauthv1.ForgotPasswordRequest{Email: "a@x.io"})
		require.Equal(t, code, status.Code(got), "%v", err)
	}
}
