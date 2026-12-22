package outputport

import (
	"context"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/pkg/collection"
)

type UserRepository interface {
	GetByID(id string) (*entity.User, error)
	Create(e entity.User) (*entity.User, error)
	Update(e entity.User) error
	UpdateById(id uint, e entity.User) error
	CreateByEmailIfNotExisted(email string) (*entity.User, error)
	// ClaimInvited gives the account that CreateByEmailIfNotExisted made for
	// e.Email to its owner. It returns entity.ErrUserNotFound when there is no
	// such account, or when it already has a password or an owner.
	ClaimInvited(e entity.User) (*entity.User, error)
	GetByUsername(username string) (*entity.User, error)
	GetByEmail(email string) (*entity.User, error)
	// GetByUsernameOrEmail reads an identity with an '@' as an email first, and
	// any other identity as a username first.
	GetByUsernameOrEmail(identity string) (*entity.User, error)
	List(ctx context.Context, query collection.Query) (collection.Page[entity.User], error)
}
