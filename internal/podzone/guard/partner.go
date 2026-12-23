// Package guard holds the rules of the podzone service that a field definition cannot say. A guard
// wraps the record backend of metap, so a rule holds for every way to write a record.
package guard

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Partner fills in the code of a partner, keeps it, and stores lists and addresses in one form.
type Partner struct{ action.Backend }

// Create implements action.Backend.
func (g Partner) Create(
	ctx context.Context,
	entity string,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity != entities.Partners {
		return g.Backend.Create(ctx, entity, data, rc, reason)
	}
	data, err := normalize(data)
	if err != nil {
		return action.Record{}, err
	}
	code := Code(text(data[entities.PartnerCode]))
	if code == "" {
		code = Code(text(data[entities.PartnerName]))
	}
	if code == "" {
		return action.Record{}, invalid(entities.PartnerCode, "needs a letter from a to z or a digit")
	}
	data[entities.PartnerCode] = raw(code)
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g Partner) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity != entities.Partners {
		return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
	}
	data, err := normalize(data)
	if err != nil {
		return action.Record{}, err
	}
	if code, sent := data[entities.PartnerCode]; sent {
		current, err := g.Get(ctx, entity, id, rc)
		if err != nil {
			return action.Record{}, err
		}
		if text(code) != text(current.Record.Data[entities.PartnerCode]) {
			return action.Record{}, invalid(entities.PartnerCode, "cannot be changed")
		}
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}

// Transition implements action.Backend. A change of status can carry fields, which would go around
// the rules above. No status of a partner asks for any.
func (g Partner) Transition(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	move action.Move,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity == entities.Partners {
		for field := range data {
			return action.Record{}, invalid(field, "cannot be changed together with the status")
		}
	}
	return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
}

// Code makes the code of a partner from any text: a to z, digits, and single dashes between them.
func Code(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), "-")
}

type shippingCost struct {
	Region string  `json:"region"`
	Cost   float64 `json:"cost"`
}

func normalize(in action.Object) (action.Object, error) {
	data := make(action.Object, len(in))
	for k, v := range in {
		data[k] = v
	}
	for _, field := range []string{entities.PartnerProductTypes, entities.PartnerRegions} {
		var items []string
		// Anything but a list of texts is left for metap to refuse.
		if v, sent := data[field]; sent && json.Unmarshal(v, &items) == nil && items != nil {
			data[field] = raw(lowerUnique(items))
		}
	}
	if email := text(data[entities.PartnerEmail]); email != "" {
		data[entities.PartnerEmail] = raw(strings.ToLower(strings.TrimSpace(email)))
	}
	if v, sent := data[entities.PartnerShipping]; sent {
		rules, err := shipping(v)
		if err != nil {
			return nil, err
		}
		data[entities.PartnerShipping] = raw(rules)
	}
	return data, nil
}

func shipping(v json.RawMessage) ([]shippingCost, error) {
	var in []shippingCost
	if err := json.Unmarshal(v, &in); err != nil {
		return nil, invalid(entities.PartnerShipping, "must be a list of a region and a cost")
	}
	seen := map[string]bool{}
	out := make([]shippingCost, 0, len(in))
	for _, rule := range in {
		rule.Region = strings.ToLower(strings.TrimSpace(rule.Region))
		switch {
		case rule.Region == "":
			return nil, invalid(entities.PartnerShipping, "needs a region for each cost")
		case rule.Cost < 0:
			return nil, invalid(entities.PartnerShipping, "cannot have a negative cost")
		case seen[rule.Region]:
			return nil, invalid(entities.PartnerShipping, "has the region "+rule.Region+" twice")
		}
		seen[rule.Region] = true
		out = append(out, rule)
	}
	return out, nil
}

func lowerUnique(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func text(v json.RawMessage) string {
	var s string
	_ = json.Unmarshal(v, &s)
	return s
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func invalid(field, message string) error {
	return action.InvalidFields(map[string][]string{field: {message}})
}
