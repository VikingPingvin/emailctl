// Package query translates Gmail-style query strings into provider-specific
// search criteria (e.g. IMAP SEARCH).
package query

import (
	"net/textproto"
	"strings"
	"time"

	"github.com/emersion/go-imap"
)

// Parse accepts a Gmail-style query string and returns a canonical form that
// can be passed directly to any Provider.Fetch call.
//
// For the Gmail REST provider this is a no-op passthrough; the API accepts
// raw query strings natively.
func Parse(raw string) string {
	return raw
}

// ToIMAPCriteria parses a Gmail-style query string and returns an
// *imap.SearchCriteria for use with an IMAP SEARCH command.
//
// Supported operators:
//
//	is:unread          → WithoutFlags: ["\Seen"]
//	is:read            → WithFlags:    ["\Seen"]
//	from:<addr>        → Header: From = addr
//	subject:<text>     → Header: Subject = text
//	after:YYYY/MM/DD   → Since
//	before:YYYY/MM/DD  → Before
//
// Unrecognised tokens (bare words, has:attachment, etc.) are silently ignored.
func ToIMAPCriteria(raw string) *imap.SearchCriteria {
	c := &imap.SearchCriteria{
		Header: make(textproto.MIMEHeader),
	}

	for _, token := range strings.Fields(raw) {
		switch {
		case token == "is:unread":
			c.WithoutFlags = append(c.WithoutFlags, imap.SeenFlag)
		case token == "is:read":
			c.WithFlags = append(c.WithFlags, imap.SeenFlag)
		case strings.HasPrefix(token, "from:"):
			c.Header.Add("From", strings.TrimPrefix(token, "from:"))
		case strings.HasPrefix(token, "subject:"):
			c.Header.Add("Subject", strings.TrimPrefix(token, "subject:"))
		case strings.HasPrefix(token, "after:"):
			if t, err := time.Parse("2006/01/02", strings.TrimPrefix(token, "after:")); err == nil {
				c.Since = t
			}
		case strings.HasPrefix(token, "before:"):
			if t, err := time.Parse("2006/01/02", strings.TrimPrefix(token, "before:")); err == nil {
				c.Before = t
			}
		}
	}

	return c
}
