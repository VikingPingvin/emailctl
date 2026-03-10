package provider

import (
	"context"
	"time"
)

// Email is the canonical, provider-agnostic representation of an email message.
type Email struct {
	ID            string    `json:"id"`
	ThreadID      string    `json:"thread_id,omitempty"`
	From          string    `json:"from"`
	To            []string  `json:"to"`
	Subject       string    `json:"subject"`
	Snippet       string    `json:"snippet"`
	Body          string    `json:"body"`
	Date          time.Time `json:"date"`
	Labels        []string  `json:"labels,omitempty"`
	IsRead        bool      `json:"is_read"`
	HasAttachment bool      `json:"has_attachment"`
}

// FetchOptions controls which messages are returned and how many.
type FetchOptions struct {
	Query  string
	Limit  int
	Offset int
}

// Provider is the interface every email backend must implement.
// MarkRead and Archive are included for future use; implementing them
// is optional — return ErrNotImplemented until ready.
type Provider interface {
	Fetch(ctx context.Context, opts FetchOptions) ([]Email, error)
	MarkRead(ctx context.Context, id string, read bool) error
	Archive(ctx context.Context, id string) error
}
