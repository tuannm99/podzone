package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/internal/auth/infrastructure/model"
)

var _ outputport.EmailTokenRepository = (*EmailTokenRepositoryImpl)(nil)

type EmailTokenRepositoryImpl struct {
	db *sqlx.DB
}

func NewEmailTokenRepositoryImpl(p UserRepoParams) *EmailTokenRepositoryImpl {
	return &EmailTokenRepositoryImpl{db: p.DB}
}

func (r *EmailTokenRepositoryImpl) Create(ctx context.Context, token entity.EmailToken) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		// Holding the user row makes concurrent requests replace each other's token.
		var id uint64
		err := tx.GetContext(ctx, &id, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, token.UserID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM auth_email_tokens WHERE user_id = $1 AND purpose = $2`,
			token.UserID, token.Purpose,
		); err != nil {
			return err
		}
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO auth_email_tokens (id, user_id, purpose, email, token_hash, created_at, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			token.ID, token.UserID, token.Purpose, token.Email, token.TokenHash, token.CreatedAt, token.ExpiresAt,
		)
		return err
	})
}

func (r *EmailTokenRepositoryImpl) GetUser(
	ctx context.Context,
	purpose entity.EmailTokenPurpose,
	tokenHash string,
) (*entity.User, error) {
	query, args, err := psql.
		Select(userColumns...).
		From("users").
		Where(sq.Expr(
			`EXISTS (
				SELECT 1 FROM auth_email_tokens t
				WHERE t.user_id = users.id AND t.email = users.email
				  AND t.token_hash = ? AND t.purpose = ? AND t.used_at IS NULL AND t.expires_at > ?
			)`,
			tokenHash, purpose, time.Now().UTC(),
		)).
		ToSql()
	if err != nil {
		return nil, err
	}
	var out model.User
	if err := r.db.GetContext(ctx, &out, query, args...); err != nil {
		return nil, tokenError(err)
	}
	return out.ToEntity()
}

func (r *EmailTokenRepositoryImpl) VerifyEmail(ctx context.Context, userID uint, tokenHash string) error {
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		now := time.Now().UTC()
		owner, err := useToken(ctx, tx, entity.EmailTokenVerify, tokenHash, now)
		if err != nil {
			return err
		}
		if owner != userID {
			return entity.ErrEmailTokenInvalid
		}
		return updateUser(ctx, tx, psql.
			Update("users").
			Set("email_verified_at", now).
			Set("updated_at", now).
			Where(sq.Eq{"id": userID}))
	})
}

func (r *EmailTokenRepositoryImpl) ResetPassword(ctx context.Context, tokenHash, password string) error {
	// Google accounts have no password: they are identified by Google's id.
	owned := sq.NotEq{"initial_from": entity.UserSourceGoogle}
	return r.setPassword(ctx, tokenHash, password, owned, nil)
}

func (r *EmailTokenRepositoryImpl) ClaimWithPassword(
	ctx context.Context,
	tokenHash, username, password string,
) error {
	return r.setPassword(ctx, tokenHash, password, unclaimed, sq.Eq{
		"username":     username,
		"initial_from": entity.UserSourcePodzone,
	})
}

// setPassword uses the token, updates the user when it matches the condition,
// and ends every session.
func (r *EmailTokenRepositoryImpl) setPassword(
	ctx context.Context,
	tokenHash, password string,
	condition sq.Sqlizer,
	extra sq.Eq,
) error {
	hashed, err := entity.GeneratePasswordHash(password)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		now := time.Now().UTC()
		userID, err := useToken(ctx, tx, entity.EmailTokenSetPassword, tokenHash, now)
		if err != nil {
			return err
		}
		update := psql.
			Update("users").
			Set("password", hashed).
			Set("email_verified_at", sq.Expr("COALESCE(email_verified_at, ?)", now)).
			Set("updated_at", now).
			Where(sq.Eq{"id": userID}).
			Where(condition)
		if len(extra) > 0 {
			update = update.SetMap(extra)
		}
		if err := updateUser(ctx, tx, update); err != nil {
			return err
		}
		return revokeAllSessions(ctx, tx, userID, now)
	})
}

// useToken marks a usable token as used and returns its user.
func useToken(
	ctx context.Context,
	tx *sqlx.Tx,
	purpose entity.EmailTokenPurpose,
	tokenHash string,
	now time.Time,
) (uint, error) {
	var userID uint
	err := tx.GetContext(
		ctx, &userID,
		`UPDATE auth_email_tokens t SET used_at = $1
		 FROM users u
		 WHERE u.id = t.user_id AND u.email = t.email
		   AND t.token_hash = $2 AND t.purpose = $3 AND t.used_at IS NULL AND t.expires_at > $1
		 RETURNING t.user_id`,
		now, tokenHash, purpose,
	)
	return userID, tokenError(err)
}

func updateUser(ctx context.Context, tx *sqlx.Tx, update sq.UpdateBuilder) error {
	query, args, err := update.ToSql()
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if isUniqueViolation(err) {
		return entity.ErrUsernameExisted
	}
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return entity.ErrEmailTokenInvalid
	}
	return nil
}

func revokeAllSessions(ctx context.Context, tx *sqlx.Tx, userID uint, now time.Time) error {
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE auth_refresh_tokens SET revoked_at = $1, updated_at = $1
		 WHERE revoked_at IS NULL AND session_id IN (SELECT id FROM auth_sessions WHERE user_id = $2)`,
		now, userID,
	); err != nil {
		return err
	}
	_, err := tx.ExecContext(
		ctx,
		`UPDATE auth_sessions SET status = $1, revoked_at = $2, updated_at = $2
		 WHERE user_id = $3 AND revoked_at IS NULL`,
		entity.SessionStatusRevoked, now, userID,
	)
	return err
}

func tokenError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return entity.ErrEmailTokenInvalid
	}
	return err
}

func (r *EmailTokenRepositoryImpl) inTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
