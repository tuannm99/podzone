package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/tuannm99/podzone/internal/auth/config"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/inputport"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const (
	verifyEmailTTL   = 24 * time.Hour
	resetPasswordTTL = time.Hour
	firstPasswordTTL = 7 * 24 * time.Hour
)

var _ inputport.AccountEmailUsecase = (*accountEmailInteractor)(nil)

type accountEmailInteractor struct {
	users        outputport.UserRepository
	tokens       outputport.EmailTokenRepository
	mailer       outputport.Mailer
	limiter      outputport.EmailLimiter
	background   outputport.BackgroundRunner
	logger       pdlog.Logger
	appPublicURL string
}

func NewAccountEmailUsecase(
	users outputport.UserRepository,
	tokens outputport.EmailTokenRepository,
	mailer outputport.Mailer,
	limiter outputport.EmailLimiter,
	background outputport.BackgroundRunner,
	logger pdlog.Logger,
	cfg config.AuthConfig,
) *accountEmailInteractor {
	return &accountEmailInteractor{
		users:        users,
		tokens:       tokens,
		mailer:       mailer,
		limiter:      limiter,
		background:   background,
		logger:       logger,
		appPublicURL: strings.TrimRight(cfg.AppPublicURL, "/"),
	}
}

func (u *accountEmailInteractor) Registered(ctx context.Context, user entity.User) {
	u.sendFirst(ctx, user, u.sendVerification)
}

func (u *accountEmailInteractor) EnsureAccount(ctx context.Context, email string) (*entity.User, bool, error) {
	user, err := u.users.GetByEmail(email)
	if !errors.Is(err, entity.ErrUserNotFound) {
		return user, false, err
	}
	user, err = u.users.CreateByEmailIfNotExisted(email)
	if err != nil {
		return nil, false, err
	}
	// Somebody may have registered the email since the lookup.
	if !user.IsUnclaimed() {
		return user, false, nil
	}
	u.sendFirst(ctx, *user, u.sendFirstPassword)
	return user, true, nil
}

func (u *accountEmailInteractor) SendVerification(ctx context.Context, userID uint) error {
	user, err := u.users.GetByID(strconv.FormatUint(uint64(userID), 10))
	if err != nil {
		return err
	}
	if user.EmailVerified {
		return nil
	}
	if !u.mailer.Enabled() {
		return entity.ErrMailUnavailable
	}
	allowed, err := u.limiter.Allow(ctx, user.Email)
	if err != nil {
		return err
	}
	if !allowed {
		return entity.ErrTooManyEmails
	}
	return u.inBackground(func(ctx context.Context) { u.sendVerification(ctx, *user) })
}

func (u *accountEmailInteractor) VerifyEmail(ctx context.Context, userID uint, token string) error {
	return u.tokens.VerifyEmail(ctx, userID, entity.HashToken(token))
}

// ForgotPassword does everything that depends on the account in the background,
// so neither the answer nor its timing shows whether there is one. For the same
// reason a request over the limit is dropped without telling the caller.
func (u *accountEmailInteractor) ForgotPassword(ctx context.Context, email string) error {
	if !u.mailer.Enabled() {
		return entity.ErrMailUnavailable
	}
	email = strings.TrimSpace(email)
	allowed, err := u.limiter.Allow(ctx, email)
	if err != nil {
		return err
	}
	if !allowed {
		u.logger.Info("Password mail skipped, too many for this address")
		return nil
	}
	return u.inBackground(func(ctx context.Context) {
		user, err := u.users.GetByEmail(email)
		if errors.Is(err, entity.ErrUserNotFound) {
			return
		}
		if err != nil {
			u.logger.Error("Password mail not sent", "err", err)
			return
		}
		switch {
		case user.IsUnclaimed():
			u.sendPasswordLink(ctx, *user, resetPasswordTTL, firstPasswordMail)
		case user.InitialFrom == entity.UserSourceGoogle:
			u.deliver(ctx, *user, "google_account", googleAccountMail(u.appPublicURL))
		default:
			u.sendPasswordLink(ctx, *user, resetPasswordTTL, resetPasswordMail)
		}
	})
}

func (u *accountEmailInteractor) ResetPassword(ctx context.Context, cmd inputport.ResetPasswordCmd) error {
	if err := entity.ValidatePassword(cmd.Password); err != nil {
		return err
	}
	hash := entity.HashToken(cmd.Token)
	user, err := u.tokens.GetUser(ctx, entity.EmailTokenSetPassword, hash)
	if err != nil {
		return err
	}
	if !user.IsUnclaimed() {
		return u.tokens.ResetPassword(ctx, hash, cmd.Password)
	}
	username := strings.TrimSpace(cmd.Username)
	if err := entity.ValidateNewUsername(username); err != nil {
		return err
	}
	return u.tokens.ClaimWithPassword(ctx, hash, username, cmd.Password)
}

// sendFirst sends the one mail that belongs to creating an account. It counts
// towards the limit but is never refused by it, and it never fails the caller:
// the person can ask for another mail.
func (u *accountEmailInteractor) sendFirst(
	ctx context.Context,
	user entity.User,
	send func(context.Context, entity.User),
) {
	if !u.mailer.Enabled() {
		return
	}
	if _, err := u.limiter.Allow(ctx, user.Email); err != nil {
		u.logger.Warn("Mail not counted", "user_id", user.Id, "err", err)
	}
	if err := u.inBackground(func(ctx context.Context) { send(ctx, user) }); err != nil {
		u.logger.Error("Mail not sent", "user_id", user.Id, "err", err)
	}
}

func (u *accountEmailInteractor) inBackground(task func(context.Context)) error {
	if !u.background.Run(task) {
		return entity.ErrMailUnavailable
	}
	return nil
}

func (u *accountEmailInteractor) sendVerification(ctx context.Context, user entity.User) {
	u.sendLink(ctx, user, entity.EmailTokenVerify, verifyEmailTTL, func(token string) entity.Mail {
		return verifyEmailMail(u.appPublicURL, token)
	})
}

func (u *accountEmailInteractor) sendFirstPassword(ctx context.Context, user entity.User) {
	u.sendPasswordLink(ctx, user, firstPasswordTTL, firstPasswordMail)
}

func (u *accountEmailInteractor) sendPasswordLink(
	ctx context.Context,
	user entity.User,
	ttl time.Duration,
	compose func(appURL, token string, ttl time.Duration) entity.Mail,
) {
	u.sendLink(ctx, user, entity.EmailTokenSetPassword, ttl, func(token string) entity.Mail {
		return compose(u.appPublicURL, token, ttl)
	})
}

func (u *accountEmailInteractor) sendLink(
	ctx context.Context,
	user entity.User,
	purpose entity.EmailTokenPurpose,
	ttl time.Duration,
	compose func(token string) entity.Mail,
) {
	token, err := randomToken(32)
	if err == nil {
		now := time.Now().UTC()
		err = u.tokens.Create(ctx, entity.EmailToken{
			ID:        uuid.NewString(),
			UserID:    user.Id,
			Purpose:   purpose,
			Email:     user.Email,
			TokenHash: entity.HashToken(token),
			CreatedAt: now,
			ExpiresAt: now.Add(ttl),
		})
	}
	if err != nil {
		u.logger.Error("Mail not sent", "purpose", string(purpose), "user_id", user.Id, "err", err)
		return
	}
	u.deliver(ctx, user, string(purpose), compose(token))
}

func (u *accountEmailInteractor) deliver(ctx context.Context, user entity.User, purpose string, mail entity.Mail) {
	mail.To = user.Email
	if err := u.mailer.Send(ctx, mail); err != nil {
		u.logger.Error("Mail not sent", "purpose", purpose, "user_id", user.Id, "err", err)
		return
	}
	u.logger.Info("Mail sent", "purpose", purpose, "user_id", user.Id)
}
