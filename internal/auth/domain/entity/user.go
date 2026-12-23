package entity

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	Id            uint      `json:"id"`
	Username      string    `json:"username"`
	Password      string    `json:"password"`
	Email         string    `json:"email"`
	FullName      string    `json:"full_name"`
	MiddleName    string    `json:"middle_name"`
	FirstName     string    `json:"first_name"`
	LastName      string    `json:"last_name"`
	Address       string    `json:"address"`
	Age           uint8     `json:"age"`
	InitialFrom   string    `json:"initial_from"`
	EmailVerified bool      `json:"email_verified"`
	Dob           time.Time `json:"dob"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

const (
	UserSourcePodzone = "podzone"
	UserSourceGoogle  = "google"

	// GoogleUsernamePrefix is reserved: a Google account is stored under this
	// prefix followed by Google's stable subject id.
	GoogleUsernamePrefix = "google_"

	// InvitedUsernamePrefix is reserved: it marks an account created for an
	// email that somebody else added, which nobody has signed in to yet.
	InvitedUsernamePrefix = "invited_"
)

// IsReservedUsername reports whether registration must refuse the username.
func IsReservedUsername(username string) bool {
	return strings.HasPrefix(username, GoogleUsernamePrefix) ||
		strings.HasPrefix(username, InvitedUsernamePrefix)
}

// ValidateNewUsername keeps usernames and emails distinguishable: people are
// looked up by either one, for example when they are added to a workspace.
func ValidateNewUsername(username string) error {
	if username == "" || strings.Contains(username, "@") {
		return ErrInvalidUsername
	}
	if IsReservedUsername(username) {
		return ErrUsernameExisted
	}
	return nil
}

// IsUnclaimed reports whether the account was created for an email that
// somebody else added and nobody has signed in to it yet. Only the owner of the
// email can claim it.
func (u User) IsUnclaimed() bool {
	return u.Password == "" && u.InitialFrom == UserSourceGoogle &&
		// Accounts created before invited usernames existed have none.
		(u.Username == "" || strings.HasPrefix(u.Username, InvitedUsernamePrefix))
}

// CheckPassword takes as long for an empty hash as for a real one, so the
// response time does not tell which accounts have a password.
func CheckPassword(hashedPassword, plainPassword string) error {
	if hashedPassword == "" {
		_ = bcrypt.CompareHashAndPassword(placeholderHash(), []byte(plainPassword))
		return ErrWrongPassword
	}
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
	if err != nil {
		return ErrWrongPassword
	}

	return nil
}

var placeholderHash = sync.OnceValue(func() []byte {
	hashed, _ := bcrypt.GenerateFromPassword([]byte("placeholder"), bcrypt.DefaultCost)
	return hashed
})

func GeneratePasswordHash(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hashed), nil
}

var (
	ErrUsernameExisted   = errors.New("username existed")
	ErrEmailExisted      = errors.New("email existed")
	ErrInvalidUserID     = errors.New("user id is required")
	ErrUserNotFound      = errors.New("user not found")
	ErrWrongPassword     = errors.New("wrong username, email or password")
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrInvalidUsername   = errors.New("username is required and must not contain '@'")
	ErrInvalidEmail      = errors.New("email must contain '@'")

	ErrOAuthSessionExpired  = errors.New("oauth sign-in session is missing or expired")
	ErrOAuthEmailUnverified = errors.New("oauth provider does not report a verified email")
	ErrOAuthAccountExists   = errors.New("email already belongs to another account")
)
