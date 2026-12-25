package storefront

import (
	"container/list"
	"sync"
	"time"
)

// answer is what podzone said to a question.
type answer struct {
	Status int
	Type   string
	Body   []byte
	// Packed is Body in gzip, or nil when that is no use, as for photos.
	Packed []byte
	Tag    string
	// Workspace and Store are whose page it is, if podzone said so.
	Workspace, Store string
	// At is when podzone said it.
	At time.Time
	// next is when this copy has to look for a newer one.
	next time.Time
}

func (a answer) good() bool { return a.Status == 200 }

// memory keeps the answers that were used last, up to a size.
type memory struct {
	limit int

	mutex sync.Mutex
	size  int
	order *list.List // the last used is in front
	byKey map[string]*list.Element
}

type remembered struct {
	key string
	answer
}

func newMemory(limit int) *memory {
	return &memory{limit: limit, order: list.New(), byKey: map[string]*list.Element{}}
}

// overhead is about what an answer needs besides its key and body.
const overhead = 512

func (r *remembered) size() int { return len(r.key) + len(r.Body) + len(r.Packed) + overhead }

func (m *memory) get(key string) (answer, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	element, ok := m.byKey[key]
	if !ok {
		return answer{}, false
	}
	m.order.MoveToFront(element)
	return element.Value.(*remembered).answer, true
}

func (m *memory) put(key string, a answer) {
	one := &remembered{key: key, answer: a}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if element, ok := m.byKey[key]; ok {
		m.drop(element)
	}
	// One answer must not push out all others.
	if one.size() > m.limit/4 {
		return
	}
	m.byKey[key] = m.order.PushFront(one)
	m.size += one.size()
	for m.size > m.limit {
		m.drop(m.order.Back())
	}
}

func (m *memory) drop(element *list.Element) {
	one := m.order.Remove(element).(*remembered)
	delete(m.byKey, one.key)
	m.size -= one.size()
}
