package silon

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// eventsPath has NO trailing slash — the events endpoints are exact.
const eventsPath = "/api/v1/events"

// EventData is the "data" payload carried inside an event envelope.
//
// The shape varies by the envelope's Type:
//
//   - message.delivered / message.failed: a settled-message snapshot.
//   - broadcast.completed: aggregate counts.
//   - message.received: the inbound message, with the whole thread under
//     Conversation so no follow-up read is needed.
//   - conversation.created / .status_changed / .assigned: the conversation
//     itself, exactly as Conversations.Get returns it.
//
// This is a flattened union of all of those, so every field is optional —
// branch on the parent envelope's Type. ID is a string when present.
type EventData struct {
	ID          *string    `json:"id,omitempty"`
	Object      *string    `json:"object,omitempty"`
	Channel     *string    `json:"channel,omitempty"`
	Recipient   *string    `json:"recipient,omitempty"`
	ClientID    *string    `json:"client_id,omitempty"`
	Status      *string    `json:"status,omitempty"`
	Error       *string    `json:"error,omitempty"`
	BroadcastID *string    `json:"broadcast_id,omitempty"`
	Provider    *string    `json:"provider,omitempty"`
	ExternalID  *string    `json:"external_id,omitempty"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`

	// Livemode is false when the underlying send ran in test mode.
	Livemode *bool `json:"livemode,omitempty"`

	// broadcast.completed only.
	TargetCount *int `json:"target_count,omitempty"`
	Sent        *int `json:"sent,omitempty"`
	Failed      *int `json:"failed,omitempty"`

	// message.received only. Direction is always "inbound" and Author always
	// "customer" — the event fires for customer messages exclusively.
	Body           *string       `json:"body,omitempty"`
	ConversationID *string       `json:"conversation_id,omitempty"`
	Direction      *string       `json:"direction,omitempty"`
	Author         *string       `json:"author,omitempty"`
	Conversation   *Conversation `json:"conversation,omitempty"`

	// conversation.* only. Channel / ClientID / ExternalID / Status above
	// carry the conversation's meaning on these types.
	Priority           *string    `json:"priority,omitempty"`
	Subject            *string    `json:"subject,omitempty"`
	Labels             []string   `json:"labels,omitempty"`
	Unread             *int       `json:"unread,omitempty"`
	Archived           *bool      `json:"archived,omitempty"`
	AssigneeID         *int       `json:"assignee_id,omitempty"`
	TeamID             *int       `json:"team_id,omitempty"`
	SnoozedUntil       *time.Time `json:"snoozed_until,omitempty"`
	ResolvedAt         *time.Time `json:"resolved_at,omitempty"`
	Created            *time.Time `json:"created,omitempty"`
	Updated            *time.Time `json:"updated,omitempty"`
	PreviousStatus     *string    `json:"previous_status,omitempty"`
	Reason             *string    `json:"reason,omitempty"`
	PreviousAssigneeID *int       `json:"previous_assignee_id,omitempty"`

	Amount        *string    `json:"amount,omitempty"`
	TaxAmount     *string    `json:"tax_amount,omitempty"`
	Total         *string    `json:"total,omitempty"`
	TaxRate       *string    `json:"tax_rate,omitempty"`
	Currency      *string    `json:"currency,omitempty"`
	Description   *string    `json:"description,omitempty"`
	URL           *string    `json:"url,omitempty"`
	CustomerName  *string    `json:"customer_name,omitempty"`
	CustomerEmail *string    `json:"customer_email,omitempty"`
	CustomerPhone *string    `json:"customer_phone,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	CancelledAt   *time.Time `json:"cancelled_at,omitempty"`
	SendAt        *time.Time `json:"send_at,omitempty"`
	CanceledAt    *time.Time `json:"canceled_at,omitempty"`
	Application   *string    `json:"application,omitempty"`
	Platform      *string    `json:"platform,omitempty"`
	TokenSuffix   *string    `json:"token_suffix,omitempty"`
	Active        *bool      `json:"active,omitempty"`
	Method        *string    `json:"method,omitempty"`
	MembershipID  *int64     `json:"membership_id,omitempty"`
	Role          *string    `json:"role,omitempty"`
	KeyID         *int64     `json:"key_id,omitempty"`
	AccountID     *int64     `json:"account_id,omitempty"`
	ObjectType    *string    `json:"object_type,omitempty"`
	ObjectID      *string    `json:"object_id,omitempty"`
	Action        *string    `json:"action,omitempty"`
	Fields        []string   `json:"fields,omitempty"`
}

// Event is an event envelope — the exact JSON returned by the Events API
// and POSTed to subscribed webhook endpoints.
type Event struct {
	// ID is the opaque event id, "evt_" prefixed.
	ID string `json:"id"`

	Object string `json:"object,omitempty"`

	// Type is the event type, e.g. "message.delivered", "message.received"
	// or "conversation.status_changed".
	Type string `json:"type"`

	// Livemode is false when the event was produced by a test-mode
	// (sk_test_) send; true for live traffic.
	Livemode bool `json:"livemode"`

	APIVersion string     `json:"api_version,omitempty"`
	Created    *time.Time `json:"created,omitempty"`
	Data       EventData  `json:"data,omitempty"`
}

// EventsService reads the event stream your webhook endpoints are fed
// from (newest first). Access it via Client.Events.
type EventsService struct {
	client *Client
}

// EventListParams filter and paginate EventsService.List. Nil fields are
// omitted from the query.
type EventListParams struct {
	// Type filters to one event type, e.g. "message.failed".
	Type *string

	// Cursor resumes listing from an opaque pagination cursor.
	Cursor *string

	// Limit caps the page size.
	Limit *int
}

func (p EventListParams) values() url.Values {
	q := url.Values{}
	if p.Type != nil {
		q.Set("type", *p.Type)
	}
	if p.Cursor != nil {
		q.Set("cursor", *p.Cursor)
	}
	if p.Limit != nil {
		q.Set("limit", strconv.Itoa(*p.Limit))
	}
	return q
}

// List pages through past events, newest first (GET /api/v1/events —
// no trailing slash; cursor-paginated).
func (s *EventsService) List(ctx context.Context, params EventListParams) (*Page[Event], error) {
	return fetchPage[Event](ctx, s.client, eventsPath, params.values())
}

// Retrieve fetches one event by id (GET /api/v1/events/{event_id} — no
// trailing slash).
func (s *EventsService) Retrieve(ctx context.Context, eventID string) (*Event, error) {
	var out Event
	if err := s.client.get(ctx, eventsPath+"/"+url.PathEscape(eventID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
