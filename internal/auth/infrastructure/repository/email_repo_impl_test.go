package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/migrations"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

type tokenFixture struct {
	users  *UserRepositoryImpl
	tokens *EmailTokenRepositoryImpl
	db     *sqlx.DB
}

func newTokenFixture(t *testing.T) tokenFixture {
	t.Helper()
	users, db := setupRepo(t)
	return tokenFixture{
		users:  users,
		tokens: NewEmailTokenRepositoryImpl(UserRepoParams{Logger: nopLogger{}, DB: db}),
		db:     db,
	}
}

func (f tokenFixture) register(t *testing.T, name string) *entity.User {
	t.Helper()
	user, err := f.users.Create(entity.User{
		Username: name, Email: name + "@x.io", Password: "old password", InitialFrom: entity.UserSourcePodzone,
	})
	require.NoError(t, err)
	require.False(t, user.EmailVerified)
	return user
}

// issue stores a token and returns its hash.
func (f tokenFixture) issue(
	t *testing.T,
	user *entity.User,
	purpose entity.EmailTokenPurpose,
	ttl time.Duration,
) string {
	t.Helper()
	hash := uuid.NewString()
	now := time.Now().UTC()
	require.NoError(t, f.tokens.Create(context.Background(), entity.EmailToken{
		ID: uuid.NewString(), UserID: user.Id, Purpose: purpose, Email: user.Email,
		TokenHash: hash, CreatedAt: now, ExpiresAt: now.Add(ttl),
	}))
	return hash
}

func (f tokenFixture) reload(t *testing.T, user *entity.User) *entity.User {
	t.Helper()
	found, err := f.users.GetByEmail(user.Email)
	require.NoError(t, err)
	return found
}

func TestEmailToken_VerifyEmail(t *testing.T) {
	f := newTokenFixture(t)
	ctx := context.Background()
	bob, eve := f.register(t, "bob"), f.register(t, "eve")
	hash := f.issue(t, bob, entity.EmailTokenVerify, time.Hour)

	// Someone else's session cannot use the link, and does not use it up.
	require.ErrorIs(t, f.tokens.VerifyEmail(ctx, eve.Id, hash), entity.ErrEmailTokenInvalid)
	require.False(t, f.reload(t, bob).EmailVerified)

	require.NoError(t, f.tokens.VerifyEmail(ctx, bob.Id, hash))
	require.True(t, f.reload(t, bob).EmailVerified)
	require.False(t, f.reload(t, eve).EmailVerified)
	require.ErrorIs(t, f.tokens.VerifyEmail(ctx, bob.Id, hash), entity.ErrEmailTokenInvalid)
}

func TestEmailToken_UnusableTokens(t *testing.T) {
	f := newTokenFixture(t)
	ctx := context.Background()
	bob := f.register(t, "bob")
	refused := func(name, hash string) {
		t.Helper()
		_, err := f.tokens.GetUser(ctx, entity.EmailTokenSetPassword, hash)
		require.ErrorIs(t, err, entity.ErrEmailTokenInvalid, name)
		require.ErrorIs(t, f.tokens.ResetPassword(ctx, hash, "new password"), entity.ErrEmailTokenInvalid, name)
	}

	refused("unknown", "nothing")
	refused("expired", f.issue(t, bob, entity.EmailTokenSetPassword, -time.Second))
	refused("for another purpose", f.issue(t, bob, entity.EmailTokenVerify, time.Hour))

	replaced := f.issue(t, bob, entity.EmailTokenSetPassword, time.Hour)
	current := f.issue(t, bob, entity.EmailTokenSetPassword, time.Hour)
	refused("replaced", replaced)

	_, err := f.db.Exec(`UPDATE users SET email = 'moved@x.io' WHERE id = $1`, bob.Id)
	require.NoError(t, err)
	refused("email changed since", current)
}

func TestEmailToken_ResetPasswordEndsEverySession(t *testing.T) {
	f := newTokenFixture(t)
	ctx := context.Background()
	params := UserRepoParams{Logger: nopLogger{}, DB: f.db}
	sessions, refreshTokens := NewSessionRepositoryImpl(params), NewRefreshTokenRepositoryImpl(params)
	bob, eve := f.register(t, "bob"), f.register(t, "eve")
	now := time.Now().UTC()
	for _, user := range []*entity.User{bob, eve} {
		require.NoError(t, sessions.Create(ctx, entity.Session{
			ID: user.Username, UserID: user.Id, Status: entity.SessionStatusActive,
			CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour),
		}))
		require.NoError(t, refreshTokens.Create(ctx, entity.RefreshToken{
			ID: user.Username, SessionID: user.Username, TokenHash: user.Username,
			CreatedAt: now, UpdatedAt: now, ExpiresAt: now.Add(time.Hour),
		}))
	}

	hash := f.issue(t, bob, entity.EmailTokenSetPassword, time.Hour)
	require.NoError(t, f.tokens.ResetPassword(ctx, hash, "new password"))

	after := f.reload(t, bob)
	require.NoError(t, entity.CheckPassword(after.Password, "new password"))
	require.Equal(t, "bob", after.Username)
	require.True(t, after.EmailVerified)

	for name, revoked := range map[string]bool{"bob": true, "eve": false} {
		session, err := sessions.GetByID(ctx, name)
		require.NoError(t, err)
		require.Equal(t, revoked, session.Status == entity.SessionStatusRevoked, name)
		token, err := refreshTokens.GetByTokenHash(ctx, name)
		require.NoError(t, err)
		require.Equal(t, revoked, token.RevokedAt != nil, name)
	}
}

func TestEmailToken_WorksOnceWhenUsedTwiceAtOnce(t *testing.T) {
	f := newTokenFixture(t)
	hash := f.issue(t, f.register(t, "bob"), entity.EmailTokenSetPassword, time.Hour)

	errs := make([]error, 5)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = f.tokens.ResetPassword(context.Background(), hash, "new password") })
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, entity.ErrEmailTokenInvalid)
	}
	require.Equal(t, 1, succeeded)
}

func TestEmailToken_ClaimWithPassword(t *testing.T) {
	f := newTokenFixture(t)
	ctx := context.Background()
	f.register(t, "bob")
	invited, err := f.users.CreateByEmailIfNotExisted("new@x.io")
	require.NoError(t, err)
	require.True(t, invited.IsUnclaimed())
	hash := f.issue(t, invited, entity.EmailTokenSetPassword, time.Hour)

	// A failed attempt leaves the link usable.
	require.ErrorIs(t, f.tokens.ClaimWithPassword(ctx, hash, "bob", "password"), entity.ErrUsernameExisted)
	require.ErrorIs(t, f.tokens.ResetPassword(ctx, hash, "password"), entity.ErrEmailTokenInvalid)

	require.NoError(t, f.tokens.ClaimWithPassword(ctx, hash, "alice", "password"))
	alice := f.reload(t, invited)
	require.Equal(t, invited.Id, alice.Id)
	require.Equal(t, "alice", alice.Username)
	require.Equal(t, entity.UserSourcePodzone, alice.InitialFrom)
	require.True(t, alice.EmailVerified)
	require.False(t, alice.IsUnclaimed())
	require.NoError(t, entity.CheckPassword(alice.Password, "password"))
}

func TestEmailToken_NeverGivesAGoogleAccountAPassword(t *testing.T) {
	f := newTokenFixture(t)
	ctx := context.Background()
	invited, err := f.users.CreateByEmailIfNotExisted("new@x.io")
	require.NoError(t, err)
	hash := f.issue(t, invited, entity.EmailTokenSetPassword, time.Hour)

	// The person signs in with Google before opening the mail.
	claimed, err := f.users.ClaimInvited(entity.User{Username: "google_1", Email: "new@x.io"})
	require.NoError(t, err)
	require.True(t, claimed.EmailVerified)

	require.ErrorIs(t, f.tokens.ClaimWithPassword(ctx, hash, "alice", "password"), entity.ErrEmailTokenInvalid)
	require.ErrorIs(t, f.tokens.ResetPassword(ctx, hash, "password"), entity.ErrEmailTokenInvalid)
	require.Empty(t, f.reload(t, invited).Password)
}

func TestMigration_MarksOnlyGoogleAccountsVerified(t *testing.T) {
	f := newTokenFixture(t)
	goose.SetBaseFS(migrations.MigrationsFS)
	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.DownTo(f.db.DB, "authsql", 24))
	for _, row := range [][3]string{
		{"google_1", "g@x.io", "google"},
		{"invited_1", "i@x.io", "google"},
		{"bob", "bob@x.io", "podzone"},
	} {
		_, err := f.db.Exec(
			`INSERT INTO users (username, email, initial_from) VALUES ($1, $2, $3)`, row[0], row[1], row[2],
		)
		require.NoError(t, err)
	}
	require.NoError(t, migrations.Apply(context.Background(), f.db.DB, "postgres"))

	var verified []string
	require.NoError(t, f.db.Select(&verified, `SELECT username FROM users WHERE email_verified_at IS NOT NULL`))
	require.Equal(t, []string{"google_1"}, verified)
}

func TestEmailLimiter(t *testing.T) {
	_, client := setupOauthStateRepo(t)
	if client == nil {
		return
	}
	limiter := NewEmailLimiterImpl(OauthStateRepoParams{RedisClient: redis.Cmdable(client), Logger: pdlog.NopLogger{}})
	ctx := context.Background()
	allow := func(email string) bool {
		t.Helper()
		allowed, err := limiter.Allow(ctx, email)
		require.NoError(t, err)
		return allowed
	}
	hourKey := emailLimitPrefix + entity.HashToken("bob@x.io") + ":hour"
	minuteKey := emailLimitPrefix + entity.HashToken("bob@x.io") + ":minute"

	require.True(t, allow("bob@x.io"))
	require.False(t, allow("bob@x.io"), "twice in a minute")
	require.False(t, allow(" Bob@X.io "), "same address written differently")
	require.True(t, allow("eve@x.io"))

	for i := 2; i <= 6; i++ {
		require.NoError(t, client.Del(ctx, minuteKey).Err()) // A minute passes.
		require.Equal(t, i <= 5, allow("bob@x.io"), "mail %d in the hour", i)
	}
	ttl, err := client.TTL(ctx, hourKey).Result()
	require.NoError(t, err)
	require.Positive(t, ttl)
	require.LessOrEqual(t, ttl, time.Hour)
}
