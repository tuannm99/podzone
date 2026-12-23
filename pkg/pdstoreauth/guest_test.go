package pdstoreauth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pbauthv1 "github.com/tuannm99/podzone/pkg/api/proto/auth/v1"
	"github.com/tuannm99/podzone/pkg/pdauthn"
)

// Acceptance criteria 9 and 10 of PZEP-0028.
func TestGuests(t *testing.T) {
	t.Parallel()
	secret := strings.Repeat("g", 32)
	guests, err := NewGuests(secret, "secret")
	require.NoError(t, err)
	others, err := NewGuests(strings.Repeat("o", 32), "secret")
	require.NoError(t, err)
	issue := func(from *Guests, lifetime time.Duration) string {
		token, err := from.Issue(time.Now().Add(-time.Minute), lifetime)
		require.NoError(t, err)
		return token
	}
	forUsers, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: "podzone-design", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(secret))
	require.NoError(t, err)

	iam := &fakeIAM{membership: "active", allowed: true}
	authorizer := &iamAuthorizer{
		guests:   guests,
		verifier: pdauthn.NewVerifier(pdauthn.Config{JWTSecret: "secret"}),
		auth:     fakeAuth{session: &pbauthv1.Session{Status: "active", UserId: 7, ActiveTenantId: "t1"}},
		iam:      iam,
	}
	with := func(token string) context.Context {
		return metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+token))
	}
	guest := with(issue(guests, time.Hour))
	for name, test := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"guest":          {guest, codes.OK},
		"user":           {signedIn(t, "secret", jwt.SigningMethodHS256), codes.OK},
		"after the end":  {with(issue(guests, time.Second)), codes.Unauthenticated},
		"other secret":   {with(issue(others, time.Hour)), codes.Unauthenticated},
		"other audience": {with(forUsers), codes.Unauthenticated},
		"nobody":         {t.Context(), codes.Unauthenticated},
	} {
		assert.Equal(t, test.want, status.Code(authorizer.RequireViewer(test.ctx)), name)
	}

	// Everything else is closed for a guest.
	assert.Equal(t, codes.Unauthenticated, status.Code(authorizer.RequireStore(guest, "t1", "s1", "store_config:read")))
	assert.Equal(t, codes.Unauthenticated, status.Code(authorizer.RequireTenant(guest, "t1", "partner:read")))
	_, err = pdauthn.NewVerifier(pdauthn.Config{JWTSecret: "secret"}).ClaimsFromContext(guest)
	require.Error(t, err)

	authorizer.guests = nil
	assert.Equal(t, codes.Unauthenticated, status.Code(authorizer.RequireViewer(guest)), "guests are switched off")
	_, err = NewGuests("short", "secret")
	require.Error(t, err)
	_, err = NewGuests(secret, secret)
	require.Error(t, err)
}
