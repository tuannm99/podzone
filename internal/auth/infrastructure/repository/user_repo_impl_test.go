package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/domain"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/migrations"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/testkit"
)

type nopLogger = pdlog.NopLogger

func setupRepo(t *testing.T) (*UserRepositoryImpl, *sqlx.DB) {
	t.Helper()

	db := testkit.PostgresDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, migrations.Apply(ctx, db.DB, "postgres"))

	truncateUsers(t, db)

	repo := NewUserRepositoryImpl(UserRepoParams{
		Logger: nopLogger{},
		DB:     db,
	})
	return repo, db
}

func truncateUsers(t *testing.T, db *sqlx.DB) {
	t.Helper()
	_, err := db.Exec(`TRUNCATE TABLE users RESTART IDENTITY CASCADE`)
	require.NoError(t, err)
}

func insertUser(t *testing.T, db *sqlx.DB, u entity.User) uint {
	t.Helper()
	if u.Username == "" {
		u.Username = "user"
	}
	if u.Email == "" {
		u.Email = "user@example.com"
	}
	if u.Password == "" {
		u.Password = "pw"
	}

	var id uint
	err := db.Get(
		&id,
		`INSERT INTO users (username, email, password) VALUES ($1, $2, $3) RETURNING id`,
		u.Username,
		u.Email,
		u.Password,
	)
	require.NoError(t, err)
	return id
}

func Test_isUniqueViolation_Table(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"duplicate key", errors.New("duplicate key value violates unique constraint"), true},
		{"unique constraint", errors.New("unique constraint"), true},
		{"other", errors.New("other"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isUniqueViolation(tc.err))
		})
	}
}

func TestUserRepository_GetByUsernameOrEmail(t *testing.T) {
	repo, db := setupRepo(t)

	id := insertUser(t, db, entity.User{Username: "jdoe", Email: "a@b.com"})

	u, err := repo.GetByUsernameOrEmail("a@b.com")
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, id, u.Id)
}

func TestUserRepository_GetByUsernameOrEmail_NotFound(t *testing.T) {
	repo, _ := setupRepo(t)

	u, err := repo.GetByUsernameOrEmail("missing")
	require.ErrorIs(t, err, entity.ErrUserNotFound)
	require.Nil(t, u)
}

func TestUserRepository_GetByUsername_IgnoresEmail(t *testing.T) {
	repo, db := setupRepo(t)
	insertUser(t, db, entity.User{Username: "someone", Email: "google_1"})

	u, err := repo.GetByUsername("google_1")
	require.ErrorIs(t, err, entity.ErrUserNotFound)
	require.Nil(t, u)

	id := insertUser(t, db, entity.User{Username: "google_1", Email: "a@b.com"})
	u, err = repo.GetByUsername("google_1")
	require.NoError(t, err)
	require.Equal(t, id, u.Id)
}

func TestUserRepository_GoogleSignIn(t *testing.T) {
	repo, db := setupRepo(t)
	uc := domain.NewUserUsecase(repo)
	google := func(sub, email string) entity.User {
		return entity.User{
			Username:    entity.GoogleUsernamePrefix + sub,
			Email:       email,
			FullName:    "Name " + sub,
			InitialFrom: entity.UserSourceGoogle,
		}
	}

	first, err := uc.CreateNewAfterAuthCallback(google("1", "one@x.io"))
	require.NoError(t, err)
	second, err := uc.CreateNewAfterAuthCallback(google("2", "two@x.io"))
	require.NoError(t, err)
	require.NotEqual(t, first.Id, second.Id)

	again, err := uc.CreateNewAfterAuthCallback(google("1", "renamed@x.io"))
	require.NoError(t, err)
	require.Equal(t, first.Id, again.Id)
	require.Equal(t, "Name 1", again.FullName)

	insertUser(t, db, entity.User{Username: "owner", Email: "owner@x.io"})
	_, err = uc.CreateNewAfterAuthCallback(google("3", "owner@x.io"))
	require.ErrorIs(t, err, entity.ErrOAuthAccountExists)
}

func TestUserRepository_InvitedUserClaimsAccountWithGoogle(t *testing.T) {
	repo, db := setupRepo(t)
	uc := domain.NewUserUsecase(repo)
	google := func(sub, email string) entity.User {
		return entity.User{
			Username:    entity.GoogleUsernamePrefix + sub,
			Email:       email,
			FullName:    "Name " + sub,
			InitialFrom: entity.UserSourceGoogle,
		}
	}

	// More than one person can be invited.
	bob, err := repo.CreateByEmailIfNotExisted("Bob@x.io")
	require.NoError(t, err)
	eve, err := repo.CreateByEmailIfNotExisted("eve@x.io")
	require.NoError(t, err)
	require.NotEqual(t, bob.Id, eve.Id)

	claimed, err := uc.CreateNewAfterAuthCallback(google("1", "bob@x.io"))
	require.NoError(t, err)
	require.Equal(t, bob.Id, claimed.Id)
	require.Equal(t, "google_1", claimed.Username)
	require.Equal(t, "Name 1", claimed.FullName)

	// Claimed once: another Google account with the same email is refused.
	_, err = uc.CreateNewAfterAuthCallback(google("2", "Bob@x.io"))
	require.ErrorIs(t, err, entity.ErrOAuthAccountExists)

	// A row created before invited usernames existed.
	var old uint
	require.NoError(t, db.Get(
		&old, `INSERT INTO users (email, initial_from) VALUES ('old@x.io', 'google') RETURNING id`,
	))
	claimed, err = uc.CreateNewAfterAuthCallback(google("3", "old@x.io"))
	require.NoError(t, err)
	require.Equal(t, old, claimed.Id)
}

func TestUserRepository_ClaimInvited_RefusesAccountsWithAnOwner(t *testing.T) {
	repo, db := setupRepo(t)
	rows := []struct{ username, email, password, source string }{
		{"owner", "password@x.io", "hash", "podzone"},
		// Registered with an empty password: its owner still holds a session.
		{"", "empty-password@x.io", "", "podzone"},
		{"invited_1", "invited-with-password@x.io", "hash", "google"},
		{"google_1", "google@x.io", "", "google"},
	}
	for _, r := range rows {
		_, err := db.Exec(
			`INSERT INTO users (username, email, password, initial_from) VALUES ($1, $2, $3, $4)`,
			r.username, r.email, r.password, r.source,
		)
		require.NoError(t, err)
		_, err = repo.ClaimInvited(entity.User{Username: "google_9", Email: r.email})
		require.ErrorIs(t, err, entity.ErrUserNotFound, r.email)
	}
}

func TestUserRepository_EmailIsNotTakenOverByAUsername(t *testing.T) {
	repo, db := setupRepo(t)
	insertUser(t, db, entity.User{Username: "bob@x.io", Email: "other@x.io"})
	insertUser(t, db, entity.User{Username: "someone", Email: "alice"})

	_, err := repo.GetByEmail("bob@x.io")
	require.ErrorIs(t, err, entity.ErrUserNotFound)

	bob, err := repo.CreateByEmailIfNotExisted("bob@x.io")
	require.NoError(t, err)
	require.Equal(t, "bob@x.io", bob.Email)
	found, err := repo.GetByUsernameOrEmail("bob@x.io")
	require.NoError(t, err)
	require.Equal(t, bob.Id, found.Id)

	alice := insertUser(t, db, entity.User{Username: "alice", Email: "alice@x.io"})
	found, err = repo.GetByUsernameOrEmail("alice")
	require.NoError(t, err)
	require.Equal(t, alice, found.Id)

	// An older account whose username is an email can still be found by it.
	old := insertUser(t, db, entity.User{Username: "old@x.io", Email: "new@x.io"})
	found, err = repo.GetByUsernameOrEmail("old@x.io")
	require.NoError(t, err)
	require.Equal(t, old, found.Id)
}

func TestUserRepository_ListSearchesAndPaginates(t *testing.T) {
	repo, db := setupRepo(t)

	insertUser(t, db, entity.User{Username: "alice", Email: "alice@example.com"})
	insertUser(t, db, entity.User{Username: "alina", Email: "alina@example.com"})
	insertUser(t, db, entity.User{Username: "bob", Email: "bob@example.com"})

	page, err := repo.List(context.Background(), collection.Query{
		Page:          2,
		PageSize:      1,
		Search:        "ali",
		SortBy:        "username",
		SortDirection: collection.SortAscending,
	})

	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "alina", page.Items[0].Username)
	require.Equal(t, int64(2), page.Total)
	require.Equal(t, 2, page.TotalPages)
	require.False(t, page.HasNext)
	require.True(t, page.HasPrevious)
	require.Empty(t, page.Items[0].Password)
}

// IAM restricts a list to the members of a workspace by adding a filter, so a
// second filter on the same field must narrow the result, not replace the first.
func TestUserRepository_ListRequiresEveryFilter(t *testing.T) {
	repo, db := setupRepo(t)
	alice := fmt.Sprint(insertUser(t, db, entity.User{Username: "alice", Email: "alice@example.com"}))
	bob := fmt.Sprint(insertUser(t, db, entity.User{Username: "bob", Email: "bob@example.com"}))
	carol := fmt.Sprint(insertUser(t, db, entity.User{Username: "carol", Email: "carol@example.com"}))

	page, err := repo.List(context.Background(), collection.Query{
		Search: "example.com",
		Filters: []collection.Filter{
			{Field: "id", Operator: collection.FilterIn, Values: []string{bob, carol}},
			{Field: "id", Operator: collection.FilterIn, Values: []string{alice, bob}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, "bob", page.Items[0].Username)
}

func TestUserRepository_GetByID(t *testing.T) {
	repo, db := setupRepo(t)

	id := insertUser(t, db, entity.User{Username: "jdoe", Email: "jdoe@example.com"})

	u, err := repo.GetByID(strconv.FormatUint(uint64(id), 10))
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, id, u.Id)
}

func TestUserRepository_GetByID_NotFound(t *testing.T) {
	repo, _ := setupRepo(t)

	u, err := repo.GetByID("9999")
	require.ErrorIs(t, err, entity.ErrUserNotFound)
	require.Nil(t, u)
}

func TestUserRepository_Create(t *testing.T) {
	repo, _ := setupRepo(t)

	out, err := repo.Create(entity.User{
		Username: "jdoe",
		Email:    "jdoe@example.com",
		Password: "secret",
		FullName: "John Doe",
		Age:      30,
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.NotZero(t, out.Id)
}

func TestUserRepository_Create_UniqueViolation(t *testing.T) {
	repo, db := setupRepo(t)

	_ = insertUser(t, db, entity.User{Username: "dup", Email: "dup@example.com"})

	out, err := repo.Create(entity.User{Username: "dup2", Email: "dup@example.com"})
	require.ErrorIs(t, err, entity.ErrUserAlreadyExists)
	require.Nil(t, out)
}

func TestUserRepository_Update_EarlyReturn(t *testing.T) {
	repo, _ := setupRepo(t)

	require.ErrorIs(t, repo.Update(entity.User{Id: 0}), entity.ErrUserNotFound)
	require.NoError(t, repo.Update(entity.User{Id: 1}))
}

func TestUserRepository_Update(t *testing.T) {
	repo, db := setupRepo(t)

	id := insertUser(t, db, entity.User{Username: "jdoe", Email: "jdoe@example.com"})

	err := repo.Update(entity.User{
		Id:       id,
		FullName: "John X",
		Age:      31,
	})
	require.NoError(t, err)

	var fullName string
	var age int
	err = db.Get(&fullName, `SELECT full_name FROM users WHERE id=$1`, id)
	require.NoError(t, err)
	require.Equal(t, "John X", fullName)

	err = db.Get(&age, `SELECT age FROM users WHERE id=$1`, id)
	require.NoError(t, err)
	require.Equal(t, 31, age)
}

func TestUserRepository_Update_NotFound(t *testing.T) {
	repo, _ := setupRepo(t)

	err := repo.Update(entity.User{Id: 9999, Email: "x@example.com"})
	require.ErrorIs(t, err, entity.ErrUserNotFound)
}

func TestUserRepository_Update_UniqueViolation(t *testing.T) {
	repo, db := setupRepo(t)

	id1 := insertUser(t, db, entity.User{Username: "u1", Email: "u1@example.com"})
	_ = insertUser(t, db, entity.User{Username: "u2", Email: "u2@example.com"})

	err := repo.Update(entity.User{Id: id1, Email: "u2@example.com"})
	require.ErrorIs(t, err, entity.ErrUserAlreadyExists)
}

func TestUserRepository_UpdateById(t *testing.T) {
	repo, db := setupRepo(t)

	id := insertUser(t, db, entity.User{Username: "u", Email: "u@example.com"})

	err := repo.UpdateById(id, entity.User{FullName: "A"})
	require.NoError(t, err)

	var fullName string
	err = db.Get(&fullName, `SELECT full_name FROM users WHERE id=$1`, id)
	require.NoError(t, err)
	require.Equal(t, "A", fullName)
}
