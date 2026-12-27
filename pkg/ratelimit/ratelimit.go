package ratelimit

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/firebase/genkit/go/core/status"
)

const window = time.Minute

var ErrLimit = status.Errorf(status.ErrResourceExhausted, "limit of requests per minute reached")

type (
	doer interface {
		Do(*http.Request) (*http.Response, error)
	}

	Transport struct {
		client  doer
		maxWait time.Duration
		mu      sync.Mutex
		slots   []time.Time
		oldest  int
	}
)

func NewTransport(client doer, perMinute int, maxWait time.Duration) *Transport {
	return &Transport{client: client, maxWait: maxWait, slots: make([]time.Time, perMinute)}
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	wait, ok := t.reserve()
	if !ok {
		return nil, fmt.Errorf("%w, next one in %s", ErrLimit, wait.Round(time.Second))
	}
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-time.After(wait):
		return t.client.Do(req)
	}
}

func (t *Transport) reserve() (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	start := now
	if free := t.slots[t.oldest].Add(window); free.After(now) {
		start = free
	}
	wait := start.Sub(now)
	if wait > t.maxWait {
		return wait, false
	}
	t.slots[t.oldest] = start
	t.oldest = (t.oldest + 1) % len(t.slots)
	return wait, true
}
