package repository

import (
	"context"
	"encoding/json"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/design/domain"
)

type draftRow struct {
	TenantID   string    `db:"tenant_id"`
	StoreID    string    `db:"store_id"`
	ProductID  string    `db:"product_id"`
	TemplateID string    `db:"template_id"`
	Document   []byte    `db:"document"`
	Number     int64     `db:"number"`
	RevisionID string    `db:"revision_id"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func draftOf(scope domain.Scope, productID string) sq.Sqlizer {
	return sq.And{inScope(scope), sq.Eq{"product_id": productID}}
}

func (r *Repository) GetDraft(
	ctx context.Context,
	scope domain.Scope,
	productID string,
) (*domain.Draft, error) {
	var row draftRow
	err := getBuilder(ctx, r.db, &row,
		psql.Select("*").From("design_drafts").Where(draftOf(scope, productID)))
	if err != nil {
		return nil, notFound(err)
	}
	draft := domain.Draft{
		Scope: scope, ProductID: row.ProductID, TemplateID: row.TemplateID,
		Number: row.Number, RevisionID: row.RevisionID, UpdatedAt: row.UpdatedAt,
	}
	return &draft, json.Unmarshal(row.Document, &draft.Document)
}

func (r *Repository) SaveDraft(ctx context.Context, draft domain.Draft) (int64, error) {
	document, err := json.Marshal(draft.Document)
	if err != nil {
		return 0, err
	}
	next := draft.Number + 1
	var statement sq.Sqlizer
	if draft.Number == 0 {
		statement = psql.Insert("design_drafts").
			Columns("tenant_id", "store_id", "product_id", "template_id", "document", "number").
			Values(draft.Scope.TenantID, draft.Scope.StoreID, draft.ProductID, draft.TemplateID, document, next).
			Suffix("ON CONFLICT DO NOTHING")
	} else {
		statement = psql.Update("design_drafts").
			Set("template_id", draft.TemplateID).
			Set("document", document).
			Set("number", next).
			Set("revision_id", "").
			Set("updated_at", sq.Expr("NOW()")).
			Where(draftOf(draft.Scope, draft.ProductID)).Where(sq.Eq{"number": draft.Number})
	}
	saved, err := execBuilder(ctx, r.db, statement)
	if err == nil && saved == 0 {
		err = domain.ErrDraftChanged
	}
	return next, err
}

func (r *Repository) SaveVersion(ctx context.Context, draft domain.Draft, revisionID string) error {
	document, err := json.Marshal(draft.Document)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := execBuilder(ctx, tx, psql.Insert("design_versions").
			Columns("revision_id", "tenant_id", "store_id", "product_id", "template_id", "document").
			Values(
				revisionID, draft.Scope.TenantID, draft.Scope.StoreID, draft.ProductID, draft.TemplateID, document,
			)); err != nil {
			return err
		}
		_, err := execBuilder(ctx, tx, psql.Update("design_drafts").Set("revision_id", revisionID).
			Where(draftOf(draft.Scope, draft.ProductID)).Where(sq.Eq{"number": draft.Number}))
		return err
	})
}
