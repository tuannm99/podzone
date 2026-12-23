package guard

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// store keeps what reaches the backend behind the guard.
type store struct {
	action.Backend
	current action.Object
	saved   action.Object
}

func (s *store) Get(context.Context, string, uuid.UUID, *permission.RequestContext) (action.GetResult, error) {
	var got action.GetResult
	got.Record.Data = s.current
	return got, nil
}

func (s *store) Create(
	_ context.Context, _ string, data action.Object, _ *permission.RequestContext, _ *string,
) (action.Record, error) {
	s.saved = data
	return action.Record{}, nil
}

func (s *store) Update(
	_ context.Context, _ string, _ uuid.UUID, _ int32, data action.Object, _ *permission.RequestContext, _ *string,
) (action.Record, error) {
	s.saved = data
	return action.Record{}, nil
}

func object(t *testing.T, s string) action.Object {
	t.Helper()
	var out action.Object
	require.NoError(t, json.Unmarshal([]byte(s), &out))
	return out
}

func create(t *testing.T, entity, data string) (action.Object, error) {
	t.Helper()
	s := &store{}
	_, err := Partner{Backend: s}.Create(context.Background(), entity, object(t, data), nil, nil)
	return s.saved, err
}

func TestCreateFillsInTheCodeFromTheName(t *testing.T) {
	saved, err := create(t, entities.Partners, `{"name":" Print Fast & Co "}`)
	require.NoError(t, err)
	require.JSONEq(t, `"print-fast-co"`, string(saved["partnerCode"]))
}

func TestCreateKeepsAGivenCodeInOneForm(t *testing.T) {
	saved, err := create(t, entities.Partners, `{"name":"Print Fast","partnerCode":" PF_01 "}`)
	require.NoError(t, err)
	require.JSONEq(t, `"pf-01"`, string(saved["partnerCode"]))
}

func TestCreateNeedsSomethingToMakeACodeFrom(t *testing.T) {
	saved, err := create(t, entities.Partners, `{"name":"印刷"}`)
	require.Error(t, err)
	require.Nil(t, saved)
}

func TestCreateStoresListsAndEmailInOneForm(t *testing.T) {
	saved, err := create(t, entities.Partners, `{
		"name": "P", "contactEmail": " Ops@Print.Example ",
		"supportedRegions": ["US", " us", "", "EU"],
		"shippingCostRules": [{"region": " US ", "cost": 3.5}]
	}`)
	require.NoError(t, err)
	require.JSONEq(t, `"ops@print.example"`, string(saved["contactEmail"]))
	require.JSONEq(t, `["us","eu"]`, string(saved["supportedRegions"]))
	require.JSONEq(t, `[{"region":"us","cost":3.5}]`, string(saved["shippingCostRules"]))
}

func TestCreateRefusesWrongShippingCosts(t *testing.T) {
	for name, rules := range map[string]string{
		"no list":       `{"region":"us"}`,
		"no region":     `[{"cost":1}]`,
		"negative cost": `[{"region":"us","cost":-1}]`,
		"region twice":  `[{"region":"us","cost":1},{"region":"US","cost":2}]`,
	} {
		t.Run(name, func(t *testing.T) {
			saved, err := create(t, entities.Partners, `{"name":"P","shippingCostRules":`+rules+`}`)
			require.Error(t, err)
			require.Nil(t, saved)
		})
	}
}

func TestOtherRecordsPassUnchanged(t *testing.T) {
	saved, err := create(t, entities.Stores, `{"name":" Main "}`)
	require.NoError(t, err)
	require.Equal(t, object(t, `{"name":" Main "}`), saved)
}

func TestUpdateRefusesAnotherCode(t *testing.T) {
	s := &store{current: object(t, `{"partnerCode":"print-fast"}`)}
	update := func(data string) error {
		s.saved = nil
		_, err := Partner{Backend: s}.Update(
			context.Background(), entities.Partners, uuid.New(), 1, object(t, data), nil, nil,
		)
		return err
	}
	require.Error(t, update(`{"partnerCode":"other"}`))
	require.Nil(t, s.saved)
	require.NoError(t, update(`{"partnerCode":"print-fast","name":"New name"}`), "a form sends every field back")
	require.NoError(t, update(`{"supportedRegions":["EU"]}`))
	require.JSONEq(t, `["eu"]`, string(s.saved["supportedRegions"]))
}

func (s *store) Transition(
	_ context.Context, _ string, _ uuid.UUID, _ action.Move, data action.Object,
	_ *permission.RequestContext, _ *string,
) (action.Record, error) {
	s.saved = data
	return action.Record{}, nil
}

func TestAChangeOfStatusCannotCarryFields(t *testing.T) {
	s := &store{}
	move := func(entity, data string) error {
		_, err := Partner{Backend: s}.Transition(
			context.Background(), entity, uuid.New(), action.Move{}, object(t, data), nil, nil,
		)
		return err
	}
	require.Error(t, move(entities.Partners, `{"partnerCode":"other"}`))
	require.Nil(t, s.saved)
	require.NoError(t, move(entities.Partners, `{}`))
	require.NoError(t, move(entities.Stores, `{"description":"open"}`))
}
