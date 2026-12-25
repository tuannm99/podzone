// Package stream is what programs of podzone tell each other through Kafka: the topics, and what is in a message.
// Messages have ids and times only. Nothing in them is about a buyer.
package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Topics. The key of every message is the workspace, so what happens in one stays in order.
const (
	// Catalog has a Change for each store, product, variant, design and photo that changed.
	Catalog = "pod.catalog"
	// Views has a View for each time that a buyer opened a product.
	Views = "shop.views"
	// ViewsRetry has those that could not be counted yet.
	ViewsRetry = "shop.views.retry"
)

// In is the name of a topic in a cell whose programs are its own, such as b.shop.views. A program of another cell could
// do nothing with its messages. cell is "" when all cells share the programs. The first one
// goes on with the same names.
func In(cell, topic string) string {
	if cell == "" || cell == "default" {
		return topic
	}
	return cell + "." + topic
}

// Headers with which podzone tells the storefront whose page it is. The storefront keeps them for itself.
const (
	WorkspaceHeader = "X-Podzone-Workspace"
	StoreHeader     = "X-Podzone-Store"
)

// partitions limits how many readers can share a topic. More can be added, but then the messages of a workspace
// can go to another one.
const partitions = 12

// Change says that a record is not as it was.
type Change struct {
	// ID is that of the event. It is the same when a message comes twice.
	ID        uuid.UUID `json:"id"`
	Workspace uuid.UUID `json:"workspace"`
	// Topic is that of metap, such as pod.products.record.updated.
	Topic  string    `json:"topic"`
	Record uuid.UUID `json:"record"`
	At     time.Time `json:"at"`
}

// View is one look at a product.
type View struct {
	Workspace uuid.UUID `json:"workspace"`
	Store     uuid.UUID `json:"store"`
	Product   uuid.UUID `json:"product"`
	At        time.Time `json:"at"`
}

// Open makes a client for brokers, such as "kafka:9092,kafka-2:9092". It does not connect yet.
func Open(brokers string, options ...kgo.Opt) (*kgo.Client, error) {
	return kgo.NewClient(append([]kgo.Opt{Seeds(brokers)}, options...)...)
}

// Seeds are the first brokers to ask.
func Seeds(brokers string) kgo.Opt { return kgo.SeedBrokers(strings.Split(brokers, ",")...) }

// Record is a message of a workspace.
func Record(topic string, workspace uuid.UUID, message any) (*kgo.Record, error) {
	value, err := json.Marshal(message)
	return &kgo.Record{Topic: topic, Key: []byte(workspace.String()), Value: value}, err
}

// MakeTopics makes the topics that are missing. It tries until Kafka answers or ctx ends, so a program can start
// before Kafka.
func MakeTopics(ctx context.Context, client *kgo.Client, cell string, replicas int16) {
	for pause := time.Second; ; pause = min(2*pause, time.Minute) {
		err := makeTopics(ctx, client, cell, replicas)
		if err == nil || ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "making the topics of Kafka", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

func makeTopics(ctx context.Context, client *kgo.Client, cell string, replicas int16) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	made, err := kadm.NewClient(client).CreateTopics(ctx, partitions, replicas, nil,
		In(cell, Catalog), In(cell, Views), In(cell, ViewsRetry))
	if err != nil {
		return err
	}
	for _, topic := range made.Sorted() {
		if topic.Err != nil && !errors.Is(topic.Err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("%s: %w", topic.Topic, topic.Err)
		}
	}
	return nil
}
