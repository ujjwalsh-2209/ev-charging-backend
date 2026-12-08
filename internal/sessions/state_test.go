package sessions

import "testing"

func TestCanTransition(t *testing.T) {
	legal := []struct {
		from, to Status
	}{
		{StatusPending, StatusStarting},
		{StatusPending, StatusFailed},
		{StatusStarting, StatusActive},
		{StatusStarting, StatusFailed},
		{StatusActive, StatusStopping},
		{StatusActive, StatusCompleted},
		{StatusActive, StatusFailed},
		{StatusStopping, StatusCompleted},
		{StatusStopping, StatusFailed},
	}
	for _, tc := range legal {
		if !CanTransition(tc.from, tc.to) {
			t.Errorf("expected %s -> %s to be allowed", tc.from, tc.to)
		}
	}

	illegal := []struct {
		from, to Status
	}{
		{StatusPending, StatusActive},
		{StatusPending, StatusCompleted},
		{StatusStarting, StatusStopping},
		{StatusActive, StatusStarting},
		{StatusCompleted, StatusActive},
		{StatusCompleted, StatusFailed},
		{StatusFailed, StatusActive},
		{StatusStopping, StatusActive},
	}
	for _, tc := range illegal {
		if CanTransition(tc.from, tc.to) {
			t.Errorf("expected %s -> %s to be rejected", tc.from, tc.to)
		}
	}
}

func TestStatusIsLive(t *testing.T) {
	for _, s := range []Status{StatusPending, StatusStarting, StatusActive, StatusStopping} {
		if !s.IsLive() {
			t.Errorf("%s should be live", s)
		}
	}
	for _, s := range []Status{StatusCompleted, StatusFailed} {
		if s.IsLive() {
			t.Errorf("%s should not be live", s)
		}
	}
}
