package room

import "sync"

// Cache keeps finished pictures (as PNG bytes) so the same room is not drawn twice.
//
// The key is made by the caller and must say everything the picture depends on. When anything in the room changes, the key changes,
// so the old picture is simply never asked for again and drops out when the cache is full. Nothing has to be cleared by hand.
type Cache struct {
	mu    sync.Mutex
	max   int
	items map[string][]byte
	order []string // oldest first
}

// NewCache keeps at most max pictures.
func NewCache(max int) *Cache {
	if max < 1 {
		max = 1
	}
	return &Cache{max: max, items: map[string][]byte{}}
}

// Get returns the picture for key, calling build to make it when it is not there yet. A picture that failed to build is not kept.
// The returned bytes are shared: the caller must not change them.
func (c *Cache) Get(key string, build func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	if b, ok := c.items[key]; ok {
		c.mu.Unlock()
		return b, nil
	}
	c.mu.Unlock()

	b, err := build() // built outside the lock: drawing takes a moment and must not block other rooms
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; !ok { // someone else may have built it meanwhile; keep theirs
		c.items[key] = b
		c.order = append(c.order, key)
		for len(c.order) > c.max {
			delete(c.items, c.order[0])
			c.order = c.order[1:]
		}
	}
	return c.items[key], nil
}

// Len is how many pictures are kept.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}
