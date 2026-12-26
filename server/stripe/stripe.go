// Package stripe talks to Stripe's API: the few calls MUM needs to let people
// pay for a plan on Stripe's own pages. MUM never sees card details.
package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// Base is Stripe's API.
	Base = "https://api.stripe.com"
	// version fixes the shape of Stripe's answers.
	version    = "2026-12-16.endive"
	timeout    = 15 * time.Second
	maxAnswer  = 1 << 20
	maxIDBytes = 255
)

var (
	// ErrUnavailable is for a request without a usable answer. Whether it was
	// carried out is not known.
	ErrUnavailable = errors.New("stripe did not answer")
	// ErrKeyRefused is for a key Stripe doesn't accept.
	ErrKeyRefused = errors.New("stripe refused the key")
	// ErrPermission is for a restricted key that isn't allowed to do this.
	ErrPermission = errors.New("the stripe key misses a permission")
	// ErrNotFound is for something this Stripe account doesn't have.
	ErrNotFound = errors.New("stripe has no such object")
)

// Refusal is Stripe turning a request down.
type Refusal struct {
	Status int
	Code   string
	// Param is the field Stripe didn't accept, when it named one.
	Param string
}

func (r *Refusal) Error() string {
	text := fmt.Sprintf("stripe refused the request: %d %s", r.Status, r.Code)
	if r.Param != "" {
		text += " in " + r.Param
	}
	return text
}

var (
	keyPattern   = regexp.MustCompile(`^(?:rk|sk)_(test|live)_[A-Za-z0-9_]{10,240}$`)
	paramPattern = regexp.MustCompile(`^[a-z0-9_\[\]]{1,100}$`)
	idPattern    = regexp.MustCompile(`^[a-z]+_[A-Za-z0-9_]+$`)
)

// ParseKey reports whether a key has the shape of a secret or restricted key,
// and whether it takes real payments.
func ParseKey(key string) (live, ok bool) {
	m := keyPattern.FindStringSubmatch(key)
	return m != nil && m[1] == "live", m != nil
}

// Client is one Stripe account.
type Client struct {
	base, key string
	http      *http.Client
}

// New makes a client. An empty base is Stripe itself.
func New(base, key string, client *http.Client) *Client {
	if base == "" {
		base = Base
	}
	copied := http.Client{Timeout: timeout}
	if client != nil {
		copied = *client
		copied.Timeout = timeout
	}
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{base: strings.TrimRight(base, "/"), key: key, http: &copied}
}

// Checkout is a payment page.
type Checkout struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	Status       string `json:"status"` // open, complete or expired
	Subscription string `json:"subscription"`
	Customer     string `json:"customer"`
}

// NewCheckout is what a payment page is made from.
type NewCheckout struct {
	// Reference is MUM's own ID for it, and the idempotency key.
	Reference string
	Name      string
	Amount    int64
	Currency  string
	Every     string // month or year
	// FirstPayment is the Unix time of the first payment, or 0 for right away.
	FirstPayment int64
	// Customer is set for someone who already pays, and empty for anyone else.
	Customer  string
	ReturnURL string
	CancelURL string
	ExpiresAt int64
}

// OpenCheckout makes the payment page for a subscription. Asking again with
// the same values within a day returns the same page.
func (c *Client) OpenCheckout(ctx context.Context, n NewCheckout) (Checkout, error) {
	form := url.Values{
		"mode":                                           {"subscription"},
		"allowed_payment_method_types[0]":                {"card"},
		"client_reference_id":                            {n.Reference},
		"metadata[mum_checkout]":                         {n.Reference},
		"subscription_data[metadata][mum_checkout]":      {n.Reference},
		"line_items[0][quantity]":                        {"1"},
		"line_items[0][price_data][currency]":            {strings.ToLower(n.Currency)},
		"line_items[0][price_data][unit_amount]":         {strconv.FormatInt(n.Amount, 10)},
		"line_items[0][price_data][recurring][interval]": {n.Every},
		"line_items[0][price_data][product_data][name]":  {n.Name},
		"success_url":                                    {n.ReturnURL},
		"cancel_url":                                     {n.CancelURL},
		"expires_at":                                     {strconv.FormatInt(n.ExpiresAt, 10)},
	}
	if n.FirstPayment > 0 {
		form.Set("subscription_data[trial_end]", strconv.FormatInt(n.FirstPayment, 10))
	}
	if n.Customer != "" {
		form.Set("customer", n.Customer)
	}
	var out Checkout
	if err := c.call(ctx, http.MethodPost, "/v1/checkout/sessions", form, "checkout-"+n.Reference, &out); err != nil {
		return out, err
	}
	if !validID(out.ID, "cs_") || !secureURL(out.URL) {
		return out, ErrUnavailable
	}
	return out, nil
}

// Checkout reads a payment page.
func (c *Client) Checkout(ctx context.Context, id string) (Checkout, error) {
	var out Checkout
	err := c.call(ctx, http.MethodGet, "/v1/checkout/sessions/"+url.PathEscape(id), nil, "", &out)
	if err == nil && (out.ID != id || out.Status == "complete" && (!validID(out.Subscription, "sub_") || !validID(out.Customer, "cus_"))) {
		err = ErrUnavailable
	}
	return out, err
}

// ExpireCheckout closes a payment page nobody paid on.
func (c *Client) ExpireCheckout(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/checkout/sessions/"+url.PathEscape(id)+"/expire", url.Values{}, "expire-"+id, nil)
}

// Subscription is what someone pays for.
type Subscription struct {
	ID       string
	Customer string
	Status   string
	// PeriodEnd is when the paid time, or the time before the first payment,
	// runs out.
	PeriodEnd time.Time
	// CancelsAt is when it stops by itself, or zero while it renews.
	CancelsAt time.Time
}

type subscriptionAnswer struct {
	ID                string `json:"id"`
	Customer          string `json:"customer"`
	Status            string `json:"status"`
	CancelAt          int64  `json:"cancel_at"`
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
	Items             struct {
		Data []struct {
			PeriodEnd int64 `json:"current_period_end"`
		} `json:"data"`
	} `json:"items"`
}

func (a subscriptionAnswer) subscription(id string) (Subscription, error) {
	if a.ID != id || a.Status == "" || !validID(a.Customer, "cus_") || len(a.Items.Data) == 0 || a.Items.Data[0].PeriodEnd <= 0 {
		return Subscription{}, ErrUnavailable
	}
	s := Subscription{ID: a.ID, Customer: a.Customer, Status: a.Status, PeriodEnd: time.Unix(a.Items.Data[0].PeriodEnd, 0)}
	switch {
	case a.CancelAt > 0:
		s.CancelsAt = time.Unix(a.CancelAt, 0)
	case a.CancelAtPeriodEnd:
		s.CancelsAt = s.PeriodEnd
	}
	return s, nil
}

// Subscription reads a subscription.
func (c *Client) Subscription(ctx context.Context, id string) (Subscription, error) {
	var out subscriptionAnswer
	if err := c.call(ctx, http.MethodGet, "/v1/subscriptions/"+url.PathEscape(id), nil, "", &out); err != nil {
		return Subscription{}, err
	}
	return out.subscription(id)
}

// CancelSubscription stops a subscription now, so nothing is charged any more.
// With credit, the unused part of the paid time goes to the customer's balance,
// which pays for their next invoices. Cancelling twice is safe: Stripe then
// says it doesn't know the subscription, and Subscription still reads it as
// canceled.
func (c *Client) CancelSubscription(ctx context.Context, id string, credit bool) (Subscription, error) {
	path := "/v1/subscriptions/" + url.PathEscape(id)
	if credit {
		path += "?prorate=true&invoice_now=true"
	}
	var out subscriptionAnswer
	if err := c.call(ctx, http.MethodDelete, path, nil, "", &out); err != nil {
		return Subscription{}, err
	}
	return out.subscription(id)
}

// CancelAtPeriodEnd lets a subscription run until the paid time is over and
// takes no payment after that.
func (c *Client) CancelAtPeriodEnd(ctx context.Context, id string) (Subscription, error) {
	var out subscriptionAnswer
	if err := c.call(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id), url.Values{"cancel_at_period_end": {"true"}}, "", &out); err != nil {
		return Subscription{}, err
	}
	return out.subscription(id)
}

// CreatePortalConfiguration says what people can do on Stripe's own page for
// their payments: change the card, see invoices, and cancel at the end of the
// time they paid for.
func (c *Client) CreatePortalConfiguration(ctx context.Context, reference string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	form := url.Values{
		"name": {"MUM"},
		"features[payment_method_update][enabled]": {"true"},
		"features[invoice_history][enabled]":       {"true"},
		"features[subscription_cancel][enabled]":   {"true"},
		"features[subscription_cancel][mode]":      {"at_period_end"},
	}
	err := c.call(ctx, http.MethodPost, "/v1/billing_portal/configurations", form, "portal-"+reference, &out)
	if err == nil && !validID(out.ID, "bpc_") {
		err = ErrUnavailable
	}
	return out.ID, err
}

// OpenPortal makes the address where a customer manages their payments.
func (c *Client) OpenPortal(ctx context.Context, customer, configuration, returnURL string) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	err := c.call(ctx, http.MethodPost, "/v1/billing_portal/sessions", url.Values{"customer": {customer}, "configuration": {configuration}, "return_url": {returnURL}}, "", &out)
	if err == nil && !secureURL(out.URL) {
		err = ErrUnavailable
	}
	return out.URL, err
}

// Check makes sure the key can read what MUM reads.
func (c *Client) Check(ctx context.Context) error {
	for _, path := range []string{"/v1/checkout/sessions", "/v1/subscriptions"} {
		if err := c.call(ctx, http.MethodGet, path+"?limit=1", nil, "", nil); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) call(ctx context.Context, method, path string, form url.Values, idempotency string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Stripe-Version", version)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotency != "" {
		req.Header.Set("Idempotency-Key", idempotency)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil || len(data) > maxAnswer {
		return ErrUnavailable
	}
	switch res.StatusCode {
	case http.StatusOK:
		if out != nil && json.Unmarshal(data, out) != nil {
			return ErrUnavailable
		}
		return nil
	case http.StatusUnauthorized:
		return ErrKeyRefused
	case http.StatusForbidden:
		return ErrPermission
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusBadRequest, http.StatusPaymentRequired:
		// Only the code and the field are kept: the message can repeat what was sent.
		var refusal struct {
			Error struct {
				Code  string `json:"code"`
				Param string `json:"param"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &refusal)
		if refusal.Error.Code == "resource_missing" {
			return ErrNotFound
		}
		out := &Refusal{Status: res.StatusCode, Code: refusal.Error.Code}
		if paramPattern.MatchString(refusal.Error.Param) {
			out.Param = refusal.Error.Param
		}
		return out
	}
	return ErrUnavailable
}

func validID(id, prefix string) bool {
	return len(id) <= maxIDBytes && strings.HasPrefix(id, prefix) && idPattern.MatchString(id)
}

func secureURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
