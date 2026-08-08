package adapter

import (
	"sync"
	"time"
)

type reasoningGroup struct {
	reasoning string
	ids       []string
	createdAt time.Time
	expiresAt time.Time
}

type ReasoningStore struct {
	mu         sync.Mutex
	ttl        time.Duration
	maxEntries int
	maxBytes   int64
	now        func() time.Time
	byID       map[string]*reasoningGroup
	groups     map[*reasoningGroup]struct{}
	totalBytes int64
}

func NewReasoningStore(ttl time.Duration, maxEntries int, maxBytes int64) *ReasoningStore {
	return &ReasoningStore{
		ttl:        ttl,
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		now:        time.Now,
		byID:       make(map[string]*reasoningGroup),
		groups:     make(map[*reasoningGroup]struct{}),
	}
}

func (s *ReasoningStore) Put(toolCallIDs []string, reasoning string) bool {
	ids := uniqueNonEmpty(toolCallIDs)
	if len(ids) == 0 || reasoning == "" || int64(len(reasoning)) > s.maxBytes || len(ids) > s.maxEntries {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneExpired(now)

	for _, id := range ids {
		if existing := s.byID[id]; existing != nil {
			s.remove(existing)
		}
	}
	for len(s.byID)+len(ids) > s.maxEntries || s.totalBytes+int64(len(reasoning)) > s.maxBytes {
		oldest := s.oldest()
		if oldest == nil {
			return false
		}
		s.remove(oldest)
	}

	group := &reasoningGroup{
		reasoning: reasoning,
		ids:       ids,
		createdAt: now,
		expiresAt: now.Add(s.ttl),
	}
	s.groups[group] = struct{}{}
	s.totalBytes += int64(len(reasoning))
	for _, id := range ids {
		s.byID[id] = group
	}
	return true
}

func (s *ReasoningStore) Get(toolCallID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneExpired(s.now())
	group := s.byID[toolCallID]
	if group == nil {
		return "", false
	}
	return group.reasoning, true
}

func (s *ReasoningStore) pruneExpired(now time.Time) {
	for group := range s.groups {
		if !now.Before(group.expiresAt) {
			s.remove(group)
		}
	}
}

func (s *ReasoningStore) oldest() *reasoningGroup {
	var oldest *reasoningGroup
	for group := range s.groups {
		if oldest == nil || group.createdAt.Before(oldest.createdAt) {
			oldest = group
		}
	}
	return oldest
}

func (s *ReasoningStore) remove(group *reasoningGroup) {
	if _, ok := s.groups[group]; !ok {
		return
	}
	delete(s.groups, group)
	s.totalBytes -= int64(len(group.reasoning))
	for _, id := range group.ids {
		if s.byID[id] == group {
			delete(s.byID, id)
		}
	}
}

func uniqueNonEmpty(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
