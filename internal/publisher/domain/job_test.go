package domain

import "testing"

func TestJobPublishableStates(t *testing.T) {
	cases := []struct {
		status Status
		want   bool
	}{
		{StatusReady, true},
		{StatusRetryWait, true},
		{StatusProcessing, false},
		{StatusPublished, false},
		{StatusBlocked, false},
	}

	for _, tc := range cases {
		job := Job{Status: tc.status}
		if got := job.Publishable(); got != tc.want {
			t.Fatalf("status %q: got %v want %v", tc.status, got, tc.want)
		}
	}
}
