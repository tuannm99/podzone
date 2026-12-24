package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/messaging/outbox"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/events"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
	"github.com/tuannm99/podzone/internal/stream"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func TestOnlyIDsOfTheCatalogLeave(t *testing.T) {
	s := shoptest.New(t, "events")
	shirt, _ := s.Product("Secret shirt", "t-shirt", "8", "20", nil)
	brokers, broker := testkit.Kafka(t)
	client, err := stream.Open(brokers, kgo.ConsumeTopics("b."+stream.Catalog))
	require.NoError(t, err)
	defer client.Close()
	sender, err := events.New(brokers, "b")
	require.NoError(t, err)
	sender.MakeTopics(t.Context(), 1)

	require.NoError(t, sender.Send(t.Context(), []outbox.Message{
		{ID: uuid.New(), Topic: "pod.products.record.created", Payload: []byte("no json")},
		{ID: uuid.New(), Topic: "pod.orders.record.created", Payload: []byte("{}")},
	}), "what nobody can read, or reads, holds up nothing")
	sent, err := outbox.Send(t.Context(), s.Pool, sender, 500)
	require.NoError(t, err)
	require.Positive(t, sent)

	found := map[string]bool{}
	require.Eventually(t, func() bool {
		client.PollFetches(t.Context()).EachRecord(func(record *kgo.Record) {
			require.NotContains(t, string(record.Value), "Secret")
			require.Equal(t, s.Tenant.String(), string(record.Key))
			var change stream.Change
			require.NoError(t, json.Unmarshal(record.Value, &change))
			require.Equal(t, s.Tenant, change.Workspace)
			found[change.Topic+" "+change.Record.String()] = true
		})
		return found[entities.Products+".record.created "+shirt.String()]
	}, 10*time.Second, 10*time.Millisecond, "%v", found)

	require.NoError(t, broker.Stop(t.Context(), nil))
	s.Product("Mug", "mug", "3", "9", nil)
	_, err = outbox.Send(t.Context(), s.Pool, sender, 500)
	require.Error(t, err)
	require.NoError(t, broker.Start(t.Context()))
	require.Eventually(t, func() bool {
		sent, err = outbox.Send(t.Context(), s.Pool, sender, 500)
		return err == nil && sent > 0
	}, 20*time.Second, 200*time.Millisecond, "the events waited")
}
