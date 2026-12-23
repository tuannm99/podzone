package inputport

import (
	"context"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
)

type ResetPasswordCmd struct {
	Token    string
	Password string
	// Username is used only when nobody owns the account yet.
	Username string
}

type AccountEmailUsecase interface {
	// Registered mails the verification link to a new account.
	Registered(ctx context.Context, user entity.User)
	// EnsureAccount returns the account of an email. When there is none it
	// creates one and mails a link to set its password.
	EnsureAccount(ctx context.Context, email string) (user *entity.User, created bool, err error)
	SendVerification(ctx context.Context, userID uint) error
	VerifyEmail(ctx context.Context, userID uint, token string) error
	// ForgotPassword never tells whether the email has an account.
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, cmd ResetPasswordCmd) error
}
