package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeLister struct {
	stuck  []int64
	silent []int64
	err    error
}

func (f *fakeLister) ListStuckStarts(context.Context, time.Time) ([]int64, error) {
	return f.stuck, f.err
}
func (f *fakeLister) ListSilentSessions(context.Context, time.Time) ([]int64, error) {
	return f.silent, f.err
}

type fakeCloser struct {
	failed   []int64
	closed   []int64
	closeErr error
}

func (f *fakeCloser) FailStuckStart(_ context.Context, id int64) error {
	f.failed = append(f.failed, id)
	return nil
}
func (f *fakeCloser) ForceClose(_ context.Context, id int64, _ string) error {
	if f.closeErr != nil {
		return f.closeErr
	}
	f.closed = append(f.closed, id)
	return nil
}

func TestReapOnceClosesStuckAndSilentSessions(t *testing.T) {
	lister := &fakeLister{stuck: []int64{1, 2}, silent: []int64{3}}
	closer := &fakeCloser{}
	now := time.Now()

	n, err := ReapOnce(context.Background(), lister, closer, time.Minute, 10*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("repaired = %d, want 3", n)
	}
	if len(closer.failed) != 2 || len(closer.closed) != 1 {
		t.Fatalf("failed=%v closed=%v", closer.failed, closer.closed)
	}
}

func TestReapOnceContinuesAfterOneFailure(t *testing.T) {
	lister := &fakeLister{silent: []int64{1, 2}}
	closer := &fakeCloser{closeErr: errors.New("boom")}

	n, err := ReapOnce(context.Background(), lister, closer, time.Minute, 10*time.Minute, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("repaired = %d, want 0", n)
	}
}

func TestReapOnceReturnsListError(t *testing.T) {
	lister := &fakeLister{err: errors.New("db down")}
	if _, err := ReapOnce(context.Background(), lister, &fakeCloser{}, time.Minute, time.Minute, time.Now()); err == nil {
		t.Fatal("expected an error")
	}
}
