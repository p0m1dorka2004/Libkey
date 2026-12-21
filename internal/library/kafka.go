package library

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

type BookReadEvent struct {
	EventID    string    `json:"event_id"`
	UserID     string    `json:"user_id"`
	BookID     int64     `json:"book_id"`
	CategoryID string    `json:"category_id"`
	ReadAt     time.Time `json:"read_at"`
}

type EventPublisher interface {
	PublishBookRead(event BookReadEvent)
}

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

type KafkaPublisher struct {
	writer messageWriter
	log    *slog.Logger
}

func NewKafkaPublisher(broker string, log *slog.Logger) *KafkaPublisher {
	if log == nil {
		log = slog.Default()
	}
	w := &kafka.Writer{
		Addr:         kafka.TCP(broker),
		Topic:        "book.read",
		Balancer:     &kafka.Hash{},
		Async:        true,
		WriteTimeout: 2 * time.Second,
		RequiredAcks: kafka.RequireOne,
		Completion: func(msgs []kafka.Message, err error) {
			if err != nil {
				log.Warn("kafka publish failed", "err", err)
			}
		},
	}
	return &KafkaPublisher{writer: w, log: log}
}

func (p *KafkaPublisher) PublishBookRead(event BookReadEvent) {
	if event.EventID == "" {
		event.EventID = uuid.NewString()
	}
	if event.ReadAt.IsZero() {
		event.ReadAt = time.Now().UTC()
	}
	data, err := json.Marshal(event)
	if err != nil {
		p.log.Warn("kafka marshal failed", "err", err)
		return
	}
	err = p.writer.WriteMessages(context.Background(), kafka.Message{
		Key:   []byte(event.CategoryID),
		Value: data,
	})
	if err != nil {
		p.log.Warn("kafka publish failed", "err", err)
	}
}

func (p *KafkaPublisher) Close() error {
	return p.writer.Close()
}
