package guard

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

func TestSMSIsRefusedWhereNobodyCanSendIt(t *testing.T) {
	turn := func(to string, texts bool) error {
		_, err := Store{Backend: &store{}, Texts: texts}.Update(
			context.Background(), entities.Stores, uuid.New(), 1, object(t, `{"smsWhenShipped":`+to+`}`), nil, nil)
		return err
	}
	refused, ok := action.AsError(turn("true", false))
	require.True(t, ok)
	require.Contains(t, refused.FieldErrors, entities.SMSWhenShipped)
	require.NoError(t, turn("false", false))
	require.NoError(t, turn("true", true))
}
