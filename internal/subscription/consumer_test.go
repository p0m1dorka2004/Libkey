package subscription

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNewConsumer(t *testing.T) {
	c := NewConsumer("localhost:9092", newTestService(&fakeRepo{}, &fakeCache{}), nil)
	if c == nil {
		t.Fatal("consumer is nil")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}
}

func TestConsumerHandleMessage(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		repo := &fakeRepo{}
		c := &Consumer{svc: newTestService(repo, &fakeCache{}), log: NewService(&fakeRepo{}, &fakeCache{}, nil).log}
		data := []byte(`{"event_id":"evt-1","user_id":"42","book_id":1,"category_id":"classic","read_at":"2026-12-21T10:00:00Z"}`)
		if err := c.handleMessage(ctx, data); err != nil {
			t.Fatal(err)
		}
		if repo.readEvent != "evt-1" || repo.readCat != "classic" {
			t.Fatalf("unexpected args: %q %q", repo.readEvent, repo.readCat)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		repo := &fakeRepo{}
		c := &Consumer{svc: newTestService(repo, &fakeCache{}), log: NewService(&fakeRepo{}, &fakeCache{}, nil).log}
		if err := c.handleMessage(ctx, []byte("{bad")); err == nil {
			t.Fatal("want error for invalid json")
		}
		if repo.readEvent != "" {
			t.Fatal("repository must not be called")
		}
	})

	t.Run("service error", func(t *testing.T) {
		wantErr := errors.New("db down")
		repo := &fakeRepo{addReadErr: wantErr}
		c := &Consumer{svc: newTestService(repo, &fakeCache{}), log: NewService(&fakeRepo{}, &fakeCache{}, nil).log}
		data := []byte(`{"event_id":"evt-1","user_id":"42","book_id":1,"category_id":"classic","read_at":"2026-12-21T10:00:00Z"}`)
		if err := c.handleMessage(ctx, data); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestConsumerRunStopsOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c := NewConsumer("127.0.0.1:1", newTestService(&fakeRepo{}, &fakeCache{}), nil)
	defer c.Close()

	done := make(chan struct{})
	go func() {
		c.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}
}
