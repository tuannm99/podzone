package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/internal/auth/infrastructure/model"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/toolkit"
	"go.uber.org/fx"
)

var _ outputport.UserRepository = (*UserRepositoryImpl)(nil)

type UserRepoParams struct {
	fx.In
	Logger pdlog.Logger
	DB     *sqlx.DB `name:"sql-auth"`
}

type IAMUserRepoParams struct {
	fx.In
	Logger pdlog.Logger
	DB     *sqlx.DB `name:"sql-iam"`
}

func NewUserRepositoryImpl(p UserRepoParams) *UserRepositoryImpl {
	return &UserRepositoryImpl{
		logger: p.Logger,
		db:     p.DB,
	}
}

func NewIAMUserRepositoryImpl(p IAMUserRepoParams) *UserRepositoryImpl {
	return &UserRepositoryImpl{
		logger: p.Logger,
		db:     p.DB,
	}
}

type UserRepositoryImpl struct {
	logger pdlog.Logger
	db     *sqlx.DB `name:"sql-auth"`
}

// -------------------- Squirrel setup --------------------

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

var userColumns = []string{
	"id",
	"username",
	"email",
	"password",
	"full_name",
	"middle_name",
	"first_name",
	"last_name",
	"address",
	"initial_from",
	"age",
	"dob",
	"email_verified_at",
	"created_at",
	"updated_at",
}

var userDirectoryColumns = []string{
	"id",
	"username",
	"email",
	"full_name",
	"middle_name",
	"first_name",
	"last_name",
	"address",
	"initial_from",
	"age",
	"dob",
	"email_verified_at",
	"created_at",
	"updated_at",
}

// -------------------- helpers --------------------

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	// lib/pq or pgx both include similar phrases
	return strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint")
}

func hashIfSet(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return entity.GeneratePasswordHash(plain)
}

// -------------------- repository methods --------------------

// GetByUsernameOrEmail implements outputport.UserRepository.
func (u *UserRepositoryImpl) GetByUsernameOrEmail(identity string) (*entity.User, error) {
	first, second := u.GetByUsername, u.GetByEmail
	if strings.Contains(identity, "@") {
		first, second = second, first
	}
	user, err := first(identity)
	if errors.Is(err, entity.ErrUserNotFound) {
		return second(identity)
	}
	return user, err
}

// GetByEmail implements outputport.UserRepository.
func (u *UserRepositoryImpl) GetByEmail(email string) (*entity.User, error) {
	return u.getOne(sq.Eq{"email": email})
}

// GetByUsername implements outputport.UserRepository.
func (u *UserRepositoryImpl) GetByUsername(username string) (*entity.User, error) {
	return u.getOne(sq.Eq{"username": username})
}

func (u *UserRepositoryImpl) getOne(where sq.Sqlizer) (*entity.User, error) {
	ctx := context.Background()

	qb := psql.
		Select(userColumns...).
		From("users").
		Where(where).
		Limit(1)

	query, args, err := qb.ToSql()
	if err != nil {
		return nil, err
	}

	var m model.User
	if err := u.db.GetContext(ctx, &m, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrUserNotFound
		}
		return nil, err
	}
	return m.ToEntity()
}

func (u *UserRepositoryImpl) List(
	ctx context.Context,
	listQuery collection.Query,
) (collection.Page[entity.User], error) {
	spec := collectionSpec{
		searchColumns: []string{"username", "email", "full_name", "first_name", "last_name"},
		filterFields: map[string]collectionField{
			"id": {
				column:    "id",
				operators: operators(collection.FilterEqual, collection.FilterIn),
			},
			"username": {
				column: "username",
				operators: operators(
					collection.FilterEqual,
					collection.FilterContains,
					collection.FilterStartsWith,
				),
			},
			"email": {
				column: "email",
				operators: operators(
					collection.FilterEqual,
					collection.FilterContains,
					collection.FilterStartsWith,
				),
			},
			"initial_from": {
				column:    "initial_from",
				operators: operators(collection.FilterEqual, collection.FilterIn),
			},
			"created_at": {
				column: "created_at",
				operators: operators(
					collection.FilterGreaterThan,
					collection.FilterGreaterThanOrEqual,
					collection.FilterLessThan,
					collection.FilterLessThanOrEqual,
				),
			},
		},
		sortFields: map[string]string{
			"id":         "id",
			"username":   "username",
			"email":      "email",
			"full_name":  "full_name",
			"created_at": "created_at",
			"updated_at": "updated_at",
		},
		defaultSort: "created_at",
	}
	normalized, where, orderBy, err := buildCollectionQuery(listQuery, spec)
	if err != nil {
		return collection.Page[entity.User]{}, err
	}

	countBuilder := psql.Select("COUNT(*)").From("users")
	for _, clause := range where {
		countBuilder = countBuilder.Where(clause)
	}
	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return collection.Page[entity.User]{}, err
	}
	var total int64
	if err := u.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return collection.Page[entity.User]{}, err
	}

	queryBuilder := psql.
		Select(userDirectoryColumns...).
		From("users").
		OrderBy(orderBy, "id ASC").
		Limit(uint64(normalized.PageSize)).
		Offset(uint64(normalized.Offset()))
	for _, clause := range where {
		queryBuilder = queryBuilder.Where(clause)
	}
	querySQL, queryArgs, err := queryBuilder.ToSql()
	if err != nil {
		return collection.Page[entity.User]{}, err
	}
	var rows []model.User
	if err := u.db.SelectContext(ctx, &rows, querySQL, queryArgs...); err != nil {
		return collection.Page[entity.User]{}, err
	}
	users := make([]entity.User, 0, len(rows))
	for i := range rows {
		user, err := rows[i].ToEntity()
		if err != nil {
			return collection.Page[entity.User]{}, err
		}
		users = append(users, *user)
	}
	return collection.NewPage(users, total, normalized), nil
}

// Create implements outputport.UserRepository.
func (u *UserRepositoryImpl) Create(e entity.User) (*entity.User, error) {
	ctx := context.Background()

	m, err := toolkit.MapStruct[entity.User, model.User](e)
	if err != nil {
		return nil, err
	}

	if m.Password != "" {
		hashed, err := hashIfSet(m.Password)
		if err != nil {
			return nil, err
		}
		m.Password = hashed
	}
	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now
	if e.EmailVerified {
		m.EmailVerifiedAt = &now
	}

	qb := psql.
		Insert("users").
		Columns(
			"username", "email", "password",
			"full_name", "middle_name", "first_name", "last_name",
			"address", "initial_from", "age", "dob", "email_verified_at",
			"created_at", "updated_at",
		).
		Values(
			m.Username, m.Email, m.Password,
			m.FullName, m.MiddleName, m.FirstName, m.LastName,
			m.Address, m.InitialFrom, m.Age, m.Dob, m.EmailVerifiedAt,
			m.CreatedAt, m.UpdatedAt,
		).
		Suffix("RETURNING " + strings.Join(userColumns, ","))

	query, args, err := qb.ToSql()
	if err != nil {
		return nil, err
	}

	var out model.User
	if err := u.db.QueryRowxContext(ctx, query, args...).StructScan(&out); err != nil {
		if isUniqueViolation(err) {
			return nil, entity.ErrUserAlreadyExists
		}
		return nil, err
	}
	return out.ToEntity()
}

// CreateByEmailIfNotExisted implements outputport.UserRepository.
// INSERT ... ON CONFLICT DO NOTHING RETURNING ... ; if no row returned, SELECT one.
func (u *UserRepositoryImpl) CreateByEmailIfNotExisted(email string) (*entity.User, error) {
	ctx := context.Background()

	qb := psql.
		Insert("users").
		Columns("username", "email", "initial_from", "created_at", "updated_at").
		Values(
			entity.InvitedUsernamePrefix+uuid.NewString(), email, entity.UserSourceGoogle,
			sq.Expr("NOW()"), sq.Expr("NOW()"),
		).
		Suffix("ON CONFLICT (email) DO NOTHING RETURNING " + strings.Join(userColumns, ","))

	query, args, err := qb.ToSql()
	if err != nil {
		return nil, err
	}

	var out model.User
	if err := u.db.QueryRowxContext(ctx, query, args...).StructScan(&out); err == nil {
		return out.ToEntity()
	}
	return u.GetByEmail(email)
}

// unclaimed is entity.User.IsUnclaimed as a condition.
var unclaimed = sq.And{
	sq.Eq{"password": "", "initial_from": entity.UserSourceGoogle},
	sq.Or{
		sq.Expr("STARTS_WITH(username, ?)", entity.InvitedUsernamePrefix),
		sq.Eq{"username": ""},
	},
}

// ClaimInvited implements outputport.UserRepository. The conditions are part of
// the UPDATE, so an account can be claimed only once.
func (u *UserRepositoryImpl) ClaimInvited(e entity.User) (*entity.User, error) {
	now := time.Now().UTC()
	invited := sq.And{sq.Expr("LOWER(email) = LOWER(?)", e.Email), unclaimed}
	query, args, err := psql.
		Update("users").
		SetMap(sq.Eq{
			"username":          e.Username,
			"full_name":         e.FullName,
			"first_name":        e.FirstName,
			"last_name":         e.LastName,
			"email_verified_at": now,
			"updated_at":        now,
		}).
		Where(invited).
		// Emails are stored as typed, so two rows may differ only in case.
		Where(sq.Expr("id = (?)", sq.Select("MIN(id)").From("users").Where(invited))).
		Suffix("RETURNING " + strings.Join(userColumns, ",")).
		ToSql()
	if err != nil {
		return nil, err
	}

	var out model.User
	if err := u.db.QueryRowxContext(context.Background(), query, args...).StructScan(&out); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrUserNotFound
		}
		if isUniqueViolation(err) {
			return nil, entity.ErrUserAlreadyExists
		}
		return nil, err
	}
	return out.ToEntity()
}

// Update implements outputport.UserRepository.
// Strategy: SET only provided (non-zero) fields; hash password when provided.
func (u *UserRepositoryImpl) Update(usr entity.User) error {
	if usr.Id == 0 {
		return entity.ErrUserNotFound
	}

	ctx := context.Background()

	set := sq.Eq{"updated_at": time.Now().UTC()}

	if usr.Username != "" {
		set["username"] = usr.Username
	}
	if usr.Email != "" {
		set["email"] = usr.Email
	}
	if usr.FullName != "" {
		set["full_name"] = usr.FullName
	}
	if usr.MiddleName != "" {
		set["middle_name"] = usr.MiddleName
	}
	if usr.FirstName != "" {
		set["first_name"] = usr.FirstName
	}
	if usr.LastName != "" {
		set["last_name"] = usr.LastName
	}
	if usr.Address != "" {
		set["address"] = usr.Address
	}
	if usr.InitialFrom != "" {
		set["initial_from"] = usr.InitialFrom
	}
	if usr.Age != 0 {
		set["age"] = usr.Age
	}
	if !usr.Dob.IsZero() {
		set["dob"] = usr.Dob
	}
	if usr.Password != "" {
		hashed, err := hashIfSet(usr.Password)
		if err != nil {
			return err
		}
		set["password"] = hashed
	}

	// nothing to update?
	if len(set) == 1 { // only updated_at
		return nil
	}

	qb := psql.
		Update("users").
		SetMap(set).
		Where(sq.Eq{"id": usr.Id})

	query, args, err := qb.ToSql()
	if err != nil {
		return err
	}

	res, err := u.db.ExecContext(ctx, query, args...)
	if err != nil {
		if isUniqueViolation(err) {
			return entity.ErrUserAlreadyExists
		}
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return entity.ErrUserNotFound
	}
	return nil
}

// GetByID implements outputport.UserRepository.
func (u *UserRepositoryImpl) GetByID(id string) (*entity.User, error) {
	ctx := context.Background()

	qb := psql.
		Select(userColumns...).
		From("users").
		Where(sq.Eq{"id": id}).
		Limit(1)

	query, args, err := qb.ToSql()
	if err != nil {
		return nil, err
	}

	var m model.User
	if err := u.db.GetContext(ctx, &m, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrUserNotFound
		}
		return nil, err
	}
	return m.ToEntity()
}

// UpdateById implements outputport.UserRepository.
func (u *UserRepositoryImpl) UpdateById(id uint, user entity.User) error {
	user.Id = id
	return u.Update(user)
}
