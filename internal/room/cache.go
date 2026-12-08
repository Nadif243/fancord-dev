package room

import (
	"container/list"
	"sync"
)

type cacheEntry struct {
	key  string
	data []byte
}

type cacheCall struct {
	done chan struct{}
	data []byte
	err  error
}

// Cache keeps finished pictures (as PNG bytes) in an LRU cache so the same room, house, preview or shop shelf is not drawn twice.
//
// The key is made by the caller and must say everything the picture depends on. When anything in the room changes, the key changes,
// so the old picture is simply never asked for again and drops out when least recently used. Concurrent misses for the same key share
// one build instead of drawing the same picture in parallel.
type Cache struct {
	mu       sync.Mutex
	max      int
	items    map[string]*list.Element
	lru      *list.List // front = most recently used, back = least recently used
	inflight map[string]*cacheCall
}

// NewCache keeps at most max pictures.
func NewCache(max int) *Cache {
	if max < 1 {
		max = 1
	}
	return &Cache{
		max:      max,
		items:    make(map[string]*list.Element, max),
		lru:      list.New(),
		inflight: map[string]*cacheCall{},
	}
}

// Get returns the picture for key, calling build to make it when it is not there yet. A picture that failed to build is not kept.
// The returned bytes are shared: the caller must not change them.
func (c *Cache) Get(key string, build func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	if elem, ok := c.items[key]; ok {
		c.lru.MoveToFront(elem)
		b := elem.Value.(*cacheEntry).data
		c.mu.Unlock()
		return b, nil
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-call.done
		return call.data, call.err
	}
	call := &cacheCall{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	defer func() {
		// Always clean up inflight and unblock waiters even if build panics.
		c.mu.Lock()
		delete(c.inflight, key)
		c.mu.Unlock()
		close(call.done)
	}()

	b, err := build() // built outside the lock: drawing takes a moment and must not block other rooms
	call.data, call.err = b, err
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if elem, ok := c.items[key]; ok {
		c.lru.MoveToFront(elem)
		elem.Value.(*cacheEntry).data = b
	} else {
		elem = c.lru.PushFront(&cacheEntry{key: key, data: b})
		c.items[key] = elem
		for c.lru.Len() > c.max {
			oldest := c.lru.Back()
			if oldest == nil {
				break
			}
			c.lru.Remove(oldest)
			delete(c.items, oldest.Value.(*cacheEntry).key)
		}
	}
	c.mu.Unlock()
	return b, nil
}

// Len is how many pictures are kept.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}
