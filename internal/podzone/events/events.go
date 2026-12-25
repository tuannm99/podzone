// Package events tells other programs what changed, through Kafka.
package events

import (
	"context"
	"log/slog"
	"time"

	"github.com/metap-org/metap/pkg/messaging/events"
	"github.com/metap-org/metap/pkg/messaging/outbox"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/stream"
)

// inCatalog are the records that a page of a shop shows something of.
var inCatalog = map[string]bool{
	entities.Stores: true, entities.Products: true, entities.Variants: true,
	entities.Revisions: true, entities.Images: true,
}

// Wanted reports whether any program reads the events of a topic. metap does not write the others.
func Wanted(topic string) bool { return inCatalog[events.ParseTopic(topic).Entity] }

// Sender takes events of metap to Kafka. An event of metap has a copy of the record, and ours only its id: a reader
// asks podzone for more, which checks what it may see.
type Sender struct {
	client *kgo.Client
	cell   string
}

var _ outbox.Sender = (*Sender)(nil)

// wait is how long Kafka has for some events. metap holds a transaction for that time, and then asks again later.
const wait = 10 * time.Second

// New makes a sender for the workspaces of a cell, see stream.In. It does not connect yet.
func New(brokers, cell string) (*Sender, error) {
	// Without this option nothing ends the wait for a broker that went away in the middle. An event may then come
	// twice, which readers have to bear anyway.
	client, err := stream.Open(brokers, kgo.AllowIdempotentProduceCancellation())
	return &Sender{client: client, cell: cell}, err
}

// MakeTopics makes the topics that are missing, each with so many copies.
func (s *Sender) MakeTopics(ctx context.Context, replicas int16) {
	stream.MakeTopics(ctx, s.client, s.cell, replicas)
}

// Ping asks Kafka whether it answers.
func (s *Sender) Ping(ctx context.Context) error { return s.client.Ping(ctx) }

// Send leaves out what no program reads, which an older copy of podzone may have written.
func (s *Sender) Send(ctx context.Context, messages []outbox.Message) error {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var out []*kgo.Record
	for _, m := range messages {
		if !Wanted(m.Topic) {
			continue
		}
		about, err := events.Decode[events.Envelope](m.Payload)
		if err != nil {
			// It would fail each time, and hold up all that come after it.
			slog.ErrorContext(ctx, "an event that nobody can read", "id", m.ID, "topic", m.Topic, "error", err)
			continue
		}
		record, err := stream.Record(stream.In(s.cell, stream.Catalog), about.TenantID, stream.Change{
			ID: m.ID, Workspace: about.TenantID, Topic: m.Topic, Record: about.RecordID, At: m.CreatedAt,
		})
		if err != nil {
			return err
		}
		out = append(out, record)
	}
	if len(out) == 0 {
		return nil
	}
	return s.client.ProduceSync(ctx, out...).FirstErr()
}
