// Package ordering is what people do with orders and fulfillments. Each action reads the records as the
// caller, applies the rules of package orders, and writes the result in one transaction. The entities are
// behind guard.ActionsOnly, so nothing else writes them.
package ordering

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Locker lets one caller at a time change what a key names. tenancy.Router is one: the lock ends with the
// transaction that fn's context carries.
type Locker interface {
	WithKeyLock(ctx context.Context, tenant uuid.UUID, key string, fn func(ctx context.Context) error) error
}

// Register adds the actions. deps.Records must check permissions, and be behind no guard.
func Register(registry *action.Registry, deps action.Deps, locker Locker) error {
	s := service{locker: locker}
	for _, a := range s.actions() {
		if err := a.Register(registry, deps); err != nil {
			return err
		}
	}
	return nil
}

type service struct{ locker Locker }

func (s service) actions() []action.Action {
	return []action.Action{
		action.OnEntity(entities.Orders, entities.ActionPlace, s.place),
		action.OnEntity(entities.Orders, entities.ActionRecommend, s.recommend),
		action.Custom(entities.Fulfillments, entities.ActionPartnerOptions, s.partnerOptions),
		change(s, entities.ActionAdvance, advance),
		change(s, entities.ActionReroute, reroute),
		change(s, entities.ActionOpenIssue, openIssue),
		change(s, entities.ActionSetIssueStatus, setIssueStatus),
		change(s, entities.ActionHandleIssue, handleIssue),
		change(s, entities.ActionShip, ship),
		change(s, entities.ActionSettle, settle),
		change(s, entities.ActionPlan, plan),
	}
}

// asError gives a broken rule the answer that a client understands.
func asError(err error) error {
	var invalid *orders.InvalidError
	var refused *orders.RefusedError
	switch {
	case errors.As(err, &invalid):
		return action.Invalid(invalid.Field, invalid.Message)
	case errors.As(err, &refused):
		return action.Conflict("rule_refused", refused.Message)
	default:
		return err
	}
}

const pageSize = 100

// all reads every record that matches.
func all[T any](
	ctx context.Context,
	records action.Backend,
	rc *permission.RequestContext,
	entity, sort string,
	filters ...[2]string,
) ([]stored[T], error) {
	var out []stored[T]
	for {
		page, err := records.List(ctx, entity, query.ListInput{
			Limit: pageSize, Offset: int64(len(out)), Sort: &sort, Filters: filters,
		}, rc)
		if err != nil {
			return nil, err
		}
		for _, record := range page.Data {
			item, err := read[T](record)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		if len(page.Data) < pageSize {
			return out, nil
		}
	}
}

// stored is a record with its data in a type.
type stored[T any] struct {
	ID      uuid.UUID
	Version int32
	Data    T
}

func read[T any](record action.Record) (stored[T], error) {
	out := stored[T]{ID: record.ID, Version: record.Version}
	raw, err := json.Marshal(record.Data)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out.Data)
}

// object is the data of a record as metap takes it.
func object(v any) action.Object {
	out, _ := action.ToObject(v, nil)
	return out
}
