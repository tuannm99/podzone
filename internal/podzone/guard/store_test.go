package guard

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

func TestMessagesAreRefusedWhereNobodyCanSendThem(t *testing.T) {
	for field, can := range map[string]Sends{
		entities.SMSWhenShipped: {Texts: true}, entities.MailWhenOrdered: {Mails: true},
		entities.MailWhenShipped:   {Mails: true},
		entities.MailWhenCancelled: {Mails: true},
		entities.MailWhenPaidBack:  {Mails: true},
	} {
		turn := func(to string, sends Sends) error {
			_, err := Store{Backend: &store{}, Sends: sends}.Update(
				context.Background(), entities.Stores, uuid.New(), 1, object(t, `{"`+field+`":`+to+`}`), nil, nil)
			return err
		}
		other := Sends{Texts: !can.Texts, Mails: !can.Mails}
		refused, ok := action.AsError(turn("true", other))
		require.True(t, ok)
		require.Contains(t, refused.FieldErrors, field)
		require.NoError(t, turn("false", other))
		require.NoError(t, turn("true", can))
	}
}
