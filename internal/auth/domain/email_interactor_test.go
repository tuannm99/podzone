package domain

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/config"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/inputport"
	outputmocks "github.com/tuannm99/podzone/internal/auth/domain/outputport/mocks"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

// emailFixture runs background tasks at once and keeps what was sent.
type emailFixture struct {
	uc      *accountEmailInteractor
	users   *outputmocks.MockUserRepository
	tokens  *outputmocks.MockEmailTokenRepository
	stored  []entity.EmailToken
	mails   []entity.Mail
	counted []string
	// Settings a test may change.
	mailOff, overLimit, queueFull bool
	sendErr                       error
}

func newEmailFixture(t *testing.T) *emailFixture {
	t.Helper()
	f := &emailFixture{
		users:  outputmocks.NewMockUserRepository(t),
		tokens: outputmocks.NewMockEmailTokenRepository(t),
	}
	f.tokens.EXPECT().Create(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, token entity.EmailToken) error {
			f.stored = append(f.stored, token)
			return nil
		}).Maybe()
	mailer := outputmocks.NewMockMailer(t)
	mailer.EXPECT().Enabled().RunAndReturn(func() bool { return !f.mailOff }).Maybe()
	mailer.EXPECT().Send(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, mail entity.Mail) error {
			f.mails = append(f.mails, mail)
			return f.sendErr
		}).Maybe()
	limiter := outputmocks.NewMockEmailLimiter(t)
	limiter.EXPECT().Allow(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, email string) (bool, error) {
			f.counted = append(f.counted, email)
			return !f.overLimit, nil
		}).Maybe()
	background := outputmocks.NewMockBackgroundRunner(t)
	background.EXPECT().Run(mock.Anything).RunAndReturn(func(task func(context.Context)) bool {
		if f.queueFull {
			return false
		}
		task(context.Background())
		return true
	}).Maybe()
	f.uc = NewAccountEmailUsecase(
		f.users, f.tokens, mailer, limiter, background, pdlog.NopLogger{},
		config.AuthConfig{AppPublicURL: "https://app.example.com/"},
	)
	return f
}

// linkToken returns the token of the link that starts with prefix.
func linkToken(t *testing.T, mail entity.Mail, prefix string) string {
	t.Helper()
	_, rest, found := strings.Cut(mail.Body, prefix)
	require.True(t, found, mail.Body)
	token, _, _ := strings.Cut(rest, "\n")
	return token
}

var (
	ownedUser   = entity.User{Id: 7, Username: "bob", Password: "hash", Email: "bob@x.io", InitialFrom: "podzone"}
	invitedUser = entity.User{Id: 8, Username: "invited_1", Email: "new@x.io", InitialFrom: "google"}
	googleUser  = entity.User{Id: 9, Username: "google_1", Email: "g@x.io", InitialFrom: "google", EmailVerified: true}
)

func TestRegistered_SendsAVerificationLink(t *testing.T) {
	f := newEmailFixture(t)
	f.overLimit = true // The first mail is counted but never refused.
	f.uc.Registered(context.Background(), ownedUser)

	require.Equal(t, []string{"bob@x.io"}, f.counted)
	require.Len(t, f.mails, 1)
	require.Equal(t, "bob@x.io", f.mails[0].To)
	token := linkToken(t, f.mails[0], "https://app.example.com/verify-email#token=")
	require.Len(t, f.stored, 1)
	require.Equal(t, entity.HashToken(token), f.stored[0].TokenHash)
	require.NotContains(t, f.stored[0].TokenHash, token)
	require.Equal(t, entity.EmailTokenVerify, f.stored[0].Purpose)
	require.Equal(t, "bob@x.io", f.stored[0].Email)
	require.Equal(t, 24*time.Hour, f.stored[0].ExpiresAt.Sub(f.stored[0].CreatedAt))
}

func TestRegistered_NeverSendsWhenMailIsOff(t *testing.T) {
	f := newEmailFixture(t)
	f.mailOff = true
	f.uc.Registered(context.Background(), ownedUser)
	require.Empty(t, f.mails)
	require.Empty(t, f.stored)
}

func TestEnsureAccount(t *testing.T) {
	t.Run("new account gets a link to set a password", func(t *testing.T) {
		f := newEmailFixture(t)
		f.users.EXPECT().GetByEmail("new@x.io").Return(nil, entity.ErrUserNotFound)
		f.users.EXPECT().CreateByEmailIfNotExisted("new@x.io").Return(&invitedUser, nil)
		user, created, err := f.uc.EnsureAccount(context.Background(), "new@x.io")
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, invitedUser.Id, user.Id)
		linkToken(t, f.mails[0], "https://app.example.com/reset-password#new=1&token=")
		require.Equal(t, 7*24*time.Hour, f.stored[0].ExpiresAt.Sub(f.stored[0].CreatedAt))
	})
	t.Run("existing account gets no mail", func(t *testing.T) {
		f := newEmailFixture(t)
		f.users.EXPECT().GetByEmail("bob@x.io").Return(&ownedUser, nil)
		_, created, err := f.uc.EnsureAccount(context.Background(), "bob@x.io")
		require.NoError(t, err)
		require.False(t, created)
		require.Empty(t, f.mails)
	})
	t.Run("registered by its owner at the same moment", func(t *testing.T) {
		f := newEmailFixture(t)
		f.users.EXPECT().GetByEmail("bob@x.io").Return(nil, entity.ErrUserNotFound)
		f.users.EXPECT().CreateByEmailIfNotExisted("bob@x.io").Return(&ownedUser, nil)
		_, created, err := f.uc.EnsureAccount(context.Background(), "bob@x.io")
		require.NoError(t, err)
		require.False(t, created)
		require.Empty(t, f.mails)
	})
}

func TestSendVerification(t *testing.T) {
	cases := map[string]struct {
		user  entity.User
		setup func(*emailFixture)
		mails int
		err   error
	}{
		"sends":            {user: ownedUser, mails: 1},
		"already verified": {user: googleUser},
		"over the limit": {
			user: ownedUser, setup: func(f *emailFixture) { f.overLimit = true }, err: entity.ErrTooManyEmails,
		},
		"mail is off": {
			user: ownedUser, setup: func(f *emailFixture) { f.mailOff = true }, err: entity.ErrMailUnavailable,
		},
		"queue is full": {
			user: ownedUser, setup: func(f *emailFixture) { f.queueFull = true }, err: entity.ErrMailUnavailable,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEmailFixture(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			f.users.EXPECT().GetByID("7").Return(&tc.user, nil)
			require.ErrorIs(t, f.uc.SendVerification(context.Background(), 7), tc.err)
			require.Len(t, f.mails, tc.mails)
		})
	}
}

func TestForgotPassword_AnswersTheSameForEveryAddress(t *testing.T) {
	cases := map[string]struct {
		user *entity.User
		err  error
		link string
	}{
		"password account":  {user: &ownedUser, link: "/reset-password#token="},
		"invited account":   {user: &invitedUser, link: "/reset-password#new=1&token="},
		"google account":    {user: &googleUser, link: "/login"},
		"unknown address":   {err: entity.ErrUserNotFound},
		"database is down":  {err: errors.New("down")},
		"mail is not taken": {user: &ownedUser, link: "/reset-password#token="},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEmailFixture(t)
			if name == "mail is not taken" {
				f.sendErr = errors.New("smtp down")
			}
			f.users.EXPECT().GetByEmail("a@x.io").Return(tc.user, tc.err)
			require.NoError(t, f.uc.ForgotPassword(context.Background(), " a@x.io "))
			if tc.link == "" {
				require.Empty(t, f.mails)
				return
			}
			require.Len(t, f.mails, 1)
			require.Contains(t, f.mails[0].Body, "https://app.example.com"+tc.link)
			if tc.user == &googleUser {
				require.Empty(t, f.stored)
			} else {
				require.Equal(t, time.Hour, f.stored[0].ExpiresAt.Sub(f.stored[0].CreatedAt))
			}
		})
	}

	t.Run("over the limit", func(t *testing.T) {
		f := newEmailFixture(t)
		f.overLimit = true
		require.NoError(t, f.uc.ForgotPassword(context.Background(), "a@x.io"))
		require.Empty(t, f.mails)
	})
	t.Run("mail is off", func(t *testing.T) {
		f := newEmailFixture(t)
		f.mailOff = true
		require.ErrorIs(t, f.uc.ForgotPassword(context.Background(), "a@x.io"), entity.ErrMailUnavailable)
	})
}

func TestResetPassword(t *testing.T) {
	hash := entity.HashToken("t")
	reset := func(f *emailFixture, username, password string) error {
		return f.uc.ResetPassword(context.Background(), inputport.ResetPasswordCmd{
			Token: "t", Password: password, Username: username,
		})
	}

	t.Run("existing account keeps its username", func(t *testing.T) {
		f := newEmailFixture(t)
		f.tokens.EXPECT().GetUser(mock.Anything, entity.EmailTokenSetPassword, hash).Return(&ownedUser, nil)
		f.tokens.EXPECT().ResetPassword(mock.Anything, hash, "password").Return(nil)
		require.NoError(t, reset(f, "ignored", "password"))
	})
	t.Run("invited account needs a valid username", func(t *testing.T) {
		f := newEmailFixture(t)
		f.tokens.EXPECT().GetUser(mock.Anything, entity.EmailTokenSetPassword, hash).Return(&invitedUser, nil)
		require.ErrorIs(t, reset(f, "", "password"), entity.ErrInvalidUsername)
		require.ErrorIs(t, reset(f, "a@x.io", "password"), entity.ErrInvalidUsername)
		require.ErrorIs(t, reset(f, "google_1", "password"), entity.ErrUsernameExisted)
		f.tokens.EXPECT().ClaimWithPassword(mock.Anything, hash, "alice", "password").Return(nil)
		require.NoError(t, reset(f, " alice ", "password"))
	})
	t.Run("weak password does not use the token", func(t *testing.T) {
		require.ErrorIs(t, reset(newEmailFixture(t), "", "1234567"), entity.ErrInvalidPassword)
	})
	t.Run("unusable token", func(t *testing.T) {
		f := newEmailFixture(t)
		f.tokens.EXPECT().GetUser(mock.Anything, mock.Anything, hash).Return(nil, entity.ErrEmailTokenInvalid)
		require.ErrorIs(t, reset(f, "", "password"), entity.ErrEmailTokenInvalid)
	})
}
