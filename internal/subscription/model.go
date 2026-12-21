package subscription

import (
	"errors"
	"time"
)

type Subscription struct {
	ID         string
	UserID     string
	CategoryID string
	StartsAt   time.Time
	ExpiresAt  time.Time
	Status     string
}

type AccessResult struct {
	Allowed       bool   `json:"allowed"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
	Reason        string `json:"reason"`
}

type CategoryCount struct {
	CategoryID string
	Reads      int64
}

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)
