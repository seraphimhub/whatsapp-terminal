package app

import (
	"testing"

	"wa/internal/ui"
)

func TestEventQueueCoalescesRefresh(t *testing.T) {
	q := newEventQueue()
	for i := 0; i < 100; i++ {
		q.notify(ui.RefreshMsg{})
	}
	if len(q.refresh) != 1 {
		t.Fatalf("refresh channel should hold one coalesced token, got %d", len(q.refresh))
	}
	if len(q.critical) != 0 {
		t.Fatal("refresh must not use the critical queue")
	}
}

func TestEventQueueDropsAreCounted(t *testing.T) {
	q := &eventQueue{critical: make(chan any, 2), refresh: make(chan struct{}, 1)}
	for i := 0; i < 5; i++ {
		q.notify(ui.StatusMsg{Text: "x"})
	}
	if len(q.critical) != 2 {
		t.Fatalf("critical queue length = %d, want 2", len(q.critical))
	}
	if q.dropped.Load() != 3 {
		t.Fatalf("dropped = %d, want 3", q.dropped.Load())
	}
}
