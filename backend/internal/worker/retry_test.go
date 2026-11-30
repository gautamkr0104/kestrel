package worker

import (
	"testing"
	"time"
)

func TestCalculateBackoff(t *testing.T) {
	base := 2 * time.Second
	maxDelay := 30 * time.Second

	d1 := CalculateBackoff(1, base, maxDelay)
	if d1 < base || d1 > 3*time.Second {
		t.Fatalf("attempt 1 backoff out of expected range: %v", d1)
	}

	d2 := CalculateBackoff(2, base, maxDelay)
	if d2 < 3*time.Second || d2 > 5*time.Second {
		t.Fatalf("attempt 2 backoff out of expected range: %v", d2)
	}

	d10 := CalculateBackoff(10, base, maxDelay)
	if d10 > time.Duration(float64(maxDelay)*1.2) {
		t.Fatalf("attempt 10 exceeded maxDelay+jitter: %v", d10)
	}
}
