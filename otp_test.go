package silon

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var otpSendResponse = map[string]any{
	"otp_id":     "018f7c2e-0000-7000-8000-000000000001",
	"expires_at": "2026-07-02T12:05:00Z",
	"channel":    "sms",
	"channels":   []any{"sms"},
	"livemode":   true,
	"task_ids":   []any{"t1"},
}

var otpMultiChannelSendResponse = map[string]any{
	"otp_id":     "018f7c2e-0000-7000-8000-000000000001",
	"expires_at": "2026-07-02T12:05:00Z",
	"channel":    "email",
	"channels":   []any{"email", "whatsapp"},
	"livemode":   true,
	"task_ids":   []any{"t1", "t2"},
	"code":       "001234",
}

func TestOTPSendMultiChannelReturnsOneOTPIDForEveryCopy(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(202, otpMultiChannelSendResponse)))
	c := newTestClient(t, m)

	result, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose: "login",
		AppHash: "AbCdEf123+/",
		To:      map[string]any{"email": "a@b.c", "phone_number": "+96512345678"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// One code, one id to verify — the fan-out is a delivery detail.
	if result.OTPID != "018f7c2e-0000-7000-8000-000000000001" || result.Channel != "email" {
		t.Errorf("result = %+v", result)
	}
	if result.Code != "001234" {
		t.Error("missing returned code")
	}
	if !reflect.DeepEqual(result.Channels, []string{"email", "whatsapp"}) {
		t.Errorf("Channels = %v", result.Channels)
	}
	want := map[string]any{
		"purpose":  "login",
		"app_hash": "AbCdEf123+/",
		"to":       map[string]any{"email": "a@b.c", "phone_number": "+96512345678"},
	}
	if got := m.lastCall(t).jsonBody(t); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestOTPSendChannelsEmptyOnOlderServers(t *testing.T) {
	legacy := map[string]any{
		"otp_id":     "018f7c2e-0000-7000-8000-000000000001",
		"expires_at": "2026-07-02T12:05:00Z",
		"channel":    "sms",
		"livemode":   true,
	}
	m := newMockAPI(t, always(jsonStub(202, legacy)))
	c := newTestClient(t, m)

	result, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose: "login",
		To:      map[string]any{"phone_number": "+96512345678"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Channels) != 0 || result.Channel != "sms" {
		t.Errorf("result = %+v", result)
	}
}

func TestOTPSend(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(202, otpSendResponse)))
	c := newTestClient(t, m)

	result, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose: "login",
		To:      map[string]any{"phone_number": "+96512345678"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.OTPID != "018f7c2e-0000-7000-8000-000000000001" || result.Channel != "sms" {
		t.Errorf("result = %+v", result)
	}
	wantExpiry := time.Date(2026, 7, 2, 12, 5, 0, 0, time.UTC)
	if !result.ExpiresAt.Equal(wantExpiry) {
		t.Errorf("ExpiresAt = %v, want %v", result.ExpiresAt, wantExpiry)
	}
	if len(result.TaskIDs) != 1 || result.TaskIDs[0] != "t1" {
		t.Errorf("TaskIDs = %v", result.TaskIDs)
	}
	if !result.Livemode {
		t.Error("Livemode = false, want true on a live OTP send")
	}

	last := m.lastCall(t)
	if last.method != "POST" || last.path != "/api/v1/otp/send/" {
		t.Errorf("%s %s", last.method, last.path)
	}
	want := map[string]any{
		"purpose": "login",
		"to":      map[string]any{"phone_number": "+96512345678"},
	}
	if got := last.jsonBody(t); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	key := last.header.Get("Idempotency-Key")
	uuidV4 := regexp.MustCompile(
		`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidV4.MatchString(key) {
		t.Errorf("Idempotency-Key = %q, want a v4 UUID", key)
	}
}

func TestOTPSendExplicitIdempotencyKey(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(202, otpSendResponse)))
	c := newTestClient(t, m)

	_, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose:        "login",
		To:             map[string]any{"email": "a@b.c"},
		IdempotencyKey: "otp-key-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.lastCall(t).header.Get("Idempotency-Key"); got != "otp-key-1" {
		t.Errorf("Idempotency-Key = %q", got)
	}
}

func TestOTPSendRetriedWithSameKey(t *testing.T) {
	m := newMockAPI(t, sequence(
		jsonStub(503, map[string]any{}),
		jsonStub(202, otpSendResponse),
	))
	c := newTestClient(t, m, WithMaxRetries(2))
	captureSleeps(c)

	result, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose: "login",
		To:      map[string]any{"phone_number": "+1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Channel != "sms" {
		t.Errorf("Channel = %q", result.Channel)
	}
	if m.callCount() != 2 {
		t.Fatalf("calls = %d, want 2", m.callCount())
	}
	first := m.call(0).header.Get("Idempotency-Key")
	second := m.call(1).header.Get("Idempotency-Key")
	if first == "" || first != second {
		t.Errorf("Idempotency-Key differs across attempts: %q vs %q", first, second)
	}
}

func TestOTPVerifySuccess(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"verified":    true,
		"purpose":     "login",
		"livemode":    true,
		"verified_at": "2026-07-02T12:01:00Z",
	})))
	c := newTestClient(t, m)

	result, err := c.OTP.Verify(t.Context(), OTPVerifyParams{OTPID: "otp-1", Code: " 424242 "})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Verified || result.Purpose != "login" {
		t.Errorf("result = %+v", result)
	}
	if !result.Livemode {
		t.Error("Livemode = false, want true on a live OTP verify")
	}
	wantAt := time.Date(2026, 7, 2, 12, 1, 0, 0, time.UTC)
	if !result.VerifiedAt.Equal(wantAt) {
		t.Errorf("VerifiedAt = %v", result.VerifiedAt)
	}

	last := m.lastCall(t)
	if last.method != "POST" || last.path != "/api/v1/otp/verify/" {
		t.Errorf("%s %s", last.method, last.path)
	}
	// The code is passed through verbatim (no trimming client-side).
	want := map[string]any{"otp_id": "otp-1", "code": " 424242 "}
	if got := last.jsonBody(t); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if got := last.header.Get("Idempotency-Key"); got != "" {
		t.Errorf("verify must not send an Idempotency-Key, got %q", got)
	}
}

func TestOTPSendDecodesTestModeLivemodeFalse(t *testing.T) {
	body := map[string]any{}
	for k, v := range otpSendResponse {
		body[k] = v
	}
	body["livemode"] = false
	m := newMockAPI(t, always(jsonStub(202, body)))
	c := newTestClient(t, m)

	result, err := c.OTP.Send(t.Context(), OTPSendParams{
		Purpose: "login",
		To:      map[string]any{"phone_number": "+96512345678"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Livemode {
		t.Error("Livemode = true, want false on a test-mode OTP send")
	}
}

func TestOTPVerifyDecodesTestModeLivemodeFalse(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"verified":    true,
		"purpose":     "login",
		"livemode":    false,
		"verified_at": "2026-07-02T12:01:00Z",
	})))
	c := newTestClient(t, m)

	result, err := c.OTP.Verify(t.Context(), OTPVerifyParams{OTPID: "otp-1", Code: "000000"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Verified {
		t.Errorf("result = %+v", result)
	}
	if result.Livemode {
		t.Error("Livemode = true, want false on a test-mode OTP verify")
	}
}

func TestOTPVerifyWrongCodeExposesRemainingAttempts(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(400, map[string]any{
		"verified":           false,
		"remaining_attempts": 2,
	})))
	c := newTestClient(t, m)

	_, err := c.OTP.Verify(t.Context(), OTPVerifyParams{OTPID: "otp-1", Code: "000000"})
	if !IsBadRequest(err) {
		t.Fatalf("want 400 APIError, got %v", err)
	}
	apiErr := err.(*APIError)
	var failure struct {
		Verified          bool `json:"verified"`
		RemainingAttempts int  `json:"remaining_attempts"`
	}
	if unmarshalErr := json.Unmarshal(apiErr.Body, &failure); unmarshalErr != nil {
		t.Fatalf("Body is not the failure JSON: %v (body: %s)", unmarshalErr, apiErr.Body)
	}
	if failure.Verified || failure.RemainingAttempts != 2 {
		t.Errorf("failure body = %+v", failure)
	}
}

func TestOTPPurposesListsActiveConfigurations(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{
		"results": []any{
			map[string]any{
				"name":        "login",
				"channel":     "sms",
				"channels":    []any{"sms"},
				"description": "",
				"code_length": 6,
				"ttl_seconds": 300,
			},
			map[string]any{
				"name":        "verify-wa",
				"channel":     "whatsapp",
				"channels":    []any{"whatsapp", "email"},
				"description": "Operator OTP",
				"code_length": 8,
				"ttl_seconds": 600,
			},
		},
	})))
	c := newTestClient(t, m)

	purposes, err := c.OTP.Purposes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(purposes) != 2 || purposes[0].Name != "login" || purposes[1].Name != "verify-wa" {
		t.Fatalf("purposes = %+v", purposes)
	}
	want := OTPPurpose{
		Name: "verify-wa",
		// A purpose can deliver one code over several channels.
		Channel:     "whatsapp",
		Channels:    []string{"whatsapp", "email"},
		Description: "Operator OTP",
		CodeLength:  8,
		TTLSeconds:  600,
	}
	// DeepEqual, not ==: OTPPurpose carries a slice, so it is not comparable.
	if !reflect.DeepEqual(purposes[1], want) {
		t.Errorf("purposes[1] = %+v, want %+v", purposes[1], want)
	}
	if !reflect.DeepEqual(purposes[0].Channels, []string{"sms"}) {
		t.Errorf("purposes[0].Channels = %v", purposes[0].Channels)
	}

	last := m.lastCall(t)
	if last.method != "GET" || last.path != "/api/v1/otp/purposes/" {
		t.Errorf("%s %s", last.method, last.path)
	}
	if len(last.query) != 0 {
		t.Errorf("query = %v, want none", last.query)
	}
	if got := last.header.Get("Idempotency-Key"); got != "" {
		t.Errorf("purposes must not send an Idempotency-Key, got %q", got)
	}
}

func TestOTPPurposesToleratesMissingResults(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(200, map[string]any{"unexpected": true})))
	c := newTestClient(t, m)

	purposes, err := c.OTP.Purposes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if purposes == nil {
		t.Fatal("purposes = nil, want an empty non-nil slice")
	}
	if len(purposes) != 0 {
		t.Errorf("purposes = %+v, want empty", purposes)
	}
}

func TestOTPVerifyExpiredIsGone(t *testing.T) {
	m := newMockAPI(t, always(jsonStub(410, map[string]any{
		"type":   "https://acme.silon.tech/docs/errors/otp-expired",
		"title":  "Gone",
		"status": 410,
		"detail": "This code has expired.",
		"field":  nil,
	})))
	c := newTestClient(t, m)

	_, err := c.OTP.Verify(t.Context(), OTPVerifyParams{OTPID: "otp-1", Code: "424242"})
	if !IsGone(err) {
		t.Fatalf("want 410 APIError, got %v", err)
	}
	if !strings.Contains(err.Error(), "expired") {
		t.Errorf("message = %q, want it to mention 'expired'", err.Error())
	}
	apiErr := err.(*APIError)
	if len(apiErr.Errors) != 1 || apiErr.Errors[0].Code != "otp-expired" {
		t.Errorf("Errors = %+v", apiErr.Errors)
	}
}
