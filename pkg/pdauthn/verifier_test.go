package pdauthn

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
)

const secret = "secret"

func sign(t *testing.T, method jwt.SigningMethod, key any, change func(*Claims)) string {
	t.Helper()
	claims := Claims{
		UserID: 7, Username: "ann", ActiveTenantID: "t1", SessionID: "s1", Key: "k1",
		SessionPolicy: []PolicyStatement{{
			Effect: "allow", ActionPattern: "design:*", ResourcePattern: "*",
			Conditions: []PolicyCondition{{Operator: "equals", Key: "store", Value: "s"}},
		}},
		SessionTags:      map[string]string{"team": "art"},
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}
	if change != nil {
		change(&claims)
	}
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	require.NoError(t, err)
	return token
}

func TestAGoodTokenGivesItsClaims(t *testing.T) {
	t.Parallel()
	token := sign(t, jwt.SigningMethodHS256, []byte(secret), nil)
	for name, verifier := range map[string]*Verifier{
		"with a key":    NewVerifier(Config{JWTSecret: secret, JWTKey: "k1"}),
		"without a key": NewVerifier(Config{JWTSecret: secret}),
	} {
		claims, err := verifier.ClaimsFromAccessToken(" " + token + "\n")
		require.NoError(t, err, name)
		assert.Equal(t, uint(7), claims.UserID)
		assert.Equal(t, "ann", claims.Username)
		assert.Equal(t, "t1", claims.ActiveTenantID)
		assert.Equal(t, "s1", claims.SessionID)
		assert.Equal(t, map[string]string{"team": "art"}, claims.SessionTags)
		require.Len(t, claims.SessionPolicy, 1)
		assert.Equal(t, "store", claims.SessionPolicy[0].Conditions[0].Key)
	}
}

func TestOtherTokensAreRefused(t *testing.T) {
	t.Parallel()
	good := sign(t, jwt.SigningMethodHS256, []byte(secret), nil)
	for name, token := range map[string]string{
		"nothing":       " ",
		"no token":      "abc",
		"changed":       good[:len(good)-4] + "AAAA",
		"other secret":  sign(t, jwt.SigningMethodHS256, []byte("other"), nil),
		"not signed":    sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, nil),
		"other method":  sign(t, jwt.SigningMethodHS512, []byte(secret), nil),
		"other key":     sign(t, jwt.SigningMethodHS256, []byte(secret), func(c *Claims) { c.Key = "k2" }),
		"no key":        sign(t, jwt.SigningMethodHS256, []byte(secret), func(c *Claims) { c.Key = "" }),
		"expired":       sign(t, jwt.SigningMethodHS256, []byte(secret), func(c *Claims) { c.ExpiresAt = at(-time.Minute) }),
		"not valid yet": sign(t, jwt.SigningMethodHS256, []byte(secret), func(c *Claims) { c.NotBefore = at(time.Minute) }),
	} {
		claims, err := NewVerifier(Config{JWTSecret: secret, JWTKey: "k1"}).ClaimsFromAccessToken(token)
		require.Error(t, err, name)
		assert.Nil(t, claims, name)
	}
}

func at(after time.Duration) *jwt.NumericDate {
	return jwt.NewNumericDate(time.Now().Add(after))
}

// A service that starts without its secret must not trust tokens that anybody can make.
func TestWithoutASecretNothingIsTrusted(t *testing.T) {
	t.Parallel()
	_, err := NewVerifier(Config{}).ClaimsFromTokenString(sign(t, jwt.SigningMethodHS256, []byte(""), nil))
	require.EqualError(t, err, "missing JWT secret")
}

func TestClaimsFromContext(t *testing.T) {
	t.Parallel()
	verifier := NewVerifier(Config{JWTSecret: secret})
	token := sign(t, jwt.SigningMethodHS256, []byte(secret), nil)
	for header, message := range map[string]string{
		"Bearer " + token:    "",
		"  bearer  " + token: "",
		"":                   "invalid authorization header",
		"Bearer":             "invalid authorization header",
		token:                "invalid authorization header",
		"Basic " + token:     "invalid authorization header",
		"Bearer abc":         "invalid access token",
	} {
		ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", header))
		claims, err := verifier.ClaimsFromContext(ctx)
		if message != "" {
			require.EqualError(t, err, message, header)
			continue
		}
		require.NoError(t, err, header)
		assert.Equal(t, uint(7), claims.UserID)
	}
	_, err := verifier.ClaimsFromContext(context.Background())
	require.EqualError(t, err, "missing request metadata")
	_, err = verifier.ClaimsFromContext(metadata.NewIncomingContext(t.Context(), metadata.MD{}))
	require.EqualError(t, err, "missing authorization header")
}
