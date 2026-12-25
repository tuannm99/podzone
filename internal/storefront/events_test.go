package storefront

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/stream"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func view(s *Service, target string) int {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, target, nil))
	return w.Code
}

// of answers for a shop of a workspace, with a number that the test changes.
func of(workspace, store uuid.UUID, version *atomic.Int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(stream.WorkspaceHeader, workspace.String())
		w.Header().Set(stream.StoreHeader, store.String())
		body, _ := json.Marshal(map[string]int64{"v": version.Load()})
		reply(200, string(body))(w, r)
	}
}

func TestAChangeMakesAPageOldAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var version atomic.Int64
		workspace := uuid.New()
		p, s := start(t, nil, of(workspace, uuid.New(), &version))
		w := get(s, shop)
		require.Empty(t, w.Header().Get(stream.WorkspaceHeader), "buyers do not need to know")
		require.Empty(t, w.Header().Get(stream.StoreHeader))
		version.Store(1)
		time.Sleep(look)
		s.changed.note(uuid.NewString())
		require.JSONEq(t, `{"v":0}`, get(s, shop).Body.String(), "another workspace")
		require.EqualValues(t, 1, p.asked.Load())

		s.changed.note(workspace.String())
		time.Sleep(look)
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String())
		time.Sleep(look)
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String())
		require.EqualValues(t, 2, p.asked.Load(), "one change asks once")

		time.Sleep(look)
		s.changed.note(workspace.String())
		p.answer = reply(503, "")
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String(), "an old page is better than none")
	})
}

func TestWhichViewsCount(t *testing.T) {
	var version atomic.Int64
	_, s := start(t, nil, of(uuid.New(), uuid.New(), &version))
	require.Equal(t, 204, view(s, shop+"/products/"+uuid.NewString()+"/views"), "also without Kafka")
	require.Equal(t, 404, view(s, shop+"/products/shirt/views"))
	_, s = start(t, nil, reply(404, `{"error":{}}`))
	require.Equal(t, 404, view(s, shop+"/products/"+uuid.NewString()+"/views"))
	_, s = start(t, nil, reply(503, ""))
	require.Equal(t, 503, view(s, shop+"/products/"+uuid.NewString()+"/views"))
}

func TestKafkaTellsAndTakes(t *testing.T) {
	brokers, _ := testkit.Kafka(t)
	var version atomic.Int64
	workspace, store, product := uuid.New(), uuid.New(), uuid.New()
	p, s := start(t, nil, of(workspace, store, &version))
	end, err := s.Connect(brokers, "") // Before there are topics, as programs start in any order.
	require.NoError(t, err)
	client, err := stream.Open(brokers, kgo.ConsumeTopics(stream.Views))
	require.NoError(t, err)
	defer client.Close()
	stream.MakeTopics(t.Context(), client, "", 1)

	get(s, shop)
	version.Store(1)
	require.Eventually(t, func() bool {
		change, err := stream.Record(stream.Catalog, workspace, stream.Change{ID: uuid.New(), Workspace: workspace})
		require.NoError(t, err)
		require.NoError(t, client.ProduceSync(t.Context(), change).FirstErr())
		return get(s, shop).Body.String() == `{"v":1}`
	}, fresh-2*time.Second, 200*time.Millisecond, "sooner than by its age")
	require.Positive(t, p.asked.Load())
	require.Eventually(t, func() bool { return s.changed.lifetime() == settled }, 2*check, 100*time.Millisecond,
		"it has heard of all")

	require.Equal(t, 204, view(s, shop+"/products/"+product.String()+"/views"))
	end(t.Context())
	require.Contains(t, get(s, "http://acme.localhost/metrics").Body.String(), `storefront_views_total{outcome="kept"} 1`)
	records := client.PollFetches(t.Context()).Records()
	require.Len(t, records, 1)
	var got stream.View
	require.NoError(t, json.Unmarshal(records[0].Value, &got))
	require.WithinDuration(t, time.Now(), got.At, time.Minute)
	got.At = time.Time{}
	require.Equal(t, stream.View{Workspace: workspace, Store: store, Product: product}, got)
	require.Equal(t, workspace.String(), string(records[0].Key))
}

func TestAPageStaysWhileWeHearOfAllChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var version atomic.Int64
		workspace := uuid.New()
		p, s := start(t, nil, of(workspace, uuid.New(), &version))
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go func() {
			for ctx.Err() == nil {
				s.changed.heardAll(time.Now())
				time.Sleep(check)
			}
		}()
		get(s, shop)
		time.Sleep(settled - time.Second)
		get(s, shop)
		require.EqualValues(t, 1, p.asked.Load())
		s.changed.note(workspace.String())
		time.Sleep(look)
		get(s, shop)
		require.EqualValues(t, 2, p.asked.Load(), "it changed")

		stop()
		time.Sleep(fresh + deaf)
		get(s, shop)
		synctest.Wait()
		require.EqualValues(t, 3, p.asked.Load(), "nobody tells us any more")
	})
}
