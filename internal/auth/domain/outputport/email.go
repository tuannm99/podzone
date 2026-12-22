package outputport

import (
	"context"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
)

// EmailTokenRepository stores one-time email tokens. Each method that uses a
// token returns entity.ErrEmailTokenInvalid when it is unknown, used, replaced
// or expired, or when the user's email has changed since it was sent.
type EmailTokenRepository interface {
	// Create replaces every earlier token of the same user and purpose.
	Create(ctx context.Context, token entity.EmailToken) error
	// GetUser returns the user of a usable token without using it.
	GetUser(ctx context.Context, purpose entity.EmailTokenPurpose, tokenHash string) (*entity.User, error)
	VerifyEmail(ctx context.Context, userID uint, tokenHash string) error
	// ResetPassword sets the password, marks the email verified and revokes
	// every session, all or nothing.
	ResetPassword(ctx context.Context, tokenHash, password string) error
	// ClaimWithPassword is ResetPassword for an account that nobody owns yet.
	// It also sets the username.
	ClaimWithPassword(ctx context.Context, tokenHash, username, password string) error
}

type Mailer interface {
	Enabled() bool
	Send(ctx context.Context, mail entity.Mail) error
}

// EmailLimiter counts mails per address and reports whether one more may be sent.
type EmailLimiter interface {
	Allow(ctx context.Context, email string) (bool, error)
}

// BackgroundRunner runs a task after the caller has returned. It reports false
// when it cannot accept the task.
type BackgroundRunner interface {
	Run(task func(ctx context.Context)) bool
}
