package pdstoreauth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	guestIssuer    = "podzone-design"
	guestAudience  = "podzone-guest"
	minGuestSecret = 32
)

// Guests issues and checks the tokens of visitors without an account (ADR-0010). They have a
// secret of their own, so nothing that reads the token of a user accepts them.
type Guests struct {
	secret []byte
}

// NewGuests returns nil without a secret. There are no guests then.
func NewGuests(secret string, userSecret string) (*Guests, error) {
	if secret == "" {
		return nil, nil
	}
	if len(secret) < minGuestSecret || secret == userSecret {
		return nil, errors.New("invalid config: guest_secret needs 32 characters and must not be the secret of users")
	}
	return &Guests{secret: []byte(secret)}, nil
}

func (g *Guests) Issue(now time.Time, lifetime time.Duration) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    guestIssuer,
		Audience:  jwt.ClaimStrings{guestAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
	}).SignedString(g.secret)
}

func (g *Guests) accepts(token string) bool {
	if g == nil {
		return false
	}
	_, err := jwt.ParseWithClaims(
		token, &jwt.RegisteredClaims{}, func(*jwt.Token) (any, error) { return g.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(guestIssuer), jwt.WithAudience(guestAudience), jwt.WithExpirationRequired(),
	)
	return err == nil
}
