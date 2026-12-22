package entity

import (
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/messaging"
)

// MemberPage is one page of a workspace's members with the people behind them.
type MemberPage struct {
	collection.Page[Membership]
	Users []User
	// RootUserID is the root of the workspace's organization, 0 when it has none.
	RootUserID uint
}

// DirectoryScope says whose users a directory request may see: everybody for the
// platform, otherwise only the members of the organization or tenant.
type DirectoryScope struct {
	Scope    string
	OrgID    string
	TenantID string
}

// MembershipState is what the member rules need to know. It is read under a lock
// on the tenant, so it still holds when the change is written.
type MembershipState struct {
	// Current is nil when the user is not a member.
	Current     *Membership
	OtherOwners int
	RootUserID  uint
}

// MembershipChange is written together with its event. A nil Membership removes
// the member and everything granted to them in the tenant.
type MembershipChange struct {
	Membership *Membership
	Event      messaging.OutboxRecord
}

func IsWorkspaceRole(roleName string) bool {
	switch roleName {
	case RoleTenantOwner, RoleTenantAdmin, RoleTenantEditor, RoleTenantViewer:
		return true
	default:
		return false
	}
}

// CheckOwnership refuses a change that takes the owner role from somebody who
// must keep it. nextRole is empty for a removal.
func (s MembershipState) CheckOwnership(userID uint, nextRole string) error {
	if nextRole == RoleTenantOwner {
		return nil
	}
	// The organization root keeps full access without a membership, so removing
	// it would only look like a removal.
	if s.RootUserID == userID {
		return ErrWorkspaceCreator
	}
	isOwner := s.Current != nil && s.Current.RoleName == RoleTenantOwner && s.Current.Status == MembershipStatusActive
	if isOwner && s.OtherOwners == 0 {
		return ErrLastOwner
	}
	return nil
}
