package library

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

type fakeWriter struct {
	msgs     []kafka.Message
	writeErr error
	closeErr error
	closed   bool
}

func (f *fakeWriter) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	f.msgs = append(f.msgs, msgs...)
	return f.writeErr
}

func (f *fakeWriter) Close() error {
	f.closed = true
	return f.closeErr
}

func TestNewKafkaPublisher(t *testing.T) {
	p := NewKafkaPublisher("kafka:9092", nil)
	if p == nil {
		t.Fatal("publisher is nil")
	}
	w, ok := p.writer.(*kafka.Writer)
	if !ok {
		t.Fatalf("unexpected writer type: %T", p.writer)
	}
	if w.Topic != "book.read" {
		t.Fatalf("unexpected topic: %q", w.Topic)
	}
	if !w.Async {
		t.Fatal("writer must be async")
	}
	w.Completion(nil, nil)
	w.Completion(nil, errors.New("boom"))
}

func TestKafkaPublisherPublishBookRead(t *testing.T) {
	t.Run("fills defaults", func(t *testing.T) {
		fw := &fakeWriter{}
		p := &KafkaPublisher{writer: fw, log: testLogger()}
		p.PublishBookRead(BookReadEvent{UserID: "42", BookID: 1, CategoryID: "classic"})

		if len(fw.msgs) != 1 {
			t.Fatalf("want 1 message, got %d", len(fw.msgs))
		}
		if string(fw.msgs[0].Key) != "classic" {
			t.Fatalf("unexpected key: %q", string(fw.msgs[0].Key))
		}
		var ev BookReadEvent
		if err := json.Unmarshal(fw.msgs[0].Value, &ev); err != nil {
			t.Fatal(err)
		}
		if ev.EventID == "" || ev.ReadAt.IsZero() || ev.UserID != "42" || ev.BookID != 1 || ev.CategoryID != "classic" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	})

	t.Run("keeps preset fields", func(t *testing.T) {
		fw := &fakeWriter{}
		p := &KafkaPublisher{writer: fw, log: testLogger()}
		readAt := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		p.PublishBookRead(BookReadEvent{
			EventID:    "evt-1",
			UserID:     "42",
			BookID:     1,
			CategoryID: "classic",
			ReadAt:     readAt,
		})

		var ev BookReadEvent
		if err := json.Unmarshal(fw.msgs[0].Value, &ev); err != nil {
			t.Fatal(err)
		}
		if ev.EventID != "evt-1" || !ev.ReadAt.Equal(readAt) {
			t.Fatalf("unexpected event: %+v", ev)
		}
	})

	t.Run("write error is only logged", func(t *testing.T) {
		fw := &fakeWriter{writeErr: errors.New("kafka down")}
		p := &KafkaPublisher{writer: fw, log: testLogger()}
		p.PublishBookRead(BookReadEvent{UserID: "42", BookID: 1, CategoryID: "classic"})
		if len(fw.msgs) != 1 {
			t.Fatalf("want 1 message, got %d", len(fw.msgs))
		}
	})
}

func TestKafkaPublisherClose(t *testing.T) {
	wantErr := errors.New("close err")
	fw := &fakeWriter{closeErr: wantErr}
	p := &KafkaPublisher{writer: fw, log: testLogger()}
	if err := p.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("want %v, got %v", wantErr, err)
	}
	if !fw.closed {
		t.Fatal("writer was not closed")
	}
}
