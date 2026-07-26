package silon

import (
	"testing"
)

var conversationJSON = map[string]any{
	"id":          "263b2c1b-b5a7-414e-accc-a4fe6ea4541e",
	"object":      "conversation",
	"channel":     "whatsapp",
	"status":      "open",
	"priority":    nil,
	"subject":     "Dana K",
	"external_id": "96551230000",
	"client_id":   "CUST-3A",
	"assignee_id": nil,
	"team_id":     nil,
	"labels":      []any{"vip"},
	"unread":      1,
	"archived":    false,
	"created":     "2026-07-26T09:28:01Z",
	"updated":     "2026-07-26T09:28:05Z",
}

var conversationMessageJSON = map[string]any{
	"id":              1613,
	"object":          "message",
	"conversation_id": "263b2c1b-b5a7-414e-accc-a4fe6ea4541e",
	"body":            "Your order ships today.",
	"type":            "text",
	"direction":       "outbound",
	"author":          "operator",
	"internal":        false,
	"delivery_status": "sent",
	"created":         "2026-07-26T09:30:04Z",
}

const testConvID = "263b2c1b-b5a7-414e-accc-a4fe6ea4541e"

func TestConversationsListSendsFilters(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"results": []any{conversationJSON}, "next": nil, "previous": nil,
	})))
	c := newTestClient(t, m)

	page, err := c.Conversations.List(t.Context(), ConversationListParams{
		Status:   String("open"),
		Channel:  String("whatsapp"),
		Assignee: String("none"),
		Limit:    Int(25),
	})
	if err != nil {
		t.Fatal(err)
	}
	last := m.lastCall(t)
	if last.method != "GET" || last.path != "/api/v1/conversations" {
		t.Errorf("%s %s", last.method, last.path)
	}
	if last.query.Get("status") != "open" || last.query.Get("assignee") != "none" {
		t.Errorf("query = %v", last.query)
	}
	if last.query.Get("limit") != "25" {
		t.Errorf("limit = %q", last.query.Get("limit"))
	}
	if len(page.Results) != 1 || page.Results[0].Unread != 1 {
		t.Errorf("Results = %+v", page.Results)
	}
	if len(page.Results[0].Labels) != 1 || page.Results[0].Labels[0] != "vip" {
		t.Errorf("Labels = %v", page.Results[0].Labels)
	}
}

func TestConversationsListOmitsUnsetFilters(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"results": []any{}, "next": nil, "previous": nil,
	})))
	c := newTestClient(t, m)

	if _, err := c.Conversations.List(t.Context(), ConversationListParams{}); err != nil {
		t.Fatal(err)
	}
	if len(m.lastCall(t).query) != 0 {
		t.Errorf("query = %v, want empty", m.lastCall(t).query)
	}
}

func TestConversationsRetrieve(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, conversationJSON)))
	c := newTestClient(t, m)

	conv, err := c.Conversations.Retrieve(t.Context(), testConvID)
	if err != nil {
		t.Fatal(err)
	}
	if m.lastCall(t).path != "/api/v1/conversations/"+testConvID {
		t.Errorf("path = %s", m.lastCall(t).path)
	}
	if conv.ID != testConvID || conv.Channel != "whatsapp" || conv.Status != "open" {
		t.Errorf("conv = %+v", conv)
	}
}

func TestConversationsUpdateSendsOnlySuppliedFields(t *testing.T) {
	updated := map[string]any{}
	for k, v := range conversationJSON {
		updated[k] = v
	}
	updated["status"] = "resolved"
	m := newMockAPI(t, always(jsonStub(200, updated)))
	c := newTestClient(t, m)

	conv, err := c.Conversations.Update(t.Context(), testConvID, ConversationUpdateParams{
		Status: String("resolved"),
		Labels: []string{"vip", "bug"},
	})
	if err != nil {
		t.Fatal(err)
	}
	last := m.lastCall(t)
	if last.method != "PATCH" {
		t.Errorf("method = %s", last.method)
	}
	body := last.jsonBody(t)
	if len(body) != 2 {
		t.Errorf("body = %v, want only status + labels", body)
	}
	if body["status"] != "resolved" {
		t.Errorf("status = %v", body["status"])
	}
	if conv.Status != "resolved" {
		t.Errorf("conv.Status = %s", conv.Status)
	}
}

func TestConversationsUpdateUnassignSendsNull(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, conversationJSON)))
	c := newTestClient(t, m)

	if _, err := c.Conversations.Update(t.Context(), testConvID, ConversationUpdateParams{
		Unassign: true,
	}); err != nil {
		t.Fatal(err)
	}
	body := m.lastCall(t).jsonBody(t)
	v, present := body["assignee_id"]
	if !present || v != nil {
		t.Errorf("assignee_id = %v (present=%v), want explicit null", v, present)
	}
}

func TestConversationsListMessages(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"results": []any{conversationMessageJSON}, "next": nil, "previous": nil,
	})))
	c := newTestClient(t, m)

	page, err := c.Conversations.ListMessages(t.Context(), testConvID, ConversationMessagesParams{})
	if err != nil {
		t.Fatal(err)
	}
	if m.lastCall(t).path != "/api/v1/conversations/"+testConvID+"/messages" {
		t.Errorf("path = %s", m.lastCall(t).path)
	}
	if len(page.Results) != 1 || page.Results[0].Direction != "outbound" {
		t.Errorf("Results = %+v", page.Results)
	}
	if page.Results[0].Author != "operator" {
		t.Errorf("Author = %s", page.Results[0].Author)
	}
}

func TestConversationsReply(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(201, conversationMessageJSON)))
	c := newTestClient(t, m)

	msg, err := c.Conversations.Reply(t.Context(), testConvID, ConversationReplyParams{
		Body: "Your order ships today.",
	})
	if err != nil {
		t.Fatal(err)
	}
	last := m.lastCall(t)
	if last.method != "POST" || last.path != "/api/v1/conversations/"+testConvID+"/messages" {
		t.Errorf("%s %s", last.method, last.path)
	}
	body := last.jsonBody(t)
	if body["body"] != "Your order ships today." {
		t.Errorf("body = %v", body)
	}
	if _, present := body["internal"]; present {
		t.Error("internal must be omitted when not set")
	}
	if msg.DeliveryStatus != "sent" {
		t.Errorf("DeliveryStatus = %s", msg.DeliveryStatus)
	}
}

func TestConversationsReplyInternalNote(t *testing.T) {
	note := map[string]any{}
	for k, v := range conversationMessageJSON {
		note[k] = v
	}
	note["internal"] = true
	m := newMockAPI(t, always(jsonStub(201, note)))
	c := newTestClient(t, m)

	msg, err := c.Conversations.Reply(t.Context(), testConvID, ConversationReplyParams{
		Body:     "Checking with logistics.",
		Internal: Bool(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.lastCall(t).jsonBody(t)["internal"] != true {
		t.Error("internal not sent")
	}
	if !msg.Internal {
		t.Error("msg.Internal = false")
	}
}

func TestConversationsReplyClosedWindowIsConflict(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(409, map[string]any{
		"type":   "https://acme.silon.tech/docs/errors/messaging-window-closed",
		"title":  "Messaging window closed",
		"status": 409,
		"detail": "Messaging window has expired.",
	})))
	c := newTestClient(t, m)

	_, err := c.Conversations.Reply(t.Context(), testConvID, ConversationReplyParams{Body: "late"})
	if err == nil {
		t.Fatal("expected an error for a closed messaging window")
	}
}
