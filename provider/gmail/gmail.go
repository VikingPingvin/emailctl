package gmail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	googleapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"

	"github.com/vikingpingvin/emailctl/provider"
)

// Provider implements provider.Provider for the Gmail REST API.
type Provider struct {
	svc *googleapi.Service
}

// New creates a Gmail provider from stored credentials.
// creds must contain: client_id, client_secret, refresh_token.
func New(ctx context.Context, creds map[string]string) (*Provider, error) {
	for _, key := range []string{"client_id", "client_secret", "refresh_token"} {
		if creds[key] == "" {
			return nil, fmt.Errorf("gmail: missing credential %q", key)
		}
	}

	oauthCfg := &oauth2.Config{
		ClientID:     creds["client_id"],
		ClientSecret: creds["client_secret"],
		Endpoint:     google.Endpoint,
		Scopes:       []string{"https://www.googleapis.com/auth/gmail.readonly"},
	}

	token := &oauth2.Token{RefreshToken: creds["refresh_token"]}
	httpClient := oauthCfg.Client(ctx, token) // auto-refreshes access token

	svc, err := googleapi.NewService(ctx,
		option.WithHTTPClient(httpClient),
	)
	if err != nil {
		return nil, fmt.Errorf("gmail: create service: %w", err)
	}
	return &Provider{svc: svc}, nil
}

// Fetch lists messages matching opts.Query and returns full email details.
func (p *Provider) Fetch(ctx context.Context, opts provider.FetchOptions) ([]provider.Email, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}

	// Gmail doesn't support numeric offset natively; we walk pages using
	// pageToken to simulate skipping opts.Offset messages.
	want := opts.Offset + limit // total messages we need to request
	maxResults := int64(want)
	if maxResults > 500 {
		maxResults = 500 // Gmail API hard cap per page
	}

	listCall := p.svc.Users.Messages.List("me").
		Q(opts.Query).
		MaxResults(maxResults).
		Context(ctx)

	var msgIDs []string
	if err := listCall.Pages(ctx, func(page *googleapi.ListMessagesResponse) error {
		for _, m := range page.Messages {
			msgIDs = append(msgIDs, m.Id)
		}
		if len(msgIDs) >= want {
			return errors.New("stop") // non-nil stops pagination
		}
		return nil
	}); err != nil && err.Error() != "stop" {
		return nil, fmt.Errorf("gmail list: %w", err)
	}

	// Apply offset
	if opts.Offset >= len(msgIDs) {
		return []provider.Email{}, nil
	}
	msgIDs = msgIDs[opts.Offset:]
	if len(msgIDs) > limit {
		msgIDs = msgIDs[:limit]
	}

	emails := make([]provider.Email, 0, len(msgIDs))
	for _, id := range msgIDs {
		msg, err := p.svc.Users.Messages.Get("me", id).
			Format("full").
			Context(ctx).
			Do()
		if err != nil {
			return nil, fmt.Errorf("gmail get %s: %w", id, err)
		}
		emails = append(emails, parseMessage(msg))
	}
	return emails, nil
}

// MarkRead sets or clears the UNREAD label on the given message.
func (p *Provider) MarkRead(ctx context.Context, id string, read bool) error {
	req := &googleapi.ModifyMessageRequest{}
	if read {
		req.RemoveLabelIds = []string{"UNREAD"}
	} else {
		req.AddLabelIds = []string{"UNREAD"}
	}
	_, err := p.svc.Users.Messages.Modify("me", id, req).Context(ctx).Do()
	return err
}

// Archive moves the message out of the INBOX.
func (p *Provider) Archive(ctx context.Context, id string) error {
	req := &googleapi.ModifyMessageRequest{
		RemoveLabelIds: []string{"INBOX"},
	}
	_, err := p.svc.Users.Messages.Modify("me", id, req).Context(ctx).Do()
	return err
}

// ── parsing helpers ──────────────────────────────────────────────────────────

func parseMessage(m *googleapi.Message) provider.Email {
	e := provider.Email{
		ID:       m.Id,
		ThreadID: m.ThreadId,
		Snippet:  m.Snippet,
		Labels:   m.LabelIds,
	}

	// IsRead: absent UNREAD label means message has been read
	e.IsRead = !hasLabel(m.LabelIds, "UNREAD")

	// HasAttachment
	for _, label := range m.LabelIds {
		if label == "HAS_ATTACHMENT" {
			e.HasAttachment = true
			break
		}
	}

	if m.Payload != nil {
		// Parse headers
		for _, h := range m.Payload.Headers {
			switch strings.ToLower(h.Name) {
			case "from":
				e.From = h.Value
			case "to":
				e.To = splitAddresses(h.Value)
			case "subject":
				e.Subject = h.Value
			case "date":
				e.Date = parseDate(h.Value)
			}
		}

		// Check attachment flag via payload parts too
		if !e.HasAttachment {
			e.HasAttachment = hasAttachmentPart(m.Payload)
		}

		// Extract plain-text body
		e.Body = extractBody(m.Payload)
	}

	return e
}

func hasLabel(labels []string, target string) bool {
	for _, l := range labels {
		if l == target {
			return true
		}
	}
	return false
}

// extractBody recursively finds the first text/plain part and decodes it.
func extractBody(part *googleapi.MessagePart) string {
	if part == nil {
		return ""
	}
	if strings.HasPrefix(part.MimeType, "text/plain") {
		if part.Body != nil && part.Body.Data != "" {
			decoded, err := base64.URLEncoding.DecodeString(part.Body.Data)
			if err == nil {
				return string(decoded)
			}
		}
	}
	for _, sub := range part.Parts {
		if body := extractBody(sub); body != "" {
			return body
		}
	}
	return ""
}

func hasAttachmentPart(part *googleapi.MessagePart) bool {
	if part == nil {
		return false
	}
	if part.Filename != "" {
		return true
	}
	for _, sub := range part.Parts {
		if hasAttachmentPart(sub) {
			return true
		}
	}
	return false
}

func splitAddresses(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			result = append(result, t)
		}
	}
	return result
}

// parseDate attempts common RFC 2822 / RFC 1123 date formats.
func parseDate(v string) time.Time {
	formats := []string{
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 -0700 (MST)",
		"Mon, 02 Jan 2006 15:04:05 -0700",
		"2 Jan 2006 15:04:05 -0700",
		time.RFC1123Z,
		time.RFC3339,
	}
	for _, f := range formats {
		if t, err := time.Parse(f, v); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Ensure *Provider satisfies provider.Provider at compile time.
var _ provider.Provider = (*Provider)(nil)
