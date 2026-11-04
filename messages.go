package silon

import (
	"context"
	"net/url"
	"time"
)

const (
	messagesPath      = "/api/v1/messages/"
	messagesBatchPath = messagesPath + "batch/"
)

// MessagesService sends messages on any channel (POST /api/v1/messages/)
// and looks up delivery status. Access it via Client.Messages.
type MessagesService struct {
	client *Client
}

// MessageSendParams are the parameters for MessagesService.Send.
//
// Exactly one of To (single recipient) or Audience (broadcast selector)
// is required. All other fields are optional; nil fields are omitted from
// the request JSON. Fields not covered here can be passed via ExtraBody,
// which is merged into the body last (overriding on key collision).
type MessageSendParams struct {
	// Channel is required: "sms", "whatsapp", "email", "push", "web_push", ...
	Channel string

	// To targets a single recipient, e.g. {"client_id": ...},
	// {"phone_number": ...}, {"email": ...} or {"device_token": ...}.
	To map[string]any

	// Audience targets a broadcast, e.g. {"type": "client_group",
	// "slug": ...} or {"type": "client_ids", "client_ids": [...]}.
	Audience map[string]any

	// Content is the message content, e.g. {"body": ...} and, for email,
	// {"subject": ...}.
	Content map[string]any

	// Template references a stored message template by slug, e.g.
	// {"slug": "order-shipped", "variables": {...}}. Pin an older immutable
	// revision with an optional integer "version": {"slug": ...,
	// "version": 2}; omit it to render the latest. An unknown pinned
	// version is a 422 slug "template-version-not-found".
	Template map[string]any

	Provider    *string
	Sender      *string
	Application *string
	WidgetKey   *string
	Priority    *string
	TTL         *int

	// WhatsApp holds channel-specific options for WhatsApp sends.
	WhatsApp map[string]any

	// WhatsAppTemplate selects a WhatsApp template, e.g. {"name": ...,
	// "language": ..., "variables": {...}}.
	WhatsAppTemplate map[string]any

	// SendAt schedules the send for a future moment, serialized ISO-8601
	// with the value's own UTC offset (a time.Time always carries one).
	// Server rules: strictly in the future, at most 90 days ahead —
	// otherwise a 422 slug "send-at-invalid". The envelope answers status
	// "scheduled" and its ID is stable through dispatch; cancel while
	// still scheduled via MessagesService.Cancel. A pre-formatted
	// ISO-8601 string can be passed via ExtraBody["send_at"] instead.
	SendAt *time.Time

	// OverrideSuppression set to silon.Bool(true) delivers even when the
	// recipient is on the suppression list (SuppressionsService) — for
	// transactional/legal sends, e.g. a receipt owed to an unsubscribed
	// customer. Single-recipient sends (To) ONLY. It requires the
	// suppressions:override scope, which is in no scope preset and must
	// be granted explicitly: without it the request is rejected with a
	// 403 slug "missing-scope"; sent alongside Audience (or on batches /
	// broadcasts) it is a 422 slug "override-not-allowed". An overridden
	// send proceeds and its delivery row is flagged
	// suppression_overridden: true.
	OverrideSuppression *bool

	// Category declares what this message is, which decides whether a soft
	// opt-out applies. "marketing" honours List-Unsubscribe opt-outs
	// (marketing-scope suppressions); "transactional" — the server default
	// when empty — passes them, so receipts and service notices still reach
	// someone who unsubscribed. Declare "marketing" on promotional sends:
	// hard suppressions (bounce, STOP, manual) block either way, but an
	// undeclared promotional send WILL reach unsubscribed recipients.
	Category string

	// ImageURL is an https:// image shown in the notification (push and
	// web_push only). Omitted when empty.
	ImageURL string

	// Actions are up to 3 notification buttons (push and web_push only),
	// each {"id": ..., "title": ..., "url": ...} with title required; sent
	// as-is. Omitted when nil.
	Actions []map[string]any

	// IOSCategory names an iOS notification category the app registered
	// (push only). Omitted when empty.
	IOSCategory string

	// IdempotencyKey is sent as the Idempotency-Key header. When empty, a
	// UUIDv4 is generated — the header is ALWAYS sent, and the same value
	// is replayed on every retry attempt, so a retry can never double-send.
	IdempotencyKey string

	// ExtraBody is merged into the request body last — an escape hatch
	// for fields this SDK version does not model.
	ExtraBody map[string]any
}

func (p MessageSendParams) body() (map[string]any, error) {
	if (p.To == nil) == (p.Audience == nil) {
		return nil, &Error{
			Message: "Provide exactly one of 'to' (single recipient) or 'audience' (broadcast).",
		}
	}
	body := map[string]any{"channel": p.Channel}
	if p.To != nil {
		body["to"] = p.To
	}
	if p.Audience != nil {
		body["audience"] = p.Audience
	}
	if p.Content != nil {
		body["content"] = p.Content
	}
	if p.Template != nil {
		body["template"] = p.Template
	}
	if p.Provider != nil {
		body["provider"] = *p.Provider
	}
	if p.Sender != nil {
		body["sender"] = *p.Sender
	}
	if p.Application != nil {
		body["application"] = *p.Application
	}
	if p.WidgetKey != nil {
		body["widget_key"] = *p.WidgetKey
	}
	if p.Priority != nil {
		body["priority"] = *p.Priority
	}
	if p.TTL != nil {
		body["ttl"] = *p.TTL
	}
	if p.WhatsApp != nil {
		body["whatsapp"] = p.WhatsApp
	}
	if p.WhatsAppTemplate != nil {
		body["whatsapp_template"] = p.WhatsAppTemplate
	}
	if p.SendAt != nil {
		body["send_at"] = p.SendAt.Format(time.RFC3339Nano)
	}
	if p.OverrideSuppression != nil {
		body["override_suppression"] = *p.OverrideSuppression
	}
	if p.Category != "" {
		body["category"] = p.Category
	}
	if p.ImageURL != "" {
		body["image_url"] = p.ImageURL
	}
	if p.Actions != nil {
		body["actions"] = p.Actions
	}
	if p.IOSCategory != "" {
		body["ios_category"] = p.IOSCategory
	}
	for k, v := range p.ExtraBody {
		body[k] = v
	}
	return body, nil
}

// MessageBatchParams are the parameters for MessagesService.SendBatch.
//
// Exactly one of Messages (inline rows) or File (a saved CSV name from
// BulkFilesService.Upload) is required. All other fields are optional row
// DEFAULTS — applied to every row (or CSV column) that does not carry its
// own value; a row value always wins (row value > request default > none).
// Nil fields are omitted from the request JSON. Fields not covered here
// can be passed via ExtraBody, which is merged into the body last
// (overriding on key collision).
type MessageBatchParams struct {
	// Messages holds 1-500 inline free-form rows, each the same shape as
	// a MessageSendParams body minus Audience (rows are single-recipient
	// by definition — a row carrying "audience" fails the batch with a
	// per-index 422 pointing at POST /api/v1/broadcasts/). "to" is
	// required per row; a row's own "channel" overrides the top-level
	// default Channel (one of the two must yield a channel); the content
	// fields ("content", "template", "whatsapp_template", ...) are the
	// same as on a single send. Rows are sent verbatim.
	Messages []map[string]any

	// File is the saved server-side CSV name returned by
	// BulkFilesService.Upload (POST /api/v1/bulk/files/). Rows expand
	// asynchronously through the bulk pipeline; the request-level
	// defaults below apply to every CSV row that lacks its own column.
	// An unknown name is a 404 slug "file-not-found".
	File *string

	// Channel is the default channel applied to rows that do not carry
	// their own: "sms", "whatsapp", "email", "push", "web_push", ...
	Channel *string

	// Content is the default message content, e.g. {"body": ...} and,
	// for email, {"subject": ...}.
	Content map[string]any

	// Template is the default stored-message-template reference by slug,
	// e.g. {"slug": "order-shipped", "variables": {...}}. Pin an older
	// immutable revision with an optional integer "version": {"slug": ...,
	// "version": 2}; omit it to render the latest.
	Template map[string]any

	Provider    *string
	Sender      *string
	Application *string
	WidgetKey   *string
	Priority    *string
	TTL         *int

	// WhatsApp holds default channel-specific options for WhatsApp rows.
	WhatsApp map[string]any

	// WhatsAppTemplate is the default WhatsApp template selector, e.g.
	// {"name": ..., "language": ..., "variables": {...}}.
	WhatsAppTemplate map[string]any

	// SendAt schedules the batch — FILE form only — serialized ISO-8601
	// with the value's own UTC offset (a time.Time always carries one).
	// Server rules: strictly in the future, at most 90 days ahead —
	// otherwise a 422 slug "send-at-invalid". The envelope answers status
	// "scheduled"; rows expand and send at dispatch time. With inline
	// Messages the server rejects it with a 422 slug "batch-invalid" (no
	// batch cancel resource exists by design — schedule rows individually
	// via MessagesService.Send, which supports per-message Cancel).
	SendAt *time.Time

	// Category declares what every message in this batch is (envelope-level,
	// like SendAt): "marketing" honours List-Unsubscribe opt-outs,
	// "transactional" — the server default when empty — passes them. Rows
	// needing different categories belong in different batches.
	Category string

	// IdempotencyKey is sent as the Idempotency-Key header. When empty, a
	// UUIDv4 is generated — the header is ALWAYS sent, and the same value
	// is replayed on every retry attempt, so a retry can never double-send.
	IdempotencyKey string

	// ExtraBody is merged into the request body last — an escape hatch
	// for fields this SDK version does not model.
	ExtraBody map[string]any
}

func (p MessageBatchParams) body() (map[string]any, error) {
	if (p.Messages == nil) == (p.File == nil) {
		return nil, &Error{
			Message: "Provide exactly one of 'messages' (inline rows) or 'file' (a saved CSV name from Bulk.Files.Upload).",
		}
	}
	body := map[string]any{}
	if p.Messages != nil {
		body["messages"] = p.Messages
	}
	if p.File != nil {
		body["file"] = *p.File
	}
	if p.Channel != nil {
		body["channel"] = *p.Channel
	}
	if p.Content != nil {
		body["content"] = p.Content
	}
	if p.Template != nil {
		body["template"] = p.Template
	}
	if p.Provider != nil {
		body["provider"] = *p.Provider
	}
	if p.Sender != nil {
		body["sender"] = *p.Sender
	}
	if p.Application != nil {
		body["application"] = *p.Application
	}
	if p.WidgetKey != nil {
		body["widget_key"] = *p.WidgetKey
	}
	if p.Priority != nil {
		body["priority"] = *p.Priority
	}
	if p.TTL != nil {
		body["ttl"] = *p.TTL
	}
	if p.WhatsApp != nil {
		body["whatsapp"] = p.WhatsApp
	}
	if p.WhatsAppTemplate != nil {
		body["whatsapp_template"] = p.WhatsAppTemplate
	}
	if p.SendAt != nil {
		body["send_at"] = p.SendAt.Format(time.RFC3339Nano)
	}
	if p.Category != "" {
		body["category"] = p.Category
	}
	for k, v := range p.ExtraBody {
		body[k] = v
	}
	return body, nil
}

// BatchMessage is one per-row envelope inside BatchAccepted.
type BatchMessage struct {
	// ID is the row's message tracking id, individually pollable at
	// GET /api/v1/messages/{id}/ (MessagesService.Retrieve).
	ID string `json:"id"`

	// Object is "message".
	Object string `json:"object"`

	Channel string `json:"channel"`
	Status  string `json:"status"`
}

// BatchAccepted is the 202 envelope from POST /api/v1/messages/batch/.
type BatchAccepted struct {
	// ID is the batch id. On the inline form it identifies the accepted
	// request (inline batches have no GET endpoint); on the file form it
	// IS the created bulk batch id — per-row status reads via
	// GET /api/v1/bulk/{id}/ (BulkService.Retrieve) and the bulk reports.
	ID string `json:"id"`

	// Object is "batch".
	Object string `json:"object"`

	// Livemode is false when the batch ran in test mode (an sk_test_
	// key): no row reaches a provider and nothing is billed.
	Livemode bool `json:"livemode"`

	// Status is the aggregate batch status on the file form ("queued",
	// or "scheduled" when the request carried SendAt); empty on the
	// inline form.
	Status string `json:"status,omitempty"`

	// RowCount (file form only) is the CSV's data-row count, present
	// only when cheaply known.
	RowCount *int `json:"row_count,omitempty"`

	// Messages holds the per-row envelopes, in request order. It is set
	// on the inline form only — nil on the file form, where rows expand
	// asynchronously through the bulk pipeline. Suppressed rows are
	// omitted (counted in Skipped.Suppressed instead).
	Messages []BatchMessage `json:"messages,omitempty"`

	// SkippedCount (inline form only) is how many rows were skipped
	// rather than queued; nil on the file form, where the breakdown
	// surfaces on the bulk read side (BulkService.Retrieve) once async
	// expansion runs — and on servers predating the field.
	SkippedCount *int `json:"skipped_count,omitempty"`

	// Skipped itemises SkippedCount per reason (inline form only; nil on
	// the file form and on servers predating the breakdown).
	Skipped *SkippedBreakdown `json:"skipped,omitempty"`
}

// MessageAccepted is the 202 envelope from POST /api/v1/messages/.
type MessageAccepted struct {
	// ID is the tracking id for the message, or the broadcast id.
	ID string `json:"id"`

	// Object is "message" for a single recipient, "broadcast" for an
	// audience fan-out.
	Object string `json:"object"`

	// Livemode is false when the request ran in test mode (an sk_test_
	// key): nothing reaches a provider and nothing is billed.
	Livemode bool `json:"livemode"`

	Channel string `json:"channel"`

	// Status is "queued", "scheduled" when the request carried SendAt,
	// or "canceled" on the envelope returned by Cancel.
	Status string `json:"status"`

	// TargetCount (broadcast only) is the number of recipients targeted;
	// nil on a scheduled envelope when the channel resolves its audience
	// at dispatch time.
	TargetCount *int `json:"target_count,omitempty"`

	// SkippedCount (broadcast only) is the number of recipients skipped
	// (suppressed / duplicate / unreachable).
	SkippedCount *int `json:"skipped_count,omitempty"`

	// Skipped (broadcast only) itemises SkippedCount per reason. Nil on
	// single-recipient envelopes, on a scheduled envelope whose audience
	// resolves at dispatch time, and on servers predating the breakdown.
	Skipped *SkippedBreakdown `json:"skipped,omitempty"`
}

// MessageStatusItem is one recipient row inside a message-status batch.
type MessageStatusItem struct {
	ClientID    string `json:"client_id"`
	PhoneNumber string `json:"phone_number"`
	Email       string `json:"email"`
	IsRead      bool   `json:"is_read"`
	ReadCount   int    `json:"read_count"`
}

// MessageTimelineEntry is one attested status transition in a message's
// Timeline, in ascending order by At.
type MessageTimelineEntry struct {
	// Status is the lifecycle stage this entry attests: "scheduled",
	// "queued", "sent", "delivered", "failed" or "canceled". "delivered"
	// is per-recipient granularity that appears ONLY here (never as the
	// top-level MessageStatus.Status) and only on single-recipient sends
	// whose channel reports receipts.
	Status string `json:"status"`

	// At is when the transition happened.
	At *time.Time `json:"at,omitempty"`

	// Provider is the provider that carried the send, when known (e.g.
	// "twilio"); nil otherwise.
	Provider *string `json:"provider,omitempty"`
}

// MessageStatus is the body of GET /api/v1/messages/{event_id}/.
type MessageStatus struct {
	// ID is the message id the status was looked up by (same value as the
	// path id).
	ID string `json:"id"`

	// Object is always "message".
	Object string `json:"object,omitempty"`

	// Livemode is false when the send ran in test mode (an sk_test_
	// key) — its status transitions are simulated. Nil when the server
	// does not report a mode.
	Livemode *bool `json:"livemode,omitempty"`

	// Status is the aggregate lifecycle status: "scheduled" before a
	// SendAt message dispatches ("canceled" after a successful Cancel),
	// then "queued" while any row is in flight, then "sent" ("failed"
	// when every row failed). "delivered" never appears here — only in
	// Timeline.
	Status string `json:"status,omitempty"`

	// Channel is the channel slug the send was routed to (e.g. "sms",
	// "whatsapp"); nil when it cannot be derived from the delivery rows.
	Channel *string `json:"channel,omitempty"`

	// SendAt (scheduled sends only) is when the send will dispatch.
	SendAt *time.Time `json:"send_at,omitempty"`

	// Timeline is the ordered list of attested status transitions,
	// ascending by At. A single-recipient send carries the full journey
	// (queued -> sent -> delivered when the channel reports receipts); a
	// scheduled send answers [{Status: "scheduled", At}] until dispatch.
	Timeline []MessageTimelineEntry `json:"timeline,omitempty"`

	// EventID is a legacy alias of ID, still returned for backward
	// compatibility.
	//
	// Deprecated: use ID.
	EventID string `json:"event_id"`

	// IsSent is a legacy aggregate over the batch (true once every row has
	// left pending/queued without ending in failed).
	//
	// Deprecated: read the aggregate Status (or Timeline) instead.
	IsSent bool `json:"is_sent"`

	// Messages holds the legacy per-recipient rows.
	//
	// Deprecated: read Timeline (and, for a fan-out, BroadcastsService)
	// instead.
	Messages []MessageStatusItem `json:"messages"`
}

// Send sends a message on any channel (POST /api/v1/messages/, 202).
//
// Exactly one of params.To or params.Audience is required — a client-side
// *Error is returned otherwise. An Idempotency-Key header is always sent
// (auto-generated UUIDv4 when params.IdempotencyKey is empty), which makes
// automatic retries safe.
//
// A single-recipient send to an address on the suppression list
// (SuppressionsService) is rejected with a 422 slug "recipient-suppressed"
// — see params.OverrideSuppression for the gated transactional bypass. An
// Audience fan-out skips suppressed recipients into Skipped.Suppressed
// instead.
func (s *MessagesService) Send(ctx context.Context, params MessageSendParams) (*MessageAccepted, error) {
	body, err := params.body()
	if err != nil {
		return nil, err
	}
	key := params.IdempotencyKey
	if key == "" {
		key = newUUID()
	}
	var out MessageAccepted
	if err := s.client.post(ctx, messagesPath, body,
		map[string]string{"Idempotency-Key": key}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SendBatch sends many independent, personalised messages in one call
// (POST /api/v1/messages/batch/, 202). Use it when every recipient gets
// different content; for one content fanned out to an audience, use
// BroadcastsService.Create.
//
// Exactly one of params.Messages (up to 500 inline rows) or params.File
// (a saved CSV name from BulkFilesService.Upload) is required — a
// client-side *Error is returned otherwise (the server answers neither/
// both with a 422 slug "batch-invalid"). Request-level fields (Channel,
// Content, Template, ...) act as row defaults on both forms; a row field
// or CSV column always wins.
//
// Inline form: validation is all-or-nothing — the server validates every
// row through the same per-channel rules as Send before anything is
// queued, and any invalid row fails the whole batch with a 422 whose Attr
// carries a per-index path (e.g. "messages[3].to.phone_number"). An empty
// list is a 422 slug "batch-empty"; more than 500 rows is a 422 slug
// "batch-too-large". The 202 carries per-row envelopes in Messages, each
// id individually pollable via Retrieve.
//
// File form: rows expand asynchronously through the bulk pipeline, so the
// 202 is the aggregate envelope only — Messages is nil, Status is
// "queued", and the batch ID is the created bulk batch id (per-row status
// via BulkService.Retrieve and the bulk reports). An unknown file name is
// a 404 slug "file-not-found"; defaults the bulk pipeline cannot honor
// are rejected with a 422 slug "batch-invalid".
//
// An Idempotency-Key header is always sent (auto-generated UUIDv4 when
// params.IdempotencyKey is empty), which makes automatic retries safe —
// a replay returns the stored body: identical per-row ids on the inline
// form, the stored aggregate envelope on the file form.
// Requires the messages:send scope.
func (s *MessagesService) SendBatch(ctx context.Context, params MessageBatchParams) (*BatchAccepted, error) {
	body, err := params.body()
	if err != nil {
		return nil, err
	}
	key := params.IdempotencyKey
	if key == "" {
		key = newUUID()
	}
	var out BatchAccepted
	if err := s.client.post(ctx, messagesBatchPath, body,
		map[string]string{"Idempotency-Key": key}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Retrieve looks up a queued/sent message batch by its tracking id
// (GET /api/v1/messages/{event_id}/). The id resolves before AND after a
// scheduled dispatch: Status reads "scheduled", then the normal lifecycle.
func (s *MessagesService) Retrieve(ctx context.Context, eventID string) (*MessageStatus, error) {
	var out MessageStatus
	if err := s.client.get(ctx, messagesPath+url.PathEscape(eventID)+"/", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Cancel cancels a message that was created with SendAt and is still
// "scheduled" (POST /api/v1/messages/{event_id}/cancel/, 200) — eventID is
// the ID from the create envelope. The returned envelope shows status
// "canceled"; a canceled send never dispatches and emits a
// message.canceled event (livemode-aware).
//
// Cancel is idempotent by nature and sends NO Idempotency-Key: canceling
// an already-canceled message answers the same 200 envelope again (no
// second event). Once dispatched (or for an immediate send's id) the
// server answers 409 slug "not-cancellable"; an unknown id is a 404.
// Requires the messages:send scope.
func (s *MessagesService) Cancel(ctx context.Context, eventID string) (*MessageAccepted, error) {
	var out MessageAccepted
	if err := s.client.post(ctx, messagesPath+url.PathEscape(eventID)+"/cancel/", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
