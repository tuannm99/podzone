package entity

import "time"

type AuditLog struct {
	ID           string
	ActorUserID  uint
	Action       string
	ResourceType string
	ResourceID   string
	TenantID     string
	Status       string
	PayloadJSON  string
	CreatedAt    time.Time
}

type User struct {
	ID          uint
	Email       string
	Username    string
	DisplayName string
	// EmailVerified is true when the user has proven to own Email.
	EmailVerified bool
	// Unclaimed is true when nobody has signed in to the account yet, and only
	// the owner of Email can.
	Unclaimed bool
}

// CanReceiveAccessByEmail reports whether access given to the email reaches the
// person who owns it.
func (u User) CanReceiveAccessByEmail() bool {
	return u.EmailVerified || u.Unclaimed
}

type Permission struct {
	ID       uint64
	Name     string
	Resource string
	Action   string
}
