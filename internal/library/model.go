package library

import "errors"

type Book struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Author       string `json:"author"`
	CategoryID   string `json:"category_id"`
	CategoryName string `json:"category_name"`
}

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrAccessDenied      = errors.New("access denied")
	ErrAccessUnavailable = errors.New("access unavailable")
)
