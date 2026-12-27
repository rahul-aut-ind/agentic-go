package breaker

import (
	"sync"
	"time"
)

type (
	Breaker struct {
		limit    int
		pause    time.Duration
		maxPause time.Duration
		mu       sync.Mutex
		failures int
		next     time.Duration
		until    time.Time
	}
)

func New(limit int, pause, maxPause time.Duration) *Breaker {
	return &Breaker{limit: limit, pause: pause, maxPause: maxPause}
}

func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failures < b.limit {
		return true
	}
	now := time.Now()
	if now.Before(b.until) {
		return false
	}
	b.until = now.Add(b.next)
	b.next = min(2*b.next, b.maxPause)
	return true
}

func (b *Breaker) Open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failures >= b.limit && time.Now().Before(b.until)
}

func (b *Breaker) Record(ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ok {
		b.failures = 0
		return
	}
	b.failures++
	if b.failures == b.limit {
		b.until = time.Now().Add(b.pause)
		b.next = min(2*b.pause, b.maxPause)
	}
}
