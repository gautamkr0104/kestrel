package worker

import (
	"math"
	"math/rand/v2"
	"time"
)

// CalculateBackoff computes exponential backoff with up to 20% jitter.
// attempt is 1-based (attempt=1 -> ~baseDelay, attempt=2 -> ~2*baseDelay, ...).
func CalculateBackoff(attempt int, baseDelay, maxDelay time.Duration) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if baseDelay <= 0 {
		baseDelay = 2 * time.Second
	}
	if maxDelay < baseDelay {
		maxDelay = 5 * time.Minute
	}

	mult := math.Pow(2, float64(attempt-1))
	delay := time.Duration(float64(baseDelay) * mult)
	if delay > maxDelay || delay <= 0 {
		delay = maxDelay
	}

	// Add bounded jitter (+/- 15%) to avoid thundering-herd retries.
	jitterRange := float64(delay) * 0.15
	jitter := (rand.Float64()*2 - 1) * jitterRange
	finalDelay := time.Duration(float64(delay) + jitter)
	if finalDelay < baseDelay {
		return baseDelay
	}
	return finalDelay
}
