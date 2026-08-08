package adapter

import (
	"testing"
	"time"
)

func TestReasoningStoreSharesAndExpiresToolState(t *testing.T) {
	store := NewReasoningStore(time.Minute, 4, 1024)
	now := time.Unix(100, 0)
	store.now = func() time.Time { return now }

	if !store.Put([]string{"call-a", "call-b"}, "reasoning") {
		t.Fatal("expected state to be stored")
	}
	for _, id := range []string{"call-a", "call-b"} {
		if got, ok := store.Get(id); !ok || got != "reasoning" {
			t.Fatalf("id=%s got=%q ok=%t", id, got, ok)
		}
	}

	now = now.Add(time.Minute)
	if _, ok := store.Get("call-a"); ok {
		t.Fatal("expected expired state to be removed")
	}
}

func TestReasoningStoreEvictsOldestAndBoundsBytes(t *testing.T) {
	store := NewReasoningStore(time.Hour, 2, 8)
	now := time.Unix(100, 0)
	store.now = func() time.Time { return now }

	if !store.Put([]string{"one"}, "1234") {
		t.Fatal("expected first state")
	}
	now = now.Add(time.Second)
	if !store.Put([]string{"two"}, "5678") {
		t.Fatal("expected second state")
	}
	now = now.Add(time.Second)
	if !store.Put([]string{"three"}, "abcd") {
		t.Fatal("expected third state")
	}
	if _, ok := store.Get("one"); ok {
		t.Fatal("expected oldest state eviction")
	}
	if _, ok := store.Get("two"); !ok {
		t.Fatal("expected newer state to remain")
	}
	if store.Put([]string{"large"}, "123456789") {
		t.Fatal("expected oversized state to be rejected")
	}
}
