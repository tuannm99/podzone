// Package ordering is what people do with orders and fulfillments. Each action reads the records as the
// caller, applies the rules of package orders, and writes the result in one transaction. The entities are
// behind guard.ActionsOnly, so nothing else writes them.
package ordering

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Locker lets one caller at a time change what a key names. tenancy.Router is one: the lock ends with the
// transaction that fn's context carries.
type Locker interface {
	WithKeyLock(ctx context.Context, tenant uuid.UUID, key string, fn func(ctx context.Context) error) error
}

// Register adds the actions. deps.Records must check permissions, and be behind no guard.
func Register(registry *action.Registry, deps action.Deps, locker Locker, printer Printer) error {
	s := service{locker: locker, printer: printer}
	for _, a := range s.actions() {
		if err := a.Register(registry, deps); err != nil {
			return err
		}
	}
	return nil
}

type service struct {
	locker  Locker
	printer Printer
}

func (s service) actions() []action.Action {
	return []action.Action{
		action.OnEntity(entities.Orders, entities.ActionPlace, s.place),
		action.OnEntity(entities.Orders, entities.ActionRecommend, s.recommend),
		action.OnRecord(entities.Products, entities.ActionMargins, s.margins),
		action.Custom(entities.Fulfillments, entities.ActionPartnerOptions, s.partnerOptions),
		action.OnEntity(entities.Fulfillments, entities.ActionSheet, s.sheet),
		change(s, entities.ActionAdvance, advance),
		change(s, entities.ActionReroute, reroute),
		change(s, entities.ActionPrintAgain, printAgain),
		change(s, entities.ActionChangePartner, changePartner),
		change(s, entities.ActionOpenIssue, openIssue),
		change(s, entities.ActionSetIssueStatus, setIssueStatus),
		change(s, entities.ActionHandleIssue, handleIssue),
		change(s, entities.ActionShip, ship),
		change(s, entities.ActionSettle, settle),
		change(s, entities.ActionPlan, plan),
		change(s, entities.ActionCancel, cancel),
		action.OnRecord(entities.Orders, entities.ActionCancel, s.cancelOrder),
		action.OnRecord(entities.Orders, entities.ActionChangeContact, s.changeContact),
		action.OnRecord(entities.Orders, entities.ActionShare, s.share),
		action.OnRecord(entities.Orders, entities.ActionForgetBuyer, s.forgetBuyer),
		action.OnRecord(entities.Orders, entities.ActionMailAgain, s.mailAgain),
		action.OnRecord(entities.Orders, entities.ActionPayBack, s.payBack),
		action.OnEntity(entities.Orders, entities.ActionPayBackMany, s.payBackMany),
		action.OnRecord(entities.Refunds, entities.ActionTakeBack, s.takeBack),
		action.OnRecord(entities.Checkouts, entities.ActionPlace, s.placeAgain),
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
