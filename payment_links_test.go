package silon

import "testing"

var paymentLinkJSON = map[string]any{
	"id":          "pl_ef54c50946d7a22870eacc9a2649f428",
	"object":      "payment_link",
	"status":      "pending",
	"livemode":    true,
	"amount":      "10.500",
	"tax_amount":  "1.575",
	"total":       "12.075",
	"tax_rate":    "15.00",
	"currency":    "KWD",
	"description": "Order #1042",
	"url":         "https://acme.silon.tech/pay/pl_ef54c50946d7a22870eacc9a2649f428/",
	"expires_at":  "2026-07-29T15:40:00Z",
}

const testLinkID = "pl_ef54c50946d7a22870eacc9a2649f428"

func TestPaymentLinksCreate(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(201, paymentLinkJSON)))
	c := newTestClient(t, m)

	link, err := c.PaymentLinks.Create(t.Context(), PaymentLinkCreateParams{
		Amount:      "10.500",
		Currency:    String("KWD"),
		TaxRate:     String("15"),
		Description: String("Order #1042"),
	})
	if err != nil {
		t.Fatal(err)
	}

	last := m.lastCall(t)
	if last.method != "POST" || last.path != "/api/v1/payment_links" {
		t.Errorf("%s %s", last.method, last.path)
	}
	body := last.jsonBody(t)
	if body["amount"] != "10.500" {
		t.Errorf("amount = %v, want the string \"10.500\" — a float would round it", body["amount"])
	}
	// Money stays a string end to end: 10.500 + 1.575 in float64 is not
	// exactly 12.075.
	if link.Amount != "10.500" || link.Total != "12.075" {
		t.Errorf("amount=%q total=%q", link.Amount, link.Total)
	}
	if link.URL == "" {
		t.Error("URL is empty — it is the whole point of the response")
	}
}

func TestPaymentLinksCreateOmitsUnsetFields(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(201, paymentLinkJSON)))
	c := newTestClient(t, m)

	if _, err := c.PaymentLinks.Create(t.Context(), PaymentLinkCreateParams{Amount: "5"}); err != nil {
		t.Fatal(err)
	}
	body := m.lastCall(t).jsonBody(t)
	if len(body) != 1 || body["amount"] != "5" {
		t.Errorf("body = %v, want only amount", body)
	}
}

func TestPaymentLinksNeverExpiresIsSent(t *testing.T) {
	// Zero means "never expires". It must reach the server rather than being
	// dropped as an empty value, which would silently apply the 72h default —
	// which is why ExpiresInHours is a pointer.
	m := newMockAPI(t, always(jsonStub(201, paymentLinkJSON)))
	c := newTestClient(t, m)

	if _, err := c.PaymentLinks.Create(t.Context(), PaymentLinkCreateParams{
		Amount: "5", ExpiresInHours: Int(0),
	}); err != nil {
		t.Fatal(err)
	}
	body := m.lastCall(t).jsonBody(t)
	v, ok := body["expires_in_hours"]
	if !ok || v.(float64) != 0 {
		t.Errorf("expires_in_hours = %v (present=%v), want 0", v, ok)
	}
}

func TestPaymentLinksGetAndCancel(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, paymentLinkJSON)))
	c := newTestClient(t, m)

	if _, err := c.PaymentLinks.Get(t.Context(), testLinkID); err != nil {
		t.Fatal(err)
	}
	if got := m.lastCall(t).path; got != "/api/v1/payment_links/"+testLinkID {
		t.Errorf("get path = %q", got)
	}

	if _, err := c.PaymentLinks.Cancel(t.Context(), testLinkID); err != nil {
		t.Fatal(err)
	}
	last := m.lastCall(t)
	if last.method != "POST" || last.path != "/api/v1/payment_links/"+testLinkID+"/cancel" {
		t.Errorf("cancel = %s %s", last.method, last.path)
	}
}

func TestPaymentLinksListSendsFilters(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"results": []any{paymentLinkJSON}, "next": nil, "previous": nil,
	})))
	c := newTestClient(t, m)

	page, err := c.PaymentLinks.List(t.Context(), PaymentLinkListParams{
		Status: String("pending"), Limit: Int(10),
	})
	if err != nil {
		t.Fatal(err)
	}
	last := m.lastCall(t)
	if last.path != "/api/v1/payment_links" {
		t.Errorf("path = %q", last.path)
	}
	if last.query.Get("status") != "pending" || last.query.Get("limit") != "10" {
		t.Errorf("query = %v", last.query)
	}
	if len(page.Results) != 1 || page.Results[0].Total != "12.075" {
		t.Errorf("Results = %+v", page.Results)
	}
}
