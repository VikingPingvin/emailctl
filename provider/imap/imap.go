// Package imap implements provider.Provider using a standard IMAP server.
// Authentication uses a plain username/password (e.g. a Gmail App Password).
package imap

import (
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strconv"
	"strings"

	goimap "github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/vikingpingvin/emailctl/provider"
	"github.com/vikingpingvin/emailctl/query"
)

// Provider is an IMAP-backed email provider.
type Provider struct {
	c *client.Client
}

// Compile-time interface check.
var _ provider.Provider = (*Provider)(nil)

// New dials host:port with TLS, logs in, and returns a ready Provider.
// Required keys in creds: "host", "port", "email", "password".
func New(_ context.Context, creds map[string]string) (*Provider, error) {
	host := creds["host"]
	port := creds["port"]
	email := creds["email"]
	password := creds["password"]

	if host == "" || port == "" || email == "" || password == "" {
		return nil, fmt.Errorf("imap: credentials must include host, port, email, and password")
	}

	c, err := client.DialTLS(host+":"+port, nil)
	if err != nil {
		return nil, fmt.Errorf("imap: dial %s:%s: %w", host, port, err)
	}

	if err := c.Login(email, password); err != nil {
		_ = c.Logout()
		return nil, fmt.Errorf("imap: login failed: %w", err)
	}

	return &Provider{c: c}, nil
}

// Fetch searches INBOX for messages matching opts.Query and returns up to
// opts.Limit results starting at opts.Offset.
func (p *Provider) Fetch(_ context.Context, opts provider.FetchOptions) ([]provider.Email, error) {
	// Select INBOX read-only.
	if _, err := p.c.Select("INBOX", true); err != nil {
		return nil, fmt.Errorf("imap: select INBOX: %w", err)
	}

	criteria := query.ToIMAPCriteria(opts.Query)

	seqNums, err := p.c.Search(criteria)
	if err != nil {
		return nil, fmt.Errorf("imap: search: %w", err)
	}

	// Apply offset + limit.
	if opts.Offset >= len(seqNums) {
		return []provider.Email{}, nil
	}
	seqNums = seqNums[opts.Offset:]
	if opts.Limit > 0 && len(seqNums) > opts.Limit {
		seqNums = seqNums[:opts.Limit]
	}
	if len(seqNums) == 0 {
		return []provider.Email{}, nil
	}

	seqset := new(goimap.SeqSet)
	seqset.AddNum(seqNums...)

	messages := make(chan *goimap.Message, len(seqNums))
	fetchItems := []goimap.FetchItem{goimap.FetchEnvelope, goimap.FetchFlags, goimap.FetchRFC822}

	if err := p.c.Fetch(seqset, fetchItems, messages); err != nil {
		return nil, fmt.Errorf("imap: fetch: %w", err)
	}

	var emails []provider.Email
	for msg := range messages {
		emails = append(emails, toEmail(msg))
	}
	return emails, nil
}

// MarkRead adds or removes the \Seen flag on the message with the given ID.
func (p *Provider) MarkRead(_ context.Context, id string, read bool) error {
	seqNum, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return fmt.Errorf("imap: invalid message id %q: %w", id, err)
	}

	seqset := new(goimap.SeqSet)
	seqset.AddNum(uint32(seqNum))

	var op goimap.FlagsOp
	if read {
		op = goimap.AddFlags
	} else {
		op = goimap.RemoveFlags
	}

	item := goimap.FormatFlagsOp(op, true)
	flags := []interface{}{goimap.SeenFlag}
	return p.c.Store(seqset, item, flags, nil)
}

// Archive moves the message to the [Gmail]/All Mail folder (Gmail-specific).
// For generic IMAP servers this simply deletes the message.
func (p *Provider) Archive(_ context.Context, id string) error {
	seqNum, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return fmt.Errorf("imap: invalid message id %q: %w", id, err)
	}

	seqset := new(goimap.SeqSet)
	seqset.AddNum(uint32(seqNum))

	item := goimap.FormatFlagsOp(goimap.AddFlags, true)
	flags := []interface{}{goimap.DeletedFlag}
	if err := p.c.Store(seqset, item, flags, nil); err != nil {
		return fmt.Errorf("imap: archive (mark deleted): %w", err)
	}
	return p.c.Expunge(nil)
}

// toEmail converts an *imap.Message into a provider.Email.
func toEmail(msg *goimap.Message) provider.Email {
	e := provider.Email{
		ID:     strconv.FormatUint(uint64(msg.SeqNum), 10),
		IsRead: true, // default; corrected below if \Seen is absent
	}

	// Flags — absence of \Seen means unread.
	seen := false
	for _, f := range msg.Flags {
		if f == goimap.SeenFlag {
			seen = true
			break
		}
	}
	e.IsRead = seen

	// Envelope — From, To, Subject, Date.
	if env := msg.Envelope; env != nil {
		e.Subject = env.Subject
		e.Date = env.Date

		if len(env.From) > 0 {
			e.From = formatAddress(env.From[0])
		}
		for _, addr := range env.To {
			e.To = append(e.To, formatAddress(addr))
		}
	}

	// Body — parse RFC 822 bytes for plain-text part.
	for _, literal := range msg.Body {
		if literal == nil {
			continue
		}
		if body := extractPlainText(literal); body != "" {
			e.Body = body
			if len(body) > 200 {
				e.Snippet = body[:200]
			} else {
				e.Snippet = body
			}
		}
		break // only one body section requested
	}

	return e
}

func formatAddress(a *goimap.Address) string {
	if a == nil {
		return ""
	}
	addr := a.MailboxName + "@" + a.HostName
	if a.PersonalName != "" {
		return a.PersonalName + " <" + addr + ">"
	}
	return addr
}

// extractPlainText parses an RFC 2822 message and returns the text/plain body.
func extractPlainText(r io.Reader) string {
	m, err := mail.ReadMessage(r)
	if err != nil {
		return ""
	}

	ct := m.Header.Get("Content-Type")
	mediaType, params, _ := mime.ParseMediaType(ct)

	switch {
	case strings.HasPrefix(mediaType, "text/plain"):
		b, _ := io.ReadAll(m.Body)
		return string(b)

	case strings.HasPrefix(mediaType, "multipart/"):
		boundary := params["boundary"]
		mr := multipart.NewReader(m.Body, boundary)
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			partCT := part.Header.Get("Content-Type")
			partMedia, _, _ := mime.ParseMediaType(partCT)
			if strings.HasPrefix(partMedia, "text/plain") {
				b, _ := io.ReadAll(part)
				return string(b)
			}
		}
	}

	return ""
}
