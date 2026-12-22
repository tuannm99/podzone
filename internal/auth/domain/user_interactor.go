package domain

import (
	"errors"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/inputport"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
)

var _ inputport.UserUsecase = (*userUCImpl)(nil)

func NewUserUsecase(userRepo outputport.UserRepository) *userUCImpl {
	return &userUCImpl{
		userRepo: userRepo,
	}
}

type userUCImpl struct {
	userRepo outputport.UserRepository
}

func (uc *userUCImpl) CreateNew(user entity.User) (*entity.User, error) {
	return uc.userRepo.Create(user)
}

// CreateNewAfterAuthCallback returns the user of a Google account, creating it
// on first sign-in. The account is identified by username, never by email,
// except for an invited account that nobody owns yet.
func (uc *userUCImpl) CreateNewAfterAuthCallback(user entity.User) (*entity.User, error) {
	existing, err := uc.findGoogleUser(user.Username)
	if !errors.Is(err, entity.ErrUserNotFound) {
		return existing, err
	}

	// Safe to match by email only here: nobody can have signed in to an invited
	// account, and the caller has checked that Google verified the email.
	claimed, err := uc.userRepo.ClaimInvited(user)
	if err == nil {
		return claimed, nil
	}
	if !errors.Is(err, entity.ErrUserNotFound) && !errors.Is(err, entity.ErrUserAlreadyExists) {
		return nil, err
	}

	created, err := uc.userRepo.Create(user)
	if !errors.Is(err, entity.ErrUserAlreadyExists) {
		return created, err
	}

	// The conflict is either a concurrent sign-in of the same Google account,
	// or another account that already uses this email.
	existing, err = uc.findGoogleUser(user.Username)
	if errors.Is(err, entity.ErrUserNotFound) {
		return nil, entity.ErrOAuthAccountExists
	}
	return existing, err
}

func (uc *userUCImpl) findGoogleUser(username string) (*entity.User, error) {
	user, err := uc.userRepo.GetByUsername(username)
	if err != nil {
		return nil, err
	}
	if user.InitialFrom != entity.UserSourceGoogle {
		return nil, entity.ErrOAuthAccountExists
	}
	return user, nil
}

func (uc *userUCImpl) UpdateOne(id uint, user entity.User) error {
	return uc.userRepo.UpdateById(id, user)
}
