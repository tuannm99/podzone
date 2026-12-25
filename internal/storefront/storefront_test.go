package storefront

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// podzone counts its requests and answers what the test wants.
type podzone struct {
	asked  atomic.Int64
	answer func(w http.ResponseWriter, r *http.Request)
}

func (p *podzone) RoundTrip(r *http.Request) (*http.Response, error) {
	p.asked.Add(1)
	w := httptest.NewRecorder()
	p.answer(w, r)
	return w.Result(), nil
}

func start(t *testing.T, shared *Valkey, answer http.HandlerFunc) (*podzone, *Service) {
	t.Helper()
	p := &podzone{answer: answer}
	s, err := New("http://podzone:4001", 1<<20, shared)
	require.NoError(t, err)
	s.client = &http.Client{Transport: p, Timeout: askTimeout}
	return p, s
}

func get(s *Service, target string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

const shop = "http://acme.localhost/public/shops/tees"

func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", jsonType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestAPageGetsOld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, s := start(t, nil, reply(200, `{"v":1}`))
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String())
		p.answer = reply(200, `{"v":2}`)
		time.Sleep(fresh - time.Millisecond)
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String())
		require.EqualValues(t, 1, p.asked.Load(), "it is fresh")

		time.Sleep(time.Second)
		require.JSONEq(t, `{"v":1}`, get(s, shop).Body.String(), "nobody waits for the new one")
		synctest.Wait()
		require.JSONEq(t, `{"v":2}`, get(s, shop).Body.String())
		require.EqualValues(t, 2, p.asked.Load())

		p.answer = reply(200, `{"v":3}`)
		time.Sleep(fresh + soonOld)
		require.JSONEq(t, `{"v":3}`, get(s, shop).Body.String(), "too old to show")
	})
}

func TestAnOldPageStandsInForPodzone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, s := start(t, nil, reply(200, `{"v":1}`))
		get(s, shop)
		p.answer = reply(503, `{"error":{}}`)
		time.Sleep(2 * soonOld)
		for range 3 {
			w := get(s, shop)
			require.Equal(t, 200, w.Code)
			require.JSONEq(t, `{"v":1}`, w.Body.String())
		}
		require.EqualValues(t, 2, p.asked.Load(), "it does not ask each time")
		w := get(s, shop+"/products/1")
		require.Equal(t, 503, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Equal(t, "5", w.Header().Get("Retry-After"))

		time.Sleep(keep)
		require.Equal(t, 503, get(s, shop).Code, "a day is too old")
		p.answer = reply(200, `{"v":2}`)
		require.JSONEq(t, `{"v":2}`, get(s, shop).Body.String())
	})
}

func TestAClosedShopIsGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, s := start(t, nil, reply(200, `{"v":1}`))
		get(s, shop)
		p.answer = reply(404, `{"error":{"code":"not_found"}}`)
		time.Sleep(fresh + soonOld)
		w := get(s, shop)
		require.Equal(t, 404, w.Code)
		require.Equal(t, "public, max-age=0, s-maxage=10", w.Header().Get("Cache-Control"))
		p.answer = reply(500, "")
		time.Sleep(fresh + soonOld)
		require.Equal(t, 503, get(s, shop).Code, "the page does not come back")
	})
}

func TestOneAsksForAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, s := start(t, nil, func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Second)
			reply(200, `{}`)(w, r)
		})
		var group sync.WaitGroup
		for range 50 {
			group.Go(func() { require.Equal(t, 200, get(s, shop).Code) }) //nolint:testifylint // Goexit ends one caller.
		}
		group.Wait()
		require.EqualValues(t, 1, p.asked.Load())
	})
}

// Who asks too often must not take the page from others.
func TestARefusalIsForOneCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, s := start(t, nil, func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Second)
			status := 200
			if strings.HasPrefix(r.Header.Get("X-Forwarded-For"), "6.6.6.6") {
				status = 429
			}
			reply(status, `{}`)(w, r)
		})
		var bad, good int
		var group sync.WaitGroup
		group.Go(func() { bad = get(s, shop, "X-Forwarded-For", "6.6.6.6").Code })
		time.Sleep(time.Millisecond)
		group.Go(func() { good = get(s, shop, "X-Forwarded-For", "1.1.1.1").Code })
		group.Wait()
		require.Equal(t, 429, bad)
		require.Equal(t, 200, good)
		time.Sleep(2 * soonOld)
		require.Equal(t, 200, get(s, shop, "X-Forwarded-For", "6.6.6.6").Code, "the old one is better than none")
		require.Equal(t, 200, get(s, shop, "X-Forwarded-For", "1.1.1.1").Code)
		require.EqualValues(t, 4, p.asked.Load(), "and the next one asked again")
	})
}

// An answer goes to everybody, so nothing of one buyer may be in the question.
func TestWhatPodzoneHears(t *testing.T) {
	var heard []*http.Request
	_, s := start(t, nil, func(w http.ResponseWriter, r *http.Request) {
		heard = append(heard, r)
		reply(200, `{}`)(w, r)
	})
	get(s, "http://ACME.localhost:8090/public/shops/tees?search=+red+shirt&page=2&x=1",
		"Cookie", "session=1", "Authorization", "Bearer 1", "X-Tenant-ID", "2", "X-Forwarded-For", "1.1.1.1")
	get(s, "http://acme.localhost/public/shops/tees?page=2&search=red%20shirt")
	get(s, "http://other.localhost/public/shops/tees?page=2&search=red%20shirt")
	get(s, shop+"?page=99999999")
	get(s, shop+"?page=1000")
	get(s, shop+"?page=-4")
	get(s, shop)
	require.Len(t, heard, 4, "the same page has one name")
	require.Equal(t, "acme.localhost", heard[0].Host)
	require.Equal(t, "/public/shops/tees?page=2&search=red+shirt", heard[0].URL.String()[len("http://podzone:4001"):])
	require.NotEmpty(t, heard[0].Header.Get("X-Request-ID"), "to find it in both logs")
	require.Len(t, heard[0].Header, 3)
	require.NotEmpty(t, heard[0].Header.Get("Traceparent"))
	require.Equal(t, "1.1.1.1, 192.0.2.1", heard[0].Header.Get("X-Forwarded-For"))
	require.Equal(t, "other.localhost", heard[1].Host)
	require.Equal(t, 404, get(s, shop+"?search="+strings.Repeat("a", longest)).Code)
	require.Len(t, heard, 4)
}

func TestHeaders(t *testing.T) {
	_, s := start(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "photos") {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("jpeg"))
			return
		}
		w.Header().Set("Set-Cookie", "a=b")
		reply(200, `{}`)(w, r)
	})
	w := get(s, shop)
	require.Contains(t, w.Header().Get("Cache-Control"), "s-maxage=60")
	require.Empty(t, w.Header().Get("Set-Cookie"))
	tag := w.Header().Get("Etag")
	w = get(s, shop, "If-None-Match", `"x", W/`+tag)
	require.Equal(t, 304, w.Code)
	require.Empty(t, w.Body.String())
	w = get(s, "http://acme.localhost/public/photos/1/2.jpg")
	require.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	require.Equal(t, "image/jpeg", w.Header().Get("Content-Type"))
	require.Equal(t, "jpeg", w.Body.String())
	require.Equal(t, 404, get(s, "http://acme.localhost/public/orders/1").Code, "podzone has the rest")

	require.Contains(t, get(s, "/metrics").Body.String(), `storefront_answers_total{from="podzone"} 2`)
	require.Equal(t, 200, get(s, "/ready").Code)
	s.Stopping.Store(true)
	require.Equal(t, 503, get(s, "/ready").Code)
	require.Equal(t, 200, get(s, "/health").Code)
}

func TestMemoryHasALimit(t *testing.T) {
	m := newMemory(10 * (overhead + 100))
	for i := range 100 {
		m.put(fmt.Sprint(i), answer{Body: make([]byte, 90)})
		m.get("0")
	}
	require.LessOrEqual(t, m.size, m.limit)
	require.Len(t, m.byKey, m.order.Len())
	_, ok := m.get("0")
	require.True(t, ok, "it is in use")
	_, ok = m.get("50")
	require.False(t, ok)
	size := m.size
	m.put("0", answer{Body: make([]byte, 90)})
	require.Equal(t, size, m.size)
	m.put("0", answer{Body: make([]byte, m.limit)})
	_, ok = m.get("0")
	require.False(t, ok, "too large, and the old one is not right any more")
}

func TestNewRefusesNoAddress(t *testing.T) {
	_, err := New("podzone", 1, nil)
	require.Error(t, err)
	_, err = OpenValkey("valkey:6379")
	require.Error(t, err)
}

func TestAShopOfAnotherCell(t *testing.T) {
	p, s := start(t, nil, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Tenant-Elsewhere", "its-workspace")
		w.WriteHeader(http.StatusMisdirectedRequest)
	})
	for range 2 {
		got := get(s, shop)
		require.Equal(t, http.StatusMisdirectedRequest, got.Code)
		require.Equal(t, "its-workspace", got.Header().Get("X-Tenant-Elsewhere"), "for switchyard")
		require.Equal(t, "no-store", got.Header().Get("Cache-Control"))
	}
	require.EqualValues(t, 2, p.asked.Load(), "nobody remembers it")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, shop+"/products/x/views", nil))
	require.Equal(t, http.StatusMisdirectedRequest, w.Code)
}

func TestAPageIsCompressedOnce(t *testing.T) {
	long := `{"v":"` + strings.Repeat("shirt ", 500) + `"}`
	_, s := start(t, nil, reply(200, long))
	plain, small := get(s, shop), get(s, shop, "Accept-Encoding", "gzip")
	require.Equal(t, long, plain.Body.String())
	require.Equal(t, "gzip", small.Header().Get("Content-Encoding"))
	require.Less(t, small.Body.Len(), len(long)/10)
	require.Equal(t, fmt.Sprint(small.Body.Len()), small.Header().Get("Content-Length"))
	tag := small.Header().Get("Etag")
	require.Equal(t, tag, plain.Header().Get("Etag"))
	require.True(t, strings.HasPrefix(tag, `W/"`), "it stands for both forms")
	same := get(s, shop, "Accept-Encoding", "gzip", "If-None-Match", tag)
	require.Equal(t, 304, same.Code)
	require.Equal(t, "Accept-Encoding", same.Header().Get("Vary"))
}
