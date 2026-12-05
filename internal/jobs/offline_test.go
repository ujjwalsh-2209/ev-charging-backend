package jobs

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type stubMarker struct {
	calls atomic.Int32
}

func (m *stubMarker) MarkStaleOffline(_ context.Context, _ time.Time) (int, error) {
	m.calls.Add(1)
	return 2, nil
}

func TestRunOfflineDetectorStopsOnCancel(t *testing.T) {
	m := &stubMarker{}
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		RunOfflineDetector(ctx, m, 15*time.Millisecond, 90*time.Second)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunOfflineDetector did not stop on context cancel")
	}
	if m.calls.Load() == 0 {
		t.Fatal("expected at least one MarkStaleOffline call")
	}
}
