package domain

import "testing"

func TestCanTransitionJobStatus(t *testing.T) {
	cases := []struct {
		from JobStatus
		to   JobStatus
		want bool
	}{
		{JobStatusPending, JobStatusRunning, true},
		{JobStatusPending, JobStatusCancelled, true},
		{JobStatusPending, JobStatusCompleted, false},
		{JobStatusRunning, JobStatusCompleted, true},
		{JobStatusRunning, JobStatusRetrying, true},
		{JobStatusRunning, JobStatusDeadLetter, true},
		{JobStatusRetrying, JobStatusRunning, true},
		{JobStatusFailed, JobStatusPending, true},     // replay
		{JobStatusDeadLetter, JobStatusPending, true}, // replay
		{JobStatusCancelled, JobStatusPending, true},  // replay
		{JobStatusCompleted, JobStatusPending, false},
		{JobStatusCompleted, JobStatusRunning, false},
	}

	for _, tc := range cases {
		if got := CanTransitionJobStatus(tc.from, tc.to); got != tc.want {
			t.Errorf("CanTransitionJobStatus(%s, %s) = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}
