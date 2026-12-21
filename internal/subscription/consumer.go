package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

type Consumer struct {
	reader *kafka.Reader
	svc    *Service
	log    *slog.Logger
}

type bookReadEvent struct {
	EventID    string    `json:"event_id"`
	UserID     string    `json:"user_id"`
	BookID     int64     `json:"book_id"`
	CategoryID string    `json:"category_id"`
	ReadAt     time.Time `json:"read_at"`
}

func NewConsumer(broker string, svc *Service, log *slog.Logger) *Consumer {
	if log == nil {
		log = slog.Default()
	}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: []string{broker},
		GroupID: "subscription-service",
		Topic:   "book.read",
	})
	return &Consumer{reader: reader, svc: svc, log: log}
}

func (c *Consumer) Close() error {
	return c.reader.Close()
}

func (c *Consumer) handleMessage(ctx context.Context, data []byte) error {
	var ev bookReadEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return err
	}
	if err := c.svc.HandleBookRead(ctx, ev.EventID, ev.CategoryID); err != nil {
		return err
	}
	c.log.Info("consumed book.read", "event", ev.EventID, "user", ev.UserID, "category", ev.CategoryID)
	return nil
}

func (c *Consumer) Run(ctx context.Context) {
	c.log.Info("consumer started", "topic", "book.read", "group", "subscription-service")
	for {
		msg, err := c.reader.ReadMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			c.log.Error("kafka read failed", "err", err)
			continue
		}
		if err := c.handleMessage(ctx, msg.Value); err != nil {
			c.log.Error("kafka message handling failed", "err", err)
			continue
		}
	}
}
