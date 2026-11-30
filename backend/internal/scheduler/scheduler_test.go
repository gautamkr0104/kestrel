package scheduler

import (
	"testing"
	"time"
)

func TestNextRunTime(t *testing.T) {
	base := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	nextUTC, err := NextRunTime("*/5 * * * *", "UTC", base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantUTC := time.Date(2026, 11, 30, 10, 5, 0, 0, time.UTC)
	if !nextUTC.Equal(wantUTC) {
		t.Fatalf("got %v, want %v", nextUTC, wantUTC)
	}

	// Timezone-aware check: 00:00 in Asia/Kolkata (UTC+5:30) is 18:30 UTC
	nextIST, err := NextRunTime("0 0 * * *", "Asia/Kolkata", base)
	if err != nil {
		t.Fatalf("unexpected error for IST: %v", err)
	}
	if nextIST.Hour() != 18 || nextIST.Minute() != 30 {
		t.Fatalf("expected 18:30 UTC for 00:00 Asia/Kolkata, got %v", nextIST)
	}

	if _, err := NextRunTime("invalid-cron", "UTC", base); err == nil {
		t.Fatal("expected error for invalid cron")
	}
	if _, err := NextRunTime("* * * * *", "Mars/Olympus", base); err == nil {
		t.Fatal("expected error for invalid timezone")
	}
}
