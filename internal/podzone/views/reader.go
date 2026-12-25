package views

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"github.com/tuannm99/podzone/internal/stream"
)

const (
	// batch is the most messages of one round.
	batch = 5000
	// together is how many databases a round writes to at the same time.
	together = 8
	// tooOld is a view of a workspace that was away for so long. Kafka forgets messages after this time too.
	tooOld = 7 * 24 * time.Hour
)

// Reader takes views from Kafka. Several share the work.
//
// Nothing is lost and nothing counts twice, also when a reader, a database or Kafka stops in the middle:
//
//   - A database counts a view and remembers its offset in one transaction.
//   - The views of a workspace whose database fails go to a second topic, together with the offset of this round in
//     one transaction of Kafka. So one database does not hold up the others.
//
// One case is left: a database that breaks during a commit, and does not come back within the tries of count.
type Reader struct {
	Brokers string
	// Cell is whose views it reads, see stream.In.
	Cell      string
	Databases Databases
	// Pause is how long a workspace gets nothing after its database failed. A minute if it is 0.
	Pause time.Duration

	mutex sync.Mutex
	away  map[uuid.UUID]time.Time
}

// Run reads until ctx ends.
func (r *Reader) Run(ctx context.Context) {
	if r.Pause == 0 {
		r.Pause = time.Minute
	}
	r.away = map[uuid.UUID]time.Time{}
	var both sync.WaitGroup
	for _, topic := range []string{stream.In(r.Cell, stream.Views), stream.In(r.Cell, stream.ViewsRetry)} {
		both.Go(func() {
			for ctx.Err() == nil {
				if err := r.read(ctx, topic); err != nil && ctx.Err() == nil {
					slog.ErrorContext(ctx, "counting views", "topic", topic, "error", err)
					rest(ctx, 5*time.Second)
				}
			}
		})
	}
	both.Wait()
}

func (r *Reader) read(ctx context.Context, topic string) error {
	session, err := kgo.NewGroupTransactSession(
		stream.Seeds(r.Brokers),
		kgo.TransactionalID("podzone-views-"+uuid.NewString()),
		kgo.ConsumerGroup("podzone-"+topic),
		// So long does nobody read what a reader had that crashed.
		kgo.SessionTimeout(15*time.Second),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.FetchIsolationLevel(kgo.ReadCommitted()),
	)
	if err != nil {
		return err
	}
	defer session.Close()
	topics, err := kadm.NewClient(session.Client()).ListTopics(ctx, topic)
	if err != nil {
		return err
	}
	if err := topics.Error(); err != nil {
		return err
	}
	id := topics[topic].ID.String()
	retry := stream.In(r.Cell, stream.ViewsRetry)
	for {
		fetched := session.PollRecords(ctx, batch)
		if ctx.Err() != nil {
			return nil
		}
		if err := fetched.Err(); err != nil {
			return err
		}
		if fetched.Empty() {
			continue
		}
		if err := session.Begin(); err != nil {
			return err
		}
		failed, err := r.round(ctx, id, fetched)
		moved := kgo.AbortingFirstErrPromise(session.Client())
		if err == nil {
			for _, record := range failed {
				// These are few and go together, also when ctx ends now.
				session.Produce(context.WithoutCancel(ctx),
					&kgo.Record{Topic: retry, Key: record.Key, Value: record.Value}, moved.Promise())
			}
		}
		// Without a commit this round comes again, and the databases know what they counted.
		err = errors.Join(err, moved.Err())
		if ended := end(ctx, session, err == nil); ended != nil || err != nil {
			return errors.Join(err, ended)
		}
		if topic == retry && len(failed) > 0 {
			rest(ctx, r.Pause)
		}
	}
}

// end also tells Kafka when ctx has ended. If not, the next reader would wait until Kafka gives up on this one.
func end(ctx context.Context, session *kgo.GroupTransactSession, commit bool) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_, err := session.End(ctx, kgo.TransactionEndTry(commit))
	return err
}

// round counts what was fetched, and returns the messages of workspaces that cannot count now.
func (r *Reader) round(ctx context.Context, topicID string, fetched kgo.Fetches) ([]*kgo.Record, error) {
	type part struct {
		workspace uuid.UUID
		place
	}
	views, records := map[part][]seen{}, map[part][]*kgo.Record{}
	fetched.EachRecord(func(record *kgo.Record) {
		view := seen{offset: record.Offset}
		if err := json.Unmarshal(record.Value, &view.View); err != nil {
			slog.ErrorContext(ctx, "a view that nobody can read", "offset", record.Offset, "error", err)
			return
		}
		if time.Since(view.At) > tooOld {
			slog.ErrorContext(ctx, "a view is lost, as its workspace was away for too long", "workspace", view.Workspace)
			return
		}
		at := part{view.Workspace, place{topicID, record.Partition}}
		views[at], records[at] = append(views[at], view), append(records[at], record)
	})
	var (
		group  errgroup.Group
		mutex  sync.Mutex
		failed []*kgo.Record
	)
	group.SetLimit(together)
	for at, some := range views {
		group.Go(func() error {
			err := r.countIn(ctx, at.workspace, at.place, some)
			if errors.Is(err, errUnknown) || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			if err != nil {
				mutex.Lock()
				defer mutex.Unlock()
				failed = append(failed, records[at]...)
			}
			return nil
		})
	}
	return failed, group.Wait()
}

func (r *Reader) countIn(ctx context.Context, workspace uuid.UUID, from place, views []seen) error {
	r.mutex.Lock()
	until := r.away[workspace]
	r.mutex.Unlock()
	if time.Now().Before(until) {
		return errors.New("its database failed a moment ago")
	}
	err := r.try(ctx, workspace, from, views)
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "the views of a workspace have to wait", "workspace", workspace, "error", err)
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if err != nil {
		r.away[workspace] = time.Now().Add(r.Pause)
	} else {
		delete(r.away, workspace)
	}
	return err
}

func (r *Reader) try(ctx context.Context, workspace uuid.UUID, from place, views []seen) error {
	pool, err := r.Databases.PoolFor(ctx, workspace)
	if err != nil {
		return fmt.Errorf("opening its database: %w", err)
	}
	err = count(ctx, pool, from, views)
	// Until the database says whether it counted, nobody else may.
	for range 20 {
		if !errors.Is(err, errUnknown) || ctx.Err() != nil {
			return err
		}
		rest(ctx, time.Second)
		if again := count(ctx, pool, from, views); again == nil || errors.Is(again, errUnknown) {
			err = again
		}
	}
	return err
}

func rest(ctx context.Context, pause time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(pause):
	}
}
