package stripe

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseKey(t *testing.T) {
	for key, want := range map[string][2]bool{
		"rk_live_0123456789ab":   {true, true},
		"sk_test_0123456789ab":   {false, true},
		"pk_live_0123456789ab":   {false, false},
		"rk_live_short":          {false, false},
		"rk_live_0123456789a\nb": {false, false},
		"":                       {false, false},
	} {
		if live, ok := ParseKey(key); live != want[0] || ok != want[1] {
			t.Errorf("%q: %v %v", key, live, ok)
		}
	}
}

func answering(t *testing.T, status int, body string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Stripe-Version") != version {
			t.Error("no version")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return New(server.URL, "rk_test_0123456789ab", nil)
}

func TestSubscriptionEnds(t *testing.T) {
	const start = `{"id":"sub_1","customer":"cus_1","status":"active","items":{"data":[{"current_period_end":1800000000}]}`
	for more, cancels := range map[string]int64{`}`: 0, `,"cancel_at_period_end":true}`: 1800000000, `,"cancel_at":1790000000}`: 1790000000} {
		s, err := answering(t, 200, start+more).Subscription(t.Context(), "sub_1")
		if err != nil || !s.PeriodEnd.Equal(time.Unix(1800000000, 0)) || cancels == 0 != s.CancelsAt.IsZero() || cancels != 0 && s.CancelsAt.Unix() != cancels {
			t.Error(more, s, err)
		}
	}
	if _, err := answering(t, 200, start+`}`).Subscription(t.Context(), "sub_2"); !errors.Is(err, ErrUnavailable) {
		t.Error("took another subscription's answer", err)
	}
}

func TestErrors(t *testing.T) {
	for status, want := range map[int]error{401: ErrKeyRefused, 403: ErrPermission, 404: ErrNotFound, 409: ErrUnavailable, 429: ErrUnavailable, 500: ErrUnavailable, 302: ErrUnavailable} {
		if err := answering(t, status, `{}`).Check(t.Context()); !errors.Is(err, want) {
			t.Error(status, err)
		}
	}
	var refusal *Refusal
	if err := answering(t, 400, `{"error":{"code":"amount_too_small","message":"rk_test_secret"}}`).Check(t.Context()); !errors.As(err, &refusal) || refusal.Code != "amount_too_small" || refusal.Error() != "stripe refused the request: 400 amount_too_small" {
		t.Error(err)
	}
	if err := answering(t, 400, `{"error":{"param":"line_items[0][price_data]"}}`).Check(t.Context()); err == nil || !strings.HasSuffix(err.Error(), "in line_items[0][price_data]") {
		t.Error(err)
	}
	if err := answering(t, 400, `{"error":{"param":"Sent rk_test_secret"}}`).Check(t.Context()); err == nil || strings.Contains(err.Error(), "secret") {
		t.Error("repeated what was sent", err)
	}
	if _, err := answering(t, 200, `{"id":"cs_test_1","url":"http://stripe.example/pay"}`).OpenCheckout(t.Context(), NewCheckout{}); !errors.Is(err, ErrUnavailable) {
		t.Error("an address without https", err)
	}
}
