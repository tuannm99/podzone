package entity

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	Id          uint      `json:"id"`
	Username    string    `json:"username"`
	Password    string    `json:"password"`
	Email       string    `json:"email"`
	FullName    string    `json:"full_name"`
	MiddleName  string    `json:"middle_name"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Address     string    `json:"address"`
	Age         uint8     `json:"age"`
	InitialFrom string    `json:"initial_from"`
	Dob         time.Time `json:"dob"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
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

func CheckPassword(hashedPassword, plainPassword string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
	if err != nil {
		return ErrWrongPassword
	}

	return nil
}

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
	ErrWrongPassword     = errors.New("wrong password")
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrInvalidUsername   = errors.New("username must not contain '@'")
	ErrInvalidEmail      = errors.New("email must contain '@'")

	ErrOAuthSessionExpired  = errors.New("oauth sign-in session is missing or expired")
	ErrOAuthEmailUnverified = errors.New("oauth provider does not report a verified email")
	ErrOAuthAccountExists   = errors.New("email already belongs to another account")
)
