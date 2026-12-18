package whatsapp

import (
	"testing"
	"time"
)

func TestReconnectDelayBounds(t *testing.T) {
	prev := time.Duration(0)
	for attempt := 1; attempt <= 10; attempt++ {
		d := ReconnectDelay(attempt)
		if d < time.Second || d > 80*time.Second {
			t.Fatalf("attempt %d delay out of range: %v", attempt, d)
		}
		if attempt > 1 && d < prev/2 {
			t.Fatalf("delay should grow with attempts: %v then %v", prev, d)
		}
		prev = d
	}
}
