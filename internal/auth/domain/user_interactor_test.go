package domain

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	outputmocks "github.com/tuannm99/podzone/internal/auth/domain/outputport/mocks"
)

func TestUserUsecase_CreateNew_DelegatesToRepo(t *testing.T) {
	repo := &outputmocks.MockUserRepository{}
	uc := NewUserUsecase(repo)

	in := entity.User{Email: "x@x.io", Username: "x"}
	out := &entity.User{Id: 10, Email: "x@x.io", Username: "x"}

	repo.
		On("Create", in).
		Return(out, nil)

	got, err := uc.CreateNew(in)
	require.NoError(t, err)
	require.Equal(t, out, got)

	repo.AssertExpectations(t)
}

func TestUserUsecase_CreateNewAfterAuthCallback(t *testing.T) {
	in := entity.User{Username: "google_1", Email: "neo@mx.io", InitialFrom: entity.UserSourceGoogle}
	stored := &entity.User{Id: 99, Username: "google_1", Email: "old@mx.io", InitialFrom: entity.UserSourceGoogle}
	squatted := &entity.User{Id: 5, Username: "google_1", InitialFrom: entity.UserSourcePodzone}

	t.Run("returning user", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(stored, nil).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.NoError(t, err)
		require.Equal(t, stored, got)
	})

	t.Run("new user", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().ClaimInvited(in).Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().Create(in).Return(stored, nil).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.NoError(t, err)
		require.Equal(t, stored, got)
	})

	t.Run("invited user", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().ClaimInvited(in).Return(stored, nil).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.NoError(t, err)
		require.Equal(t, stored, got)
	})

	t.Run("concurrent first sign-in", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().ClaimInvited(in).Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().Create(in).Return(nil, entity.ErrUserAlreadyExists).Once()
		repo.EXPECT().GetByUsername("google_1").Return(stored, nil).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.NoError(t, err)
		require.Equal(t, stored, got)
	})

	t.Run("email belongs to another account", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(nil, entity.ErrUserNotFound).Twice()
		repo.EXPECT().ClaimInvited(in).Return(nil, entity.ErrUserNotFound).Once()
		repo.EXPECT().Create(in).Return(nil, entity.ErrUserAlreadyExists).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.ErrorIs(t, err, entity.ErrOAuthAccountExists)
		require.Nil(t, got)
	})

	t.Run("username taken by a password account", func(t *testing.T) {
		repo := outputmocks.NewMockUserRepository(t)
		repo.EXPECT().GetByUsername("google_1").Return(squatted, nil).Once()
		got, err := NewUserUsecase(repo).CreateNewAfterAuthCallback(in)
		require.ErrorIs(t, err, entity.ErrOAuthAccountExists)
		require.Nil(t, got)
	})
}

func TestUserUsecase_UpdateOne_DelegatesToRepo(t *testing.T) {
	repo := &outputmocks.MockUserRepository{}
	uc := NewUserUsecase(repo)

	id := uint(7)
	update := entity.User{FullName: "John Doe"}

	repo.
		On("UpdateById", id, mock.MatchedBy(func(u entity.User) bool {
			return u.FullName == "John Doe"
		})).
		Return(nil)

	err := uc.UpdateOne(id, update)
	require.NoError(t, err)

	repo.AssertExpectations(t)
}
