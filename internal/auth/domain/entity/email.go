package entity

import (
	"errors"
	"time"
	"unicode/utf8"
)

type EmailTokenPurpose string

const (
	EmailTokenVerify      EmailTokenPurpose = "verify_email"
	EmailTokenSetPassword EmailTokenPurpose = "set_password"
)

const (
	minPasswordLength = 8
	// bcrypt refuses longer input.
	maxPasswordBytes = 72
)

// EmailToken is a one-time token mailed to an address. Using it proves that the
// person controls the address. Only the hash of the token is kept.
type EmailToken struct {
	ID        string
	UserID    uint
	Purpose   EmailTokenPurpose
	Email     string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Mail struct {
	To      string
	Subject string
	Body    string
}

var (
	ErrEmailTokenInvalid = errors.New("this link is invalid, already used or expired")
	ErrInvalidPassword   = errors.New("password must have at least 8 characters and at most 72 bytes")
	ErrTooManyEmails     = errors.New("an email was sent recently, wait a while and try again")
	ErrMailUnavailable   = errors.New("email cannot be sent right now")
)

func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength || len(password) > maxPasswordBytes {
		return ErrInvalidPassword
	}
	return nil
}
