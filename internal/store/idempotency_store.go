package store

import (
	"sync"
	"time"
)

const idempotencyTTL = 24 * time.Hour

type IdempotencyRecord struct {
	Key          string
	Endpoint     string
	ResponseBody []byte
	StatusCode   int
	CreatedAt    time.Time
}

type IdempotencyStore struct {
	mu      sync.RWMutex
	records map[string]*IdempotencyRecord
}

func NewIdempotencyStore() *IdempotencyStore {
	return &IdempotencyStore{records: make(map[string]*IdempotencyRecord)}
}

func (s *IdempotencyStore) Get(key, endpoint string) (*IdempotencyRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.records[key]
	if !ok {
		return nil, false
	}
	if time.Since(r.CreatedAt) > idempotencyTTL {
		return nil, false
	}
	return r, true
}

func (s *IdempotencyStore) Set(key, endpoint string, statusCode int, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[key] = &IdempotencyRecord{
		Key:          key,
		Endpoint:     endpoint,
		ResponseBody: body,
		StatusCode:   statusCode,
		CreatedAt:    time.Now(),
	}
}

// Cleanup removes expired records. Call from a background goroutine.
func (s *IdempotencyStore) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, r := range s.records {
		if time.Since(r.CreatedAt) > idempotencyTTL {
			delete(s.records, k)
		}
	}
}
