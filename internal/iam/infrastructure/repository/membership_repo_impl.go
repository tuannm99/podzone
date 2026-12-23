package repository

import (
	"context"
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	entity "github.com/tuannm99/podzone/internal/iam/domain/entity"
	"github.com/tuannm99/podzone/internal/iam/domain/outputport"
	"github.com/tuannm99/podzone/pkg/collection"
	messagingsqlstore "github.com/tuannm99/podzone/pkg/messaging/sqlstore"
)

type MembershipRepositoryImpl struct {
	db     *sqlx.DB
	outbox *messagingsqlstore.OutboxStore
}

var _ outputport.MembershipRepository = (*MembershipRepositoryImpl)(nil)

func NewMembershipRepository(p repoParams) (outputport.MembershipRepository, error) {
	outbox, err := messagingsqlstore.NewOutboxStore(p.DB, iamOutboxTableName)
	if err != nil {
		return nil, err
	}
	return &MembershipRepositoryImpl{db: p.DB, outbox: outbox}, nil
}

func (r *MembershipRepositoryImpl) Upsert(ctx context.Context, membership entity.Membership) error {
	return upsertMembership(ctx, r.db, membership)
}

func upsertMembership(ctx context.Context, db sqlx.ExecerContext, membership entity.Membership) error {
	_, err := db.ExecContext(
		ctx,
		`INSERT INTO tenant_memberships (tenant_id, user_id, role_id, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (tenant_id, user_id) DO UPDATE
		 SET role_id = EXCLUDED.role_id,
		     status = EXCLUDED.status,
		     updated_at = EXCLUDED.updated_at`,
		membership.TenantID,
		membership.UserID,
		membership.RoleID,
		membership.Status,
		membership.CreatedAt,
		membership.UpdatedAt,
	)
	return err
}

func (r *MembershipRepositoryImpl) GetByTenantAndUser(
	ctx context.Context,
	tenantID string,
	userID uint,
) (*entity.Membership, error) {
	return getMembership(ctx, r.db, tenantID, userID)
}

func getMembership(
	ctx context.Context,
	db sqlx.QueryerContext,
	tenantID string,
	userID uint,
) (*entity.Membership, error) {
	var out membershipModel
	err := sqlx.GetContext(
		ctx,
		db,
		&out,
		`SELECT tm.tenant_id, tm.user_id, tm.role_id, r.name AS role_name, tm.status, tm.created_at, tm.updated_at
		 FROM tenant_memberships tm
		 JOIN iam_roles r ON r.id = tm.role_id
		 WHERE tm.tenant_id = $1 AND tm.user_id = $2`,
		tenantID,
		userID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrMembershipNotFound
		}
		return nil, err
	}
	return &entity.Membership{
		TenantID:  out.TenantID,
		UserID:    out.UserID,
		RoleID:    out.RoleID,
		RoleName:  out.RoleName,
		Status:    out.Status,
		CreatedAt: out.CreatedAt,
		UpdatedAt: out.UpdatedAt,
	}, nil
}

func (r *MembershipRepositoryImpl) ListPageByTenant(
	ctx context.Context,
	tenantID string,
	query collection.Query,
) (collection.Page[entity.Membership], error) {
	page, err := listIAMCollectionModels[membershipModel](
		ctx,
		r.db,
		query,
		"tenant_memberships tm JOIN iam_roles r ON r.id = tm.role_id",
		[]string{
			"tm.tenant_id",
			"tm.user_id",
			"tm.role_id",
			"r.name AS role_name",
			"tm.status",
			"tm.created_at",
			"tm.updated_at",
		},
		[]sq.Sqlizer{sq.Eq{"tm.tenant_id": tenantID}},
		tenantMembershipCollectionColumns,
		[]string{"CAST(tm.user_id AS TEXT)", "r.name", "tm.status"},
		"tm.created_at",
		"tm.user_id ASC",
	)
	if err != nil {
		return collection.Page[entity.Membership]{}, err
	}
	out := make([]entity.Membership, 0, len(page.Items))
	for _, row := range page.Items {
		out = append(out, entity.Membership{
			TenantID:  row.TenantID,
			UserID:    row.UserID,
			RoleID:    row.RoleID,
			RoleName:  row.RoleName,
			Status:    row.Status,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return collection.NewPage(out, page.Total, query), nil
}

func (r *MembershipRepositoryImpl) ListByUser(ctx context.Context, userID uint) ([]entity.Membership, error) {
	var rows []membershipModel
	if err := r.db.SelectContext(
		ctx,
		&rows,
		`SELECT memberships.tenant_id,
		        memberships.user_id,
		        memberships.role_id,
		        memberships.role_name,
		        memberships.status,
		        memberships.created_at,
		        memberships.updated_at
		 FROM (
			SELECT tm.tenant_id,
			       tm.user_id,
			       tm.role_id,
			       r.name AS role_name,
			       tm.status,
			       tm.created_at,
			       tm.updated_at
			FROM tenant_memberships tm
			JOIN iam_roles r ON r.id = tm.role_id
			WHERE tm.user_id = $1
			UNION ALL
			SELECT t.id,
			       $1,
			       owner_role.id,
			       owner_role.name,
			       'active',
			       t.created_at,
			       t.updated_at
			FROM iam_organizations o
			JOIN tenants t ON t.org_id = o.id
			JOIN iam_roles owner_role ON owner_role.name = 'tenant_owner'
			WHERE o.root_user_id = $1
			  AND NOT EXISTS (
				SELECT 1
				FROM tenant_memberships tm
				WHERE tm.tenant_id = t.id AND tm.user_id = $1
			  )
		 ) AS memberships
		 ORDER BY memberships.created_at ASC`,
		userID,
	); err != nil {
		return nil, err
	}
	out := make([]entity.Membership, 0, len(rows))
	for _, row := range rows {
		out = append(out, entity.Membership{
			TenantID:  row.TenantID,
			UserID:    row.UserID,
			RoleID:    row.RoleID,
			RoleName:  row.RoleName,
			Status:    row.Status,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *MembershipRepositoryImpl) ListUserIDsByTenant(ctx context.Context, tenantID string) ([]uint, error) {
	var ids []uint
	err := r.db.SelectContext(
		ctx,
		&ids,
		`SELECT user_id FROM tenant_memberships WHERE tenant_id = $1 ORDER BY user_id`,
		tenantID,
	)
	return ids, err
}

func (r *MembershipRepositoryImpl) Change(
	ctx context.Context,
	tenantID string,
	userID uint,
	decide func(entity.MembershipState) (entity.MembershipChange, error),
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	state, err := lockMembershipState(ctx, tx, tenantID, userID)
	if err != nil {
		return err
	}
	change, err := decide(state)
	if err != nil {
		return err
	}
	if change.Membership != nil {
		err = upsertMembership(ctx, tx, *change.Membership)
	} else {
		err = deleteMember(ctx, tx, tenantID, userID)
	}
	if err != nil {
		return err
	}
	if err := r.outbox.Append(ctx, tx, change.Event); err != nil {
		return err
	}
	return tx.Commit()
}

// lockMembershipState locks the tenant row, so member changes of one tenant run
// one after another and two owners cannot remove each other at once.
func lockMembershipState(
	ctx context.Context,
	tx *sqlx.Tx,
	tenantID string,
	userID uint,
) (entity.MembershipState, error) {
	var state entity.MembershipState
	err := tx.GetContext(
		ctx,
		&state.RootUserID,
		`SELECT COALESCE((SELECT o.root_user_id FROM iam_organizations o WHERE o.id = t.org_id), 0)
		 FROM tenants t
		 WHERE t.id = $1
		 FOR UPDATE OF t`,
		tenantID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return state, entity.ErrTenantNotFound
	}
	if err != nil {
		return state, err
	}
	if err := tx.GetContext(
		ctx,
		&state.OtherOwners,
		`SELECT COUNT(*)
		 FROM tenant_memberships tm
		 JOIN iam_roles r ON r.id = tm.role_id
		 WHERE tm.tenant_id = $1 AND tm.user_id <> $2 AND tm.status = $3 AND r.name = $4`,
		tenantID,
		userID,
		entity.MembershipStatusActive,
		entity.RoleTenantOwner,
	); err != nil {
		return state, err
	}
	state.Current, err = getMembership(ctx, tx, tenantID, userID)
	if errors.Is(err, entity.ErrMembershipNotFound) {
		return state, nil
	}
	return state, err
}

// deleteMember also deletes what was granted to the user in the tenant, so that
// it does not apply again if they are added later.
func deleteMember(ctx context.Context, tx *sqlx.Tx, tenantID string, userID uint) error {
	for _, statement := range []string{
		`DELETE FROM iam_tenant_user_policy_attachments WHERE tenant_id = $1 AND user_id = $2`,
		`DELETE FROM iam_tenant_user_inline_policies WHERE tenant_id = $1 AND user_id = $2`,
		`DELETE FROM iam_tenant_user_permission_boundaries WHERE tenant_id = $1 AND user_id = $2`,
		`DELETE FROM iam_group_members gm USING iam_groups g
		 WHERE g.id = gm.group_id AND g.tenant_id = $1 AND gm.user_id = $2`,
		`DELETE FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2`,
	} {
		if _, err := tx.ExecContext(ctx, statement, tenantID, userID); err != nil {
			return err
		}
	}
	return nil
}
