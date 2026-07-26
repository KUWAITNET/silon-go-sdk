package silon

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

const paymentLinksPath = "/api/v1/payment_links"

// PaymentLink is a request for money, addressed to one customer.
//
// Money fields are fixed-precision decimal STRINGS at the currency's own
// precision (3 places for KWD and its Gulf siblings, 2 elsewhere) — never
// float64, which would round a merchant's money. Parse them with a decimal
// package, or keep them as strings.
type PaymentLink struct {
	// ID is the payment link id, "pl_" prefixed.
	ID     string `json:"id"`
	Object string `json:"object,omitempty"`

	// Status is "pending", "paid", "failed", "expired" or "cancelled".
	Status string `json:"status,omitempty"`

	// Livemode is false for a link created with an sk_test_ key: it settles
	// against the gateway's sandbox and moves no real money.
	Livemode bool `json:"livemode,omitempty"`

	// Amount is the net amount before tax, as a decimal string.
	Amount    string `json:"amount,omitempty"`
	TaxAmount string `json:"tax_amount,omitempty"`
	// Total is what the customer is charged: Amount + TaxAmount.
	Total    string  `json:"total,omitempty"`
	TaxRate  *string `json:"tax_rate,omitempty"`
	Currency string  `json:"currency,omitempty"`

	Description string `json:"description,omitempty"`

	// URL is the page to send the customer to, on your own domain.
	URL string `json:"url,omitempty"`

	CustomerName   string  `json:"customer_name,omitempty"`
	CustomerEmail  string  `json:"customer_email,omitempty"`
	CustomerPhone  string  `json:"customer_phone,omitempty"`
	ConversationID *string `json:"conversation_id,omitempty"`
	ClientID       *string `json:"client_id,omitempty"`
	Provider       *string `json:"provider,omitempty"`

	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty"`
	Created     *time.Time `json:"created,omitempty"`
	Updated     *time.Time `json:"updated,omitempty"`
}

// PaymentLinkListParams filters PaymentLinks.List.
type PaymentLinkListParams struct {
	Status       *string
	Conversation *string
	ClientID     *string
	CreatedSince *string
	Cursor       *string
	Limit        *int
}

func (p PaymentLinkListParams) values() url.Values {
	q := url.Values{}
	if p.Status != nil {
		q.Set("status", *p.Status)
	}
	if p.Conversation != nil {
		q.Set("conversation", *p.Conversation)
	}
	if p.ClientID != nil {
		q.Set("client_id", *p.ClientID)
	}
	if p.CreatedSince != nil {
		q.Set("created_since", *p.CreatedSince)
	}
	if p.Cursor != nil {
		q.Set("cursor", *p.Cursor)
	}
	if p.Limit != nil {
		q.Set("limit", strconv.Itoa(*p.Limit))
	}
	return q
}

// PaymentLinkCreateParams is the body of PaymentLinks.Create.
//
// Amount is a string on purpose: a float64 would round the money before it
// ever reached the API.
type PaymentLinkCreateParams struct {
	Amount         string  `json:"amount"`
	Currency       *string `json:"currency,omitempty"`
	TaxRate        *string `json:"tax_rate,omitempty"`
	TaxAmount      *string `json:"tax_amount,omitempty"`
	Description    *string `json:"description,omitempty"`
	CustomerName   *string `json:"customer_name,omitempty"`
	CustomerEmail  *string `json:"customer_email,omitempty"`
	CustomerPhone  *string `json:"customer_phone,omitempty"`
	ClientID       *string `json:"client_id,omitempty"`
	ConversationID *string `json:"conversation_id,omitempty"`
	// ExpiresInHours defaults to 72. Zero means the link NEVER expires — a
	// standing invoice anyone who sees the URL can pay — so it is a pointer:
	// leaving it nil takes the default, setting it to 0 asks for "never".
	ExpiresInHours *int    `json:"expires_in_hours,omitempty"`
	ExpiresAt      *string `json:"expires_at,omitempty"`
	AccountID      *int    `json:"account_id,omitempty"`
}

// PaymentLinksService asks customers for money.
//
// Reading needs the payments:read scope; creating or cancelling needs
// payments:write. Fully mode-aware: an sk_test_ key creates links against the
// gateway's sandbox and never sees live ones.
type PaymentLinksService struct{ client *Client }

// List returns payment links in this key's mode, newest first.
func (s *PaymentLinksService) List(ctx context.Context, params PaymentLinkListParams) (*Page[PaymentLink], error) {
	return fetchPage[PaymentLink](ctx, s.client, paymentLinksPath, params.values())
}

// Create makes a payment link and returns the URL to send the customer.
//
// No gateway call happens here: the checkout session opens when the customer
// first opens the link.
func (s *PaymentLinksService) Create(ctx context.Context, params PaymentLinkCreateParams) (*PaymentLink, error) {
	body := map[string]any{"amount": params.Amount}
	setBody(body, "currency", params.Currency)
	setBody(body, "tax_rate", params.TaxRate)
	setBody(body, "tax_amount", params.TaxAmount)
	setBody(body, "description", params.Description)
	setBody(body, "customer_name", params.CustomerName)
	setBody(body, "customer_email", params.CustomerEmail)
	setBody(body, "customer_phone", params.CustomerPhone)
	setBody(body, "client_id", params.ClientID)
	setBody(body, "conversation_id", params.ConversationID)
	setBody(body, "expires_at", params.ExpiresAt)
	if params.ExpiresInHours != nil {
		body["expires_in_hours"] = *params.ExpiresInHours
	}
	if params.AccountID != nil {
		body["account_id"] = *params.AccountID
	}

	var out PaymentLink
	if err := s.client.post(ctx, paymentLinksPath, body, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// setBody adds a pointer field to a request body when it is set.
func setBody(body map[string]any, key string, value *string) {
	if value != nil {
		body[key] = *value
	}
}

// Get fetches one payment link.
func (s *PaymentLinksService) Get(ctx context.Context, id string) (*PaymentLink, error) {
	var out PaymentLink
	if err := s.client.get(ctx, paymentLinksPath+"/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Cancel withdraws an unpaid link.
//
// A link that has already been paid returns a 409: reversing a settled payment
// is a refund, done in the payment gateway, not here.
func (s *PaymentLinksService) Cancel(ctx context.Context, id string) (*PaymentLink, error) {
	var out PaymentLink
	path := paymentLinksPath + "/" + url.PathEscape(id) + "/cancel"
	if err := s.client.post(ctx, path, map[string]any{}, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
