package silon

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

const conversationsPath = "/api/v1/conversations"

// ConversationsService reads and works the shared inbox
// (/api/v1/conversations). Access it via Client.Conversations.
//
// Reading needs the conversations:read scope; replying or changing a thread
// needs conversations:write. A key is a workspace credential, so it sees every
// conversation in the workspace — not the assigned/team subset a human
// operator sees.
type ConversationsService struct {
	client *Client
}

// Conversation is one thread in the shared inbox.
type Conversation struct {
	// ID is the conversation id (a UUID).
	ID string `json:"id"`

	// Object is always the string "conversation".
	Object string `json:"object,omitempty"`

	// Channel the thread runs on — "whatsapp", "silon_chat", "email", …
	Channel string `json:"channel"`

	// Status is the lifecycle state: "open", "pending", "resolved" or
	// "snoozed".
	Status string `json:"status"`

	// Priority is "urgent", "high", "medium", "low", or empty when unset.
	Priority string `json:"priority,omitempty"`

	// Subject is the display name of the customer side of the thread.
	Subject string `json:"subject,omitempty"`

	// ExternalID is the remote party's identifier on the channel.
	ExternalID string `json:"external_id,omitempty"`

	// ClientID is the linked contact id, when matched to a CRM contact.
	ClientID string `json:"client_id,omitempty"`

	// AssigneeID is the operator the thread is assigned to, if any.
	AssigneeID *int `json:"assignee_id,omitempty"`

	// TeamID is the team the thread is routed to, if any.
	TeamID *int `json:"team_id,omitempty"`

	// Labels are the label slugs on the conversation.
	Labels []string `json:"labels,omitempty"`

	// Unread counts inbound messages not yet read by an operator.
	Unread int `json:"unread"`

	// Archived reports whether the thread has been archived.
	Archived bool `json:"archived"`

	SnoozedUntil *time.Time `json:"snoozed_until,omitempty"`
	ResolvedAt   *time.Time `json:"resolved_at,omitempty"`
	Created      *time.Time `json:"created,omitempty"`
	Updated      *time.Time `json:"updated,omitempty"`
}

// ConversationMessage is one message inside a conversation.
type ConversationMessage struct {
	ID     int    `json:"id"`
	Object string `json:"object,omitempty"`

	// ConversationID is the thread this message belongs to.
	ConversationID string `json:"conversation_id"`

	Body string `json:"body,omitempty"`

	// Type is "text", "image", "system", …
	Type string `json:"type,omitempty"`

	// Direction is "inbound" from the customer, "outbound" from your team or
	// the bot.
	Direction string `json:"direction"`

	// Author is "customer", "operator" or "bot".
	Author string `json:"author"`

	// Internal marks a team-only note that was never delivered.
	Internal bool `json:"internal"`

	MediaURL       string     `json:"media_url,omitempty"`
	DeliveryStatus string     `json:"delivery_status,omitempty"`
	Created        *time.Time `json:"created,omitempty"`
}

// ConversationListParams filters the inbox listing. Nil fields are omitted.
type ConversationListParams struct {
	// Status narrows to "open", "pending", "resolved" or "snoozed".
	Status *string

	// Channel narrows to one channel slug.
	Channel *string

	// Assignee is an operator id, or the literal "none" for the unassigned
	// pool.
	Assignee *string

	// Team narrows to one team id.
	Team *int

	// Label narrows to conversations carrying a label slug.
	Label *string

	// Archived selects archived (true) or live (false) threads; nil is both.
	Archived *bool

	// UpdatedSince is an ISO-8601 timestamp — only threads touched at or
	// after it. Poll with this.
	UpdatedSince *string

	// Q is a free-text search over customer name, channel id and message
	// bodies.
	Q *string

	// Cursor resumes listing from an opaque pagination cursor.
	Cursor *string

	// Limit caps the page size.
	Limit *int
}

func (p ConversationListParams) values() url.Values {
	q := url.Values{}
	if p.Status != nil {
		q.Set("status", *p.Status)
	}
	if p.Channel != nil {
		q.Set("channel", *p.Channel)
	}
	if p.Assignee != nil {
		q.Set("assignee", *p.Assignee)
	}
	if p.Team != nil {
		q.Set("team", strconv.Itoa(*p.Team))
	}
	if p.Label != nil {
		q.Set("label", *p.Label)
	}
	if p.Archived != nil {
		q.Set("archived", strconv.FormatBool(*p.Archived))
	}
	if p.UpdatedSince != nil {
		q.Set("updated_since", *p.UpdatedSince)
	}
	if p.Q != nil {
		q.Set("q", *p.Q)
	}
	if p.Cursor != nil {
		q.Set("cursor", *p.Cursor)
	}
	if p.Limit != nil {
		q.Set("limit", strconv.Itoa(*p.Limit))
	}
	return q
}

// ConversationMessagesParams pages a thread's message history.
type ConversationMessagesParams struct {
	Cursor *string
	Limit  *int
}

func (p ConversationMessagesParams) values() url.Values {
	q := url.Values{}
	if p.Cursor != nil {
		q.Set("cursor", *p.Cursor)
	}
	if p.Limit != nil {
		q.Set("limit", strconv.Itoa(*p.Limit))
	}
	return q
}

// ConversationUpdateParams is a partial update; nil fields are left alone.
type ConversationUpdateParams struct {
	Status   *string
	Priority *string

	// AssigneeID reassigns the thread to an operator. Leave nil to keep the
	// current assignee; to clear it, set Unassign instead.
	AssigneeID *int

	// Unassign clears the assignee (assignee_id: null) when true. Takes
	// precedence over AssigneeID.
	Unassign bool

	// Labels REPLACES the conversation's label set. An unknown slug is a 422.
	Labels []string

	Archived     *bool
	SnoozedUntil *string
}

// ConversationReplyParams is the body of a reply.
type ConversationReplyParams struct {
	// Body is the text to send. Required.
	Body string

	// Internal records a team-only note instead of delivering to the
	// customer.
	Internal *bool
}

// List pages the workspace inbox, most recently active first.
func (s *ConversationsService) List(ctx context.Context, params ConversationListParams) (*Page[Conversation], error) {
	return fetchPage[Conversation](ctx, s.client, conversationsPath, params.values())
}

// Retrieve fetches one conversation by id.
func (s *ConversationsService) Retrieve(ctx context.Context, conversationID string) (*Conversation, error) {
	var out Conversation
	if err := s.client.get(ctx, conversationsPath+"/"+url.PathEscape(conversationID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update changes status, priority, assignee, labels or archive state. Only the
// fields you set are altered.
func (s *ConversationsService) Update(ctx context.Context, conversationID string, params ConversationUpdateParams) (*Conversation, error) {
	body := map[string]any{}
	if params.Status != nil {
		body["status"] = *params.Status
	}
	if params.Priority != nil {
		body["priority"] = *params.Priority
	}
	if params.Unassign {
		// Sent as a flag rather than an explicit null so every SDK can express
		// it (most strip nulls when serializing).
		body["unassign"] = true
	} else if params.AssigneeID != nil {
		body["assignee_id"] = *params.AssigneeID
	}
	if params.Labels != nil {
		body["labels"] = params.Labels
	}
	if params.Archived != nil {
		body["archived"] = *params.Archived
	}
	if params.SnoozedUntil != nil {
		body["snoozed_until"] = *params.SnoozedUntil
	}
	var out Conversation
	if err := s.client.patch(ctx, conversationsPath+"/"+url.PathEscape(conversationID), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListMessages pages a thread's message history, newest first.
func (s *ConversationsService) ListMessages(ctx context.Context, conversationID string, params ConversationMessagesParams) (*Page[ConversationMessage], error) {
	path := conversationsPath + "/" + url.PathEscape(conversationID) + "/messages"
	return fetchPage[ConversationMessage](ctx, s.client, path, params.values())
}

// Reply sends a message to the customer on the conversation's own channel.
//
// Set Internal to record a team-only note instead — nothing is delivered. A
// closed messaging window (WhatsApp's 24 hours, for example) returns a
// ConflictError; send an approved template to reopen it.
func (s *ConversationsService) Reply(ctx context.Context, conversationID string, params ConversationReplyParams) (*ConversationMessage, error) {
	body := map[string]any{"body": params.Body}
	if params.Internal != nil {
		body["internal"] = *params.Internal
	}
	path := conversationsPath + "/" + url.PathEscape(conversationID) + "/messages"
	var out ConversationMessage
	if err := s.client.post(ctx, path, body, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
